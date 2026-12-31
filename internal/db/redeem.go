package db

import (
	"database/sql"
	"errors"
)

type RedeemCode struct {
	Code      string
	Coins     int64
	MaxUses   int
	UsedCount int
	CreatedAt int64
}

// RedeemStore menyimpan kode redeem dan riwayat pemakaiannya.
type RedeemStore interface {
	CreateRedeemCode(code string, coins int64, maxUses int, createdAt int64) error
	RedeemCode(code, userID string, now int64) (int64, error)
	ListRedeemCodes() ([]RedeemCode, error)
	DeleteRedeemCode(code string) (bool, error)
}

func (db *DB) CreateRedeemCode(code string, coins int64, maxUses int, createdAt int64) error {
	if code == "" || coins <= 0 || maxUses <= 0 {
		return ErrInvalidAmount
	}
	_, err := db.sql.Exec(`INSERT INTO redeem_codes (code, coins, max_uses, used_count, created_at) VALUES (?, ?, ?, 0, ?)`,
		code, coins, maxUses, createdAt)
	return err
}

// RedeemCode menukar kode jadi koin secara atomik. Satu pengguna hanya bisa
// memakai satu kode satu kali, dan total pemakaian dibatasi max_uses.
func (db *DB) RedeemCode(code, userID string, now int64) (int64, error) {
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var coins int64
	var maxUses, usedCount int
	err = tx.QueryRow(`SELECT coins, max_uses, used_count FROM redeem_codes WHERE code = ?`, code).Scan(&coins, &maxUses, &usedCount)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrRedeemNotFound
	}
	if err != nil {
		return 0, err
	}
	var already int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM redeem_uses WHERE code = ? AND user_id = ?`, code, userID).Scan(&already); err != nil {
		return 0, err
	}
	if already > 0 {
		return 0, ErrRedeemAlreadyUsed
	}
	if usedCount >= maxUses {
		return 0, ErrRedeemExhausted
	}
	if _, err := tx.Exec(`INSERT INTO redeem_uses (code, user_id, used_at) VALUES (?, ?, ?)`, code, userID, now); err != nil {
		return 0, err
	}
	res, err := tx.Exec(`UPDATE redeem_codes SET used_count = used_count + 1 WHERE code = ? AND used_count < max_uses`, code)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, ErrRedeemExhausted
	}
	if _, err := tx.Exec(`INSERT INTO wallets (user_id, coins, last_daily) VALUES (?, ?, '')
		ON CONFLICT(user_id) DO UPDATE SET coins = coins + excluded.coins`, userID, coins); err != nil {
		return 0, err
	}
	if err := recordLedgerTx(tx, userID, "redeem", coins, now); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return coins, nil
}

func (db *DB) ListRedeemCodes() ([]RedeemCode, error) {
	rows, err := db.sql.Query(`SELECT code, coins, max_uses, used_count, created_at FROM redeem_codes ORDER BY created_at DESC, code ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RedeemCode
	for rows.Next() {
		var c RedeemCode
		if err := rows.Scan(&c.Code, &c.Coins, &c.MaxUses, &c.UsedCount, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (db *DB) DeleteRedeemCode(code string) (bool, error) {
	tx, err := db.sql.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`DELETE FROM redeem_codes WHERE code = ?`, code)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if n == 0 {
		return false, nil
	}
	if _, err := tx.Exec(`DELETE FROM redeem_uses WHERE code = ?`, code); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
