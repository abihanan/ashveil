package db

type Suggestion struct {
	ID          int64
	UserID      string
	DisplayName string
	Text        string
	CreatedAt   int64
	DeliveredAt int64
}

// SuggestionStore menyimpan saran pengguna untuk owner.
type SuggestionStore interface {
	AddSuggestion(userID, displayName, text string, now int64) error
	PendingSuggestions() ([]Suggestion, error)
	MarkSuggestionsDelivered(ids []int64, at int64) error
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
