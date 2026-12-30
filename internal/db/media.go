package db

import (
	"database/sql"
	"errors"
)

type Media struct {
	Name string
	Kind string
	Path string
}

// MediaStore menyimpan daftar media yang di-upload lewat .addmedia.
type MediaStore interface {
	AddMedia(name, kind, path string) error
	GetMedia(name string) (Media, bool, error)
	ListMedia() ([]Media, error)
	DeleteMedia(name string) error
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
