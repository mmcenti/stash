package stash

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/mmcenti/stash/apps/api/internal/stashdb"
)

type wishlistView struct {
	ID                  string `json:"id,omitempty"`
	Title               string `json:"title"`
	Description         string `json:"description"`
	ShareSlug           string `json:"share_slug,omitempty"`
	ShowPurchasedStatus bool   `json:"show_purchased_status"`
	RevealBuyerDetails  bool   `json:"reveal_buyer_details"`
}

func listView(list stashdb.Wishlist) wishlistView {
	return wishlistView{list.ID, list.Title, list.Description.String, list.ShareSlug, list.ShowPurchasedStatus, list.RevealBuyerDetails}
}

type purchaseView struct {
	ID          string    `json:"id,omitempty"`
	Quantity    int64     `json:"quantity"`
	Version     int64     `json:"version,omitempty"`
	PurchasedAt time.Time `json:"purchased_at"`
	BuyerName   string    `json:"buyer_name,omitempty"`
	StoreName   string    `json:"store_name,omitempty"`
	OrderNumber string    `json:"order_number,omitempty"`
}

type itemView struct {
	Quantity      int64          `json:"quantity"`
	Remaining     *int64         `json:"quantity_remaining,omitempty"`
	MyPurchaseID  string         `json:"my_purchase_id,omitempty"`
	Purchases     []purchaseView `json:"purchases,omitempty"`
	ID            string         `json:"id"`
	Title         string         `json:"title"`
	URL           string         `json:"url"`
	ImageURL      string         `json:"image_url"`
	PriceCents    *int64         `json:"price_cents"`
	Notes         string         `json:"notes"`
	Tags          []string       `json:"tags"`
	IsFavorite    bool           `json:"is_favorite"`
	IsPrivate     bool           `json:"is_private,omitempty"`
	SortOrder     int64          `json:"sort_order"`
	IsPurchased   bool           `json:"is_purchased"`
	PurchasedByMe bool           `json:"is_purchased_by_me,omitempty"`
	BuyerName     string         `json:"buyer_name,omitempty"`
	StoreName     string         `json:"store_name,omitempty"`
	OrderNumber   string         `json:"order_number,omitempty"`
	PurchasedAt   *time.Time     `json:"purchased_at,omitempty"`
}

func commonItem(item stashdb.Item) itemView {
	view := itemView{ID: item.ID, Quantity: item.Quantity, Title: item.Title, URL: item.Url.String, ImageURL: item.ImageUrl.String,
		Notes: item.Notes.String, IsFavorite: item.IsFavorite, SortOrder: item.SortOrder, Tags: []string{}}
	_ = json.Unmarshal([]byte(item.Tags.String), &view.Tags)
	if item.PriceCents.Valid {
		view.PriceCents = &item.PriceCents.Int64
	}
	return view
}

func (view *itemView) addAvailability(purchases []stashdb.Purchase) {
	var purchased int64
	for _, purchase := range purchases {
		purchased += purchase.Quantity
	}
	remaining := max(0, view.Quantity-purchased)
	view.Remaining = &remaining
	view.IsPurchased = remaining == 0
}

func ownerItem(item stashdb.Item, list stashdb.Wishlist, purchases []stashdb.Purchase) itemView {
	view := commonItem(item)
	view.IsPrivate = item.IsPrivate
	if !list.ShowPurchasedStatus {
		return view
	}
	view.addAvailability(purchases)
	if len(purchases) > 0 {
		view.PurchasedAt = &purchases[0].PurchasedAt
	}
	if list.RevealBuyerDetails {
		for _, purchase := range purchases {
			view.Purchases = append(view.Purchases, purchaseView{
				Quantity: purchase.Quantity, PurchasedAt: purchase.PurchasedAt,
				BuyerName: purchase.BuyerName.String, StoreName: purchase.StoreName.String, OrderNumber: purchase.OrderNumber.String,
			})
		}
		if len(view.Purchases) == 1 {
			purchase := view.Purchases[0]
			view.BuyerName, view.StoreName, view.OrderNumber = purchase.BuyerName, purchase.StoreName, purchase.OrderNumber
		}
	}
	return view
}

func purchasesByItem(purchases []stashdb.Purchase) map[string][]stashdb.Purchase {
	result := make(map[string][]stashdb.Purchase)
	for _, purchase := range purchases {
		result[purchase.ItemID] = append(result[purchase.ItemID], purchase)
	}
	return result
}

func slug() (string, error) {
	const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	var out [12]byte
	for i := range out {
		index, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", err
		}
		out[i] = alphabet[index.Int64()]
	}
	return string(out[:]), nil
}

type listInput struct {
	Title               *string `json:"title"`
	Description         *string `json:"description"`
	ShowPurchasedStatus *bool   `json:"show_purchased_status"`
	RevealBuyerDetails  *bool   `json:"reveal_buyer_details"`
}

func (p listInput) apply(list *stashdb.Wishlist) bool {
	if p.Title != nil {
		list.Title = strings.TrimSpace(*p.Title)
	}
	if p.Description != nil {
		list.Description = nullable(*p.Description)
	}
	if p.ShowPurchasedStatus != nil {
		list.ShowPurchasedStatus = *p.ShowPurchasedStatus
	}
	if p.RevealBuyerDetails != nil {
		list.RevealBuyerDetails = *p.RevealBuyerDetails
	}
	return list.Title != "" && len(list.Title) <= 200 && len(list.Description.String) <= 4000
}

func nullable(s string) sql.NullString {
	s = strings.TrimSpace(s)
	return sql.NullString{String: s, Valid: s != ""}
}

func (a *App) wishlists(w http.ResponseWriter, r *http.Request) {
	lists, err := a.q.Wishlists(r.Context(), owner(r).ID)
	if err != nil {
		databaseError(w, err)
		return
	}
	views := make([]wishlistView, 0, len(lists))
	for _, list := range lists {
		views = append(views, listView(list))
	}
	writeJSON(w, 200, views)
}

func (a *App) addWishlist(w http.ResponseWriter, r *http.Request) {
	var input listInput
	if !decode(w, r, &input, false) {
		return
	}
	var values stashdb.Wishlist
	if !input.apply(&values) {
		invalid(w, "Enter a title up to 200 characters and a description up to 4,000 characters.")
		return
	}
	share, err := slug()
	if err != nil {
		databaseError(w, err)
		return
	}
	list, err := a.q.AddWishlist(r.Context(), stashdb.AddWishlistParams{ID: uuid.NewString(),
		UserID: owner(r).ID, ShareSlug: share, Title: values.Title, Description: values.Description})
	if err != nil {
		databaseError(w, err)
		return
	}
	writeJSON(w, 201, listView(list))
}

func ownedList(r *http.Request) stashdb.OwnedWishlistParams {
	return stashdb.OwnedWishlistParams{ID: chi.URLParam(r, "id"), UserID: owner(r).ID}
}

func (a *App) wishlist(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback()
	q := a.q.WithTx(tx)
	list, err := q.OwnedWishlist(ctx, ownedList(r))
	if err != nil {
		databaseError(w, err)
		return
	}
	items, err := q.OwnerItems(ctx, list.ID)
	if err != nil {
		databaseError(w, err)
		return
	}
	deleted, err := q.RecentlyDeletedItems(ctx, list.ID)
	if err != nil {
		databaseError(w, err)
		return
	}
	type deletedItem struct {
		ID        string    `json:"id"`
		Title     string    `json:"title"`
		DeletedAt time.Time `json:"deleted_at"`
	}
	recentlyDeleted := make([]deletedItem, 0, len(deleted))
	for _, item := range deleted {
		recentlyDeleted = append(recentlyDeleted, deletedItem{item.ID, item.Title, item.DeletedAt.Time})
	}
	var purchases []stashdb.Purchase
	if list.ShowPurchasedStatus {
		purchases, err = q.ListPurchases(ctx, list.ID)
		if err != nil {
			databaseError(w, err)
			return
		}
	}
	byItem := purchasesByItem(purchases)
	if err := tx.Commit(); err != nil {
		databaseError(w, err)
		return
	}
	views := make([]itemView, 0, len(items))
	for _, item := range items {
		views = append(views, ownerItem(item, list, byItem[item.ID]))
	}
	writeJSON(w, 200, struct {
		wishlistView
		Items           []itemView    `json:"items"`
		RecentlyDeleted []deletedItem `json:"recently_deleted"`
	}{listView(list), views, recentlyDeleted})
}

func (a *App) updateWishlist(w http.ResponseWriter, r *http.Request) {
	var input listInput
	if !decode(w, r, &input, false) {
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
	list, err := q.OwnedWishlist(ctx, ownedList(r))
	if err != nil {
		databaseError(w, err)
		return
	}
	if !input.apply(&list) {
		invalid(w, "Enter a title up to 200 characters and a description up to 4,000 characters.")
		return
	}
	list, err = q.UpdateWishlist(ctx, stashdb.UpdateWishlistParams{ID: list.ID, UserID: list.UserID,
		Title: list.Title, Description: list.Description, ShowPurchasedStatus: list.ShowPurchasedStatus, RevealBuyerDetails: list.RevealBuyerDetails})
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	writeJSON(w, 200, listView(list))
}

func (a *App) rotateWishlist(w http.ResponseWriter, r *http.Request) {
	key := ownedList(r)
	share, err := slug()
	if err != nil {
		databaseError(w, err)
		return
	}
	list, err := a.q.RotateWishlist(r.Context(), stashdb.RotateWishlistParams{ID: key.ID, UserID: key.UserID, ShareSlug: share})
	if err != nil {
		databaseError(w, err)
		return
	}
	writeJSON(w, 200, listView(list))
}

func (a *App) deleteWishlist(w http.ResponseWriter, r *http.Request) {
	key := ownedList(r)
	rows, err := a.q.DeleteWishlist(r.Context(), stashdb.DeleteWishlistParams{ID: key.ID, UserID: key.UserID})
	if err == nil && rows == 0 {
		err = sql.ErrNoRows
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(204)
}

type itemInput struct {
	Title      *string         `json:"title"`
	URL        *string         `json:"url"`
	ImageURL   *string         `json:"image_url"`
	PriceCents json.RawMessage `json:"price_cents"`
	Quantity   json.RawMessage `json:"quantity"`
	Notes      *string         `json:"notes"`
	Tags       *[]string       `json:"tags"`
	IsFavorite *bool           `json:"is_favorite"`
	IsPrivate  *bool           `json:"is_private"`
	SortOrder  *int64          `json:"sort_order"`
	Position   *int            `json:"position"`
}

// placeItem assigns consecutive sort values within the item's Top Pick group.
func placeItem(r *http.Request, tx *sql.Tx, q *stashdb.Queries, item stashdb.Item, position int) error {
	items, err := q.OwnerItems(r.Context(), item.WishlistID)
	if err != nil {
		return err
	}
	group := make([]stashdb.Item, 0, len(items))
	for _, other := range items {
		if other.ID != item.ID && other.IsFavorite == item.IsFavorite {
			group = append(group, other)
		}
	}
	if position < 1 {
		position = 1
	}
	if position > len(group)+1 {
		position = len(group) + 1
	}
	group = append(group, stashdb.Item{})
	copy(group[position:], group[position-1:])
	group[position-1] = item
	for i, entry := range group {
		if _, err := tx.ExecContext(r.Context(), `UPDATE items SET sort_order = ? WHERE id = ?`, i+1, entry.ID); err != nil {
			return err
		}
	}
	return nil
}

func webURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return nil, errors.New("enter an HTTP or HTTPS URL")
	}
	return u, nil
}

const maxQuantity = 9999

func validQuantity(value int64) bool { return value >= 1 && value <= maxQuantity }

func (p itemInput) apply(item *stashdb.Item) error {
	if p.Quantity != nil {
		var quantity int64
		if err := json.Unmarshal(p.Quantity, &quantity); err != nil || !validQuantity(quantity) {
			return errors.New("enter a whole quantity from 1 to 9,999")
		}
		item.Quantity = quantity
	}
	if p.Title != nil {
		item.Title = strings.TrimSpace(*p.Title)
	}
	if p.URL != nil {
		item.Url = nullable(*p.URL)
	}
	if p.ImageURL != nil {
		item.ImageUrl = nullable(*p.ImageURL)
	}
	if p.Notes != nil {
		item.Notes = nullable(*p.Notes)
	}
	if p.IsFavorite != nil {
		item.IsFavorite = *p.IsFavorite
	}
	if p.IsPrivate != nil {
		item.IsPrivate = *p.IsPrivate
	}
	if p.SortOrder != nil {
		item.SortOrder = *p.SortOrder
	}
	if p.PriceCents != nil {
		var price *int64
		if err := json.Unmarshal(p.PriceCents, &price); err != nil || (price != nil && *price < 0) {
			return errors.New("enter a nonnegative price in cents")
		}
		item.PriceCents = sql.NullInt64{}
		if price != nil {
			item.PriceCents = sql.NullInt64{Int64: *price, Valid: true}
		}
	}
	if p.Tags != nil {
		tags := make([]string, 0, len(*p.Tags))
		seen := map[string]bool{}
		if len(*p.Tags) > 20 {
			return errors.New("add at most 20 tags")
		}
		for _, tag := range *p.Tags {
			tag = strings.TrimSpace(tag)
			if len(tag) > 40 {
				return errors.New("tags can have at most 40 characters")
			}
			key := strings.ToLower(tag)
			if tag != "" && !seen[key] {
				tags = append(tags, tag)
				seen[key] = true
			}
		}
		raw, _ := json.Marshal(tags)
		item.Tags = nullable(string(raw))
	}
	if item.Title == "" || len(item.Title) > 200 || len(item.Notes.String) > 4000 {
		return errors.New("enter a title up to 200 characters and notes up to 4,000 characters")
	}
	for _, value := range []sql.NullString{item.Url, item.ImageUrl} {
		if value.Valid {
			if _, err := webURL(value.String); err != nil || len(value.String) > 4096 {
				return errors.New("use HTTP or HTTPS links up to 4,096 characters")
			}
		}
	}
	return nil
}

func (a *App) addItem(w http.ResponseWriter, r *http.Request) {
	var input itemInput
	if !decode(w, r, &input, false) {
		return
	}
	item := stashdb.Item{Quantity: 1}
	if err := input.apply(&item); err != nil {
		invalid(w, err.Error())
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
	list, err := q.OwnedWishlist(ctx, ownedList(r))
	if err != nil {
		databaseError(w, err)
		return
	}
	item, err = q.AddItem(ctx, stashdb.AddItemParams{ID: uuid.NewString(), WishlistID: list.ID, Title: item.Title,
		Url: item.Url, ImageUrl: item.ImageUrl, PriceCents: item.PriceCents, Notes: item.Notes, Tags: item.Tags,
		IsFavorite: item.IsFavorite, SortOrder: item.SortOrder, IsPrivate: item.IsPrivate, Quantity: item.Quantity})
	if err == nil && input.Position != nil {
		err = placeItem(r, tx, q, item, *input.Position)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	writeJSON(w, 201, ownerItem(item, list, nil))
}

func (a *App) updateItem(w http.ResponseWriter, r *http.Request) {
	var input itemInput
	if !decode(w, r, &input, false) {
		return
	}
	ctx := r.Context()
	user := owner(r).ID
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback()
	q := a.q.WithTx(tx)
	item, err := q.OwnedItem(ctx, stashdb.OwnedItemParams{ItemID: chi.URLParam(r, "id"), UserID: user})
	if err != nil {
		databaseError(w, err)
		return
	}
	if err := input.apply(&item); err != nil {
		invalid(w, err.Error())
		return
	}
	list, err := q.OwnedWishlist(ctx, stashdb.OwnedWishlistParams{ID: item.WishlistID, UserID: user})
	if err != nil {
		databaseError(w, err)
		return
	}
	item, err = q.UpdateItem(ctx, stashdb.UpdateItemParams{ID: item.ID, OwnerID: user, Title: item.Title,
		Url: item.Url, ImageUrl: item.ImageUrl, PriceCents: item.PriceCents, Notes: item.Notes, Tags: item.Tags,
		IsFavorite: item.IsFavorite, SortOrder: item.SortOrder, IsPrivate: item.IsPrivate, Quantity: item.Quantity})
	if err == nil && input.Position != nil {
		err = placeItem(r, tx, q, item, *input.Position)
	}
	var purchases []stashdb.Purchase
	if err == nil && list.ShowPurchasedStatus {
		purchases, err = q.ItemPurchases(ctx, item.ID)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	writeJSON(w, 200, ownerItem(item, list, purchases))
}

func (a *App) deleteItem(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, user := chi.URLParam(r, "id"), owner(r).ID
	force := 0
	if r.URL.Query().Get("force") == "true" {
		force = 1
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback()
	q := a.q.WithTx(tx)
	rows, err := q.DeleteItem(ctx, stashdb.DeleteItemParams{ID: id, OwnerID: user, ForceDelete: force})
	if err != nil {
		databaseError(w, err)
		return
	}
	if rows == 0 {
		if _, err := q.OwnedItem(ctx, stashdb.OwnedItemParams{ItemID: id, UserID: user}); err != nil {
			databaseError(w, err)
			return
		}
		fail(w, 409, "ITEM_SECRETLY_PURCHASED", "Someone has already marked this item purchased. Are you sure you want to delete it?")
		return
	}
	if err := q.PurgeDeletedItems(ctx); err != nil {
		databaseError(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(204)
}

func (a *App) restoreItem(w http.ResponseWriter, r *http.Request) {
	rows, err := a.q.RestoreItem(r.Context(), stashdb.RestoreItemParams{
		ID: chi.URLParam(r, "id"), OwnerID: owner(r).ID,
	})
	if err != nil {
		databaseError(w, err)
		return
	}
	if rows == 0 {
		fail(w, 404, "RESTORE_UNAVAILABLE", "This item can no longer be restored.")
		return
	}
	w.WriteHeader(204)
}
