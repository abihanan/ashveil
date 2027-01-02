// Package db menyimpan data bot (pengingat, AFK, media, ekonomi, dll.) di
// SQLite; setiap domain punya interface sendiri dengan *DB sebagai adapter.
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
	value TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (jid, category)
);
CREATE TABLE IF NOT EXISTS settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS wallets (
	user_id TEXT PRIMARY KEY,
	coins INTEGER NOT NULL DEFAULT 0,
	bank INTEGER NOT NULL DEFAULT 0,
	last_daily TEXT NOT NULL DEFAULT '',
	daily_streak INTEGER NOT NULL DEFAULT 0,
	last_wealth_tax TEXT NOT NULL DEFAULT '',
	daily_job TEXT NOT NULL DEFAULT '',
	daily_job_last_claim INTEGER NOT NULL DEFAULT 0,
	business_migrated INTEGER NOT NULL DEFAULT 0,
	robbery_count INTEGER NOT NULL DEFAULT 0,
	last_robbery_at INTEGER NOT NULL DEFAULT 0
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
CREATE TABLE IF NOT EXISTS user_sanctions (
	user_id TEXT PRIMARY KEY,
	kind TEXT NOT NULL,
	reason TEXT NOT NULL DEFAULT '',
	until INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS user_warnings (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id TEXT NOT NULL,
	reason TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_user_warnings_user ON user_warnings(user_id);
CREATE TABLE IF NOT EXISTS economy_ledger (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id TEXT NOT NULL DEFAULT '',
	source TEXT NOT NULL,
	amount INTEGER NOT NULL,
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_economy_ledger_created ON economy_ledger(created_at);
CREATE INDEX IF NOT EXISTS idx_economy_ledger_user ON economy_ledger(user_id, id DESC);
CREATE TABLE IF NOT EXISTS game_reward_caps (
	user_id TEXT NOT NULL,
	date TEXT NOT NULL,
	earned INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (user_id, date)
);
CREATE TABLE IF NOT EXISTS market_seeds (
	asset TEXT NOT NULL,
	bucket INTEGER NOT NULL,
	seed INTEGER NOT NULL,
	PRIMARY KEY (asset, bucket)
);
CREATE TABLE IF NOT EXISTS market_price_history (
	asset TEXT NOT NULL,
	bucket INTEGER NOT NULL,
	price INTEGER NOT NULL,
	PRIMARY KEY (asset, bucket)
);
CREATE TABLE IF NOT EXISTS price_alerts (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id TEXT NOT NULL,
	chat_jid TEXT NOT NULL,
	asset TEXT NOT NULL,
	direction TEXT NOT NULL,
	target_price INTEGER NOT NULL,
	active INTEGER NOT NULL DEFAULT 1,
	fired_at INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_price_alerts_active ON price_alerts(active);
CREATE TABLE IF NOT EXISTS finance_subs (
	user_id TEXT PRIMARY KEY,
	tier TEXT NOT NULL,
	expires_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS user_businesses (
	user_id TEXT NOT NULL,
	biz_code TEXT NOT NULL,
	units INTEGER NOT NULL DEFAULT 1,
	last_claimed_at INTEGER NOT NULL,
	revenue INTEGER NOT NULL DEFAULT 0,
	maintenance INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (user_id, biz_code)
);
CREATE TABLE IF NOT EXISTS robbery_offenses (
	user_id TEXT PRIMARY KEY,
	count INTEGER NOT NULL DEFAULT 0,
	last_robbery_at INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS robbery_attempts (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	robber_id TEXT NOT NULL,
	victim_id TEXT NOT NULL,
	group_jid TEXT NOT NULL,
	success INTEGER NOT NULL DEFAULT 0,
	fine_paid INTEGER NOT NULL DEFAULT 0,
	caught INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS daily_jobs (
	user_id TEXT NOT NULL,
	date TEXT NOT NULL,
	job_id TEXT NOT NULL,
	progress INTEGER NOT NULL DEFAULT 0,
	target INTEGER NOT NULL,
	completed INTEGER NOT NULL DEFAULT 0,
	claimed INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (user_id, date, job_id)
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
		`ALTER TABLE wallets ADD COLUMN daily_streak INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE wallets ADD COLUMN bank INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE wallets ADD COLUMN last_wealth_tax TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE group_settings ADD COLUMN value TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE wallets ADD COLUMN daily_job TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE wallets ADD COLUMN daily_job_last_claim INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE wallets ADD COLUMN business_migrated INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE wallets ADD COLUMN robbery_count INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE wallets ADD COLUMN last_robbery_at INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE user_businesses ADD COLUMN revenue INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE user_businesses ADD COLUMN maintenance INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE market_holdings ADD COLUMN bought_at INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE market_holdings ADD COLUMN realized_profit INTEGER NOT NULL DEFAULT 0`,
	} {
		// Abaikan error jika kolom sudah ada pada database lama.
		_, _ = d.Exec(stmt)
	}
	return &DB{sql: d}, nil
}

func (db *DB) Close() error {
	return db.sql.Close()
}

// Pastikan *DB memenuhi semua interface domain.
var (
	_ WalletStore       = (*DB)(nil)
	_ SettingsStore     = (*DB)(nil)
	_ ReminderStore     = (*DB)(nil)
	_ AFKStore          = (*DB)(nil)
	_ MediaStore        = (*DB)(nil)
	_ StatsStore        = (*DB)(nil)
	_ ProfileStore      = (*DB)(nil)
	_ RedeemStore       = (*DB)(nil)
	_ LoanStore         = (*DB)(nil)
	_ InvestmentStore   = (*DB)(nil)
	_ MarketStore       = (*DB)(nil)
	_ MissionStore      = (*DB)(nil)
	_ ShopStore         = (*DB)(nil)
	_ SuggestionStore   = (*DB)(nil)
	_ ModerationStore   = (*DB)(nil)
	_ FinanceStore      = (*DB)(nil)
	_ PriceAlertStore   = (*DB)(nil)
	_ PriceHistoryStore = (*DB)(nil)
)
