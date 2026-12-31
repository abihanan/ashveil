package db

import (
	"database/sql"
	"errors"
	"time"
)

// ShopStore menyimpan item toko milik pengguna.
type ShopStore interface {
	GetUserItems(userID string, nowMs int64) (map[string]int64, error)
	BuyShopItem(userID, item string, price, expiresAt int64, permanent bool) (int64, error)
}

func (db *DB) GetUserItems(userID string, nowMs int64) (map[string]int64, error) {
	rows, err := db.sql.Query(`SELECT item, expires_at FROM user_items WHERE user_id = ? AND (expires_at = 0 OR expires_at > ?)`, userID, nowMs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var item string
		var exp int64
		if err := rows.Scan(&item, &exp); err != nil {
			return nil, err
		}
		out[item] = exp
	}
	return out, rows.Err()
}

// BuyShopItem membeli item toko secara atomik. Jika permanent=true dan sudah dimiliki,
// mengembalikan ErrItemOwned.
func (db *DB) BuyShopItem(userID, item string, price, expiresAt int64, permanent bool) (int64, error) {
	if price <= 0 {
		return 0, ErrInvalidAmount
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if permanent {
		var exists int
		err := tx.QueryRow(`SELECT 1 FROM user_items WHERE user_id = ? AND item = ?`, userID, item).Scan(&exists)
		if err == nil {
			return 0, ErrItemOwned
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}
	}

	res, err := tx.Exec(`UPDATE wallets SET coins = coins - ? WHERE user_id = ? AND coins >= ?`, price, userID, price)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, ErrInsufficient
	}

	if _, err := tx.Exec(`INSERT INTO user_items (user_id, item, expires_at) VALUES (?, ?, ?)
		ON CONFLICT(user_id, item) DO UPDATE SET expires_at = excluded.expires_at`, userID, item, expiresAt); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`INSERT INTO bot_pool (id, coins) VALUES (1, ?)
		ON CONFLICT(id) DO UPDATE SET coins = coins + excluded.coins`, price); err != nil {
		return 0, err
	}
	if err := recordLedgerTx(tx, userID, "toko", -price, time.Now().UnixMilli()); err != nil {
		return 0, err
	}
	var balance int64
	if err := tx.QueryRow(`SELECT coins FROM wallets WHERE user_id = ?`, userID).Scan(&balance); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return balance, nil
}
