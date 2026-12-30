package db

import (
	"database/sql"
	"errors"
)

type Holding struct {
	UserID    string
	Asset     string
	Units     int64
	CostBasis int64
}

// MarketStore menyimpan kepemilikan aset pasar.
type MarketStore interface {
	GetHoldings(userID string) ([]Holding, error)
	BuyAsset(userID, asset string, units, totalCost int64) (int64, error)
	SellAsset(userID, asset string, units, pricePerUnit int64) (proceeds, profit, newBalance int64, err error)
}

func (db *DB) GetHoldings(userID string) ([]Holding, error) {
	rows, err := db.sql.Query(`SELECT user_id, asset, units, cost_basis FROM market_holdings WHERE user_id = ? AND units > 0 ORDER BY asset ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Holding
	for rows.Next() {
		var h Holding
		if err := rows.Scan(&h.UserID, &h.Asset, &h.Units, &h.CostBasis); err != nil {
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

	if _, err := tx.Exec(`INSERT INTO market_holdings (user_id, asset, units, cost_basis) VALUES (?, ?, ?, ?)
		ON CONFLICT(user_id, asset) DO UPDATE SET units = units + excluded.units, cost_basis = cost_basis + excluded.cost_basis`,
		userID, asset, units, totalCost); err != nil {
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

func (db *DB) SellAsset(userID, asset string, units, pricePerUnit int64) (proceeds, profit, newBalance int64, err error) {
	if units <= 0 || pricePerUnit <= 0 {
		return 0, 0, 0, ErrInvalidAmount
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, 0, 0, err
	}
	defer tx.Rollback()

	var owned, costBasis int64
	err = tx.QueryRow(`SELECT units, cost_basis FROM market_holdings WHERE user_id = ? AND asset = ?`, userID, asset).
		Scan(&owned, &costBasis)
	if errors.Is(err, sql.ErrNoRows) || owned < units {
		return 0, 0, 0, ErrInsufficientAsset
	}
	if err != nil {
		return 0, 0, 0, err
	}

	soldCost := costBasis * units / owned
	proceeds = units * pricePerUnit
	profit = proceeds - soldCost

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
	if err := tx.QueryRow(`SELECT coins FROM wallets WHERE user_id = ?`, userID).Scan(&newBalance); err != nil {
		return 0, 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, 0, err
	}
	return proceeds, profit, newBalance, nil
}
