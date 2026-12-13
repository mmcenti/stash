package stash

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type fixture struct {
	app     *App
	handler http.Handler
	links   []string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	db, err := Open(t.Context(), filepath.Join(t.TempDir(), "stash.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	origin, _ := url.Parse("https://stash.example")
	f := &fixture{}
	f.app = New(db, origin, []byte(strings.Repeat("secret", 8)), func(_ context.Context, _, link string, _ emailCopy) error {
		f.links = append(f.links, link)
		return nil
	})
	if err := f.app.Seed(t.Context(), "owner@example.org"); err != nil {
		t.Fatal(err)
	}
	f.handler = f.app.Routes(http.NotFoundHandler())
	return f
}

func (f *fixture) request(method, target, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if strings.HasPrefix(target, "/auth/verify") && method == "POST" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	f.handler.ServeHTTP(recorder, req)
	return recorder
}

func status(t *testing.T, result *httptest.ResponseRecorder, expected int) {
	t.Helper()
	if result.Code != expected {
		t.Fatalf("got %d, want %d: %s", result.Code, expected, result.Body.String())
	}
}

func jsonBody[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func (f *fixture) token(t *testing.T) *url.URL {
	t.Helper()
	status(t, f.request("POST", "/api/auth/login", `{"email":"OWNER@example.org"}`, nil), 202)
	if len(f.links) == 0 {
		t.Fatal("missing login email")
	}
	link, err := url.Parse(f.links[len(f.links)-1])
	if err != nil {
		t.Fatal(err)
	}
	return link
}

func (f *fixture) signIn(t *testing.T) *http.Cookie {
	t.Helper()
	link := f.token(t)
	result := f.request("POST", link.Path, link.Query().Encode(), nil)
	status(t, result, 303)
	return result.Result().Cookies()[0]
}

func (f *fixture) gift(t *testing.T, owner *http.Cookie) (string, string, string) {
	t.Helper()
	response := f.request("POST", "/api/app/wishlists", `{"title":"Birthday","description":"In green, please"}`, owner)
	status(t, response, 201)
	list := jsonBody[wishlistView](t, response)
	if len(list.ShareSlug) != 12 {
		t.Fatalf("invalid slug: %q", list.ShareSlug)
	}
	response = f.request("POST", "/api/app/wishlists/"+list.ID+"/items",
		`{"title":"Tea cup","price_cents":2400,"notes":"Large","tags":["Kitchen"],"is_favorite":true}`, owner)
	status(t, response, 201)
	item := jsonBody[itemView](t, response)
	return list.ID, list.ShareSlug, item.ID
}

func TestItemPositions(t *testing.T) {
	f := newFixture(t)
	cookie := f.signIn(t)
	list, _, favorite := f.gift(t, cookie)
	path := "/api/app/wishlists/" + list
	first := f.request("POST", path+"/items", `{"title":"First","position":1}`, cookie)
	status(t, first, 201)
	firstID := jsonBody[itemView](t, first).ID
	second := f.request("POST", path+"/items", `{"title":"Second","position":1}`, cookie)
	status(t, second, 201)
	secondID := jsonBody[itemView](t, second).ID
	check := func(want ...string) {
		t.Helper()
		response := f.request("GET", path, "", cookie)
		status(t, response, 200)
		items := jsonBody[struct {
			Items []itemView `json:"items"`
		}](t, response).Items
		if len(items) != len(want) {
			t.Fatalf("got %d items, want %d", len(items), len(want))
		}
		for i, id := range want {
			if items[i].ID != id {
				t.Fatalf("position %d: got %s, want %s", i+1, items[i].ID, id)
			}
		}
	}
	check(favorite, secondID, firstID)
	status(t, f.request("PATCH", "/api/app/items/"+firstID, `{"position":1}`, cookie), 200)
	check(favorite, firstID, secondID)
	status(t, f.request("PATCH", "/api/app/items/"+secondID, `{"is_favorite":true,"position":1}`, cookie), 200)
	check(secondID, favorite, firstID)
}

func TestMagicLinkHashSingleUseAndExpiry(t *testing.T) {
	f := newFixture(t)
	link := f.token(t)
	raw := link.Query().Get("token")
	var stored string
	var expires int64
	if err := f.app.db.QueryRow("SELECT token_hash, unixepoch(expires_at) - unixepoch('now') FROM magic_tokens").Scan(&stored, &expires); err != nil {
		t.Fatal(err)
	}
	if raw == "" || stored == raw || stored != tokenHash(raw) || len(stored) != 64 || expires < 895 || expires > 900 {
		t.Fatal("token storage did not match SHA-256 and 15-minute TTL")
	}
	for range 2 {
		prefetch := f.request("GET", link.RequestURI(), "", nil)
		status(t, prefetch, 200)
		if prefetch.Header().Get("Referrer-Policy") != "strict-origin" {
			t.Fatal("verification page must omit the token from referrers and retain the form Origin")
		}
		if !strings.Contains(prefetch.Body.String(), "Complete Sign-In") || len(prefetch.Result().Cookies()) > 0 {
			t.Fatal("unexpected prefetch behavior")
		}
	}
	var used sql.NullTime
	if err := f.app.db.QueryRow("SELECT used_at FROM magic_tokens WHERE token_hash = ?", stored).Scan(&used); err != nil || used.Valid {
		t.Fatalf("prefetch consumed token: %v", err)
	}
	signedIn := f.request("POST", link.Path, link.Query().Encode(), nil)
	status(t, signedIn, 303)
	cookie := signedIn.Result().Cookies()[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatal("session cookie missing security flags")
	}
	status(t, f.request("GET", "/api/app/me", "", cookie), 200)
	status(t, f.request("POST", link.Path, link.Query().Encode(), nil), 400)
	tampered := *cookie
	tampered.Value += "x"
	status(t, f.request("GET", "/api/app/me", "", &tampered), 401)
	expired := f.token(t)
	if _, err := f.app.db.Exec("UPDATE magic_tokens SET expires_at = datetime('now', '-1 second')"); err != nil {
		t.Fatal(err)
	}
	status(t, f.request("POST", expired.Path, expired.Query().Encode(), nil), 400)
}

func TestSurpriseModeAndDeleteProtection(t *testing.T) {
	f := newFixture(t)
	owner := f.signIn(t)
	listID, slug, itemID := f.gift(t, owner)
	listPath := "/api/app/wishlists/" + listID
	itemPath := "/api/app/items/" + itemID
	claim := f.request("POST", "/api/w/"+slug+"/items/"+itemID+"/purchase", `{"buyer_name":"Linda","store_name":"Shop","order_number":"secret-order"}`, nil)
	status(t, claim, 204)

	for _, tc := range []struct{ show, details bool }{{false, false}, {false, true}, {true, false}, {true, true}} {
		t.Run(fmt.Sprintf("show=%t/details=%t", tc.show, tc.details), func(t *testing.T) {
			settings := fmt.Sprintf(`{"show_purchased_status":%t,"reveal_buyer_details":%t}`, tc.show, tc.details)
			status(t, f.request("PATCH", listPath, settings, owner), 200)
			result := f.request("GET", listPath, "", owner)
			status(t, result, 200)
			items := jsonBody[struct{ Items []itemView }](t, result).Items
			edited := f.request("PATCH", itemPath, `{"title":"Edited cup"}`, owner)
			status(t, edited, 200)
			for _, item := range append(items, jsonBody[itemView](t, edited)) {
				if item.IsPurchased != tc.show || (item.PurchasedAt != nil) != tc.show {
					t.Fatal("wrong purchase visibility")
				}
				if tc.show && tc.details {
					if item.BuyerName != "Linda" || item.StoreName != "Shop" || item.OrderNumber != "secret-order" {
						t.Fatal("missing purchase details")
					}
				} else if item.BuyerName != "" || item.StoreName != "" || item.OrderNumber != "" {
					t.Fatal("purchase details leaked")
				}
			}
			if strings.Contains(result.Body.String()+edited.Body.String(), "buyer_token") {
				t.Fatal("buyer token leaked")
			}
		})
	}
	status(t, f.request("PATCH", listPath, `{"show_purchased_status":false}`, owner), 200)
	guarded := f.request("DELETE", itemPath, "", owner)
	status(t, guarded, 409)
	if out := jsonBody[map[string]string](t, guarded); out["code"] != "ITEM_SECRETLY_PURCHASED" ||
		out["message"] != "Someone has already marked this item purchased. Are you sure you want to delete it?" || len(out) != 2 {
		t.Fatalf("unexpected conflict response: %v", out)
	}
	status(t, f.request("DELETE", itemPath+"?force=true", "", owner), 204)
	status(t, f.request("DELETE", itemPath+"?force=true", "", owner), 404)
}

func TestPublicPurchaseOwnershipAndRotation(t *testing.T) {
	f := newFixture(t)
	owner := f.signIn(t)
	listID, slug, itemID := f.gift(t, owner)
	public := "/api/w/" + slug
	claimPath := public + "/items/" + itemID + "/purchase"
	claim := f.request("POST", claimPath, `{"buyer_name":"Linda","store_name":"Shop","order_number":"secret-order"}`, nil)
	status(t, claim, 204)
	buyer := claim.Result().Cookies()[0]
	if buyer.Name != buyerCookie || !buyer.Secure || !buyer.HttpOnly || buyer.MaxAge != 365*86400 {
		t.Fatal("unexpected buyer cookie")
	}
	status(t, f.request("POST", claimPath, `{"buyer_name":"Other visitor"}`, nil), 409)
	status(t, f.request("POST", claimPath, `{"buyer_name":"Linda","store_name":"New Shop"}`, buyer), 204)

	for _, cookie := range []*http.Cookie{nil, buyer} {
		result := f.request("GET", public, "", cookie)
		status(t, result, 200)
		body := result.Body.String()
		for _, secret := range []string{"order_number", "secret-order", "buyer_token", buyer.Value} {
			if strings.Contains(body, secret) {
				t.Fatalf("public response leaks %s", secret)
			}
		}
		item := jsonBody[struct{ Items []itemView }](t, result).Items[0]
		if !item.IsPurchased || item.PurchasedByMe != (cookie != nil) {
			t.Fatal("wrong buyer ownership")
		}
		if cookie != nil && item.StoreName != "New Shop" {
			t.Fatal("buyer edit was not saved")
		}
	}
	var order string
	if err := f.app.db.QueryRow("SELECT order_number FROM purchases WHERE item_id = ?", itemID).Scan(&order); err != nil || order != "secret-order" {
		t.Fatal("editing without an order number did not preserve the existing order")
	}
	status(t, f.request("DELETE", claimPath, "", nil), 409)
	status(t, f.request("DELETE", claimPath, "", buyer), 204)
	status(t, f.request("POST", claimPath, `{"buyer_name":"Linda"}`, buyer), 204)
	status(t, f.request("DELETE", claimPath, `{"confirm_override":true}`, nil), 204)
	rotated := f.request("POST", "/api/app/wishlists/"+listID+"/regenerate-slug", "", owner)
	status(t, rotated, 200)
	status(t, f.request("GET", public, "", nil), 404)
	status(t, f.request("GET", "/api/w/"+jsonBody[wishlistView](t, rotated).ShareSlug, "", nil), 200)
}

func TestPrivateItems(t *testing.T) {
	f := newFixture(t)
	owner := f.signIn(t)
	listID, slug, sharedID := f.gift(t, owner)
	listPath := "/api/app/wishlists/" + listID
	publicPath := "/api/w/" + slug

	added := f.request("POST", listPath+"/items", `{"title":"Private item","is_private":true}`, owner)
	status(t, added, 201)
	private := jsonBody[itemView](t, added)
	if !private.IsPrivate {
		t.Fatal("new private item is missing its privacy flag")
	}
	itemPath := "/api/app/items/" + private.ID
	purchasePath := publicPath + "/items/" + private.ID + "/purchase"

	status(t, f.request("PATCH", itemPath, `{"position":1}`, owner), 200)
	owned := f.request("GET", listPath, "", owner)
	status(t, owned, 200)
	ownedItems := jsonBody[struct{ Items []itemView }](t, owned).Items
	if len(ownedItems) != 2 || ownedItems[1].ID != private.ID || !ownedItems[1].IsPrivate {
		t.Fatalf("expected the owner's list to include the private item after moving it, got %+v", ownedItems)
	}

	assertShared := func(wantCount int) {
		t.Helper()
		result := f.request("GET", publicPath, "", nil)
		status(t, result, 200)
		items := jsonBody[struct{ Items []itemView }](t, result).Items
		if len(items) != wantCount || items[0].ID != sharedID || (wantCount == 2 && items[1].ID != private.ID) {
			t.Fatalf("unexpected shared items: %+v", items)
		}
	}
	assertShared(1)
	status(t, f.request("POST", purchasePath, `{"buyer_name":"Guest"}`, nil), 404)

	status(t, f.request("PATCH", itemPath, `{"is_private":false}`, owner), 200)
	assertShared(2)
	claim := f.request("POST", purchasePath, `{"buyer_name":"Guest"}`, nil)
	status(t, claim, 204)
	buyer := claim.Result().Cookies()[0]

	status(t, f.request("PATCH", itemPath, `{"is_private":true}`, owner), 200)
	assertShared(1)
	status(t, f.request("POST", purchasePath, `{"buyer_name":"Guest"}`, buyer), 404)
	status(t, f.request("DELETE", purchasePath, `{"confirm_override":true}`, buyer), 404)

	status(t, f.request("PATCH", itemPath, `{"is_private":false}`, owner), 200)
	result := f.request("GET", publicPath, "", buyer)
	status(t, result, 200)
	items := jsonBody[struct{ Items []itemView }](t, result).Items
	if len(items) != 2 || items[1].ID != private.ID || !items[1].PurchasedByMe {
		t.Fatalf("expected the purchase to persist across visibility changes, got %+v", items)
	}
}

func TestConcurrentClaims(t *testing.T) {
	f := newFixture(t)
	_, slug, itemID := f.gift(t, f.signIn(t))
	results := make(chan int, 2)
	var group sync.WaitGroup
	for range 2 {
		group.Go(func() {
			result := f.request("POST", "/api/w/"+slug+"/items/"+itemID+"/purchase", `{"buyer_name":"Buyer"}`, nil)
			results <- result.Code
		})
	}
	group.Wait()
	first, second := <-results, <-results
	if !((first == 204 && second == 409) || (first == 409 && second == 204)) {
		t.Fatalf("expected one claim and one conflict, got %d and %d", first, second)
	}
}

func TestScrapeSSRFAndSoftFailure(t *testing.T) {
	f := newFixture(t)
	owner := f.signIn(t)
	route := "/api/app/scrape"
	status(t, f.request("POST", route, `{"url":"https://example.org"}`, nil), 401)
	for _, raw := range []string{"file:///etc/passwd", "http://localhost./", "http://127.7.8.9/", "http://169.254.169.254/",
		"http://10.0.0.1/", "http://100.100.100.200/", "http://[::ffff:127.0.0.1]/", "http://[fc00::1]/", "https://[fe80::1]/",
		"https://[64:ff9b::a00:1]/"} {
		status(t, f.request("POST", route, fmt.Sprintf(`{"url":%q}`, raw), owner), 400)
	}
	if !publicIP(netip.MustParseAddr("8.8.8.8")) || !publicIP(netip.MustParseAddr("2606:4700::1")) {
		t.Fatal("public addresses rejected")
	}
	for _, target := range []string{"http://127.0.0.1", "http://169.254.169.254"} {
		req, _ := http.NewRequest("GET", target, nil)
		if scraper.CheckRedirect(req, []*http.Request{{}}) == nil {
			t.Fatal("private redirect accepted")
		}
	}
	transport := scraper.Transport
	scraper.Transport = stubTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 403, Body: io.NopCloser(strings.NewReader("Forbidden")), Request: r}, nil
	})
	t.Cleanup(func() { scraper.Transport = transport })
	response := f.request("POST", route, `{"url":"https://example.org"}`, owner)
	status(t, response, 200)
	if jsonBody[metadata](t, response).Warning == "" {
		t.Fatal("missing manual-entry warning")
	}
}

type stubTransport func(*http.Request) (*http.Response, error)

func (s stubTransport) RoundTrip(r *http.Request) (*http.Response, error) { return s(r) }

func TestMetadataExtraction(t *testing.T) {
	base, _ := url.Parse("https://shop.example/products/123")
	result := extractMetadata(strings.NewReader(`
 <meta property="og:title" content="OG &amp; Title">
 <script type="application/ld+json">{"@graph":[{"@type":["Thing","Product"],"name":"JSON title",
 "image":[{"contentUrl":"/product.png"}],"offers":[{"price":12.35}]}]}</script>`), base)
	if result.Title != "OG & Title" || result.ImageURL != "https://shop.example/product.png" ||
		result.PriceCents == nil || *result.PriceCents != 1235 {
		t.Fatalf("unexpected metadata: %+v", result)
	}
}

func TestMetadataPrefersMatchingProduct(t *testing.T) {
	base, _ := url.Parse("https://shop.example/products/rebrew-aiden")
	result := extractMetadata(strings.NewReader(`
 <meta property="og:title" content="Aiden Precision Coffee Maker – Fellow">
 <meta property="og:image" content="http://shop.example/aiden.png">
 <meta property="og:image:secure_url" content="https://shop.example/aiden.png">
 <meta property="og:price:amount" content="399.95">
 <script type="application/ld+json">{"@graph":[
   {"@type":"Product","name":"Related product","url":"/products/aiden","offers":{"price":49}},
   {"@type":"Product","name":"Rebrew Aiden Precision Coffee Maker","url":"/products/rebrew-aiden",
    "offers":[{"priceCurrency":"CAD","price":429},{"priceCurrency":"USD","price":"299.9500"}]}
 ]}</script>`), base)
	if result.Title != "Rebrew Aiden Precision Coffee Maker" || result.ImageURL != "https://shop.example/aiden.png" ||
		result.PriceCents == nil || *result.PriceCents != 29995 {
		t.Fatalf("unexpected metadata: %+v", result)
	}
}

func TestMetadataSocialFallback(t *testing.T) {
	base, _ := url.Parse("https://shop.example/products/aiden")
	result := extractMetadata(strings.NewReader(`
 <title>Store title</title>
 <meta name="twitter:title" content="Product title">
 <meta name="twitter:image" content="/product.png">
 <meta property="product:price:currency" content="EUR">
 <meta property="product:price:amount" content="299.95">`), base)
	if result.Title != "Product title" || result.ImageURL != "https://shop.example/product.png" ||
		result.PriceCents != nil || !strings.Contains(missingMetadataWarning(result), "missing price") {
		t.Fatalf("unexpected metadata: %+v", result)
	}
}

func TestScrapeAmazonProductAndChallenge(t *testing.T) {
	f := newFixture(t)
	owner := f.signIn(t)
	transport := scraper.Transport
	t.Cleanup(func() { scraper.Transport = transport })
	const link = "https://www.amazon.com/Fellow-Precision-App-Enabled-Scheduling-Profiles/dp/B0HJV2D2Z1/ref=sr_1_1?keywords=aiden+fellow"
	for _, tt := range []struct {
		name, html, title, image string
		price                    int64
		warning, suggestion      string
	}{
		{
			name: "listing",
			html: `
 <span class="a-price priceToPay"><span class="a-offscreen">$15.00</span></span>
 <span id="productTitle"> Fellow Aiden  Coffee Maker </span>
 <img id="landingImage" src="/thumbnail.png" data-old-hires="/product.png"/>
 <div id="corePriceDisplay_desktop_feature_div"><div>
   <span class="a-price a-text-price"><span class="a-offscreen">$1,499.50</span></span>
   <span class="a-price apex-pricetopay-value"><span class="a-offscreen">$1,299.50</span><span aria-hidden="true">1,299.50</span></span>
 </div></div>`,
			title: "Fellow Aiden Coffee Maker", image: "https://www.amazon.com/product.png", price: 129950,
		},
		{
			name:       "challenge",
			html:       `<title>Amazon.com</title><form action="/errors/validateCaptcha"></form>`,
			suggestion: "Fellow Precision App Enabled Scheduling Profiles",
			warning:    "Amazon blocked the preview. Check the title suggested from the link and add an image or price.",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			scraper.Transport = stubTransport(func(r *http.Request) (*http.Response, error) {
				if got := r.URL.String(); got != "https://www.amazon.com/dp/B0HJV2D2Z1" {
					t.Fatalf("unexpected product URL: %s", got)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tt.html)), Request: r}, nil
			})
			response := f.request("POST", "/api/app/scrape", fmt.Sprintf(`{"url":%q}`, link), owner)
			status(t, response, 200)
			result := jsonBody[metadata](t, response)
			if result.Title != tt.title || result.SuggestedTitle != tt.suggestion || result.ImageURL != tt.image || result.Warning != tt.warning {
				t.Fatalf("unexpected metadata: %+v", result)
			}
			if tt.price == 0 && result.PriceCents != nil || tt.price != 0 && (result.PriceCents == nil || *result.PriceCents != tt.price) {
				t.Fatalf("unexpected price: %+v", result)
			}
		})
	}
}

func TestInviteAndOwnerIsolation(t *testing.T) {
	f := newFixture(t)
	owner := f.signIn(t)
	id, _, item := f.gift(t, owner)
	status(t, f.request("POST", "/api/app/invites", `{"name":"Linda","email":"linda@example.org"}`, owner), 204)
	invited, _ := url.Parse(f.links[len(f.links)-1])
	verified := f.request("POST", invited.Path, invited.Query().Encode(), nil)
	status(t, verified, 303)
	linda := verified.Result().Cookies()[0]
	status(t, f.request("GET", "/api/app/wishlists/"+id, "", linda), 404)
	status(t, f.request("PATCH", "/api/app/items/"+item, `{"title":"Mine"}`, linda), 404)
	status(t, f.request("DELETE", "/api/app/items/"+item+"?force=true", "", linda), 404)
	status(t, f.request("DELETE", "/api/app/items/"+item, "", owner), 204)
	status(t, f.request("POST", "/api/app/items/"+item+"/restore", "", linda), 404)
	status(t, f.request("POST", "/api/app/items/"+item+"/restore", "", owner), 204)
	status(t, f.request("POST", "/api/app/wishlists", `{"title":"Linda’s list"}`, linda), 201)
}

func TestProductionRequiresMailer(t *testing.T) {
	for _, key := range []string{"RESEND_API_KEY", "SMTP_HOST", "SMTP_ADDR"} {
		t.Setenv(key, "")
	}
	if _, err := ConfigureMailer(false); err == nil {
		t.Fatal("production started with no email provider")
	}
	if _, err := ConfigureMailer(true); err != nil {
		t.Fatal(err)
	}
}

func TestProfileUpdatesDisplayName(t *testing.T) {
	f := newFixture(t)
	route := "/api/app/me"
	body := `{"name":"Morgan McEntire"}`
	status(t, f.request("PATCH", route, body, nil), 401)
	session := f.signIn(t)
	status(t, f.request("PATCH", route, `{"name":" "}`, session), 400)
	status(t, f.request("PATCH", route, `{"email":"elsewhere@example.org"}`, session), 400)
	status(t, f.request("PATCH", route, body, session), 200)
	result := f.request("GET", route, "", session)
	status(t, result, 200)
	user := jsonBody[map[string]any](t, result)
	if user["name"] != "Morgan McEntire" || user["email"] != "owner@example.org" {
		t.Fatal("profile should persist the new name and preserve the sign-in address")
	}
}

func TestProfileDefaultTheme(t *testing.T) {
	f := newFixture(t)
	const route = "/api/app/me"
	session := f.signIn(t)

	initial := f.request("GET", route, "", session)
	status(t, initial, 200)
	if profile := jsonBody[map[string]any](t, initial); profile["default_theme"] != "system" {
		t.Fatal("new accounts should follow the system theme")
	}
	status(t, f.request("PATCH", route, `{"default_theme":"sepia"}`, session), 400)
	status(t, f.request("PATCH", route, `{"default_theme":"dark"}`, session), 200)
	status(t, f.request("PATCH", route, `{"name":"Morgan"}`, session), 200)
	result := f.request("GET", route, "", f.signIn(t))
	status(t, result, 200)
	if profile := jsonBody[map[string]any](t, result); profile["default_theme"] != "dark" || profile["name"] != "Morgan" {
		t.Fatal("saving a display name should preserve the default theme across sign-ins")
	}
}

func TestSignInResponseForInvitedAndUnknownAccounts(t *testing.T) {
	f := newFixture(t)
	known := f.request("POST", "/api/auth/login", `{"email":"owner@example.org"}`, nil)
	unknown := f.request("POST", "/api/auth/login", `{"email":"unknown@example.org"}`, nil)
	status(t, known, 202)
	status(t, unknown, 404)
	if !strings.Contains(unknown.Body.String(), "NOT_INVITED") || len(f.links) != 1 {
		t.Fatal("login should explain uninvited addresses and send mail only to allowed addresses")
	}
}

func TestAdminAccountsRestrictedToFirstSeededUser(t *testing.T) {
	f := newFixture(t)
	owner := f.signIn(t)
	status(t, f.request("GET", "/api/app/admin/users", "", nil), 401)
	status(t, f.request("POST", "/api/app/invites", `{"name":"Friend","email":"friend@example.org"}`, owner), 204)
	link, err := url.Parse(f.links[len(f.links)-1])
	if err != nil {
		t.Fatal(err)
	}
	result := f.request("POST", link.Path, link.Query().Encode(), nil)
	status(t, result, 303)
	friend := result.Result().Cookies()[0]
	status(t, f.request("GET", "/api/app/admin/users", "", friend), 403)
	result = f.request("GET", "/api/app/admin/users", "", owner)
	status(t, result, 200)
	var users []struct {
		Email        string  `json:"email"`
		LastSignInAt *string `json:"last_sign_in_at"`
	}
	if err := json.Unmarshal(result.Body.Bytes(), &users); err != nil {
		t.Fatal(err)
	}
	if len(users) != 2 || users[0].LastSignInAt == nil || users[1].LastSignInAt == nil {
		t.Fatalf("unexpected accounts: %+v", users)
	}
}

func TestAdminEditAccount(t *testing.T) {
	f := newFixture(t)
	admin := f.signIn(t)
	status(t, f.request("POST", "/api/app/invites", `{"name":"Friend","email":"friend@example.org"}`, admin), 204)
	oldLink, err := url.Parse(f.links[len(f.links)-1])
	if err != nil {
		t.Fatal(err)
	}
	friend, err := f.app.q.UserByEmail(t.Context(), "friend@example.org")
	if err != nil {
		t.Fatal(err)
	}
	owner, err := f.app.q.UserByEmail(t.Context(), "owner@example.org")
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/app/admin/users/" + friend.ID
	status(t, f.request("PATCH", path, `{"name":"Friend","email":"new@example.org"}`, nil), 401)
	status(t, f.request("PATCH", path, `{"name":"Friend","email":"owner@example.org"}`, admin), 409)
	status(t, f.request("PATCH", "/api/app/admin/users/"+owner.ID, `{"name":"Owner","email":"new@example.org"}`, admin), 400)
	status(t, f.request("PATCH", path, `{"name":"New Name","email":"New@Example.org"}`, admin), 200)
	updated, err := f.app.q.UserByID(t.Context(), friend.ID)
	if err != nil || updated.Name != "New Name" || updated.Email != "new@example.org" {
		t.Fatalf("unexpected account: %+v, %v", updated, err)
	}
	status(t, f.request("POST", oldLink.Path, oldLink.Query().Encode(), nil), 400)
	status(t, f.request("POST", "/api/auth/login", `{"email":"new@example.org"}`, nil), 202)
	newLink, err := url.Parse(f.links[len(f.links)-1])
	if err != nil {
		t.Fatal(err)
	}
	result := f.request("POST", newLink.Path, newLink.Query().Encode(), nil)
	status(t, result, 303)
	status(t, f.request("PATCH", path, `{"name":"Bad","email":"new@example.org"}`, result.Result().Cookies()[0]), 403)
}
