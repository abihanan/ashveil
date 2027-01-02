package db

import (
	crand "crypto/rand"
	"database/sql"
	"encoding/binary"
	"errors"
	"time"
)

const (
	MinHoldingDaysForDividend = 7
	DividendPercent           = 5
)

type Holding struct {
	UserID    string
	Asset     string
	Units     int64
	CostBasis int64
	BoughtAt  int64 // unix timestamp when asset was bought
}

// MarketStore menyimpan kepemilikan aset pasar dan seed harga acak per bucket.
type MarketStore interface {
	GetHoldings(userID string) ([]Holding, error)
	BuyAsset(userID, asset string, units, totalCost int64) (int64, error)
	SellAsset(userID, asset string, units, pricePerUnit, tax int64) (proceeds, profit, dividend int64, err error)
	MarketSeed(asset string, bucket int64) (int64, error)
}

// MarketSeed mengembalikan seed acak tersimpan untuk (aset, bucket); kalau
// belum ada, seed baru dibuat dan disimpan.
func (db *DB) MarketSeed(asset string, bucket int64) (int64, error) {
	var seed int64
	err := db.sql.QueryRow(`SELECT seed FROM market_seeds WHERE asset = ? AND bucket = ?`, asset, bucket).Scan(&seed)
	if err == nil {
		return seed, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	var buf [8]byte
	if _, err := crand.Read(buf[:]); err != nil {
		return 0, err
	}
	candidate := int64(binary.BigEndian.Uint64(buf[:]) & 0x7fffffffffffffff)
	if _, err := db.sql.Exec(`INSERT INTO market_seeds (asset, bucket, seed) VALUES (?, ?, ?)
		ON CONFLICT(asset, bucket) DO NOTHING`, asset, bucket, candidate); err != nil {
		return 0, err
	}
	if err := db.sql.QueryRow(`SELECT seed FROM market_seeds WHERE asset = ? AND bucket = ?`, asset, bucket).Scan(&seed); err != nil {
		return 0, err
	}
	return seed, nil
}

func (db *DB) GetHoldings(userID string) ([]Holding, error) {
	rows, err := db.sql.Query(`SELECT user_id, asset, units, cost_basis, bought_at FROM market_holdings WHERE user_id = ? AND units > 0 ORDER BY asset ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Holding
	for rows.Next() {
		var h Holding
		if err := rows.Scan(&h.UserID, &h.Asset, &h.Units, &h.CostBasis, &h.BoughtAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (db *DB) BuyAsset(userID, asset string, units, totalCost int64) (int64, error) {
	if units <= 0 || totalCost <= 0 {
		return 0, ErrInvalidAmount
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`UPDATE wallets SET coins = coins - ? WHERE user_id = ? AND coins >= ?`, totalCost, userID, totalCost)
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

	if _, err := tx.Exec(`INSERT INTO market_holdings (user_id, asset, units, cost_basis, bought_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(user_id, asset) DO UPDATE SET units = units + excluded.units, cost_basis = cost_basis + excluded.cost_basis, bought_at = MIN(market_holdings.bought_at, excluded.bought_at)`,
		userID, asset, units, totalCost, time.Now().Unix()); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`INSERT INTO bot_pool (id, coins) VALUES (1, ?)
		ON CONFLICT(id) DO UPDATE SET coins = coins + excluded.coins`, totalCost); err != nil {
		return 0, err
	}
	if err := recordLedgerTx(tx, userID, "pasar", -totalCost, time.Now().UnixMilli()); err != nil {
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

// SellAsset menjual aset; tax ditahan di kas bot sehingga kas hanya berkurang
// sebesar yang diterima pengguna. proceeds dan profit adalah nilai bersih.
// Jika holding > MinHoldingDaysForDividend dan profit positif, tambahkan dividend.
func (db *DB) SellAsset(userID, asset string, units, pricePerUnit, tax int64) (proceeds, profit, dividend int64, err error) {
	if units <= 0 || pricePerUnit <= 0 || tax < 0 {
		return 0, 0, 0, ErrInvalidAmount
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, 0, 0, err
	}
	defer tx.Rollback()

	var owned, costBasis, boughtAt int64
	err = tx.QueryRow(`SELECT units, cost_basis, bought_at FROM market_holdings WHERE user_id = ? AND asset = ?`, userID, asset).
		Scan(&owned, &costBasis, &boughtAt)
	if errors.Is(err, sql.ErrNoRows) || owned < units {
		return 0, 0, 0, ErrInsufficientAsset
	}
	if err != nil {
		return 0, 0, 0, err
	}

	soldCost := costBasis * units / owned
	gross := units * pricePerUnit
	if tax >= gross {
		return 0, 0, 0, ErrInvalidAmount
	}
	proceeds = gross - tax
	profit = proceeds - soldCost

	// Calculate dividend for long-term holdings
	if profit > 0 && boughtAt > 0 {
		holdDays := int(time.Since(time.Unix(boughtAt, 0)).Hours() / 24)
		if holdDays >= MinHoldingDaysForDividend {
			dividend = profit * DividendPercent / 100
			proceeds += dividend
		}
	}

	res, err := tx.Exec(`UPDATE bot_pool SET coins = coins - ? WHERE id = 1 AND coins >= ?`, proceeds, proceeds)
	if err != nil {
		return 0, 0, 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, 0, 0, err
	}
	if n == 0 {
		return 0, 0, 0, ErrPoolInsufficient
	}

	if units == owned {
		if _, err := tx.Exec(`DELETE FROM market_holdings WHERE user_id = ? AND asset = ?`, userID, asset); err != nil {
			return 0, 0, 0, err
		}
	} else {
		if _, err := tx.Exec(`UPDATE market_holdings SET units = units - ?, cost_basis = cost_basis - ? WHERE user_id = ? AND asset = ?`,
			units, soldCost, userID, asset); err != nil {
			return 0, 0, 0, err
		}
	}

	if _, err := tx.Exec(`INSERT INTO wallets (user_id, coins, last_daily) VALUES (?, ?, '')
		ON CONFLICT(user_id) DO UPDATE SET coins = coins + excluded.coins`, userID, proceeds); err != nil {
		return 0, 0, 0, err
	}
	now := time.Now().UnixMilli()
	if err := recordLedgerTx(tx, userID, "jual_aset", proceeds, now); err != nil {
		return 0, 0, 0, err
	}
	if tax > 0 {
		if err := recordLedgerTx(tx, "", "pajak", tax, now); err != nil {
			return 0, 0, 0, err
		}
	}
	if dividend > 0 {
		if err := recordLedgerTx(tx, userID, "dividend", dividend, now); err != nil {
			return 0, 0, 0, err
		}
	}
	var newBalance int64
	if err := tx.QueryRow(`SELECT coins FROM wallets WHERE user_id = ?`, userID).Scan(&newBalance); err != nil {
		return 0, 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, 0, err
	}
	return proceeds, profit, dividend, nil
}
