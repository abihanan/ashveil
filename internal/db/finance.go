package db

import (
	"database/sql"
	"errors"
)

// FinanceSub adalah langganan pengelola keuangan satu pengguna.
type FinanceSub struct {
	UserID    string
	Tier      string
	ExpiresAt int64
	UpdatedAt int64
}

// FinanceStore menyimpan langganan keuangan berbayar koin (masuk kas bot).
type FinanceStore interface {
	GetFinanceSub(userID string) (FinanceSub, bool, error)
	SubscribeFinance(userID, tier string, price, durationMs, nowMs int64) (FinanceSub, int64, error)
}

// PriceAlert adalah peringatan harga satu kali untuk satu pengguna.
type PriceAlert struct {
	ID          int64
	UserID      string
	ChatJID     string
	Asset       string
	Direction   string
	TargetPrice int64
	Active      bool
	FiredAt     int64
	CreatedAt   int64
}

// PriceAlertStore menyimpan alert harga pengguna.
type PriceAlertStore interface {
	CreatePriceAlert(userID, chatJID, asset, direction string, targetPrice, nowMs int64) (PriceAlert, error)
	ListPriceAlerts(userID string) ([]PriceAlert, error)
	CountActivePriceAlerts(userID string) (int, error)
	DeletePriceAlert(userID string, id int64) (bool, error)
	ActivePriceAlerts() ([]PriceAlert, error)
	MarkPriceAlertFired(id, nowMs int64) error
}

// PricePoint adalah satu harga historis dalam satu bucket pasar.
type PricePoint struct {
	Asset  string
	Bucket int64
	Price  int64
}

// PriceHistoryStore menyimpan snapshot harga per bucket pasar.
type PriceHistoryStore interface {
	RecordPrices(points []PricePoint) error
	PriceHistory(asset string, sinceBucket int64) ([]PricePoint, error)
	PrunePriceHistory(beforeBucket int64) error
}

func (db *DB) GetFinanceSub(userID string) (FinanceSub, bool, error) {
	s := FinanceSub{UserID: userID}
	err := db.sql.QueryRow(`SELECT tier, expires_at, updated_at FROM finance_subs WHERE user_id = ?`, userID).
		Scan(&s.Tier, &s.ExpiresAt, &s.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return s, false, nil
	}
	if err != nil {
		return FinanceSub{}, false, err
	}
	return s, true, nil
}

// SubscribeFinance memotong harga paket dari dompet ke kas bot secara
// atomik dan memperpanjang masa aktif dari sisa langganan yang ada.
func (db *DB) SubscribeFinance(userID, tier string, price, durationMs, nowMs int64) (FinanceSub, int64, error) {
	if price <= 0 || durationMs <= 0 {
		return FinanceSub{}, 0, ErrInvalidAmount
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return FinanceSub{}, 0, err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`UPDATE wallets SET coins = coins - ? WHERE user_id = ? AND coins >= ?`, price, userID, price)
	if err != nil {
		return FinanceSub{}, 0, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return FinanceSub{}, 0, err
	} else if n == 0 {
		return FinanceSub{}, 0, ErrInsufficient
	}
	if _, err := tx.Exec(`INSERT INTO bot_pool (id, coins) VALUES (1, ?)
		ON CONFLICT(id) DO UPDATE SET coins = coins + excluded.coins`, price); err != nil {
		return FinanceSub{}, 0, err
	}
	if err := recordLedgerTx(tx, userID, "langganan_keuangan", -price, nowMs); err != nil {
		return FinanceSub{}, 0, err
	}

	base := nowMs
	var existing int64
	err = tx.QueryRow(`SELECT expires_at FROM finance_subs WHERE user_id = ?`, userID).Scan(&existing)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return FinanceSub{}, 0, err
	}
	if existing > base {
		base = existing
	}
	expiresAt := base + durationMs
	if _, err := tx.Exec(`INSERT INTO finance_subs (user_id, tier, expires_at, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET tier = excluded.tier, expires_at = excluded.expires_at, updated_at = excluded.updated_at`,
		userID, tier, expiresAt, nowMs); err != nil {
		return FinanceSub{}, 0, err
	}
	var balance int64
	if err := tx.QueryRow(`SELECT coins FROM wallets WHERE user_id = ?`, userID).Scan(&balance); err != nil {
		return FinanceSub{}, 0, err
	}
	if err := tx.Commit(); err != nil {
		return FinanceSub{}, 0, err
	}
	return FinanceSub{UserID: userID, Tier: tier, ExpiresAt: expiresAt, UpdatedAt: nowMs}, balance, nil
}

func (db *DB) RecordPrices(points []PricePoint) error {
	if len(points) == 0 {
		return nil
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT OR IGNORE INTO market_price_history (asset, bucket, price) VALUES (?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, p := range points {
		if p.Price <= 0 {
			continue
		}
		if _, err := stmt.Exec(p.Asset, p.Bucket, p.Price); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (db *DB) PriceHistory(asset string, sinceBucket int64) ([]PricePoint, error) {
	rows, err := db.sql.Query(`SELECT asset, bucket, price FROM market_price_history
		WHERE asset = ? AND bucket >= ? ORDER BY bucket ASC`, asset, sinceBucket)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PricePoint
	for rows.Next() {
		var p PricePoint
		if err := rows.Scan(&p.Asset, &p.Bucket, &p.Price); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func scanPriceAlert(rows interface {
	Scan(...any) error
}) (PriceAlert, error) {
	var a PriceAlert
	var active int64
	err := rows.Scan(&a.ID, &a.UserID, &a.ChatJID, &a.Asset, &a.Direction, &a.TargetPrice, &active, &a.FiredAt, &a.CreatedAt)
	a.Active = active != 0
	return a, err
}

const priceAlertCols = `id, user_id, chat_jid, asset, direction, target_price, active, fired_at, created_at`

func (db *DB) PrunePriceHistory(beforeBucket int64) error {
	_, err := db.sql.Exec(`DELETE FROM market_price_history WHERE bucket < ?`, beforeBucket)
	return err
}

func (db *DB) CreatePriceAlert(userID, chatJID, asset, direction string, targetPrice, nowMs int64) (PriceAlert, error) {
	if targetPrice <= 0 {
		return PriceAlert{}, ErrInvalidAmount
	}
	res, err := db.sql.Exec(`INSERT INTO price_alerts (user_id, chat_jid, asset, direction, target_price, active, fired_at, created_at)
		VALUES (?, ?, ?, ?, ?, 1, 0, ?)`, userID, chatJID, asset, direction, targetPrice, nowMs)
	if err != nil {
		return PriceAlert{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return PriceAlert{}, err
	}
	return PriceAlert{ID: id, UserID: userID, ChatJID: chatJID, Asset: asset, Direction: direction,
		TargetPrice: targetPrice, Active: true, CreatedAt: nowMs}, nil
}

func (db *DB) ListPriceAlerts(userID string) ([]PriceAlert, error) {
	rows, err := db.sql.Query(`SELECT `+priceAlertCols+` FROM price_alerts WHERE user_id = ? AND active = 1 ORDER BY id ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PriceAlert
	for rows.Next() {
		a, err := scanPriceAlert(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (db *DB) CountActivePriceAlerts(userID string) (int, error) {
	var n int
	err := db.sql.QueryRow(`SELECT COUNT(*) FROM price_alerts WHERE user_id = ? AND active = 1`, userID).Scan(&n)
	return n, err
}

func (db *DB) DeletePriceAlert(userID string, id int64) (bool, error) {
	res, err := db.sql.Exec(`UPDATE price_alerts SET active = 0 WHERE id = ? AND user_id = ? AND active = 1`, id, userID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (db *DB) ActivePriceAlerts() ([]PriceAlert, error) {
	rows, err := db.sql.Query(`SELECT ` + priceAlertCols + ` FROM price_alerts WHERE active = 1 ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PriceAlert
	for rows.Next() {
		a, err := scanPriceAlert(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (db *DB) MarkPriceAlertFired(id, nowMs int64) error {
	_, err := db.sql.Exec(`UPDATE price_alerts SET active = 0, fired_at = ? WHERE id = ?`, nowMs, id)
	return err
}
