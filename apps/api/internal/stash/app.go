package stash

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/mmcenti/stash/apps/api/internal/stashdb"
)

type App struct {
	db         *sql.DB
	q          *stashdb.Queries
	baseURL    *url.URL
	secret     []byte
	send       mailer
	adminEmail string
}

func New(db *sql.DB, baseURL *url.URL, secret []byte, send mailer) *App {
	return &App{db: db, q: stashdb.New(db), baseURL: baseURL, secret: secret, send: send}
}

func (a *App) Routes(frontend http.Handler) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer, securityHeaders, a.checkOrigin)
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		if err := a.db.PingContext(r.Context()); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok\n"))
	})
	r.Post("/api/auth/login", a.login)
	r.Post("/api/auth/logout", a.logout)
	r.Get("/auth/verify", a.verifyPage)
	r.Post("/auth/verify", a.verify)
	r.Route("/api/app", func(r chi.Router) {
		r.Use(a.requireUser)
		r.Get("/me", a.me)
		r.Get("/admin/users", a.adminUsers)
		r.Patch("/admin/users/{id}", a.adminUpdateUser)
		r.Patch("/me", a.updateProfile)
		r.Post("/invites", a.invite)
		r.Get("/wishlists", a.wishlists)
		r.Post("/wishlists", a.addWishlist)
		r.Get("/wishlists/{id}", a.wishlist)
		r.Patch("/wishlists/{id}", a.updateWishlist)
		r.Delete("/wishlists/{id}", a.deleteWishlist)
		r.Post("/wishlists/{id}/regenerate-slug", a.rotateWishlist)
		r.Post("/wishlists/{id}/items", a.addItem)
		r.Patch("/items/{id}", a.updateItem)
		r.Delete("/items/{id}", a.deleteItem)
		r.Post("/items/{id}/restore", a.restoreItem)
		r.Post("/scrape", a.scrape)
	})
	r.Route("/api/tracker", func(r chi.Router) {
		r.Use(a.requireUser)
		r.Get("/", a.withTracker(getTracker))
		r.Post("/recipients", a.withTracker(saveTrackerRecipient))
		r.Patch("/recipients/{id}", a.withTracker(saveTrackerRecipient))
		r.Delete("/recipients/{id}", a.withTracker(deleteTrackerRecipient))
		r.Post("/items", a.withTracker(saveTrackerItem))
		r.Patch("/items/{id}", a.withTracker(saveTrackerItem))
		r.Delete("/items/{id}", a.withTracker(deleteTrackerItem))
		r.Post("/join/{invite_token}", a.joinTracker)
	})
	r.Route("/api/w/{slug}", func(r chi.Router) {
		r.Get("/", a.publicWishlist)
		r.Post("/items/{id}/purchase", a.purchase)
		r.Delete("/items/{id}/purchase", a.unpurchase)
	})
	r.NotFound(frontend.ServeHTTP)
	return r
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/auth/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) checkOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS" {
			origin := r.Header.Get("Origin")
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" ||
				(origin != "" && origin != a.baseURL.Scheme+"://"+a.baseURL.Host) {
				fail(w, 403, "ORIGIN", "This request must come from Stash.")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

type userKey struct{}

func owner(r *http.Request) stashdb.User { return r.Context().Value(userKey{}).(stashdb.User) }

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func fail(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"code": code, "message": message})
}

func invalid(w http.ResponseWriter, message string) { fail(w, 400, "INVALID_INPUT", message) }

func databaseError(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "NOT_FOUND", "We couldn’t find that.")
		return
	}
	log.Printf("database operation failed (%T)", err)
	fail(w, 500, "INTERNAL_ERROR", "Something went wrong. Please try again.")
}

func decode(w http.ResponseWriter, r *http.Request, data any, optional bool) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err := decoder.Decode(data)
	if optional && errors.Is(err, io.EOF) {
		return true
	}
	if err != nil || !errors.Is(decoder.Decode(new(any)), io.EOF) {
		invalid(w, "Enter a valid JSON request.")
		return false
	}
	return true
}

func getCookie(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}

func setCookie(w http.ResponseWriter, name, value string, age time.Duration) {
	maxAge := int(age.Seconds())
	if age < 0 {
		maxAge = -1
	}
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: maxAge,
		Expires: time.Now().Add(age), Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}
