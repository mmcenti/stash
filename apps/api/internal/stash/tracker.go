package stash

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/mmcenti/stash/apps/api/internal/stashdb"
)

const trackerJoinPrefix = "/tracker/join/"

func validTrackerRedirect(path string) bool {
	token, ok := strings.CutPrefix(path, trackerJoinPrefix)
	return ok && len(token) >= 26 && len(token) <= 128 &&
		strings.IndexFunc(token, func(r rune) bool {
			return (r < 'A' || r > 'Z') && (r < '2' || r > '7')
		}) == -1
}

func resolveTracker(ctx context.Context, q *stashdb.Queries, userID string) (stashdb.Tracker, error) {
	tracker, err := q.ActiveTracker(ctx, userID)
	if !errors.Is(err, sql.ErrNoRows) {
		return tracker, err
	}
	tracker, err = q.AddTracker(ctx, stashdb.AddTrackerParams{ID: uuid.NewString(), InviteToken: rand.Text()})
	if err != nil {
		return tracker, err
	}
	err = q.JoinTracker(ctx, stashdb.JoinTrackerParams{TrackerID: tracker.ID, UserID: userID, JoinedAt: time.Now().UTC()})
	return tracker, err
}

func (a *App) joinTracker(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback()
	q := a.q.WithTx(tx)

	target, err := q.TrackerByInvite(ctx, chi.URLParam(r, "invite_token"))
	if err != nil {
		databaseError(w, err)
		return
	}
	userID := owner(r).ID
	current, err := q.ActiveTracker(ctx, userID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		databaseError(w, err)
		return
	}
	if current.ID != target.ID {
		if err := q.JoinTracker(ctx, stashdb.JoinTrackerParams{TrackerID: target.ID, UserID: userID, JoinedAt: time.Now().UTC()}); err != nil {
			databaseError(w, err)
			return
		}
		if current.ID != "" {
			err := q.DeleteUnusedTracker(ctx, current.ID)
			if err != nil {
				databaseError(w, err)
				return
			}
		}
	}
	if err := tx.Commit(); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Tracker reads and edits resolve the active membership in the same transaction
// as the operation, so switching households cannot race with provisioning or edits.
type trackerAction func(http.ResponseWriter, *http.Request, *stashdb.Queries, stashdb.Tracker) (int, any, error)

func (a *App) withTracker(action trackerAction) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		tx, err := a.db.BeginTx(ctx, nil)
		if err != nil {
			databaseError(w, err)
			return
		}
		defer tx.Rollback()
		q := a.q.WithTx(tx)
		tracker, err := resolveTracker(ctx, q, owner(r).ID)
		if err != nil {
			databaseError(w, err)
			return
		}
		status, body, err := action(w, r, q, tracker)
		if err != nil {
			databaseError(w, err)
			return
		}
		if status == 0 {
			return // The action sent an input validation error.
		}
		if err := tx.Commit(); err != nil {
			databaseError(w, err)
			return
		}
		if status == http.StatusNoContent {
			w.WriteHeader(status)
		} else {
			writeJSON(w, status, body)
		}
	}
}

type trackerView struct {
	ID          string                      `json:"id"`
	InviteToken string                      `json:"invite_token"`
	Members     []stashdb.TrackerMembersRow `json:"members"`
	Recipients  []trackerRecipientView      `json:"recipients"`
}

type trackerRecipientView struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	LeadUserID  *string           `json:"lead_user_id"`
	BudgetCents *int64            `json:"budget_cents"`
	Notes       string            `json:"notes"`
	Items       []trackerItemView `json:"items"`
}

type trackerItemView struct {
	ID                string  `json:"id"`
	RecipientID       string  `json:"recipient_id"`
	Title             string  `json:"title"`
	URL               string  `json:"url"`
	Store             string  `json:"store"`
	OrderNumber       string  `json:"order_number"`
	PriceCents        *int64  `json:"price_cents"`
	Status            string  `json:"status"`
	StashItemID       *string `json:"stash_item_id"`
	PurchasedByUserID *string `json:"purchased_by_user_id"`
}

func nullPointer[T any](value T, valid bool) *T {
	if !valid {
		return nil
	}
	return &value
}

func giftView(item stashdb.TrackerItem) trackerItemView {
	return trackerItemView{
		ID: item.ID, RecipientID: item.RecipientID, Title: item.Title, URL: item.Url.String,
		Store: item.Store.String, OrderNumber: item.OrderNumber.String, Status: item.Status,
		PriceCents:        nullPointer(item.PriceCents.Int64, item.PriceCents.Valid),
		StashItemID:       nullPointer(item.StashItemID.String, item.StashItemID.Valid),
		PurchasedByUserID: nullPointer(item.PurchasedByUserID.String, item.PurchasedByUserID.Valid),
	}
}

func recipientView(recipient stashdb.TrackerRecipient, items []trackerItemView) trackerRecipientView {
	if items == nil {
		items = []trackerItemView{}
	}
	return trackerRecipientView{
		ID: recipient.ID, Name: recipient.Name, Notes: recipient.Notes.String, Items: items,
		LeadUserID:  nullPointer(recipient.LeadUserID.String, recipient.LeadUserID.Valid),
		BudgetCents: nullPointer(recipient.BudgetCents.Int64, recipient.BudgetCents.Valid),
	}
}

func getTracker(_ http.ResponseWriter, r *http.Request, q *stashdb.Queries, tracker stashdb.Tracker) (int, any, error) {
	ctx := r.Context()
	members, err := q.TrackerMembers(ctx, tracker.ID)
	if err != nil {
		return 0, nil, err
	}
	recipients, err := q.TrackerRecipients(ctx, tracker.ID)
	if err != nil {
		return 0, nil, err
	}
	items, err := q.TrackerItems(ctx, tracker.ID)
	if err != nil {
		return 0, nil, err
	}
	byRecipient := make(map[string][]trackerItemView, len(recipients))
	for _, item := range items {
		byRecipient[item.RecipientID] = append(byRecipient[item.RecipientID], giftView(item))
	}
	views := make([]trackerRecipientView, 0, len(recipients))
	for _, recipient := range recipients {
		views = append(views, recipientView(recipient, byRecipient[recipient.ID]))
	}
	return http.StatusOK, trackerView{tracker.ID, tracker.InviteToken, members, views}, nil
}

// Nullable patch fields distinguish an omitted property from an explicit null.
type trackerField[T any] struct {
	set   bool
	value *T
}

func (f *trackerField[T]) UnmarshalJSON(data []byte) error {
	f.set = true
	return json.Unmarshal(data, &f.value)
}

func trackerText(f trackerField[string], previous sql.NullString) sql.NullString {
	if !f.set {
		return previous
	}
	if f.value == nil {
		return sql.NullString{}
	}
	return nullable(*f.value)
}

func trackerCents(f trackerField[int64], previous sql.NullInt64) sql.NullInt64 {
	if !f.set {
		return previous
	}
	if f.value == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *f.value, Valid: true}
}

func saveTrackerRecipient(w http.ResponseWriter, r *http.Request, q *stashdb.Queries, tracker stashdb.Tracker) (int, any, error) {
	var input struct {
		Name        *string              `json:"name"`
		LeadUserID  trackerField[string] `json:"lead_user_id"`
		BudgetCents trackerField[int64]  `json:"budget_cents"`
		Notes       trackerField[string] `json:"notes"`
	}
	if !decode(w, r, &input, false) {
		return 0, nil, nil
	}
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	var recipient stashdb.TrackerRecipient
	var err error
	if id != "" {
		recipient, err = q.TrackerRecipient(ctx, stashdb.TrackerRecipientParams{TrackerID: tracker.ID, ID: id})
		if err != nil {
			return 0, nil, err
		}
	}
	if input.Name != nil {
		recipient.Name = strings.TrimSpace(*input.Name)
	}
	recipient.LeadUserID = trackerText(input.LeadUserID, recipient.LeadUserID)
	recipient.BudgetCents = trackerCents(input.BudgetCents, recipient.BudgetCents)
	recipient.Notes = trackerText(input.Notes, recipient.Notes)
	if recipient.Name == "" || len(recipient.Name) > 100 || len(recipient.Notes.String) > 4000 {
		invalid(w, "Enter a name up to 100 characters and notes up to 4,000 characters.")
		return 0, nil, nil
	}
	if recipient.BudgetCents.Int64 < 0 {
		invalid(w, "Enter a nonnegative budget in cents.")
		return 0, nil, nil
	}
	if recipient.LeadUserID.Valid {
		member, err := q.TrackerHasMember(ctx, stashdb.TrackerHasMemberParams{TrackerID: tracker.ID, UserID: recipient.LeadUserID.String})
		if err != nil {
			return 0, nil, err
		}
		if member == 0 {
			invalid(w, "Choose a tracker member as the lead.")
			return 0, nil, nil
		}
	}
	if id == "" {
		recipient, err = q.AddTrackerRecipient(ctx, stashdb.AddTrackerRecipientParams{
			ID: uuid.NewString(), TrackerID: tracker.ID, Name: recipient.Name,
			LeadUserID: recipient.LeadUserID, BudgetCents: recipient.BudgetCents, Notes: recipient.Notes,
		})
		return http.StatusCreated, recipientView(recipient, nil), err
	}
	recipient, err = q.UpdateTrackerRecipient(ctx, stashdb.UpdateTrackerRecipientParams{
		ID: id, TrackerID: tracker.ID, Name: recipient.Name, LeadUserID: recipient.LeadUserID,
		BudgetCents: recipient.BudgetCents, Notes: recipient.Notes,
	})
	if err != nil {
		return 0, nil, err
	}
	items, err := q.RecipientTrackerItems(ctx, stashdb.RecipientTrackerItemsParams{TrackerID: tracker.ID, RecipientID: id})
	if err != nil {
		return 0, nil, err
	}
	views := make([]trackerItemView, 0, len(items))
	for _, item := range items {
		views = append(views, giftView(item))
	}
	return http.StatusOK, recipientView(recipient, views), nil
}

func saveTrackerItem(w http.ResponseWriter, r *http.Request, q *stashdb.Queries, tracker stashdb.Tracker) (int, any, error) {
	var input struct {
		RecipientID *string              `json:"recipient_id"`
		Title       *string              `json:"title"`
		URL         trackerField[string] `json:"url"`
		Store       trackerField[string] `json:"store"`
		OrderNumber trackerField[string] `json:"order_number"`
		PriceCents  trackerField[int64]  `json:"price_cents"`
		Status      *string              `json:"status"`
	}
	if !decode(w, r, &input, false) {
		return 0, nil, nil
	}
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	item := stashdb.TrackerItem{Status: "idea"}
	var err error
	if id != "" {
		item, err = q.TrackerItem(ctx, stashdb.TrackerItemParams{TrackerID: tracker.ID, ID: id})
		if err != nil {
			return 0, nil, err
		}
		if input.RecipientID != nil && *input.RecipientID != item.RecipientID {
			invalid(w, "A gift’s recipient can only be set when adding the gift.")
			return 0, nil, nil
		}
	}
	if input.Title != nil {
		item.Title = strings.TrimSpace(*input.Title)
	}
	if input.Status != nil {
		item.Status = *input.Status
	}
	item.Url = trackerText(input.URL, item.Url)
	item.Store = trackerText(input.Store, item.Store)
	item.OrderNumber = trackerText(input.OrderNumber, item.OrderNumber)
	item.PriceCents = trackerCents(input.PriceCents, item.PriceCents)
	if item.Title == "" || len(item.Title) > 200 || len(item.Store.String) > 200 || len(item.OrderNumber.String) > 200 {
		invalid(w, "Enter a title and keep the title, store, and order number within 200 characters each.")
		return 0, nil, nil
	}
	if item.Url.Valid {
		if _, err := webURL(item.Url.String); err != nil || len(item.Url.String) > 4096 {
			invalid(w, "Use an HTTP or HTTPS link up to 4,096 characters.")
			return 0, nil, nil
		}
	}
	if item.PriceCents.Int64 < 0 {
		invalid(w, "Enter a nonnegative price in cents.")
		return 0, nil, nil
	}
	switch item.Status {
	case "idea", "bought", "wrapped":
	default:
		invalid(w, "Choose Idea, Bought, or Wrapped.")
		return 0, nil, nil
	}
	if id == "" {
		if input.RecipientID == nil || *input.RecipientID == "" {
			invalid(w, "Choose a recipient for this gift.")
			return 0, nil, nil
		}
		recipient, err := q.TrackerRecipient(ctx, stashdb.TrackerRecipientParams{TrackerID: tracker.ID, ID: *input.RecipientID})
		if err != nil {
			return 0, nil, err
		}
		item, err = q.AddTrackerItem(ctx, stashdb.AddTrackerItemParams{
			ID: uuid.NewString(), RecipientID: recipient.ID, TrackerID: tracker.ID, Title: item.Title,
			Url: item.Url, Store: item.Store, OrderNumber: item.OrderNumber, PriceCents: item.PriceCents, Status: item.Status,
		})
		return http.StatusCreated, giftView(item), err
	}
	item, err = q.UpdateTrackerItem(ctx, stashdb.UpdateTrackerItemParams{
		ID: id, TrackerID: tracker.ID, Title: item.Title, Url: item.Url, Status: item.Status,
		Store: item.Store, OrderNumber: item.OrderNumber, PriceCents: item.PriceCents,
	})
	return http.StatusOK, giftView(item), err
}

func deleteTrackerRecipient(_ http.ResponseWriter, r *http.Request, q *stashdb.Queries, tracker stashdb.Tracker) (int, any, error) {
	count, err := q.DeleteTrackerRecipient(r.Context(), stashdb.DeleteTrackerRecipientParams{TrackerID: tracker.ID, ID: chi.URLParam(r, "id")})
	if err == nil && count == 0 {
		err = sql.ErrNoRows
	}
	return http.StatusNoContent, nil, err
}

func deleteTrackerItem(_ http.ResponseWriter, r *http.Request, q *stashdb.Queries, tracker stashdb.Tracker) (int, any, error) {
	count, err := q.DeleteTrackerItem(r.Context(), stashdb.DeleteTrackerItemParams{TrackerID: tracker.ID, ID: chi.URLParam(r, "id")})
	if err == nil && count == 0 {
		err = sql.ErrNoRows
	}
	return http.StatusNoContent, nil, err
}

func syncTrackerPurchase(ctx context.Context, q *stashdb.Queries, buyerID string, list stashdb.Wishlist, item stashdb.Item, purchase stashdb.Purchase) error {
	if buyerID == "" {
		return nil
	}
	if _, err := q.UserByID(ctx, buyerID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	tracker, err := resolveTracker(ctx, q, buyerID)
	if err != nil {
		return err
	}
	// A purchase for anyone in this household must stay off the shared tracker.
	member, err := q.TrackerHasMember(ctx, stashdb.TrackerHasMemberParams{TrackerID: tracker.ID, UserID: list.UserID})
	if err != nil || member != 0 {
		return err
	}
	wishlistOwner, err := q.UserByID(ctx, list.UserID)
	if err != nil {
		return err
	}
	name := strings.TrimSpace(wishlistOwner.Name)
	recipients, err := q.TrackerRecipients(ctx, tracker.ID)
	if err != nil {
		return err
	}
	var recipientID string
	for _, recipient := range recipients {
		if strings.EqualFold(strings.TrimSpace(recipient.Name), name) {
			recipientID = recipient.ID
			break
		}
	}
	if recipientID == "" {
		recipient, err := q.AddTrackerRecipient(ctx, stashdb.AddTrackerRecipientParams{
			ID: uuid.NewString(), TrackerID: tracker.ID, Name: name,
		})
		if err != nil {
			return err
		}
		recipientID = recipient.ID
	}
	_, err = q.AddTrackerItem(ctx, stashdb.AddTrackerItemParams{
		ID: uuid.NewString(), TrackerID: tracker.ID, RecipientID: recipientID, Title: item.Title, Url: item.Url,
		Store: purchase.StoreName, OrderNumber: purchase.OrderNumber, PriceCents: item.PriceCents, Status: "bought",
		StashItemID: nullable(item.ID), PurchasedByUserID: nullable(buyerID),
	})
	return err
}
