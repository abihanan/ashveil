package db

import (
	"database/sql"
	"errors"
)

type AFK struct {
	UserID string
	Since  int64
	Reason string
}

// AFKStore menyimpan status AFK pengguna.
type AFKStore interface {
	SetAFK(userID string, since int64, reason string) error
	GetAFK(userID string) (AFK, bool, error)
	ClearAFK(userID string) error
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
