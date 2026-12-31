package db

import (
	"database/sql"
	"errors"
)

type Investment struct {
	UserID    string
	Principal int64
	Profit    int64
	CreatedAt int64
	MatureAt  int64
}

// InvestmentStore menyimpan investasi koin pengguna.
type InvestmentStore interface {
	GetInvestment(userID string) (Investment, bool, error)
	CreateInvestment(userID string, amount, profit, now, matureAt int64) (int64, error)
	WithdrawInvestment(userID string, now int64) (principal, profitReceived, newBalance int64, matured bool, err error)
}

func (db *DB) GetInvestment(userID string) (Investment, bool, error) {
	inv := Investment{UserID: userID}
	err := db.sql.QueryRow(`SELECT principal, profit, created_at, mature_at FROM investments WHERE user_id = ?`, userID).
		Scan(&inv.Principal, &inv.Profit, &inv.CreatedAt, &inv.MatureAt)
	if errors.Is(err, sql.ErrNoRows) {
		return inv, false, nil
	}
	if err != nil {
		return Investment{}, false, err
	}
	return inv, true, nil
}

// CreateInvestment mengunci koin pengguna ke kas bot secara atomik.
func (db *DB) CreateInvestment(userID string, amount, profit, now, matureAt int64) (int64, error) {
	if amount <= 0 || profit < 0 {
		return 0, ErrInvalidAmount
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var exists int
	err = tx.QueryRow(`SELECT 1 FROM investments WHERE user_id = ?`, userID).Scan(&exists)
	if err == nil {
		return 0, ErrInvestActive
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}

	res, err := tx.Exec(`UPDATE wallets SET coins = coins - ? WHERE user_id = ? AND coins >= ?`, amount, userID, amount)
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

	if _, err := tx.Exec(`INSERT INTO bot_pool (id, coins) VALUES (1, ?)
		ON CONFLICT(id) DO UPDATE SET coins = coins + excluded.coins`, amount); err != nil {
		return 0, err
	}
	if err := recordLedgerTx(tx, userID, "investasi", -amount, now); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`INSERT INTO investments (user_id, principal, profit, created_at, mature_at) VALUES (?, ?, ?, ?, ?)`,
		userID, amount, profit, now, matureAt); err != nil {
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

// WithdrawInvestment mencairkan investasi dari kas bot ke dompet pengguna.
// Jika belum jatuh tempo, hanya pokok yang dikembalikan (keuntungan hangus).
func (db *DB) WithdrawInvestment(userID string, now int64) (principal, profitReceived, newBalance int64, matured bool, err error) {
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, 0, 0, false, err
	}
	defer tx.Rollback()

	var profit, matureAt int64
	err = tx.QueryRow(`SELECT principal, profit, mature_at FROM investments WHERE user_id = ?`, userID).
		Scan(&principal, &profit, &matureAt)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, 0, false, ErrInvestNotFound
	}
	if err != nil {
		return 0, 0, 0, false, err
	}

	matured = now >= matureAt
	payout := principal
	if matured {
		profitReceived = profit
		payout += profit
	}

	res, err := tx.Exec(`UPDATE bot_pool SET coins = coins - ? WHERE id = 1 AND coins >= ?`, payout, payout)
	if err != nil {
		return 0, 0, 0, false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, 0, 0, false, err
	}
	if n == 0 {
		return 0, 0, 0, false, ErrPoolInsufficient
	}

	if _, err := tx.Exec(`DELETE FROM investments WHERE user_id = ?`, userID); err != nil {
		return 0, 0, 0, false, err
	}
	if _, err := tx.Exec(`INSERT INTO wallets (user_id, coins, last_daily) VALUES (?, ?, '')
		ON CONFLICT(user_id) DO UPDATE SET coins = coins + excluded.coins`, userID, payout); err != nil {
		return 0, 0, 0, false, err
	}
	if err := recordLedgerTx(tx, userID, "investasi_cair", payout, now); err != nil {
		return 0, 0, 0, false, err
	}
	if err := tx.QueryRow(`SELECT coins FROM wallets WHERE user_id = ?`, userID).Scan(&newBalance); err != nil {
		return 0, 0, 0, false, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, 0, false, err
	}
	return principal, profitReceived, newBalance, matured, nil
}
