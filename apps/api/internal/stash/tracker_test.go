package stash

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func (f *fixture) signInForTracker(t *testing.T, email, redirect string) *http.Cookie {
	t.Helper()
	response := f.request("POST", "/api/auth/login", fmt.Sprintf(`{"email":%q,"redirect":%q}`, email, redirect), nil)
	status(t, response, 202)
	link, err := url.Parse(f.links[len(f.links)-1])
	if err != nil {
		t.Fatal(err)
	}
	status(t, f.request("GET", link.RequestURI(), "", nil), 200)
	response = f.request("POST", link.Path, link.Query().Encode(), nil)
	status(t, response, 303)
	if redirect == "" {
		redirect = "/app"
	}
	if got := response.Header().Get("Location"); got != redirect {
		t.Fatalf("sign-in redirected to %q, want %q", got, redirect)
	}
	return response.Result().Cookies()[0]
}

func (f *fixture) readTracker(t *testing.T, session *http.Cookie) trackerView {
	t.Helper()
	response := f.request("GET", "/api/tracker", "", session)
	status(t, response, 200)
	return jsonBody[trackerView](t, response)
}

func TestGuestPurchaseLeavesTrackerUntouched(t *testing.T) {
	f := newFixture(t)
	wishlistOwner := f.signIn(t)
	_, slug, item := f.gift(t, wishlistOwner)
	before := f.readTracker(t, wishlistOwner)
	status(t, f.request("GET", "/api/tracker", "", nil), 401)

	status(t, f.request("GET", "/api/w/"+slug, "", nil), 200)
	response := f.request("POST", "/api/w/"+slug+"/items/"+item+"/purchase", `{"quantity":1,"store_name":"Guest shop","order_number":"guest order"}`, nil)
	status(t, response, 200)
	if cookies := response.Result().Cookies(); len(cookies) != 1 || cookies[0].Name != buyerCookie {
		t.Fatalf("unexpected guest cookies: %v", cookies)
	}

	after := f.readTracker(t, wishlistOwner)
	var total int
	if err := f.app.db.QueryRow("SELECT count(*) FROM trackers").Scan(&total); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) || total != 1 {
		t.Fatalf("guest purchase changed tracker state: before=%+v after=%+v total=%d", before, after, total)
	}
}

func TestTrackerSyncsAuthenticatedPurchasesForNonMembers(t *testing.T) {
	f := newFixture(t)
	if err := f.app.Seed(t.Context(), "buyer@example.org"); err != nil {
		t.Fatal(err)
	}
	wishlistOwner := f.signIn(t)
	status(t, f.request("PATCH", "/api/app/me", `{"name":"Élodie"}`, wishlistOwner), 200)
	buyer := f.signInForTracker(t, "buyer@example.org", "")
	list, slug, item := f.gift(t, wishlistOwner)
	status(t, f.request("PATCH", "/api/app/items/"+item, `{"url":"https://example.org/cup"}`, wishlistOwner), 200)

	purchasePath := "/api/w/" + slug + "/items/" + item + "/purchase"
	purchase := f.request("POST", purchasePath, `{"quantity":1,"store_name":"Cup shop","order_number":"1234"}`, buyer)
	status(t, purchase, 200)
	tracker := f.readTracker(t, buyer)
	if len(tracker.Members) != 1 || len(tracker.Recipients) != 1 {
		t.Fatalf("expected a provisioned tracker and a new recipient: %+v", tracker)
	}
	recipient := tracker.Recipients[0]
	if recipient.Name != "Élodie" || len(recipient.Items) != 1 {
		t.Fatalf("unexpected synced recipient: %+v", recipient)
	}
	gift := recipient.Items[0]
	if gift.Title != "Tea cup" || gift.URL != "https://example.org/cup" || gift.Store != "Cup shop" || gift.OrderNumber != "1234" ||
		gift.PriceCents == nil || *gift.PriceCents != 2400 || gift.Status != "bought" ||
		gift.StashItemID == nil || *gift.StashItemID != item || gift.PurchasedByUserID == nil || *gift.PurchasedByUserID != tracker.Members[0].ID {
		t.Fatalf("unexpected copied purchase: %+v", gift)
	}

	// Retrying a legacy detail edit with the same browser claim must not add another gift.
	req := httptest.NewRequest("POST", purchasePath, strings.NewReader(`{"store_name":"Updated store"}`))
	req.AddCookie(buyer)
	req.AddCookie(purchase.Result().Cookies()[0])
	result := httptest.NewRecorder()
	f.handler.ServeHTTP(result, req)
	status(t, result, 204)

	// A differently cased recipient matches the same display name.
	status(t, f.request("PATCH", "/api/tracker/recipients/"+recipient.ID, `{"name":"  éLODIE  "}`, buyer), 200)
	second := f.request("POST", "/api/app/wishlists/"+list+"/items", `{"title":"Saucer"}`, wishlistOwner)
	status(t, second, 201)
	secondItem := jsonBody[itemView](t, second).ID
	status(t, f.request("POST", "/api/w/"+slug+"/items/"+secondItem+"/purchase", `{"quantity":1}`, buyer), 200)

	// Changing or permanently deleting a source item preserves the tracker snapshot.
	status(t, f.request("PATCH", "/api/app/items/"+item, `{"title":"New name"}`, wishlistOwner), 200)
	status(t, f.request("DELETE", "/api/app/wishlists/"+list, "", wishlistOwner), 204)
	tracker = f.readTracker(t, buyer)
	if len(tracker.Recipients) != 1 || tracker.Recipients[0].ID != recipient.ID || len(tracker.Recipients[0].Items) != 2 {
		t.Fatalf("expected both gifts under the same recipient: %+v", tracker)
	}
	for _, saved := range tracker.Recipients[0].Items {
		if saved.StashItemID != nil || (saved.Title != "Tea cup" && saved.Title != "Saucer") {
			t.Fatalf("source changes affected tracker snapshot: %+v", saved)
		}
	}
}

func TestTrackerPurchaseSurpriseFirewall(t *testing.T) {
	f := newFixture(t)
	if err := f.app.Seed(t.Context(), "partner@example.org"); err != nil {
		t.Fatal(err)
	}
	buyer := f.signIn(t)
	partner := f.signInForTracker(t, "partner@example.org", "")
	tracker := f.readTracker(t, buyer)
	status(t, f.request("POST", "/api/tracker/join/"+tracker.InviteToken, "", partner), 204)
	_, slug, item := f.gift(t, partner)
	before := f.readTracker(t, partner)

	response := f.request("POST", "/api/w/"+slug+"/items/"+item+"/purchase",
		`{"quantity":1,"store_name":"Surprise shop","order_number":"surprise order"}`, buyer)
	status(t, response, 200)
	after := f.readTracker(t, buyer)
	if !reflect.DeepEqual(before, after) || len(after.Recipients) != 0 {
		t.Fatalf("co-member purchase changed the tracker: before=%+v after=%+v", before, after)
	}
	response = f.request("GET", "/api/w/"+slug, "", nil)
	status(t, response, 200)
	got := jsonBody[struct{ Items []itemView }](t, response)
	if len(got.Items) != 1 || !got.Items[0].IsPurchased {
		t.Fatalf("the purchase should still be recorded on the wishlist: %+v", got)
	}
}

func TestTrackerJoinAfterMagicLinkSharesGiftsAndRemovesEmptySolo(t *testing.T) {
	f := newFixture(t)
	if err := f.app.Seed(t.Context(), "partner@example.org"); err != nil {
		t.Fatal(err)
	}
	host := f.signIn(t)
	partner := f.signInForTracker(t, "partner@example.org", "")
	tracker := f.readTracker(t, host)
	solo := f.readTracker(t, partner)
	if tracker.ID == solo.ID {
		t.Fatal("expected independent trackers before joining")
	}
	recipientResponse := f.request("POST", "/api/tracker/recipients", `{"name":"Grandma"}`, host)
	status(t, recipientResponse, 201)
	recipient := jsonBody[trackerRecipientView](t, recipientResponse)
	if recipient.Items == nil || len(recipient.Items) != 0 {
		t.Fatalf("expected a recipient without gifts: %+v", recipient)
	}
	gift := f.request("POST", "/api/tracker/items", fmt.Sprintf(`{"recipient_id":%q,"title":"Scarf"}`, recipient.ID), host)
	status(t, gift, 201)

	apiPath := "/api/tracker/join/" + tracker.InviteToken
	pagePath := "/tracker/join/" + tracker.InviteToken
	status(t, f.request("POST", apiPath, "", nil), 401)
	status(t, f.request("POST", "/api/auth/login", `{"email":"partner@example.org","redirect":"//example.org"}`, nil), 400)
	partner = f.signInForTracker(t, "partner@example.org", pagePath)
	status(t, f.request("POST", apiPath, "", partner), 204)
	status(t, f.request("POST", apiPath, "", partner), 204)
	hostView, partnerView := f.readTracker(t, host), f.readTracker(t, partner)
	if !reflect.DeepEqual(hostView, partnerView) || partnerView.ID != tracker.ID || len(partnerView.Members) != 2 ||
		len(partnerView.Recipients) != 1 || len(partnerView.Recipients[0].Items) != 1 || partnerView.Recipients[0].Items[0].Title != "Scarf" {
		t.Fatalf("expected the same shared tracker for both members: host=%+v partner=%+v", hostView, partnerView)
	}
	status(t, f.request("POST", "/api/tracker/join/"+solo.InviteToken, "", partner), 404)
}

func TestTrackerEditsValidateMembershipAndOwnership(t *testing.T) {
	f := newFixture(t)
	if err := f.app.Seed(t.Context(), "other@example.org"); err != nil {
		t.Fatal(err)
	}
	host := f.signIn(t)
	other := f.signInForTracker(t, "other@example.org", "")
	hostTracker, otherTracker := f.readTracker(t, host), f.readTracker(t, other)
	hostID, otherID := hostTracker.Members[0].ID, otherTracker.Members[0].ID

	recipientPath := "/api/tracker/recipients"
	itemPath := "/api/tracker/items"
	status(t, f.request("POST", recipientPath, fmt.Sprintf(`{"name":"Aunt","lead_user_id":%q}`, otherID), host), 400)
	response := f.request("POST", recipientPath, fmt.Sprintf(`{"name":"Aunt","lead_user_id":%q,"budget_cents":5500,"notes":"Likes tea"}`, hostID), host)
	status(t, response, 201)
	recipient := jsonBody[trackerRecipientView](t, response)
	if recipient.LeadUserID == nil || *recipient.LeadUserID != hostID || recipient.BudgetCents == nil || *recipient.BudgetCents != 5500 || recipient.Notes != "Likes tea" {
		t.Fatalf("recipient fields were not saved: %+v", recipient)
	}
	newGift := fmt.Sprintf(`{"recipient_id":%q,"title":"Kettle","store":"Shop","order_number":"abc","price_cents":3500}`, recipient.ID)
	status(t, f.request("POST", itemPath, newGift, other), 404)
	response = f.request("POST", itemPath, newGift, host)
	status(t, response, 201)
	item := jsonBody[trackerItemView](t, response)
	if item.Status != "idea" {
		t.Fatalf("default status = %q", item.Status)
	}

	recipientPath += "/" + recipient.ID
	itemPath += "/" + item.ID
	for _, path := range []string{recipientPath, itemPath} {
		status(t, f.request("PATCH", path, `{}`, other), 404)
		status(t, f.request("DELETE", path, "", other), 404)
	}
	status(t, f.request("PATCH", itemPath, `{"status":"shipped"}`, host), 400)
	status(t, f.request("PATCH", itemPath, `{"price_cents":-1}`, host), 400)
	status(t, f.request("PATCH", itemPath, `{"status":"wrapped","store":null,"order_number":"new","price_cents":0}`, host), 200)
	status(t, f.request("PATCH", recipientPath, `{"lead_user_id":null,"budget_cents":null}`, host), 200)
	updated := f.readTracker(t, host).Recipients[0]
	item = updated.Items[0]
	if updated.LeadUserID != nil || updated.BudgetCents != nil || updated.Notes != "Likes tea" ||
		item.Status != "wrapped" || item.Store != "" || item.OrderNumber != "new" || item.PriceCents == nil || *item.PriceCents != 0 {
		t.Fatalf("patch did not preserve and clear the right fields: %+v", updated)
	}

	status(t, f.request("POST", "/api/tracker/join/"+otherTracker.InviteToken, "", host), 204)
	if active := f.readTracker(t, host); active.ID != otherTracker.ID || len(active.Recipients) != 0 {
		t.Fatalf("newly joined tracker did not become active: %+v", active)
	}
	status(t, f.request("POST", "/api/tracker/join/"+hostTracker.InviteToken, "", host), 204)
	if active := f.readTracker(t, host); active.ID != hostTracker.ID || len(active.Recipients) != 1 {
		t.Fatalf("previous tracker with recipients should be preserved: %+v", active)
	}
	status(t, f.request("DELETE", itemPath, "", host), 204)
	status(t, f.request("DELETE", recipientPath, "", host), 204)
	if active := f.readTracker(t, host); len(active.Recipients) != 0 {
		t.Fatalf("deleted recipient is still visible: %+v", active)
	}
}

func TestConcurrentTrackerProvisioning(t *testing.T) {
	f := newFixture(t)
	session := f.signIn(t)
	var group sync.WaitGroup
	results := make(chan *httptest.ResponseRecorder, 4)
	for range cap(results) {
		group.Go(func() { results <- f.request("GET", "/api/tracker", "", session) })
	}
	group.Wait()
	close(results)
	var id string
	for response := range results {
		status(t, response, 200)
		tracker := jsonBody[trackerView](t, response)
		if id == "" {
			id = tracker.ID
		}
		if tracker.ID == "" || tracker.ID != id {
			t.Fatalf("concurrent requests created different trackers: %q and %q", id, tracker.ID)
		}
	}
}
