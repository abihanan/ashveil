package db

import (
	"database/sql"
	"errors"
)

// SettingsStore menyimpan pengaturan bot global dan per grup.
type SettingsStore interface {
	GetSetting(key string) (string, error)
	SetSetting(key, value string) error
	SetGroupSetting(jid, category string, enabled bool) error
	IsGroupCategoryEnabled(jid, category string) (bool, error)
	SetGroupMode(jid, mode string) error
	GetGroupMode(jid string) (string, error)
}

// modeCategory adalah baris group_settings tempat mode isi grup disimpan.
const modeCategory = "mode"

// SetGroupMode menyimpan mode isi grup di group_settings.
func (db *DB) SetGroupMode(jid, mode string) error {
	_, err := db.sql.Exec(`INSERT INTO group_settings (jid, category, enabled, value) VALUES (?, ?, 1, ?)
		ON CONFLICT(jid, category) DO UPDATE SET enabled = 1, value = excluded.value`, jid, modeCategory, mode)
	return err
}

// GetGroupMode mengembalikan mode isi grup; kosong bila belum pernah diatur.
func (db *DB) GetGroupMode(jid string) (string, error) {
	var v string
	err := db.sql.QueryRow(`SELECT value FROM group_settings WHERE jid = ? AND category = ?`, jid, modeCategory).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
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
