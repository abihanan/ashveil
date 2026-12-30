// Package db menyimpan data bot (pengingat, AFK, media, ekonomi, dll.) di SQLite.
package db

import (
	"database/sql"
	"errors"
	"path/filepath"

	_ "modernc.org/sqlite"
)

var (
	ErrInsufficient      = errors.New("saldo tidak cukup")
	ErrInvalidAmount     = errors.New("jumlah harus positif")
	ErrRedeemNotFound    = errors.New("kode redeem tidak ditemukan")
	ErrRedeemExhausted   = errors.New("kode redeem sudah habis")
	ErrRedeemAlreadyUsed = errors.New("kode redeem sudah dipakai pengguna ini")
	ErrPoolInsufficient  = errors.New("kas pinjaman bot tidak mencukupi")
	ErrLoanActive        = errors.New("masih ada pinjaman aktif")
	ErrLoanNotFound      = errors.New("tidak ada pinjaman aktif")
	ErrInvestActive      = errors.New("masih ada investasi aktif")
	ErrInvestNotFound    = errors.New("tidak ada investasi aktif")
	ErrInsufficientAsset = errors.New("jumlah aset tidak mencukupi")
	ErrItemOwned         = errors.New("item sudah dimiliki")
)

type DB struct {
	sql *sql.DB
}

type Reminder struct {
	ID      int64
	JID     string
	FireAt  int64
	Message string
}

type AFK struct {
	UserID string
	Since  int64
	Reason string
}

type Media struct {
	Name string
	Kind string
	Path string
}

type Wallet struct {
	UserID string
	Coins  int64
}

type UserStats struct {
	UserID   string
	GameWin  int64
	GameLoss int64
	BetWin   int64
	BetLoss  int64
}

type AIProfile struct {
	UserID      string
	Nickname    string
	Preferences string
	Notes       string
	UpdatedAt   int64
}

type RedeemCode struct {
	Code      string
	Coins     int64
	MaxUses   int
	UsedCount int
	CreatedAt int64
}

type Loan struct {
	UserID         string
	Principal      int64
	TotalDue       int64
	Paid           int64
	BorrowedAt     int64
	DueAt          int64
	PenaltyDays    int
	LastRemindedAt int64
	ChatJID        string
}

type Investment struct {
	UserID    string
	Principal int64
	Profit    int64
	CreatedAt int64
	MatureAt  int64
}

type Holding struct {
	UserID    string
	Asset     string
	Units     int64
	CostBasis int64
}

type MissionProgress struct {
	Mission  string
	Progress int
	Claimed  bool
}

type MissionReward struct {
	Target int
	Reward int64
}

const schema = `
CREATE TABLE IF NOT EXISTS reminders (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	jid TEXT NOT NULL,
	fire_at INTEGER NOT NULL,
	message TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS afk (
	user_id TEXT PRIMARY KEY,
	since INTEGER NOT NULL,
	reason TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS media (
	name TEXT PRIMARY KEY,
	kind TEXT NOT NULL,
	path TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS group_settings (
	jid TEXT NOT NULL,
	category TEXT NOT NULL,
	enabled INTEGER NOT NULL,
	PRIMARY KEY (jid, category)
);
CREATE TABLE IF NOT EXISTS settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS wallets (
	user_id TEXT PRIMARY KEY,
	coins INTEGER NOT NULL DEFAULT 0,
	last_daily TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS user_stats (
	user_id TEXT PRIMARY KEY,
	game_win INTEGER NOT NULL DEFAULT 0,
	game_loss INTEGER NOT NULL DEFAULT 0,
	bet_win INTEGER NOT NULL DEFAULT 0,
	bet_loss INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS ai_profiles (
	user_id TEXT PRIMARY KEY,
	nickname TEXT NOT NULL DEFAULT '',
	preferences TEXT NOT NULL DEFAULT '',
	notes TEXT NOT NULL DEFAULT '',
	updated_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS redeem_codes (
	code TEXT PRIMARY KEY,
	coins INTEGER NOT NULL,
	max_uses INTEGER NOT NULL,
	used_count INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS redeem_uses (
	code TEXT NOT NULL,
	user_id TEXT NOT NULL,
	used_at INTEGER NOT NULL,
	PRIMARY KEY (code, user_id)
);
CREATE TABLE IF NOT EXISTS bot_pool (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	coins INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS loans (
	user_id TEXT PRIMARY KEY,
	principal INTEGER NOT NULL,
	total_due INTEGER NOT NULL,
	paid INTEGER NOT NULL DEFAULT 0,
	borrowed_at INTEGER NOT NULL,
	due_at INTEGER NOT NULL,
	penalty_days INTEGER NOT NULL DEFAULT 0,
	last_reminded_at INTEGER NOT NULL DEFAULT 0,
	chat_jid TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS investments (
	user_id TEXT PRIMARY KEY,
	principal INTEGER NOT NULL,
	profit INTEGER NOT NULL,
	created_at INTEGER NOT NULL,
	mature_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS market_holdings (
	user_id TEXT NOT NULL,
	asset TEXT NOT NULL,
	units INTEGER NOT NULL DEFAULT 0,
	cost_basis INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (user_id, asset)
);
CREATE TABLE IF NOT EXISTS daily_missions (
	user_id TEXT NOT NULL,
	date TEXT NOT NULL,
	mission TEXT NOT NULL,
	progress INTEGER NOT NULL DEFAULT 0,
	claimed INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (user_id, date, mission)
);
CREATE TABLE IF NOT EXISTS user_items (
	user_id TEXT NOT NULL,
	item TEXT NOT NULL,
	expires_at INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (user_id, item)
);
CREATE TABLE IF NOT EXISTS suggestions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id TEXT NOT NULL,
	display_name TEXT NOT NULL DEFAULT '',
	text TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	delivered_at INTEGER NOT NULL DEFAULT 0
);
`

func Open(path string) (*DB, error) {
	dsn := "file:" + filepath.ToSlash(path) + "?_pragma=busy_timeout(5000)"
	d, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if _, err := d.Exec(schema); err != nil {
		d.Close()
		return nil, err
	}
	for _, stmt := range []string{
		`ALTER TABLE loans ADD COLUMN penalty_days INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE loans ADD COLUMN last_reminded_at INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE loans ADD COLUMN chat_jid TEXT NOT NULL DEFAULT ''`,
	} {
		// Abaikan error jika kolom sudah ada pada database lama.
		_, _ = d.Exec(stmt)
	}
	return &DB{sql: d}, nil
}

func (db *DB) Close() error {
	return db.sql.Close()
}

func (db *DB) AddReminder(jid string, fireAt int64, message string) error {
	_, err := db.sql.Exec(`INSERT INTO reminders (jid, fire_at, message) VALUES (?, ?, ?)`, jid, fireAt, message)
	return err
}

func (db *DB) DueReminders(now int64) ([]Reminder, error) {
	rows, err := db.sql.Query(`SELECT id, jid, fire_at, message FROM reminders WHERE fire_at <= ? ORDER BY fire_at`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Reminder
	for rows.Next() {
		var r Reminder
		if err := rows.Scan(&r.ID, &r.JID, &r.FireAt, &r.Message); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (db *DB) DeleteReminder(id int64) error {
	_, err := db.sql.Exec(`DELETE FROM reminders WHERE id = ?`, id)
	return err
}

type Suggestion struct {
	ID          int64
	UserID      string
	DisplayName string
	Text        string
	CreatedAt   int64
	DeliveredAt int64
}

func (db *DB) AddSuggestion(userID, displayName, text string, now int64) error {
	_, err := db.sql.Exec(`INSERT INTO suggestions (user_id, display_name, text, created_at) VALUES (?, ?, ?, ?)`,
		userID, displayName, text, now)
	return err
}

func (db *DB) PendingSuggestions() ([]Suggestion, error) {
	rows, err := db.sql.Query(`SELECT id, user_id, display_name, text, created_at, delivered_at FROM suggestions WHERE delivered_at = 0 ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Suggestion
	for rows.Next() {
		var s Suggestion
		if err := rows.Scan(&s.ID, &s.UserID, &s.DisplayName, &s.Text, &s.CreatedAt, &s.DeliveredAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (db *DB) MarkSuggestionsDelivered(ids []int64, at int64) error {
	tx, err := db.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`UPDATE suggestions SET delivered_at = ? WHERE id = ?`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, id := range ids {
		if _, err := stmt.Exec(at, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (db *DB) SetAFK(userID string, since int64, reason string) error {
	_, err := db.sql.Exec(`INSERT INTO afk (user_id, since, reason) VALUES (?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET since = excluded.since, reason = excluded.reason`, userID, since, reason)
	return err
}

func (db *DB) GetAFK(userID string) (AFK, bool, error) {
	var a AFK
	err := db.sql.QueryRow(`SELECT user_id, since, reason FROM afk WHERE user_id = ?`, userID).Scan(&a.UserID, &a.Since, &a.Reason)
	if errors.Is(err, sql.ErrNoRows) {
		return AFK{}, false, nil
	}
	if err != nil {
		return AFK{}, false, err
	}
	return a, true, nil
}

func (db *DB) ClearAFK(userID string) error {
	_, err := db.sql.Exec(`DELETE FROM afk WHERE user_id = ?`, userID)
	return err
}

func (db *DB) AddMedia(name, kind, path string) error {
	_, err := db.sql.Exec(`INSERT INTO media (name, kind, path) VALUES (?, ?, ?)
		ON CONFLICT(name) DO UPDATE SET kind = excluded.kind, path = excluded.path`, name, kind, path)
	return err
}

func (db *DB) GetMedia(name string) (Media, bool, error) {
	var m Media
	err := db.sql.QueryRow(`SELECT name, kind, path FROM media WHERE name = ?`, name).Scan(&m.Name, &m.Kind, &m.Path)
	if errors.Is(err, sql.ErrNoRows) {
		return Media{}, false, nil
	}
	if err != nil {
		return Media{}, false, err
	}
	return m, true, nil
}

func (db *DB) ListMedia() ([]Media, error) {
	rows, err := db.sql.Query(`SELECT name, kind, path FROM media ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Media
	for rows.Next() {
		var m Media
		if err := rows.Scan(&m.Name, &m.Kind, &m.Path); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (db *DB) DeleteMedia(name string) error {
	_, err := db.sql.Exec(`DELETE FROM media WHERE name = ?`, name)
	return err
}

func (db *DB) SetGroupSetting(jid, category string, enabled bool) error {
	v := 0
	if enabled {
		v = 1
	}
	_, err := db.sql.Exec(`INSERT INTO group_settings (jid, category, enabled) VALUES (?, ?, ?)
		ON CONFLICT(jid, category) DO UPDATE SET enabled = excluded.enabled`, jid, category, v)
	return err
}

func (db *DB) IsGroupCategoryEnabled(jid, category string) (bool, error) {
	var v int
	err := db.sql.QueryRow(`SELECT enabled FROM group_settings WHERE jid = ? AND category = ?`, jid, category).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return v != 0, nil
}

func (db *DB) GetSetting(key string) (string, error) {
	var v string
	err := db.sql.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (db *DB) SetSetting(key, value string) error {
	_, err := db.sql.Exec(`INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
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

func (db *DB) RecordGameResult(userID string, won bool) error {
	if won {
		_, err := db.sql.Exec(`INSERT INTO user_stats (user_id, game_win) VALUES (?, 1)
			ON CONFLICT(user_id) DO UPDATE SET game_win = game_win + 1`, userID)
		return err
	}
	_, err := db.sql.Exec(`INSERT INTO user_stats (user_id, game_loss) VALUES (?, 1)
		ON CONFLICT(user_id) DO UPDATE SET game_loss = game_loss + 1`, userID)
	return err
}

func (db *DB) RecordBetResult(userID string, won bool) error {
	if won {
		_, err := db.sql.Exec(`INSERT INTO user_stats (user_id, bet_win) VALUES (?, 1)
			ON CONFLICT(user_id) DO UPDATE SET bet_win = bet_win + 1`, userID)
		return err
	}
	_, err := db.sql.Exec(`INSERT INTO user_stats (user_id, bet_loss) VALUES (?, 1)
		ON CONFLICT(user_id) DO UPDATE SET bet_loss = bet_loss + 1`, userID)
	return err
}

func (db *DB) GetUserStats(userID string) (UserStats, error) {
	s := UserStats{UserID: userID}
	err := db.sql.QueryRow(`SELECT game_win, game_loss, bet_win, bet_loss FROM user_stats WHERE user_id = ?`, userID).
		Scan(&s.GameWin, &s.GameLoss, &s.BetWin, &s.BetLoss)
	if errors.Is(err, sql.ErrNoRows) {
		return s, nil
	}
	return s, err
}

func (db *DB) GetAIProfile(userID string) (AIProfile, bool, error) {
	p := AIProfile{UserID: userID}
	err := db.sql.QueryRow(`SELECT nickname, preferences, notes, updated_at FROM ai_profiles WHERE user_id = ?`, userID).
		Scan(&p.Nickname, &p.Preferences, &p.Notes, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return p, false, nil
	}
	if err != nil {
		return AIProfile{}, false, err
	}
	return p, true, nil
}

func (db *DB) SaveAIProfile(p AIProfile) error {
	_, err := db.sql.Exec(`INSERT INTO ai_profiles (user_id, nickname, preferences, notes, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET nickname = excluded.nickname, preferences = excluded.preferences,
		notes = excluded.notes, updated_at = excluded.updated_at`,
		p.UserID, p.Nickname, p.Preferences, p.Notes, p.UpdatedAt)
	return err
}

func (db *DB) DeleteAIProfile(userID string) error {
	_, err := db.sql.Exec(`DELETE FROM ai_profiles WHERE user_id = ?`, userID)
	return err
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
	if amount <= 0 {
		return ErrInvalidAmount
	}
	_, err := db.sql.Exec(`INSERT INTO wallets (user_id, coins, last_daily) VALUES (?, ?, '')
		ON CONFLICT(user_id) DO UPDATE SET coins = coins + excluded.coins`, userID, amount)
	return err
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

// DailyClaim memberi koin sekali per tanggal (YYYY-MM-DD). Mengembalikan
// apakah berhasil diklaim dan saldo terbaru.
func (db *DB) DailyClaim(userID, date string, amount int64) (bool, int64, error) {
	if amount <= 0 {
		return false, 0, ErrInvalidAmount
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return false, 0, err
	}
	defer tx.Rollback()

	var coins int64
	var lastDaily string
	err = tx.QueryRow(`SELECT coins, last_daily FROM wallets WHERE user_id = ?`, userID).Scan(&coins, &lastDaily)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, 0, err
	}
	if lastDaily == date {
		return false, coins, nil
	}
	coins += amount
	if _, err := tx.Exec(`INSERT INTO wallets (user_id, coins, last_daily) VALUES (?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET coins = excluded.coins, last_daily = excluded.last_daily`, userID, coins, date); err != nil {
		return false, 0, err
	}
	if err := tx.Commit(); err != nil {
		return false, 0, err
	}
	return true, coins, nil
}

// TransferCoins memindahkan koin secara atomik; gagal kalau saldo kurang.
func (db *DB) TransferCoins(from, to string, amount int64) error {
	if amount <= 0 {
		return ErrInvalidAmount
	}
	if from == to {
		return errors.New("tidak bisa transfer ke diri sendiri")
	}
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
		ON CONFLICT(user_id) DO UPDATE SET coins = coins + excluded.coins`, to, amount); err != nil {
		return err
	}
	return tx.Commit()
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

func (db *DB) GetLoan(userID string) (Loan, bool, error) {
	l := Loan{UserID: userID}
	err := db.sql.QueryRow(`SELECT principal, total_due, paid, borrowed_at, due_at, penalty_days, last_reminded_at, chat_jid FROM loans WHERE user_id = ?`, userID).
		Scan(&l.Principal, &l.TotalDue, &l.Paid, &l.BorrowedAt, &l.DueAt, &l.PenaltyDays, &l.LastRemindedAt, &l.ChatJID)
	if errors.Is(err, sql.ErrNoRows) {
		return l, false, nil
	}
	if err != nil {
		return Loan{}, false, err
	}
	return l, true, nil
}

func (db *DB) SetLoanChatJID(userID, chatJID string) error {
	_, err := db.sql.Exec(`UPDATE loans SET chat_jid = ? WHERE user_id = ?`, chatJID, userID)
	return err
}

const loanDayMs int64 = 24 * 3600 * 1000

// ApplyLoanPenalty menambahkan denda +5% per hari telat (maks. 10 hari) secara atomik.
func (db *DB) ApplyLoanPenalty(userID string, nowMs int64) (Loan, bool, int64, error) {
	tx, err := db.sql.Begin()
	if err != nil {
		return Loan{}, false, 0, err
	}
	defer tx.Rollback()

	l := Loan{UserID: userID}
	err = tx.QueryRow(`SELECT principal, total_due, paid, borrowed_at, due_at, penalty_days, last_reminded_at, chat_jid FROM loans WHERE user_id = ?`, userID).
		Scan(&l.Principal, &l.TotalDue, &l.Paid, &l.BorrowedAt, &l.DueAt, &l.PenaltyDays, &l.LastRemindedAt, &l.ChatJID)
	if errors.Is(err, sql.ErrNoRows) {
		return l, false, 0, nil
	}
	if err != nil {
		return Loan{}, false, 0, err
	}
	if nowMs <= l.DueAt {
		return l, true, 0, nil
	}
	daysLate := int((nowMs - l.DueAt) / loanDayMs)
	if daysLate > 10 {
		daysLate = 10
	}
	if daysLate <= l.PenaltyDays {
		return l, true, 0, nil
	}
	var addedTotal int64
	for d := l.PenaltyDays; d < daysLate; d++ {
		rem := l.TotalDue - l.Paid
		if rem <= 0 {
			break
		}
		pen := rem * 5 / 100
		if pen < 1 {
			pen = 1
		}
		l.TotalDue += pen
		addedTotal += pen
	}
	l.PenaltyDays = daysLate
	if _, err := tx.Exec(`UPDATE loans SET total_due = ?, penalty_days = ? WHERE user_id = ?`, l.TotalDue, l.PenaltyDays, userID); err != nil {
		return Loan{}, false, 0, err
	}
	if err := tx.Commit(); err != nil {
		return Loan{}, false, 0, err
	}
	return l, true, addedTotal, nil
}

// CollectOverdueLoan memotong otomatis pemasukan pengguna untuk melunasi pinjaman yang telat.
func (db *DB) CollectOverdueLoan(userID string, maxTake, nowMs int64) (collected, remaining int64, err error) {
	if maxTake <= 0 {
		return 0, 0, nil
	}
	if _, _, _, err := db.ApplyLoanPenalty(userID, nowMs); err != nil {
		return 0, 0, err
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()

	var totalDue, paid, dueAt int64
	err = tx.QueryRow(`SELECT total_due, paid, due_at FROM loans WHERE user_id = ?`, userID).
		Scan(&totalDue, &paid, &dueAt)
	if errors.Is(err, sql.ErrNoRows) || nowMs <= dueAt {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, err
	}
	owed := totalDue - paid
	if owed <= 0 {
		_, _ = tx.Exec(`DELETE FROM loans WHERE user_id = ?`, userID)
		return 0, 0, tx.Commit()
	}

	var bal int64
	_ = tx.QueryRow(`SELECT COALESCE((SELECT coins FROM wallets WHERE user_id = ?), 0)`, userID).Scan(&bal)
	take := owed
	if maxTake < take {
		take = maxTake
	}
	if bal < take {
		take = bal
	}
	if take <= 0 {
		return 0, owed, nil
	}

	if _, err := tx.Exec(`UPDATE wallets SET coins = coins - ? WHERE user_id = ? AND coins >= ?`, take, userID, take); err != nil {
		return 0, 0, err
	}
	if _, err := tx.Exec(`INSERT INTO bot_pool (id, coins) VALUES (1, ?)
		ON CONFLICT(id) DO UPDATE SET coins = coins + excluded.coins`, take); err != nil {
		return 0, 0, err
	}
	remaining = owed - take
	if remaining <= 0 {
		if _, err := tx.Exec(`DELETE FROM loans WHERE user_id = ?`, userID); err != nil {
			return 0, 0, err
		}
		remaining = 0
	} else {
		if _, err := tx.Exec(`UPDATE loans SET paid = paid + ? WHERE user_id = ?`, take, userID); err != nil {
			return 0, 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return take, remaining, nil
}

func (db *DB) DueLoans(nowMs int64) ([]Loan, error) {
	cutoff := nowMs - loanDayMs
	rows, err := db.sql.Query(`SELECT user_id, principal, total_due, paid, borrowed_at, due_at, penalty_days, last_reminded_at, chat_jid
		FROM loans WHERE due_at <= ? AND chat_jid != '' AND (last_reminded_at = 0 OR last_reminded_at <= ?)`, nowMs, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Loan
	for rows.Next() {
		var l Loan
		if err := rows.Scan(&l.UserID, &l.Principal, &l.TotalDue, &l.Paid, &l.BorrowedAt, &l.DueAt, &l.PenaltyDays, &l.LastRemindedAt, &l.ChatJID); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (db *DB) MarkLoanReminded(userID string, nowMs int64) error {
	_, err := db.sql.Exec(`UPDATE loans SET last_reminded_at = ? WHERE user_id = ?`, nowMs, userID)
	return err
}

// BorrowCoins meminjamkan koin dari kas bot ke dompet pengguna secara atomik.
func (db *DB) BorrowCoins(userID string, amount, totalDue, now, dueAt int64) (int64, error) {
	if amount <= 0 || totalDue < amount {
		return 0, ErrInvalidAmount
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var exists int
	err = tx.QueryRow(`SELECT 1 FROM loans WHERE user_id = ?`, userID).Scan(&exists)
	if err == nil {
		return 0, ErrLoanActive
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}

	res, err := tx.Exec(`UPDATE bot_pool SET coins = coins - ? WHERE id = 1 AND coins >= ?`, amount, amount)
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

	if _, err := tx.Exec(`INSERT INTO loans (user_id, principal, total_due, paid, borrowed_at, due_at) VALUES (?, ?, ?, 0, ?, ?)`,
		userID, amount, totalDue, now, dueAt); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`INSERT INTO wallets (user_id, coins, last_daily) VALUES (?, ?, '')
		ON CONFLICT(user_id) DO UPDATE SET coins = coins + excluded.coins`, userID, amount); err != nil {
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

// RepayLoan membayar sebagian atau seluruh pinjaman secara atomik dan mengembalikan
// koin ke kas bot. Jika amount <= 0, seluruh sisa hutang dilunasi.
func (db *DB) RepayLoan(userID string, amount int64) (paidNow, remaining, newBalance int64, err error) {
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, 0, 0, err
	}
	defer tx.Rollback()

	var totalDue, paid int64
	err = tx.QueryRow(`SELECT total_due, paid FROM loans WHERE user_id = ?`, userID).Scan(&totalDue, &paid)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, 0, ErrLoanNotFound
	}
	if err != nil {
		return 0, 0, 0, err
	}
	owed := totalDue - paid
	if owed <= 0 {
		owed = 0
	}
	pay := owed
	if amount > 0 && amount < owed {
		pay = amount
	}
	if pay <= 0 {
		if _, err := tx.Exec(`DELETE FROM loans WHERE user_id = ?`, userID); err != nil {
			return 0, 0, 0, err
		}
		var bal int64
		_ = tx.QueryRow(`SELECT coins FROM wallets WHERE user_id = ?`, userID).Scan(&bal)
		return 0, 0, bal, tx.Commit()
	}

	res, err := tx.Exec(`UPDATE wallets SET coins = coins - ? WHERE user_id = ? AND coins >= ?`, pay, userID, pay)
	if err != nil {
		return 0, 0, 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, 0, 0, err
	}
	if n == 0 {
		return 0, 0, 0, ErrInsufficient
	}

	if _, err := tx.Exec(`INSERT INTO bot_pool (id, coins) VALUES (1, ?)
		ON CONFLICT(id) DO UPDATE SET coins = coins + excluded.coins`, pay); err != nil {
		return 0, 0, 0, err
	}

	remaining = owed - pay
	if remaining <= 0 {
		if _, err := tx.Exec(`DELETE FROM loans WHERE user_id = ?`, userID); err != nil {
			return 0, 0, 0, err
		}
		remaining = 0
	} else {
		if _, err := tx.Exec(`UPDATE loans SET paid = paid + ? WHERE user_id = ?`, pay, userID); err != nil {
			return 0, 0, 0, err
		}
	}

	if err := tx.QueryRow(`SELECT coins FROM wallets WHERE user_id = ?`, userID).Scan(&newBalance); err != nil {
		return 0, 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, 0, err
	}
	return pay, remaining, newBalance, nil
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
	if err := tx.QueryRow(`SELECT coins FROM wallets WHERE user_id = ?`, userID).Scan(&newBalance); err != nil {
		return 0, 0, 0, false, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, 0, false, err
	}
	return principal, profitReceived, newBalance, matured, nil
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
	var balance int64
	if err := tx.QueryRow(`SELECT coins FROM wallets WHERE user_id = ?`, attackerID).Scan(&balance); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return balance, nil
}

func (db *DB) IncrementMission(userID, date, mission string) error {
	_, err := db.sql.Exec(`INSERT INTO daily_missions (user_id, date, mission, progress, claimed) VALUES (?, ?, ?, 1, 0)
		ON CONFLICT(user_id, date, mission) DO UPDATE SET progress = progress + 1`, userID, date, mission)
	return err
}

func (db *DB) GetMissions(userID, date string) (map[string]MissionProgress, error) {
	rows, err := db.sql.Query(`SELECT mission, progress, claimed FROM daily_missions WHERE user_id = ? AND date = ?`, userID, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]MissionProgress{}
	for rows.Next() {
		var m MissionProgress
		var claimed int
		if err := rows.Scan(&m.Mission, &m.Progress, &claimed); err != nil {
			return nil, err
		}
		m.Claimed = claimed != 0
		out[m.Mission] = m
	}
	return out, rows.Err()
}

// ClaimMissions mengklaim semua misi harian yang sudah mencapai target secara atomik.
func (db *DB) ClaimMissions(userID, date string, specs map[string]MissionReward) (claimed []string, totalReward, newBalance int64, err error) {
	tx, err := db.sql.Begin()
	if err != nil {
		return nil, 0, 0, err
	}
	defer tx.Rollback()

	rows, err := tx.Query(`SELECT mission, progress, claimed FROM daily_missions WHERE user_id = ? AND date = ?`, userID, date)
	if err != nil {
		return nil, 0, 0, err
	}
	type row struct {
		mission  string
		progress int
		claimed  bool
	}
	var list []row
	for rows.Next() {
		var r row
		var c int
		if err := rows.Scan(&r.mission, &r.progress, &c); err != nil {
			rows.Close()
			return nil, 0, 0, err
		}
		r.claimed = c != 0
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, 0, err
	}
	rows.Close()

	for _, r := range list {
		if r.claimed {
			continue
		}
		spec, ok := specs[r.mission]
		if !ok || r.progress < spec.Target {
			continue
		}
		if _, err := tx.Exec(`UPDATE daily_missions SET claimed = 1 WHERE user_id = ? AND date = ? AND mission = ?`,
			userID, date, r.mission); err != nil {
			return nil, 0, 0, err
		}
		claimed = append(claimed, r.mission)
		totalReward += spec.Reward
	}

	if totalReward > 0 {
		if _, err := tx.Exec(`INSERT INTO wallets (user_id, coins, last_daily) VALUES (?, ?, '')
			ON CONFLICT(user_id) DO UPDATE SET coins = coins + excluded.coins`, userID, totalReward); err != nil {
			return nil, 0, 0, err
		}
	}
	if err := tx.QueryRow(`SELECT COALESCE((SELECT coins FROM wallets WHERE user_id = ?), 0)`, userID).Scan(&newBalance); err != nil {
		return nil, 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return nil, 0, 0, err
	}
	return claimed, totalReward, newBalance, nil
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
	var balance int64
	if err := tx.QueryRow(`SELECT coins FROM wallets WHERE user_id = ?`, userID).Scan(&balance); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return balance, nil
}
