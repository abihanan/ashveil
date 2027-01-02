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
	BankTotal   int64
	PoolTotal   int64
	Minted      int64
	Withdrawn   int64
	Released    int64
	TaxTotal    int64
	TopSources  []EconomySource
}

// LedgerEntry adalah satu baris mutasi koin pengguna.
type LedgerEntry struct {
	Source    string
	Amount    int64
	CreatedAt int64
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
	case "daily", "misi", "game_gratis", "redeem", "addkoin", "lain", "kasbot_tambah":
		return true
	}
	return false
}

// isInternalSource adalah mutasi pindah koin antar dompet/bank yang tidak
// mengubah total uang beredar, jadi tidak dihitung sebagai cetak/tarik.
func isInternalSource(source string) bool {
	switch source {
	case "bank_setor", "bank_tarik", "transfer", "transfer_terima", "pajak":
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
	if err := db.sql.QueryRow(`SELECT COALESCE(SUM(coins), 0), COALESCE(SUM(bank), 0) FROM wallets`).Scan(&s.WalletTotal, &s.BankTotal); err != nil {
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
		if source == "pajak" {
			s.TaxTotal += credit
			continue
		}
		if isInternalSource(source) {
			continue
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

// Ledger mengembalikan mutasi koin terakhir milik pengguna, terbaru dulu.
func (db *DB) Ledger(userID string, limit int) ([]LedgerEntry, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := db.sql.Query(`SELECT source, amount, created_at FROM economy_ledger
		WHERE user_id = ? ORDER BY id DESC LIMIT ?`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LedgerEntry
	for rows.Next() {
		var e LedgerEntry
		if err := rows.Scan(&e.Source, &e.Amount, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// AdjustPool mengubah kas bot sebesar delta (positif menambah, negatif
// mengurangi) dan mencatatnya di ledger atas nama kas bot (user kosong).
// Ditolak kalau kas jadi minus.
func (db *DB) AdjustPool(delta int64, source string) (int64, error) {
	if delta == 0 {
		return db.BotPool()
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if delta > 0 {
		if _, err := tx.Exec(`INSERT INTO bot_pool (id, coins) VALUES (1, ?)
			ON CONFLICT(id) DO UPDATE SET coins = coins + excluded.coins`, delta); err != nil {
			return 0, err
		}
	} else {
		res, err := tx.Exec(`UPDATE bot_pool SET coins = coins + ? WHERE id = 1 AND coins >= ?`, delta, -delta)
		if err != nil {
			return 0, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, err
		}
		if n == 0 {
			return 0, ErrPoolInsufficient
		}
	}
	if err := recordLedgerTx(tx, "", source, delta, time.Now().UnixMilli()); err != nil {
		return 0, err
	}
	var pool int64
	if err := tx.QueryRow(`SELECT COALESCE((SELECT coins FROM bot_pool WHERE id = 1), 0)`).Scan(&pool); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return pool, nil
}

// WithdrawCoins menarik koin dari dompet pengguna (aksi owner), tercatat di
// ledger sebagai owner_tarik. Gagal kalau saldo kurang.
func (db *DB) WithdrawCoins(userID string, amount int64) (int64, error) {
	if amount <= 0 {
		return 0, ErrInvalidAmount
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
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
	if err := recordLedgerTx(tx, userID, "owner_tarik", -amount, time.Now().UnixMilli()); err != nil {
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

// RecordTax mencatat pajak yang tertahan di kas bot (koinnya tidak pernah
// meninggalkan kas, jadi hanya ledger yang ditulis).
func (db *DB) RecordTax(amount int64) error {
	if amount <= 0 {
		return nil
	}
	_, err := db.sql.Exec(`INSERT INTO economy_ledger (user_id, source, amount, created_at) VALUES ('', 'pajak', ?, ?)`,
		amount, time.Now().UnixMilli())
	return err
}

// Bank mengembalikan saldo tabungan bank pengguna.
func (db *DB) Bank(userID string) (int64, error) {
	var bank int64
	err := db.sql.QueryRow(`SELECT COALESCE((SELECT bank FROM wallets WHERE user_id = ?), 0)`, userID).Scan(&bank)
	return bank, err
}

// DepositBank memindahkan koin dari dompet ke tabungan secara atomik.
func (db *DB) DepositBank(userID string, amount int64) (coins, bank int64, err error) {
	if amount <= 0 {
		return 0, 0, ErrInvalidAmount
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE wallets SET coins = coins - ?, bank = bank + ? WHERE user_id = ? AND coins >= ?`,
		amount, amount, userID, amount)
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
	if err := recordLedgerTx(tx, userID, "bank_setor", -amount, time.Now().UnixMilli()); err != nil {
		return 0, 0, err
	}
	if err := tx.QueryRow(`SELECT coins, bank FROM wallets WHERE user_id = ?`, userID).Scan(&coins, &bank); err != nil {
		return 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return coins, bank, nil
}

// WithdrawBank memindahkan koin dari tabungan ke dompet secara atomik.
func (db *DB) WithdrawBank(userID string, amount int64) (coins, bank int64, err error) {
	if amount <= 0 {
		return 0, 0, ErrInvalidAmount
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE wallets SET coins = coins + ?, bank = bank - ? WHERE user_id = ? AND bank >= ?`,
		amount, amount, userID, amount)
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
	if err := recordLedgerTx(tx, userID, "bank_tarik", amount, time.Now().UnixMilli()); err != nil {
		return 0, 0, err
	}
	if err := tx.QueryRow(`SELECT coins, bank FROM wallets WHERE user_id = ?`, userID).Scan(&coins, &bank); err != nil {
		return 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return coins, bank, nil
}
