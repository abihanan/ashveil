package db

import (
	"database/sql"
	"errors"
)

const (
	SanctionBan     = "ban"
	SanctionTimeout = "timeout"
)

type Sanction struct {
	UserID    string
	Kind      string
	Reason    string
	Until     int64 // 0 untuk ban permanen
	CreatedAt int64
}

type Warning struct {
	ID        int64
	UserID    string
	Reason    string
	CreatedAt int64
}

// ModerationStore menyimpan sanksi (ban/timeout) dan peringatan pengguna.
type ModerationStore interface {
	SetSanction(userID, kind, reason string, until, now int64) error
	GetSanction(userID string, now int64) (Sanction, bool, error)
	ClearSanction(userID string) (bool, error)
	ListSanctions(now int64) ([]Sanction, error)
	AddWarning(userID, reason string, now int64) (int, error)
	ListWarnings(userID string) ([]Warning, error)
	ClearWarnings(userID string) (int, error)
}

func (db *DB) SetSanction(userID, kind, reason string, until, now int64) error {
	_, err := db.sql.Exec(`INSERT INTO user_sanctions (user_id, kind, reason, until, created_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET kind = excluded.kind, reason = excluded.reason,
			until = excluded.until, created_at = excluded.created_at`,
		userID, kind, reason, until, now)
	return err
}

func (db *DB) GetSanction(userID string, now int64) (Sanction, bool, error) {
	var s Sanction
	err := db.sql.QueryRow(`SELECT user_id, kind, reason, until, created_at FROM user_sanctions WHERE user_id = ?`, userID).
		Scan(&s.UserID, &s.Kind, &s.Reason, &s.Until, &s.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Sanction{}, false, nil
	}
	if err != nil {
		return Sanction{}, false, err
	}
	if s.Kind != SanctionBan && s.Until <= now {
		if _, derr := db.sql.Exec(`DELETE FROM user_sanctions WHERE user_id = ?`, userID); derr != nil {
			return Sanction{}, false, derr
		}
		return Sanction{}, false, nil
	}
	return s, true, nil
}

func (db *DB) ClearSanction(userID string) (bool, error) {
	res, err := db.sql.Exec(`DELETE FROM user_sanctions WHERE user_id = ?`, userID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (db *DB) ListSanctions(now int64) ([]Sanction, error) {
	if _, err := db.sql.Exec(`DELETE FROM user_sanctions WHERE kind != ? AND until <= ?`, SanctionBan, now); err != nil {
		return nil, err
	}
	rows, err := db.sql.Query(`SELECT user_id, kind, reason, until, created_at FROM user_sanctions
		ORDER BY CASE kind WHEN ? THEN 0 ELSE 1 END, created_at`, SanctionBan)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Sanction
	for rows.Next() {
		var s Sanction
		if err := rows.Scan(&s.UserID, &s.Kind, &s.Reason, &s.Until, &s.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (db *DB) AddWarning(userID, reason string, now int64) (int, error) {
	if _, err := db.sql.Exec(`INSERT INTO user_warnings (user_id, reason, created_at) VALUES (?, ?, ?)`,
		userID, reason, now); err != nil {
		return 0, err
	}
	var count int
	if err := db.sql.QueryRow(`SELECT COUNT(*) FROM user_warnings WHERE user_id = ?`, userID).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (db *DB) ListWarnings(userID string) ([]Warning, error) {
	rows, err := db.sql.Query(`SELECT id, user_id, reason, created_at FROM user_warnings
		WHERE user_id = ? ORDER BY created_at DESC, id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Warning
	for rows.Next() {
		var w Warning
		if err := rows.Scan(&w.ID, &w.UserID, &w.Reason, &w.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (db *DB) ClearWarnings(userID string) (int, error) {
	res, err := db.sql.Exec(`DELETE FROM user_warnings WHERE user_id = ?`, userID)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return int(n), nil
}
