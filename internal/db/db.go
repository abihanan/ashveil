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
