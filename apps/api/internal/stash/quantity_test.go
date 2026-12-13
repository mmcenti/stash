package stash

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
)

type itemListResponse struct {
	Items           []itemView `json:"items"`
	RecentlyDeleted []struct {
		ID string `json:"id"`
	} `json:"recently_deleted"`
}

func TestQuantityValidationAndDefaults(t *testing.T) {
	f := newFixture(t)
	owner := f.signIn(t)
	list, slug, item := f.gift(t, owner)
	listPath := "/api/app/wishlists/" + list
	itemPath := "/api/app/items/" + item
	purchasePath := "/api/w/" + slug + "/items/" + item + "/purchase"
	for _, quantity := range []string{"0", "-1", "1.5", "10000", "null", `"2"`} {
		input := `{"quantity":` + quantity + `}`
		status(t, f.request("POST", listPath+"/items", `{"title":"Cup","quantity":`+quantity+`}`, owner), 400)
		status(t, f.request("PATCH", itemPath, input, owner), 400)
		status(t, f.request("POST", purchasePath, input, nil), 400)
	}
	initial := f.request("GET", listPath, "", owner)
	if got := jsonBody[itemListResponse](t, initial).Items[0].Quantity; got != 1 {
		t.Fatalf("quantity default = %d", got)
	}
	added := f.request("POST", listPath+"/items", `{"title":"Plates","quantity":6}`, owner)
	status(t, added, 201)
	if got := jsonBody[itemView](t, added).Quantity; got != 6 {
		t.Fatalf("created quantity = %d", got)
	}
	status(t, f.request("PATCH", itemPath, `{"quantity":4}`, owner), 200)
	edited := f.request("PATCH", itemPath, `{"notes":"Blue, please"}`, owner)
	status(t, edited, 200)
	if got := jsonBody[itemView](t, edited).Quantity; got != 4 {
		t.Fatalf("unrelated edit changed quantity to %d", got)
	}
}

func TestQuantityPurchaseCorrectionsAndPrivacy(t *testing.T) {
	f := newFixture(t)
	owner := f.signIn(t)
	list, slug, item := f.gift(t, owner)
	listPath := "/api/app/wishlists/" + list
	itemPath := "/api/app/items/" + item
	sharedPath := "/api/w/" + slug
	purchasePath := sharedPath + "/items/" + item + "/purchase"
	status(t, f.request("PATCH", itemPath, `{"quantity":5}`, owner), 200)
	first := f.request("POST", purchasePath, `{"quantity":2,"buyer_name":"Linda","order_number":"linda-order"}`, nil)
	status(t, first, 200)
	buyer := first.Result().Cookies()[0]
	second := f.request("POST", purchasePath, `{"quantity":1,"buyer_name":"Taylor","store_name":"Taylor Store"}`, nil)
	status(t, second, 200)

	read := func(path string, cookie *http.Cookie, remaining *int64) itemView {
		t.Helper()
		response := f.request("GET", path, "", cookie)
		status(t, response, 200)
		item := jsonBody[itemListResponse](t, response).Items[0]
		if remaining == nil {
			for _, field := range []string{"quantity_remaining", "purchased_at", "buyer_name", "order_number", "purchases", "my_purchase_id"} {
				if strings.Contains(response.Body.String(), `"`+field+`"`) {
					t.Fatalf("Surprise Mode leaked %s: %s", field, response.Body.String())
				}
			}
			if item.IsPurchased {
				t.Fatal("Surprise Mode exposed purchase status")
			}
		} else if item.Remaining == nil || *item.Remaining != *remaining {
			t.Fatalf("availability mismatch: %s", response.Body.String())
		}
		return item
	}
	read(listPath, owner, nil)
	read(sharedPath, owner, nil)
	status(t, f.request("POST", purchasePath, `{"quantity":1}`, owner), 403)
	remaining := int64(2)
	public := read(sharedPath, nil, &remaining)
	if public.Quantity != 5 || len(public.Purchases) != 2 || public.PurchasedByMe {
		t.Fatalf("wrong public availability: %+v", public)
	}
	for _, purchase := range public.Purchases {
		if purchase.BuyerName != "" || purchase.StoreName != "" || purchase.OrderNumber != "" {
			t.Fatalf("another buyer's details leaked: %+v", purchase)
		}
	}
	own := read(sharedPath, buyer, &remaining)
	if own.BuyerName != "Linda" || own.OrderNumber != "" || own.MyPurchaseID == "" {
		t.Fatalf("wrong buyer details on own device: %+v", own)
	}
	firstClaim, secondClaim := own.Purchases[0], own.Purchases[1]
	if firstClaim.ID != own.MyPurchaseID {
		firstClaim, secondClaim = secondClaim, firstClaim
	}

	status(t, f.request("PATCH", listPath, `{"show_purchased_status":true}`, owner), 200)
	if got := read(listPath, owner, &remaining); len(got.Purchases) != 0 || got.BuyerName != "" {
		t.Fatalf("buyer details leaked with status-only settings: %+v", got)
	}
	status(t, f.request("PATCH", listPath, `{"reveal_buyer_details":true}`, owner), 200)
	if got := read(listPath, owner, &remaining); len(got.Purchases) != 2 {
		t.Fatalf("owner should see both purchase records: %+v", got)
	}
	status(t, f.request("PATCH", listPath, `{"show_purchased_status":false}`, owner), 200)
	read(listPath, owner, nil)
	read(sharedPath, owner, nil)

	// Reducing the requested quantity cannot disclose hidden purchases or erase them.
	edited := f.request("PATCH", itemPath, `{"quantity":1}`, owner)
	status(t, edited, 200)
	if strings.Contains(edited.Body.String(), "quantity_remaining") {
		t.Fatal("item edit leaked purchase availability")
	}
	remaining = 0
	read(sharedPath, nil, &remaining)
	status(t, f.request("POST", purchasePath, `{"quantity":1}`, nil), 409)
	correction := fmt.Sprintf(`{"quantity":1,"purchase_id":%q,"version":%d}`, firstClaim.ID, firstClaim.Version)
	status(t, f.request("POST", purchasePath, correction, nil), 409)
	result := f.request("POST", purchasePath, correction, buyer)
	status(t, result, 200)
	visibility := jsonBody[wishlistView](t, result)
	if visibility.ShowPurchasedStatus || visibility.RevealBuyerDetails {
		t.Fatal("purchase confirmation did not respect effective Surprise Mode visibility")
	}

	// A stale undo cannot undo a corrected purchase, even with cross-device confirmation.
	staleUndo := fmt.Sprintf(`{"purchase_id":%q,"version":%d,"confirm_override":true}`, firstClaim.ID, firstClaim.Version)
	status(t, f.request("DELETE", purchasePath, staleUndo, nil), 409)
	otherUndo := fmt.Sprintf(`{"purchase_id":%q,"version":%d,"confirm_override":true}`, secondClaim.ID, secondClaim.Version)
	status(t, f.request("DELETE", purchasePath, otherUndo, nil), 204)
	if got := read(sharedPath, buyer, &remaining); len(got.Purchases) != 1 || !got.PurchasedByMe {
		t.Fatalf("cross-device undo removed the wrong purchase: %+v", got)
	}
	status(t, f.request("DELETE", purchasePath, otherUndo, nil), 409)
	status(t, f.request("DELETE", purchasePath, "", buyer), 204)
	remaining = 1
	read(sharedPath, nil, &remaining)
}

func TestConcurrentQuantityPurchases(t *testing.T) {
	f := newFixture(t)
	owner := f.signIn(t)
	_, slug, item := f.gift(t, owner)
	status(t, f.request("PATCH", "/api/app/items/"+item, `{"quantity":9}`, owner), 200)
	sharedPath := "/api/w/" + slug
	purchasePath := sharedPath + "/items/" + item + "/purchase"

	results := make(chan int, 8)
	var group sync.WaitGroup
	for range cap(results) {
		group.Go(func() {
			results <- f.request("POST", purchasePath, `{"quantity":2}`, nil).Code
		})
	}
	group.Wait()
	close(results)
	counts := map[int]int{}
	for result := range results {
		counts[result]++
	}
	if counts[200] != 4 || counts[409] != 4 {
		t.Fatalf("unexpected concurrent purchase results: %v", counts)
	}
	response := f.request("GET", sharedPath, "", nil)
	itemView := jsonBody[itemListResponse](t, response).Items[0]
	if itemView.Remaining == nil || *itemView.Remaining != 1 || len(itemView.Purchases) != 4 {
		t.Fatalf("unexpected availability after purchase race: %s", response.Body.String())
	}
	status(t, f.request("POST", purchasePath, `{"quantity":1}`, nil), 200)
	status(t, f.request("POST", purchasePath, `{"quantity":1}`, nil), 409)
}

func TestUndoItemDeletionPreservesPurchases(t *testing.T) {
	f := newFixture(t)
	owner := f.signIn(t)
	list, slug, item := f.gift(t, owner)
	listPath := "/api/app/wishlists/" + list
	itemPath := "/api/app/items/" + item
	sharedPath := "/api/w/" + slug
	purchasePath := sharedPath + "/items/" + item + "/purchase"
	status(t, f.request("PATCH", itemPath, `{"quantity":3}`, owner), 200)
	purchase := f.request("POST", purchasePath, `{"quantity":2}`, nil)
	status(t, purchase, 200)
	buyer := purchase.Result().Cookies()[0]
	status(t, f.request("DELETE", itemPath, "", owner), 409)
	status(t, f.request("DELETE", itemPath+"?force=true", "", owner), 204)
	owned := jsonBody[itemListResponse](t, f.request("GET", listPath, "", owner))
	if len(owned.Items) != 0 || len(owned.RecentlyDeleted) != 1 || owned.RecentlyDeleted[0].ID != item {
		t.Fatalf("owner cannot find deleted item to restore: %+v", owned)
	}
	public := jsonBody[itemListResponse](t, f.request("GET", sharedPath, "", buyer))
	if len(public.Items) != 0 || len(public.RecentlyDeleted) != 0 {
		t.Fatalf("shared list exposed a deleted item: %+v", public)
	}
	status(t, f.request("POST", purchasePath, `{"quantity":1}`, nil), 404)
	status(t, f.request("DELETE", purchasePath, "", buyer), 404)
	status(t, f.request("POST", itemPath+"/restore", "", owner), 204)
	restored := jsonBody[itemListResponse](t, f.request("GET", sharedPath, "", buyer)).Items[0]
	if restored.Quantity != 3 || restored.Remaining == nil || *restored.Remaining != 1 ||
		len(restored.Purchases) != 1 || restored.Purchases[0].Quantity != 2 || !restored.PurchasedByMe {
		t.Fatalf("restoring did not preserve item and purchase data: %+v", restored)
	}
	status(t, f.request("DELETE", itemPath+"?force=true", "", owner), 204)
	if _, err := f.app.db.Exec(`UPDATE items SET deleted_at = datetime('now', '-11 minutes') WHERE id = ?`, item); err != nil {
		t.Fatal(err)
	}
	status(t, f.request("POST", itemPath+"/restore", "", owner), 404)
	if err := f.app.q.PurgeDeletedItems(t.Context()); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := f.app.db.QueryRow(`SELECT count(*) FROM purchases WHERE item_id = ?`, item).Scan(&count); err != nil || count != 0 {
		t.Fatalf("purging expired item did not remove its purchase records: %d, %v", count, err)
	}
}
