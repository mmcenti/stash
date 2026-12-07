package stash

import (
	"net/http"
	"strings"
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
	if err := tx.Commit(); err != nil {
		databaseError(w, err)
		return
	}
	token := buyerID(r)
	views := make([]itemView, 0, len(items))
	for _, item := range items {
		view := commonItem(item)
		view.IsPurchased = item.IsPurchased
		view.PurchasedByMe = item.IsPurchased && token != "" && token == item.BuyerToken.String
		if view.PurchasedByMe {
			view.BuyerName, view.StoreName = item.BuyerName.String, item.StoreName.String
		}
		views = append(views, view)
	}
	writeJSON(w, 200, struct {
		Title       string     `json:"title"`
		Description string     `json:"description"`
		Items       []itemView `json:"items"`
	}{list.Title, list.Description.String, views})
}

func (a *App) purchase(w http.ResponseWriter, r *http.Request) {
	var input struct {
		BuyerName   string  `json:"buyer_name"`
		StoreName   *string `json:"store_name"`
		OrderNumber *string `json:"order_number"`
	}
	if !decode(w, r, &input, false) {
		return
	}
	token := buyerID(r)
	fresh := token == ""
	if fresh {
		token = uuid.NewString()
	}
	slug, id := chi.URLParam(r, "slug"), chi.URLParam(r, "id")
	params := stashdb.ClaimItemParams{ID: id, Slug: slug, Token: nullable(token),
		BuyerName: nullable(input.BuyerName), SetStore: 0, SetOrder: 0}
	if input.StoreName != nil {
		params.SetStore, params.NewStore = 1, nullable(*input.StoreName)
	}
	if input.OrderNumber != nil {
		params.SetOrder, params.NewOrder = 1, nullable(*input.OrderNumber)
	}
	if strings.TrimSpace(input.BuyerName) == "" || len(params.BuyerName.String) > 100 ||
		len(params.NewStore.String) > 200 || len(params.NewOrder.String) > 200 {
		invalid(w, "Enter your name and keep any order details under 200 characters.")
		return
	}
	rows, err := a.q.ClaimItem(r.Context(), params)
	if err != nil {
		databaseError(w, err)
		return
	}
	if rows == 0 {
		if _, err := a.q.PublicItem(r.Context(), stashdb.PublicItemParams{ItemID: id, ShareSlug: slug}); err != nil {
			databaseError(w, err)
			return
		}
		fail(w, 409, "ALREADY_PURCHASED", "Someone has already marked this item purchased.")
		return
	}
	if fresh {
		setCookie(w, buyerCookie, token, 365*24*time.Hour)
	}
	w.WriteHeader(204)
}

func (a *App) unpurchase(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ConfirmOverride bool `json:"confirm_override"`
	}
	if !decode(w, r, &input, true) {
		return
	}
	slug, id := chi.URLParam(r, "slug"), chi.URLParam(r, "id")
	override := 0
	if input.ConfirmOverride {
		override = 1
	}
	rows, err := a.q.UnclaimItem(r.Context(), stashdb.UnclaimItemParams{ID: id, Slug: slug,
		ConfirmOverride: override, Token: nullable(buyerID(r))})
	if err != nil {
		databaseError(w, err)
		return
	}
	if rows == 0 {
		item, err := a.q.PublicItem(r.Context(), stashdb.PublicItemParams{ItemID: id, ShareSlug: slug})
		if err != nil {
			databaseError(w, err)
			return
		}
		if item.IsPurchased {
			fail(w, 409, "CONFIRM_OVERRIDE", "Confirm that you want to undo the purchase from another device.")
			return
		}
	}
	w.WriteHeader(204)
}
