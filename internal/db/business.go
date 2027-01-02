package db

import (
	"database/sql"
	"errors"
)

var ErrBusinessMaxed = errors.New("jumlah unit usaha sudah maksimal")

type UserBusiness struct {
	UserID        string
	Code          string
	Units         int
	LastClaimedAt int64
}

type BusinessClaim struct {
	Code   string
	Units  int
	Hours  int64
	Earned int64
}

// BusinessStore adalah operasi kepemilikan dan panen usaha pengguna.
type BusinessStore interface {
	GetBusinesses(userID string) ([]UserBusiness, error)
	BuyBusiness(userID, code string, price int64, maxUnits int, nowMs int64) (units int, newBalance int64, err error)
	ClaimBusinesses(userID string, nowMs int64, incomePerHour map[string]int64, maxHours int64) (totalEarned, newBalance int64, details []BusinessClaim, err error)
}

func (db *DB) GetBusinesses(userID string) ([]UserBusiness, error) {
	rows, err := db.sql.Query(`SELECT user_id, biz_code, units, last_claimed_at FROM user_businesses WHERE user_id = ? ORDER BY biz_code ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UserBusiness
	for rows.Next() {
		var b UserBusiness
		if err := rows.Scan(&b.UserID, &b.Code, &b.Units, &b.LastClaimedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (db *DB) BuyBusiness(userID, code string, price int64, maxUnits int, nowMs int64) (units int, newBalance int64, err error) {
	if price <= 0 || maxUnits <= 0 {
		return 0, 0, ErrInvalidAmount
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()

	var curUnits int
	err = tx.QueryRow(`SELECT units FROM user_businesses WHERE user_id = ? AND biz_code = ?`, userID, code).Scan(&curUnits)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, 0, err
	}
	if curUnits >= maxUnits {
		return curUnits, 0, ErrBusinessMaxed
	}

	res, err := tx.Exec(`UPDATE wallets SET coins = coins - ? WHERE user_id = ? AND coins >= ?`, price, userID, price)
	if err != nil {
		return 0, 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, 0, err
	}
	if n == 0 {
		return 0, 0, ErrInsufficient
	}

	units = curUnits + 1
	if curUnits == 0 {
		if _, err := tx.Exec(`INSERT INTO user_businesses (user_id, biz_code, units, last_claimed_at) VALUES (?, ?, 1, ?)`, userID, code, nowMs); err != nil {
			return 0, 0, err
		}
	} else {
		if _, err := tx.Exec(`UPDATE user_businesses SET units = units + 1 WHERE user_id = ? AND biz_code = ?`, userID, code); err != nil {
			return 0, 0, err
		}
	}
	if err := recordLedgerTx(tx, userID, "beli_usaha", -price, nowMs); err != nil {
		return 0, 0, err
	}
	if err := tx.QueryRow(`SELECT coins FROM wallets WHERE user_id = ?`, userID).Scan(&newBalance); err != nil {
		return 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return units, newBalance, nil
}

const hourMs int64 = 3600 * 1000

func (db *DB) ClaimBusinesses(userID string, nowMs int64, incomePerHour map[string]int64, maxHours int64) (totalEarned, newBalance int64, details []BusinessClaim, err error) {
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, 0, nil, err
	}
	defer tx.Rollback()

	rows, err := tx.Query(`SELECT biz_code, units, last_claimed_at FROM user_businesses WHERE user_id = ? ORDER BY biz_code ASC`, userID)
	if err != nil {
		return 0, 0, nil, err
	}
	var list []UserBusiness
	for rows.Next() {
		var b UserBusiness
		if err := rows.Scan(&b.Code, &b.Units, &b.LastClaimedAt); err != nil {
			rows.Close()
			return 0, 0, nil, err
		}
		list = append(list, b)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, 0, nil, err
	}
	rows.Close()

	for _, b := range list {
		rate := incomePerHour[b.Code]
		if rate <= 0 || b.Units <= 0 || nowMs <= b.LastClaimedAt {
			continue
		}
		hours := (nowMs - b.LastClaimedAt) / hourMs
		if hours <= 0 {
			continue
		}
		capped := hours
		if maxHours > 0 && capped > maxHours {
			capped = maxHours
		}
		earned := capped * rate * int64(b.Units)
		if earned <= 0 {
			continue
		}
		nextClaim := b.LastClaimedAt + hours*hourMs
		if _, err := tx.Exec(`UPDATE user_businesses SET last_claimed_at = ? WHERE user_id = ? AND biz_code = ?`, nextClaim, userID, b.Code); err != nil {
			return 0, 0, nil, err
		}
		totalEarned += earned
		details = append(details, BusinessClaim{Code: b.Code, Units: b.Units, Hours: capped, Earned: earned})
	}

	if totalEarned > 0 {
		if _, err := tx.Exec(`INSERT INTO wallets (user_id, coins, last_daily) VALUES (?, ?, '')
			ON CONFLICT(user_id) DO UPDATE SET coins = coins + excluded.coins`, userID, totalEarned); err != nil {
			return 0, 0, nil, err
		}
		if err := recordLedgerTx(tx, userID, "usaha", totalEarned, nowMs); err != nil {
			return 0, 0, nil, err
		}
	}
	if err := tx.QueryRow(`SELECT COALESCE((SELECT coins FROM wallets WHERE user_id = ?), 0)`, userID).Scan(&newBalance); err != nil {
		return 0, 0, nil, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, nil, err
	}
	return totalEarned, newBalance, details, nil
}
