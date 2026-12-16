package stash

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/mmcenti/stash/apps/api/internal/stashdb"
)

const (
	sessionCookie = "stash_session"
	sessionAge    = 30 * 24 * time.Hour
	magicAge      = 15 * time.Minute
)

func tokenHash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (a *App) Seed(ctx context.Context, emails string) error {
	for _, entry := range strings.Split(emails, ",") {
		email := strings.ToLower(strings.TrimSpace(entry))
		if email == "" {
			continue
		}
		if !validEmail(email) {
			return errors.New("ADMIN_EMAILS contains an invalid email address")
		}
		if a.adminEmail == "" {
			a.adminEmail = email
		}
		name, _, _ := strings.Cut(email, "@")
		if _, err := a.q.AddUser(ctx, stashdb.AddUserParams{ID: uuid.NewString(), Email: email, Name: name}); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) issueLink(ctx context.Context, u stashdb.User, copy emailCopy, redirect string) error {
	raw := rand.Text()
	hash := tokenHash(raw)
	if err := a.q.PruneMagicTokens(ctx); err != nil {
		return err
	}
	count, err := a.q.AddMagicToken(ctx, stashdb.AddMagicTokenParams{
		TokenHash: hash, UserID: u.ID, ExpiresUnix: time.Now().Add(magicAge).Unix(), RedirectPath: nullable(redirect),
	})
	if err != nil || count == 0 {
		return err
	}
	link := a.baseURL.ResolveReference(&url.URL{Path: "/auth/verify", RawQuery: url.Values{"token": {raw}}.Encode()})
	if err := a.send(ctx, u.Email, link.String(), copy); err != nil {
		_ = a.q.DeleteMagicToken(context.WithoutCancel(ctx), hash)
		return err
	}
	return nil
}

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email    string `json:"email"`
		Redirect string `json:"redirect"`
	}
	if !decode(w, r, &input, false) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(input.Email))
	if !validEmail(email) {
		invalid(w, "Enter a valid email address.")
		return
	}
	if input.Redirect != "" && !validTrackerRedirect(input.Redirect) {
		invalid(w, "Open the tracker invite link to sign in.")
		return
	}
	user, err := a.q.UserByEmail(r.Context(), email)
	if err == nil {
		if err := a.issueLink(r.Context(), user, signInEmail, input.Redirect); err != nil {
			mailFailure(err)
		}
	} else if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "NOT_INVITED", "That email isn’t on the invited list. If you’re buying a gift, use the direct share link the list owner sent you—no account needed.")
		return
	} else {
		databaseError(w, err)
		return
	}
	writeJSON(w, 202, map[string]string{"message": "Check your inbox for a sign-in link. If it doesn’t arrive, check that you used the email address your group added to Stash."})
}

func (a *App) invite(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email string `json:"email"`
		Name  string `json:"name"`
	}
	if !decode(w, r, &input, false) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(input.Email))
	name := strings.TrimSpace(input.Name)
	if !validEmail(email) || name == "" || len(name) > 100 {
		invalid(w, "Enter a name and a valid email address.")
		return
	}
	if _, err := a.q.AddUser(r.Context(), stashdb.AddUserParams{ID: uuid.NewString(), Email: email, Name: name}); err != nil {
		databaseError(w, err)
		return
	}
	user, err := a.q.UserByEmail(r.Context(), email)
	if err != nil {
		databaseError(w, err)
		return
	}
	if err := a.issueLink(r.Context(), user, inviteEmail, ""); err != nil {
		mailFailure(err)
		fail(w, 502, "MAIL_FAILED", "The account was added, but the email couldn’t be sent. Try again.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

var verifyTemplate = template.Must(template.New("verify").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex, nofollow"><link rel="icon" href="/stash.svg"><script src="/theme.js"></script><title>Sign in · Stash</title>
<style>:root{color-scheme:light dark}:root[data-theme="light"]{color-scheme:light}:root[data-theme="dark"]{color-scheme:dark}body{margin:0;min-height:100dvh;display:grid;place-items:center;background:light-dark(#f8f7f4,#151d26);color:light-dark(#263442,#f2eee7);font:16px system-ui}
main{background:light-dark(#fff,#212c38);border:1px solid light-dark(#e5e1da,#394958);border-radius:20px;padding:36px;width:min(340px,calc(100vw - 105px))}
h1{font-size:30px;margin:16px 0 8px}p{line-height:1.6;color:light-dark(#55616b,#bcc7d1)}button{background:#e89d3c;padding:12px 20px;border:0;border-radius:9px;font:inherit;font-weight:700;color:#263442;cursor:pointer}a{color:inherit} :focus-visible{outline:2px solid light-dark(#a95e0d,#ffbb68);outline-offset:3px}</style>
</head><body><main><img src="/stash.svg" alt="Stash" width="38" height="38">
{{if .}}<h1>Sign in to Stash</h1><p>Use the button below to open your wishlists.</p>
<form method="post" action="/auth/verify"><input type="hidden" name="token" value="{{.}}"><button type="submit">Complete Sign-In</button></form>
{{else}}<h1>Link expired or used</h1><p>Request another sign-in link to open your wishlists.</p><a href="/login">Back to sign in</a>{{end}}</main></body></html>`))

func showVerify(w http.ResponseWriter, token string, status int) {
	// Keep the token out of referrers while allowing browsers to attach an Origin to the form POST.
	w.Header().Set("Referrer-Policy", "strict-origin")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; img-src 'self'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	w.WriteHeader(status)
	_ = verifyTemplate.Execute(w, token)
}

func (a *App) verifyPage(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" || len(token) > 128 {
		showVerify(w, "", 400)
		return
	}
	showVerify(w, token, 200)
}

func (a *App) verify(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	if err := r.ParseForm(); err != nil {
		showVerify(w, "", 400)
		return
	}
	raw := r.PostForm.Get("token")
	if raw == "" || len(raw) > 128 {
		showVerify(w, "", 400)
		return
	}
	link, err := a.q.ConsumeMagicToken(r.Context(), tokenHash(raw))
	if errors.Is(err, sql.ErrNoRows) {
		showVerify(w, "", 400)
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if _, err := a.db.ExecContext(r.Context(), "UPDATE users SET last_sign_in_at = CURRENT_TIMESTAMP WHERE id = ?", link.UserID); err != nil {
		databaseError(w, err)
		return
	}
	payload := link.UserID + "." + strconv.FormatInt(time.Now().Add(sessionAge).Unix(), 10)
	setCookie(w, sessionCookie, payload+"."+a.sign(payload), sessionAge)
	destination := "/app"
	if validTrackerRedirect(link.RedirectPath.String) {
		destination = link.RedirectPath.String
	}
	http.Redirect(w, r, destination, http.StatusSeeOther)
}

func (a *App) sign(payload string) string {
	mac := hmac.New(sha256.New, a.secret)
	_, _ = mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (a *App) sessionUserID(r *http.Request) string {
	parts := strings.Split(getCookie(r, sessionCookie), ".")
	if len(parts) == 3 && hmac.Equal([]byte(parts[2]), []byte(a.sign(parts[0]+"."+parts[1]))) {
		expires, err := strconv.ParseInt(parts[1], 10, 64)
		if err == nil && time.Now().Unix() < expires {
			return parts[0]
		}
	}
	return ""
}

func (a *App) requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id := a.sessionUserID(r); id != "" {
			user, err := a.q.UserByID(r.Context(), id)
			if err == nil {
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey{}, user)))
				return
			}
			if !errors.Is(err, sql.ErrNoRows) {
				databaseError(w, err)
				return
			}
		}
		fail(w, 401, "UNAUTHENTICATED", "Sign in to open your wishlists.")
	})
}

func (a *App) logout(w http.ResponseWriter, _ *http.Request) {
	setCookie(w, sessionCookie, "", -time.Hour)
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) me(w http.ResponseWriter, r *http.Request) {
	a.writeProfile(w, owner(r))
}

func (a *App) updateProfile(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name         *string `json:"name"`
		DefaultTheme *string `json:"default_theme"`
	}
	if !decode(w, r, &input, false) {
		return
	}
	update := stashdb.UpdateProfileParams{ID: owner(r).ID}
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" || len(name) > 100 {
			invalid(w, "Enter a display name up to 100 characters.")
			return
		}
		update.Name = sql.NullString{String: name, Valid: true}
	}
	if input.DefaultTheme != nil {
		switch theme := *input.DefaultTheme; theme {
		case "system", "light", "dark":
			update.DefaultTheme = sql.NullString{String: theme, Valid: true}
		default:
			invalid(w, "Choose System, Light, or Dark for your default theme.")
			return
		}
	}
	user, err := a.q.UpdateProfile(r.Context(), update)
	if err != nil {
		databaseError(w, err)
		return
	}
	a.writeProfile(w, user)
}

func (a *App) writeProfile(w http.ResponseWriter, user stashdb.User) {
	writeJSON(w, 200, struct {
		stashdb.User
		IsAdmin bool `json:"is_admin"`
	}{user, a.adminEmail != "" && user.Email == a.adminEmail})
}

func (a *App) adminUsers(w http.ResponseWriter, r *http.Request) {
	if a.adminEmail == "" || owner(r).Email != a.adminEmail {
		fail(w, 403, "FORBIDDEN", "You don't have access to this page.")
		return
	}
	rows, err := a.db.QueryContext(r.Context(), `SELECT u.id, u.name, u.email, u.created_at, u.last_sign_in_at, (SELECT count(*) FROM wishlists w WHERE w.user_id = u.id) FROM users u ORDER BY u.created_at DESC, u.email`)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	type account struct {
		ID            string  `json:"id"`
		Name          string  `json:"name"`
		Email         string  `json:"email"`
		CreatedAt     string  `json:"created_at"`
		LastSignInAt  *string `json:"last_sign_in_at"`
		WishlistCount int     `json:"wishlist_count"`
	}
	users := []account{}
	for rows.Next() {
		var u account
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.CreatedAt, &u.LastSignInAt, &u.WishlistCount); err != nil {
			databaseError(w, err)
			return
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	writeJSON(w, 200, users)
}

// adminUpdateUser changes account identity without granting access to other admins.
func (a *App) adminUpdateUser(w http.ResponseWriter, r *http.Request) {
	if a.adminEmail == "" || owner(r).Email != a.adminEmail {
		fail(w, 403, "FORBIDDEN", "You don't have access to this page.")
		return
	}
	var input struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if !decode(w, r, &input, false) {
		return
	}
	name, email := strings.TrimSpace(input.Name), strings.ToLower(strings.TrimSpace(input.Email))
	if name == "" || len(name) > 100 || !validEmail(email) {
		invalid(w, "Enter a name up to 100 characters and a valid email address.")
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback()
	var oldEmail string
	err = tx.QueryRowContext(r.Context(), "SELECT email FROM users WHERE id = ?", chi.URLParam(r, "id")).Scan(&oldEmail)
	if err != nil {
		databaseError(w, err)
		return
	}
	if oldEmail == a.adminEmail && email != oldEmail {
		invalid(w, "The administrator email is configured in ADMIN_EMAILS and cannot be changed here.")
		return
	}
	var exists bool
	if err = tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM users WHERE email = ? AND id <> ?)", email, chi.URLParam(r, "id")).Scan(&exists); err != nil {
		databaseError(w, err)
		return
	}
	if exists {
		fail(w, 409, "EMAIL_IN_USE", "Another account already uses that email address.")
		return
	}
	if _, err = tx.ExecContext(r.Context(), "UPDATE users SET name = ?, email = ? WHERE id = ?", name, email, chi.URLParam(r, "id")); err != nil {
		databaseError(w, err)
		return
	}
	if oldEmail != email {
		if _, err = tx.ExecContext(r.Context(), "DELETE FROM magic_tokens WHERE user_id = ?", chi.URLParam(r, "id")); err != nil {
			databaseError(w, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		databaseError(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"id": chi.URLParam(r, "id"), "name": name, "email": email})
}
