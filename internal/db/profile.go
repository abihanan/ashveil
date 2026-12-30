package db

import (
	"database/sql"
	"errors"
)

type AIProfile struct {
	UserID      string
	Nickname    string
	Preferences string
	Notes       string
	UpdatedAt   int64
}

// ProfileStore menyimpan profil AI per pengguna.
type ProfileStore interface {
	GetAIProfile(userID string) (AIProfile, bool, error)
	SaveAIProfile(p AIProfile) error
	DeleteAIProfile(userID string) error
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
