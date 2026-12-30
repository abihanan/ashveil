package db

type Reminder struct {
	ID      int64
	JID     string
	FireAt  int64
	Message string
}

// ReminderStore menyimpan pengingat yang dikirim bot pada waktunya.
type ReminderStore interface {
	AddReminder(jid string, fireAt int64, message string) error
	DueReminders(now int64) ([]Reminder, error)
	DeleteReminder(id int64) error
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
