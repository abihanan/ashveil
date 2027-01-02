package db

import (
	"database/sql"
	"errors"
	"time"
)

type Wallet struct {
	UserID string
	Coins  int64
}

// DailyResult adalah hasil klaim harian: hadiah, streak, dan saldo terbaru.
type DailyResult struct {
	Claimed bool
	Coins   int64
	Streak  int64
	Reward  int64
	Reset   bool
}

// WalletStore adalah semua operasi dompet koin pengguna dan kas bot (bot_pool).
type WalletStore interface {
	Wallet(userID string) (int64, error)
	AddCoins(userID string, amount int64) error
	DebitCoins(userID string, amount int64) error
	DailyClaim(userID, date string, base, bonus, maxBonusDays int64) (DailyResult, error)
	TransferCoins(from, to string, amount, tax int64) error
	Ledger(userID string, limit int) ([]LedgerEntry, error)
	AdjustPool(delta int64, source string) (int64, error)
	WithdrawCoins(userID string, amount int64) (int64, error)
	RecordTax(amount int64) error
	Bank(userID string) (int64, error)
	DepositBank(userID string, amount int64) (coins, bank int64, err error)
	WithdrawBank(userID string, amount int64) (coins, bank int64, err error)
	TopWallets(limit int) ([]Wallet, error)
	WalletRank(userID string) (rank, total int, err error)
	BotPool() (int64, error)
	AddBotPool(amount int64) error
	RobPenaltyToPool(attackerID string, penalty int64) (int64, error)
	MintCoins(userID string, amount int64, source string) error
	StakeToPool(userID string, stake, maxPayout int64, source string) error
	CreditFromPool(userID string, amount int64, source string) (int64, error)
	ClaimFreeGameReward(userID, date string, amount, cap int64) (int64, error)
	EconomyStats(dayStartMs, dayEndMs int64) (EconomyStats, error)
	ApplyWealthTax(userID, date string, threshold, percent int64) (taxed, newBalance int64, err error)
	AddCoinsWithCap(userID string, amount int64, exempt bool) (int64, bool, error)
	GetDailyJob(userID string) (jobID string, lastClaim int64, err error)
	SetDailyJob(userID, jobID string, nowMs int64) error
	ResetDailyJob(userID string) error
	IncrementJobProgress(userID, date, jobID string) error
	GetRobberyOffenseCount(userID string) (count int, lastAt int64, err error)
	RecordRobberyAttempt(robberID, victimID, groupJID string, success, caught, fine int64, nowMs int64) error
	GetBusinessMigrated(userID string) (bool, error)
	SetBusinessMigrated(userID string) error
	GetNetWorth(userID string) (netWorth int64, err error)
}

func (db *DB) Wallet(userID string) (int64, error) {
	var coins int64
	err := db.sql.QueryRow(`SELECT coins FROM wallets WHERE user_id = ?`, userID).Scan(&coins)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return coins, err
}

func (db *DB) AddCoins(userID string, amount int64) error {
	return db.MintCoins(userID, amount, "lain")
}

// DebitCoins mengurangi koin secara atomik; gagal kalau saldo kurang.
func (db *DB) DebitCoins(userID string, amount int64) error {
	if amount <= 0 {
		return ErrInvalidAmount
	}
	res, err := db.sql.Exec(`UPDATE wallets SET coins = coins - ? WHERE user_id = ? AND coins >= ?`, amount, userID, amount)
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
	return nil
}

func previousDate(date string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, -1).Format("2006-01-02")
}

// DailyClaim memberi koin sekali per tanggal (YYYY-MM-DD) dengan bonus streak
// beruntun: klaim di hari berikutnya menambah streak, bolos satu hari mereset.
func (db *DB) DailyClaim(userID, date string, base, bonus, maxBonusDays int64) (DailyResult, error) {
	if base <= 0 || bonus < 0 || maxBonusDays < 0 {
		return DailyResult{}, ErrInvalidAmount
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return DailyResult{}, err
	}
	defer tx.Rollback()

	var coins, streak int64
	var lastDaily string
	err = tx.QueryRow(`SELECT coins, last_daily, daily_streak FROM wallets WHERE user_id = ?`, userID).Scan(&coins, &lastDaily, &streak)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return DailyResult{}, err
	}
	if lastDaily == date {
		if streak < 1 {
			streak = 1
		}
		return DailyResult{Coins: coins, Streak: streak}, nil
	}
	newStreak := int64(1)
	reset := false
	if lastDaily != "" {
		if lastDaily == previousDate(date) {
			if streak < 1 {
				streak = 1
			}
			newStreak = streak + 1
		} else {
			reset = true
		}
	}
	steps := newStreak - 1
	if steps > maxBonusDays {
		steps = maxBonusDays
	}
	reward := base + bonus*steps
	coins += reward
	if _, err := tx.Exec(`INSERT INTO wallets (user_id, coins, last_daily, daily_streak) VALUES (?, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET coins = excluded.coins, last_daily = excluded.last_daily, daily_streak = excluded.daily_streak`,
		userID, coins, date, newStreak); err != nil {
		return DailyResult{}, err
	}
	if err := recordLedgerTx(tx, userID, "daily", reward, time.Now().UnixMilli()); err != nil {
		return DailyResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return DailyResult{}, err
	}
	return DailyResult{Claimed: true, Coins: coins, Streak: newStreak, Reward: reward, Reset: reset}, nil
}

// TransferCoins memindahkan koin secara atomik; gagal kalau saldo kurang.
// Bagian tax dari amount ditahan ke kas bot (pajak), penerima menerima sisanya.
func (db *DB) TransferCoins(from, to string, amount, tax int64) error {
	if amount <= 0 || tax < 0 || tax >= amount {
		return ErrInvalidAmount
	}
	if from == to {
		return errors.New("tidak bisa transfer ke diri sendiri")
	}
	received := amount - tax
	tx, err := db.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`UPDATE wallets SET coins = coins - ? WHERE user_id = ? AND coins >= ?`, amount, from, amount)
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
	if _, err := tx.Exec(`INSERT INTO wallets (user_id, coins, last_daily) VALUES (?, ?, '')
		ON CONFLICT(user_id) DO UPDATE SET coins = coins + excluded.coins`, to, received); err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	if err := recordLedgerTx(tx, from, "transfer", -amount, now); err != nil {
		return err
	}
	if err := recordLedgerTx(tx, to, "transfer_terima", received, now); err != nil {
		return err
	}
	if tax > 0 {
		if _, err := tx.Exec(`INSERT INTO bot_pool (id, coins) VALUES (1, ?)
			ON CONFLICT(id) DO UPDATE SET coins = coins + excluded.coins`, tax); err != nil {
			return err
		}
		if err := recordLedgerTx(tx, "", "pajak", tax, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (db *DB) TopWallets(limit int) ([]Wallet, error) {
	rows, err := db.sql.Query(`SELECT user_id, coins FROM wallets WHERE coins > 0 ORDER BY coins DESC, user_id ASC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Wallet
	for rows.Next() {
		var w Wallet
		if err := rows.Scan(&w.UserID, &w.Coins); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (db *DB) BotPool() (int64, error) {
	var coins int64
	err := db.sql.QueryRow(`SELECT coins FROM bot_pool WHERE id = 1`).Scan(&coins)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return coins, err
}

func (db *DB) AddBotPool(amount int64) error {
	if amount <= 0 {
		return ErrInvalidAmount
	}
	_, err := db.sql.Exec(`INSERT INTO bot_pool (id, coins) VALUES (1, ?)
		ON CONFLICT(id) DO UPDATE SET coins = coins + excluded.coins`, amount)
	return err
}

// RobPenaltyToPool memotong denda gagal rampok dari dompet pelaku dan
// memasukkannya ke kas bot (bot_pool) secara atomik.
func (db *DB) RobPenaltyToPool(attackerID string, penalty int64) (int64, error) {
	if penalty <= 0 {
		return 0, ErrInvalidAmount
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`UPDATE wallets SET coins = coins - ? WHERE user_id = ? AND coins >= ?`, penalty, attackerID, penalty)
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
		ON CONFLICT(id) DO UPDATE SET coins = coins + excluded.coins`, penalty); err != nil {
		return 0, err
	}
	if err := recordLedgerTx(tx, attackerID, "denda", -penalty, time.Now().UnixMilli()); err != nil {
		return 0, err
	}
	var balance int64
	if err := tx.QueryRow(`SELECT coins FROM wallets WHERE user_id = ?`, attackerID).Scan(&balance); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return balance, nil
}

// WalletRank mengembalikan peringkat koin (1 = terbanyak) dan jumlah dompet.
func (db *DB) WalletRank(userID string) (rank, total int, err error) {
	var coins int64
	if err = db.sql.QueryRow(`SELECT COALESCE((SELECT coins FROM wallets WHERE user_id = ?), 0)`, userID).Scan(&coins); err != nil {
		return 0, 0, err
	}
	var higher int
	if err = db.sql.QueryRow(`SELECT COUNT(*) FROM wallets WHERE coins > ?`, coins).Scan(&higher); err != nil {
		return 0, 0, err
	}
	if err = db.sql.QueryRow(`SELECT COUNT(*) FROM wallets`).Scan(&total); err != nil {
		return 0, 0, err
	}
	return higher + 1, total, nil
}

// ApplyWealthTax memotong pajak kekayaan harian (sekali per tanggal WIB)
// sebesar percent% dari kelebihan saldo di atas threshold dan memasukkannya ke kas bot.
func (db *DB) ApplyWealthTax(userID, date string, threshold, percent int64) (taxed, newBalance int64, err error) {
	if threshold <= 0 || percent <= 0 {
		return 0, 0, ErrInvalidAmount
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()

	var coins int64
	var lastTax string
	err = tx.QueryRow(`SELECT coins, last_wealth_tax FROM wallets WHERE user_id = ?`, userID).Scan(&coins, &lastTax)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, err
	}
	if coins <= threshold || lastTax == date {
		return 0, coins, nil
	}

	excess := coins - threshold
	taxed = excess * percent / 100
	if taxed < 1 {
		taxed = 1
	}
	newBalance = coins - taxed

	if _, err := tx.Exec(`UPDATE wallets SET coins = ?, last_wealth_tax = ? WHERE user_id = ?`, newBalance, date, userID); err != nil {
		return 0, 0, err
	}
	if _, err := tx.Exec(`INSERT INTO bot_pool (id, coins) VALUES (1, ?)
		ON CONFLICT(id) DO UPDATE SET coins = coins + excluded.coins`, taxed); err != nil {
		return 0, 0, err
	}
	if err := recordLedgerTx(tx, userID, "pajak_kaya", -taxed, time.Now().UnixMilli()); err != nil {
		return 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return taxed, newBalance, nil
}

const balanceCap int64 = 1_000_000

// AddCoinsWithCap menambah saldo dengan cap 1 juta pada wallet.coins.
// Exempt=true skip cap check (owner gift/faucer).
// Returns: newBalance, wasCapped (true if coins truncated).
func (db *DB) AddCoinsWithCap(userID string, amount int64, exempt bool) (int64, bool, error) {
	if amount <= 0 {
		return 0, false, ErrInvalidAmount
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()

	var current int64
	err = tx.QueryRow(`SELECT coins FROM wallets WHERE user_id = ?`, userID).Scan(&current)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}
	if err == sql.ErrNoRows {
		current = 0
	}

	if !exempt && current >= balanceCap {
		return current, false, nil
	}

	newBalance := current + amount
	capped := false
	if !exempt && newBalance > balanceCap {
		newBalance = balanceCap
		capped = true
	}

	if _, err := tx.Exec(`INSERT INTO wallets (user_id, coins, last_daily) VALUES (?, ?, '')
		ON CONFLICT(user_id) DO UPDATE SET coins = excluded.coins`, userID, newBalance); err != nil {
		return 0, false, err
	}
	if err := recordLedgerTx(tx, userID, "tambahan", amount, time.Now().UnixMilli()); err != nil {
		return 0, false, err
	}
	if err := tx.Commit(); err != nil {
		return 0, false, err
	}
	return newBalance, capped, nil
}

// GetDailyJob membaca daily_job dan last_claim dari wallets.
func (db *DB) GetDailyJob(userID string) (jobID string, lastClaim int64, err error) {
	var lastClaimInt int64
	err = db.sql.QueryRow(`SELECT daily_job, daily_job_last_claim FROM wallets WHERE user_id = ?`, userID).Scan(&jobID, &lastClaimInt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, nil
	}
	return jobID, lastClaimInt, err
}

// SetDailyJob mengatur daily_job dan timestamp claim.
func (db *DB) SetDailyJob(userID, jobID string, nowMs int64) error {
	_, err := db.sql.Exec(`UPDATE wallets SET daily_job = ?, daily_job_last_claim = ? WHERE user_id = ?`, jobID, nowMs, userID)
	return err
}

// ResetDailyJob menghapus daily_job current.
func (db *DB) ResetDailyJob(userID string) error {
	_, err := db.sql.Exec(`UPDATE wallets SET daily_job = '', daily_job_last_claim = 0 WHERE user_id = ?`, userID)
	return err
}

// GetJobProgress reads current progress for a job on a specific date.
func (db *DB) GetJobProgress(userID, date, jobID string) (int, error) {
	var progress int
	err := db.sql.QueryRow(`SELECT progress FROM daily_jobs WHERE user_id = ? AND date = ? AND job_id = ?`,
		userID, date, jobID).Scan(&progress)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return progress, err
}

// SetJobProgress sets progress for a job on a specific date (upsert).
func (db *DB) SetJobProgress(userID, date, jobID string, progress int) error {
	_, err := db.sql.Exec(`INSERT INTO daily_jobs (user_id, date, job_id, progress, target, completed, claimed)
		VALUES (?, ?, ?, ?, 0, 0, 0)
		ON CONFLICT(user_id, date, job_id) DO UPDATE SET progress = excluded.progress`,
		userID, date, jobID, progress)
	return err
}

// IncrementJobProgress increments progress by 1, creates row if not exists.
func (db *DB) IncrementJobProgress(userID, date, jobID string) error {
	_, err := db.sql.Exec(`INSERT INTO daily_jobs (user_id, date, job_id, progress, target, completed, claimed)
		VALUES (?, ?, ?, 1, 0, 0, 0)
		ON CONFLICT(user_id, date, job_id) DO UPDATE SET progress = progress + 1`,
		userID, date, jobID)
	return err
}

// GetRobberyOffenseCount membaca count dan last_at dari robbery_offenses.
func (db *DB) GetRobberyOffenseCount(userID string) (count int, lastAt int64, err error) {
	err = db.sql.QueryRow(`SELECT count, last_robbery_at FROM robbery_offenses WHERE user_id = ?`, userID).Scan(&count, &lastAt)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, err
	}
	err = db.sql.QueryRow(`SELECT robbery_count, last_robbery_at FROM wallets WHERE user_id = ?`, userID).Scan(&count, &lastAt)
	return count, lastAt, err
}

// RecordRobberyAttempt mencatat attempt dan update offence count.
func (db *DB) RecordRobberyAttempt(robberID, victimID, groupJID string, success, caught, fine int64, nowMs int64) error {
	tx, err := db.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`INSERT INTO robbery_attempts (robber_id, victim_id, group_jid, success, caught, fine_paid, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, robberID, victimID, groupJID, success, caught, fine, nowMs); err != nil {
		return err
	}

	// Update wallet offense counters
	_, err = tx.Exec(`UPDATE wallets SET robbery_count = robbery_count + 1, last_robbery_at = ? WHERE user_id = ?`, nowMs, robberID)
	if err != nil {
		return err
	}

	// Update or insert offense record
	_, err = tx.Exec(`INSERT INTO robbery_offenses (user_id, count, last_robbery_at, created_at)
		VALUES (?, 1, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET count = count + 1, last_robbery_at = ?`, robberID, nowMs, nowMs, nowMs)
	if err != nil {
		return err
	}

	return tx.Commit()
}

// GetBusinessMigrated cek flag business_migrated.
func (db *DB) GetBusinessMigrated(userID string) (bool, error) {
	var v int
	err := db.sql.QueryRow(`SELECT business_migrated FROM wallets WHERE user_id = ?`, userID).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return v == 1, nil
}

// SetBusinessMigrated set flag business_migrated.
func (db *DB) SetBusinessMigrated(userID string) error {
	_, err := db.sql.Exec(`UPDATE wallets SET business_migrated = 1 WHERE user_id = ?`, userID)
	return err
}

// GetNetWorth menghitung net_worth = wallet + bank + business_assets.
// business_assets = sum(units * base_price dari user_businesses).
func (db *DB) GetNetWorth(userID string) (netWorth int64, err error) {
	var wallet, bank int64
	err = db.sql.QueryRow(`SELECT coins, bank FROM wallets WHERE user_id = ?`, userID).Scan(&wallet, &bank)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}

	// business_assets dari market (assumed same as base price)
	var bizSum int64
	err = db.sql.QueryRow(`SELECT COALESCE(SUM(units * ?), 0) FROM user_businesses WHERE user_id = ?`, 1000, userID).Scan(&bizSum)
	if err != nil {
		return 0, err
	}

	return wallet + bank + bizSum, nil
}
