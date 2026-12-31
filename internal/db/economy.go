package db

import (
	"database/sql"
	"errors"
	"sort"
	"time"
)

type EconomySource struct {
	Source string
	Amount int64
}

// EconomyStats adalah ringkasan uang beredar dan arus koin satu hari.
type EconomyStats struct {
	WalletTotal int64
	PoolTotal   int64
	Minted      int64
	Withdrawn   int64
	Released    int64
	TopSources  []EconomySource
}

func recordLedgerTx(tx *sql.Tx, userID, source string, amount, now int64) error {
	if amount == 0 {
		return nil
	}
	if source == "" {
		source = "lain"
	}
	_, err := tx.Exec(`INSERT INTO economy_ledger (user_id, source, amount, created_at) VALUES (?, ?, ?, ?)`,
		userID, source, amount, now)
	return err
}

func isFaucetSource(source string) bool {
	switch source {
	case "daily", "misi", "game_gratis", "redeem", "addkoin", "lain":
		return true
	}
	return false
}

// MintCoins mencetak koin baru ke dompet pengguna dan mencatatnya di ledger.
func (db *DB) MintCoins(userID string, amount int64, source string) error {
	if amount <= 0 {
		return ErrInvalidAmount
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO wallets (user_id, coins, last_daily) VALUES (?, ?, '')
		ON CONFLICT(user_id) DO UPDATE SET coins = coins + excluded.coins`, userID, amount); err != nil {
		return err
	}
	if err := recordLedgerTx(tx, userID, source, amount, time.Now().UnixMilli()); err != nil {
		return err
	}
	return tx.Commit()
}

// StakeToPool memindahkan taruhan dari dompet ke kas bot secara atomik. Kalau
// maxPayout > 0, transaksi ditolak bila kas bot setelah menerima taruhan belum
// cukup untuk membayar hadiah maksimum.
func (db *DB) StakeToPool(userID string, stake, maxPayout int64, source string) error {
	if stake <= 0 {
		return ErrInvalidAmount
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`UPDATE wallets SET coins = coins - ? WHERE user_id = ? AND coins >= ?`, stake, userID, stake)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrInsufficient
	}

	var pool int64
	if err := tx.QueryRow(`SELECT COALESCE((SELECT coins FROM bot_pool WHERE id = 1), 0)`).Scan(&pool); err != nil {
		return err
	}
	if maxPayout > 0 && pool+stake < maxPayout {
		return ErrPoolInsufficient
	}
	if _, err := tx.Exec(`INSERT INTO bot_pool (id, coins) VALUES (1, ?)
		ON CONFLICT(id) DO UPDATE SET coins = coins + excluded.coins`, stake); err != nil {
		return err
	}
	if err := recordLedgerTx(tx, userID, source, -stake, time.Now().UnixMilli()); err != nil {
		return err
	}
	return tx.Commit()
}

// CreditFromPool membayar koin dari kas bot ke dompet pengguna. Kalau kas
// kurang, yang dikreditkan hanya sebesar isi kas (tidak mencetak koin baru).
func (db *DB) CreditFromPool(userID string, amount int64, source string) (int64, error) {
	if amount <= 0 {
		return 0, ErrInvalidAmount
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var pool int64
	if err := tx.QueryRow(`SELECT COALESCE((SELECT coins FROM bot_pool WHERE id = 1), 0)`).Scan(&pool); err != nil {
		return 0, err
	}
	granted := amount
	if granted > pool {
		granted = pool
	}
	if granted <= 0 {
		return 0, nil
	}
	if _, err := tx.Exec(`UPDATE bot_pool SET coins = coins - ? WHERE id = 1`, granted); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`INSERT INTO wallets (user_id, coins, last_daily) VALUES (?, ?, '')
		ON CONFLICT(user_id) DO UPDATE SET coins = coins + excluded.coins`, userID, granted); err != nil {
		return 0, err
	}
	if err := recordLedgerTx(tx, userID, source, granted, time.Now().UnixMilli()); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return granted, nil
}

// ClaimFreeGameReward memberi hadiah game gratis sampai batas harian per pengguna.
func (db *DB) ClaimFreeGameReward(userID, date string, amount, cap int64) (int64, error) {
	if amount <= 0 || cap <= 0 {
		return 0, nil
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var earned int64
	err = tx.QueryRow(`SELECT earned FROM game_reward_caps WHERE user_id = ? AND date = ?`, userID, date).Scan(&earned)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if earned >= cap {
		return 0, nil
	}
	grant := amount
	if earned+grant > cap {
		grant = cap - earned
	}
	if grant <= 0 {
		return 0, nil
	}
	if _, err := tx.Exec(`INSERT INTO game_reward_caps (user_id, date, earned) VALUES (?, ?, ?)
		ON CONFLICT(user_id, date) DO UPDATE SET earned = earned + excluded.earned`, userID, date, grant); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`INSERT INTO wallets (user_id, coins, last_daily) VALUES (?, ?, '')
		ON CONFLICT(user_id) DO UPDATE SET coins = coins + excluded.coins`, userID, grant); err != nil {
		return 0, err
	}
	if err := recordLedgerTx(tx, userID, "game_gratis", grant, time.Now().UnixMilli()); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return grant, nil
}

// EconomyStats merangkum total koin, kas bot, dan arus ledger pada rentang waktu.
func (db *DB) EconomyStats(dayStartMs, dayEndMs int64) (EconomyStats, error) {
	var s EconomyStats
	if err := db.sql.QueryRow(`SELECT COALESCE(SUM(coins), 0) FROM wallets`).Scan(&s.WalletTotal); err != nil {
		return s, err
	}
	if err := db.sql.QueryRow(`SELECT COALESCE((SELECT coins FROM bot_pool WHERE id = 1), 0)`).Scan(&s.PoolTotal); err != nil {
		return s, err
	}
	rows, err := db.sql.Query(`SELECT source,
		COALESCE(SUM(CASE WHEN amount > 0 THEN amount ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN amount < 0 THEN -amount ELSE 0 END), 0)
		FROM economy_ledger
		WHERE created_at >= ? AND created_at < ? GROUP BY source`, dayStartMs, dayEndMs)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var source string
		var credit, debit int64
		if err := rows.Scan(&source, &credit, &debit); err != nil {
			return s, err
		}
		if credit > 0 {
			if isFaucetSource(source) {
				s.Minted += credit
				s.TopSources = append(s.TopSources, EconomySource{Source: source, Amount: credit})
			} else {
				s.Released += credit
			}
		}
		s.Withdrawn += debit
	}
	if err := rows.Err(); err != nil {
		return s, err
	}
	sort.Slice(s.TopSources, func(i, j int) bool {
		if s.TopSources[i].Amount == s.TopSources[j].Amount {
			return s.TopSources[i].Source < s.TopSources[j].Source
		}
		return s.TopSources[i].Amount > s.TopSources[j].Amount
	})
	return s, nil
}
