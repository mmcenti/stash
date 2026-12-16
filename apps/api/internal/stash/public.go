package stash

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"sort"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/mmcenti/stash/apps/api/internal/stashdb"
)

const buyerCookie = "stash_buyer_token"

func buyerID(r *http.Request) string {
	value := getCookie(r, buyerCookie)
	id, err := uuid.Parse(value)
	if err != nil || value != id.String() {
		return ""
	}
	return value
}

func (a *App) publicWishlist(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback()
	q := a.q.WithTx(tx)
	list, err := q.PublicWishlist(ctx, chi.URLParam(r, "slug"))
	if err != nil {
		databaseError(w, err)
		return
	}
	items, err := q.PublicItems(ctx, list.ID)
	if err != nil {
		databaseError(w, err)
		return
	}
	ownerPreview := a.sessionUserID(r) == list.UserID
	var purchases []stashdb.Purchase
	if !ownerPreview || list.ShowPurchasedStatus {
		purchases, err = q.ListPurchases(ctx, list.ID)
		if err != nil {
			databaseError(w, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		databaseError(w, err)
		return
	}
	byItem := purchasesByItem(purchases)
	token := buyerID(r)
	views := make([]itemView, 0, len(items))
	for _, item := range items {
		claims := byItem[item.ID]
		if ownerPreview {
			views = append(views, ownerItem(item, list, claims))
			continue
		}
		view := commonItem(item)
		view.addAvailability(claims)
		for _, claim := range claims {
			view.Purchases = append(view.Purchases, purchaseView{
				ID: claim.ID, Quantity: claim.Quantity, Version: claim.Version, PurchasedAt: claim.PurchasedAt,
			})
			if token != "" && token == claim.BuyerToken.String {
				view.PurchasedByMe = true
				view.MyPurchaseID = claim.ID
				view.BuyerName, view.StoreName = claim.BuyerName.String, claim.StoreName.String
			}
		}
		views = append(views, view)
	}
	sort.SliceStable(views, func(i, j int) bool { return !views[i].IsPurchased && views[j].IsPurchased })
	writeJSON(w, 200, struct {
		Title               string     `json:"title"`
		Description         string     `json:"description"`
		ShowPurchasedStatus bool       `json:"show_purchased_status"`
		RevealBuyerDetails  bool       `json:"reveal_buyer_details"`
		OwnerPreview        bool       `json:"owner_preview,omitempty"`
		Items               []itemView `json:"items"`
	}{list.Title, list.Description.String, list.ShowPurchasedStatus, list.ShowPurchasedStatus && list.RevealBuyerDetails, ownerPreview, views})
}

func (a *App) purchasableItem(w http.ResponseWriter, r *http.Request, q *stashdb.Queries) (stashdb.Item, stashdb.Wishlist, bool) {
	ctx := r.Context()
	slug := chi.URLParam(r, "slug")
	item, err := q.PublicItem(ctx, stashdb.PublicItemParams{ItemID: chi.URLParam(r, "id"), ShareSlug: slug})
	if err != nil {
		databaseError(w, err)
		return item, stashdb.Wishlist{}, false
	}
	list, err := q.PublicWishlist(ctx, slug)
	if err != nil {
		databaseError(w, err)
		return item, stashdb.Wishlist{}, false
	}
	if a.sessionUserID(r) == list.UserID {
		fail(w, 403, "OWNER_PREVIEW", "Purchase changes are unavailable in your own wishlist preview.")
		return item, stashdb.Wishlist{}, false
	}
	return item, list, true
}

func purchaseChanged(w http.ResponseWriter) {
	fail(w, 409, "PURCHASE_CHANGED", "This purchase changed or was undone. Check the updated wishlist before trying again.")
}

func (a *App) purchase(w http.ResponseWriter, r *http.Request) {
	var input struct {
		BuyerName   *string         `json:"buyer_name"`
		StoreName   *string         `json:"store_name"`
		OrderNumber *string         `json:"order_number"`
		Quantity    json.RawMessage `json:"quantity"`
		PurchaseID  string          `json:"purchase_id"`
		Version     int64           `json:"version"`
	}
	if !decode(w, r, &input, false) {
		return
	}
	var quantity int64
	if input.Quantity != nil && (json.Unmarshal(input.Quantity, &quantity) != nil || !validQuantity(quantity)) {
		invalid(w, "Enter a whole quantity from 1 to 9,999.")
		return
	}
	for _, field := range []struct {
		value *string
		limit int
	}{{input.BuyerName, 100}, {input.StoreName, 200}, {input.OrderNumber, 200}} {
		if field.value != nil && len(nullable(*field.value).String) > field.limit {
			invalid(w, "Keep names under 100 characters and store and order details under 200 characters.")
			return
		}
	}

	ctx := r.Context()
	// An immediate SQLite transaction serializes the availability check and write,
	// including with wishlist quantity changes and undo requests.
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback()
	q := a.q.WithTx(tx)
	item, list, ok := a.purchasableItem(w, r, q)
	if !ok {
		return
	}
	claims, err := q.ItemPurchases(ctx, item.ID)
	if err != nil {
		databaseError(w, err)
		return
	}
	token := buyerID(r)
	var mine stashdb.Purchase
	var others int64
	for _, claim := range claims {
		if token != "" && token == claim.BuyerToken.String {
			mine = claim
		} else {
			others += claim.Quantity
		}
	}
	if input.PurchaseID != "" && (input.PurchaseID != mine.ID || input.Version != mine.Version) {
		purchaseChanged(w)
		return
	}
	// A create request with an explicit quantity must never replace a purchase
	// another tab on the same device just marked. Keep legacy detail edits working.
	if input.PurchaseID == "" && input.Quantity != nil && mine.ID != "" {
		purchaseChanged(w)
		return
	}
	if input.Quantity == nil {
		quantity = max(1, mine.Quantity)
	}
	// The owner may lower their requested quantity without learning whether
	// anything was bought. Preserve those gifts and allow downward corrections.
	if quantity > mine.Quantity && quantity > item.Quantity-others {
		fail(w, 409, "ALREADY_PURCHASED", "There aren’t enough available. Check the updated wishlist before trying again.")
		return
	}
	details := []struct {
		input *string
		value *sql.NullString
	}{{input.BuyerName, &mine.BuyerName}, {input.StoreName, &mine.StoreName}, {input.OrderNumber, &mine.OrderNumber}}
	for _, detail := range details {
		if detail.input != nil {
			*detail.value = nullable(*detail.input)
		}
	}
	fresh := token == ""
	if fresh {
		token = uuid.NewString()
	}
	if mine.ID == "" {
		err = q.AddPurchase(ctx, stashdb.AddPurchaseParams{
			ID: uuid.NewString(), ItemID: item.ID, Quantity: quantity, BuyerToken: nullable(token),
			BuyerName: mine.BuyerName, StoreName: mine.StoreName, OrderNumber: mine.OrderNumber,
		})
		if err == nil {
			err = syncTrackerPurchase(ctx, q, a.sessionUserID(r), list, item, mine)
		}
	} else {
		err = q.UpdatePurchase(ctx, stashdb.UpdatePurchaseParams{
			ID: mine.ID, Quantity: quantity, BuyerName: mine.BuyerName, StoreName: mine.StoreName, OrderNumber: mine.OrderNumber,
		})
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if fresh {
		setCookie(w, buyerCookie, token, 365*24*time.Hour)
	}
	if input.Quantity != nil {
		writeJSON(w, http.StatusOK, struct {
			Quantity            int64 `json:"quantity"`
			ShowPurchasedStatus bool  `json:"show_purchased_status"`
			RevealBuyerDetails  bool  `json:"reveal_buyer_details"`
		}{quantity, list.ShowPurchasedStatus, list.ShowPurchasedStatus && list.RevealBuyerDetails})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) unpurchase(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ConfirmOverride bool   `json:"confirm_override"`
		PurchaseID      string `json:"purchase_id"`
		Version         int64  `json:"version"`
	}
	if !decode(w, r, &input, true) {
		return
	}
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback()
	q := a.q.WithTx(tx)
	item, _, ok := a.purchasableItem(w, r, q)
	if !ok {
		return
	}
	claims, err := q.ItemPurchases(ctx, item.ID)
	if err != nil {
		databaseError(w, err)
		return
	}
	token := buyerID(r)
	var target stashdb.Purchase
	for _, claim := range claims {
		if input.PurchaseID == claim.ID || (input.PurchaseID == "" && token != "" && token == claim.BuyerToken.String) {
			target = claim
			break
		}
	}
	if input.PurchaseID != "" && (target.ID == "" || input.Version != target.Version) {
		purchaseChanged(w)
		return
	}
	if target.ID == "" && len(claims) == 1 && input.ConfirmOverride {
		target = claims[0]
	}
	if len(claims) > 0 && (target.ID == "" || (!input.ConfirmOverride && (token == "" || token != target.BuyerToken.String))) {
		fail(w, 409, "CONFIRM_OVERRIDE", "Select the purchase and confirm that you want to undo it from another device.")
		return
	}
	if target.ID != "" {
		err = q.DeletePurchase(ctx, target.ID)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
