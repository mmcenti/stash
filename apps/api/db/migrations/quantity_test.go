package migrations

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestQuantityMigrationPreservesItemsAndPurchases(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "stash.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, name := range []string{"001_initial.sql", "002_user_default_theme.sql", "003_last_sign_in.sql", "004_item_privacy.sql"} {
		migration, err := files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(migration)); err != nil {
			t.Fatal(err)
		}
	}
	_, err = db.Exec(`
		INSERT INTO users (id, email, name) VALUES ('owner', 'owner@example.org', 'Owner');
		INSERT INTO wishlists (id, user_id, title, share_slug, reveal_buyer_details)
		VALUES ('wishlist', 'owner', 'Birthday', 'share-link', TRUE);
		INSERT INTO items (id, wishlist_id, title, is_private, sort_order, is_purchased, buyer_token,
			buyer_name, store_name, order_number, purchased_at)
		VALUES ('book', 'wishlist', 'Book', TRUE, 7, TRUE, 'original-token',
			'Pat', 'Bookshop', 'original-order', '2026-01-02 03:04:05');
		INSERT INTO items (id, wishlist_id, title) VALUES ('game', 'wishlist', 'Game');
		PRAGMA user_version = 4;
	`)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := Apply(t.Context(), db); err != nil {
			t.Fatal(err)
		}
	}
	var defaults int
	if err := db.QueryRow(`SELECT count(*) FROM items WHERE quantity = 1 AND deleted_at IS NULL`).Scan(&defaults); err != nil || defaults != 2 {
		t.Fatalf("legacy items did not default to one: %d, %v", defaults, err)
	}
	var quantity, position int
	var private, showStatus, revealDetails bool
	var token, buyer, store, order, purchasedAt, title, shareSlug string
	err = db.QueryRow(`SELECT purchases.quantity, buyer_token, buyer_name, store_name, order_number,
		datetime(purchased_at), items.title, items.is_private, items.sort_order, wishlists.share_slug,
		wishlists.show_purchased_status, wishlists.reveal_buyer_details
		FROM purchases JOIN items ON purchases.item_id = items.id JOIN wishlists ON items.wishlist_id = wishlists.id
		WHERE item_id = 'book'`).Scan(&quantity, &token, &buyer, &store, &order, &purchasedAt, &title, &private, &position, &shareSlug, &showStatus, &revealDetails)
	if err != nil || quantity != 1 || token != "original-token" || buyer != "Pat" || store != "Bookshop" ||
		order != "original-order" || purchasedAt != "2026-01-02 03:04:05" || title != "Book" || !private ||
		position != 7 || shareSlug != "share-link" || showStatus || !revealDetails {
		t.Fatalf("migration changed legacy data: %v", err)
	}
	var purchases int
	if err := db.QueryRow(`SELECT count(*) FROM purchases`).Scan(&purchases); err != nil || purchases != 1 {
		t.Fatalf("unexpected migrated purchases: %d, %v", purchases, err)
	}
}
