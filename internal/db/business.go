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
	Revenue       int64 // penghasilan per unit per jam
	Maintenance   int64 // biaya maintenance per unit per jam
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
	UpgradeBusiness(userID, code string, upgradeCost int64, maxLevel int, nowMs int64) (newLevel, newBalance int64, err error)
	CollectRevenue(userID, code string, nowMs int64) (revenue, maintenance int64, newBalance int64, err error)
	RunRiskEvent(userID string, disasterRate float64, nowMs int64) (damage int64, updatedBusinesses []UserBusiness, err error)
	InitializeBusinessMetrics(userID, code string, revenue, maintenance int64) error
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

// UpgradeBusiness upgrades a business level, deducts cost atomically.
func (db *DB) UpgradeBusiness(userID, code string, upgradeCost int64, maxLevel int, nowMs int64) (newLevel, newBalance int64, err error) {
	if upgradeCost <= 0 || maxLevel <= 0 {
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
	if curUnits >= maxLevel {
		return int64(curUnits), 0, ErrBusinessMaxed
	}

	res, err := tx.Exec(`UPDATE wallets SET coins = coins - ? WHERE user_id = ? AND coins >= ?`, upgradeCost, userID, upgradeCost)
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

	newLevel = int64(curUnits + 1)
	if _, err := tx.Exec(`UPDATE user_businesses SET units = ? WHERE user_id = ? AND biz_code = ?`, newLevel, userID, code); err != nil {
		return 0, 0, err
	}
	if err := recordLedgerTx(tx, userID, "upgrade_usaha", -upgradeCost, nowMs); err != nil {
		return 0, 0, err
	}
	if err := tx.QueryRow(`SELECT coins FROM wallets WHERE user_id = ?`, userID).Scan(&newBalance); err != nil {
		return 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return newLevel, newBalance, nil
}

// CollectRevenue collects revenue minus maintenance for one business.
func (db *DB) CollectRevenue(userID, code string, nowMs int64) (revenue, maintenance int64, newBalance int64, err error) {
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, 0, 0, err
	}
	defer tx.Rollback()

	var units int
	var lastClaim int64
	var revPerUnit, maintPerUnit int64
	err = tx.QueryRow(`SELECT units, last_claimed_at, revenue, maintenance FROM user_businesses WHERE user_id = ? AND biz_code = ?`, userID, code).Scan(&units, &lastClaim, &revPerUnit, &maintPerUnit)
	if err != nil {
		return 0, 0, 0, err
	}

	hours := (nowMs - lastClaim) / hourMs
	if hours <= 0 {
		return 0, 0, 0, nil
	}

	revenue = hours * revPerUnit * int64(units)
	maintenance = hours * maintPerUnit * int64(units)
	net := revenue - maintenance

	if _, err := tx.Exec(`UPDATE user_businesses SET last_claimed_at = ? WHERE user_id = ? AND biz_code = ?`, nowMs, userID, code); err != nil {
		return 0, 0, 0, err
	}
	if net > 0 {
		if _, err := tx.Exec(`UPDATE wallets SET coins = coins + ? WHERE user_id = ?`, net, userID); err != nil {
			return 0, 0, 0, err
		}
		if err := recordLedgerTx(tx, userID, "usaha", net, nowMs); err != nil {
			return 0, 0, 0, err
		}
	} else if net < 0 {
		res, err := tx.Exec(`UPDATE wallets SET coins = coins - ? WHERE user_id = ? AND coins >= ?`, -net, userID, -net)
		if err != nil {
			return 0, 0, 0, err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			// insufficient funds to cover maintenance, business shuts down
			if _, err := tx.Exec(`DELETE FROM user_businesses WHERE user_id = ? AND biz_code = ?`, userID, code); err != nil {
				return 0, 0, 0, err
			}
		}
	}
	if err := tx.QueryRow(`SELECT coins FROM wallets WHERE user_id = ?`, userID).Scan(&newBalance); err != nil {
		return 0, 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, 0, err
	}
	return revenue, maintenance, newBalance, nil
}

// RunRiskEvent triggers a random disaster on user's businesses.
// disasterRate is probability (0.0-1.0) of a risk event happening.
func (db *DB) RunRiskEvent(userID string, disasterRate float64, nowMs int64) (damage int64, updatedBusinesses []UserBusiness, err error) {
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, nil, err
	}
	defer tx.Rollback()

	rows, err := tx.Query(`SELECT biz_code, units, revenue, maintenance FROM user_businesses WHERE user_id = ?`, userID)
	if err != nil {
		return 0, nil, err
	}
	var businesses []UserBusiness
	for rows.Next() {
		var b UserBusiness
		if err := rows.Scan(&b.Code, &b.Units, &b.Revenue, &b.Maintenance); err != nil {
			rows.Close()
			return 0, nil, err
		}
		businesses = append(businesses, b)
	}
	rows.Close()

	// ponytail: simplified random - use timestamp as seed source
	seed := nowMs % 1000
	if seed < int64(disasterRate*1000) {
		// disaster hits one random business
		if len(businesses) > 0 {
			idx := seed % int64(len(businesses))
			victim := businesses[idx]
			damage = int64(victim.Units) * victim.Revenue * 10 // 10 hours worth of revenue
			if _, err := tx.Exec(`DELETE FROM user_businesses WHERE user_id = ? AND biz_code = ?`, userID, victim.Code); err != nil {
				return 0, nil, err
			}
			businesses = append(businesses[:idx], businesses[idx+1:]...)
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, nil, err
	}
	return damage, businesses, nil
}

// InitializeBusinessMetrics sets revenue and maintenance for a business type.
func (db *DB) InitializeBusinessMetrics(userID, code string, revenue, maintenance int64) error {
	_, err := db.sql.Exec(`UPDATE user_businesses SET revenue = ?, maintenance = ? WHERE user_id = ? AND biz_code = ?`, revenue, maintenance, userID, code)
	return err
}
