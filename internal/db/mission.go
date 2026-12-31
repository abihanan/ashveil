package db

import "time"

type MissionProgress struct {
	Mission  string
	Progress int
	Claimed  bool
}

type MissionReward struct {
	Target int
	Reward int64
}

// MissionStore menyimpan progres misi harian.
type MissionStore interface {
	IncrementMission(userID, date, mission string) error
	GetMissions(userID, date string) (map[string]MissionProgress, error)
	ClaimMissions(userID, date string, specs map[string]MissionReward) (claimed []string, totalReward, newBalance int64, err error)
}

func (db *DB) IncrementMission(userID, date, mission string) error {
	_, err := db.sql.Exec(`INSERT INTO daily_missions (user_id, date, mission, progress, claimed) VALUES (?, ?, ?, 1, 0)
		ON CONFLICT(user_id, date, mission) DO UPDATE SET progress = progress + 1`, userID, date, mission)
	return err
}

func (db *DB) GetMissions(userID, date string) (map[string]MissionProgress, error) {
	rows, err := db.sql.Query(`SELECT mission, progress, claimed FROM daily_missions WHERE user_id = ? AND date = ?`, userID, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]MissionProgress{}
	for rows.Next() {
		var m MissionProgress
		var claimed int
		if err := rows.Scan(&m.Mission, &m.Progress, &claimed); err != nil {
			return nil, err
		}
		m.Claimed = claimed != 0
		out[m.Mission] = m
	}
	return out, rows.Err()
}

// ClaimMissions mengklaim semua misi harian yang sudah mencapai target secara atomik.
func (db *DB) ClaimMissions(userID, date string, specs map[string]MissionReward) (claimed []string, totalReward, newBalance int64, err error) {
	tx, err := db.sql.Begin()
	if err != nil {
		return nil, 0, 0, err
	}
	defer tx.Rollback()

	rows, err := tx.Query(`SELECT mission, progress, claimed FROM daily_missions WHERE user_id = ? AND date = ?`, userID, date)
	if err != nil {
		return nil, 0, 0, err
	}
	type row struct {
		mission  string
		progress int
		claimed  bool
	}
	var list []row
	for rows.Next() {
		var r row
		var c int
		if err := rows.Scan(&r.mission, &r.progress, &c); err != nil {
			rows.Close()
			return nil, 0, 0, err
		}
		r.claimed = c != 0
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, 0, err
	}
	rows.Close()

	for _, r := range list {
		if r.claimed {
			continue
		}
		spec, ok := specs[r.mission]
		if !ok || r.progress < spec.Target {
			continue
		}
		if _, err := tx.Exec(`UPDATE daily_missions SET claimed = 1 WHERE user_id = ? AND date = ? AND mission = ?`,
			userID, date, r.mission); err != nil {
			return nil, 0, 0, err
		}
		claimed = append(claimed, r.mission)
		totalReward += spec.Reward
	}

	if totalReward > 0 {
		if _, err := tx.Exec(`INSERT INTO wallets (user_id, coins, last_daily) VALUES (?, ?, '')
			ON CONFLICT(user_id) DO UPDATE SET coins = coins + excluded.coins`, userID, totalReward); err != nil {
			return nil, 0, 0, err
		}
		if err := recordLedgerTx(tx, userID, "misi", totalReward, time.Now().UnixMilli()); err != nil {
			return nil, 0, 0, err
		}
	}
	if err := tx.QueryRow(`SELECT COALESCE((SELECT coins FROM wallets WHERE user_id = ?), 0)`, userID).Scan(&newBalance); err != nil {
		return nil, 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return nil, 0, 0, err
	}
	return claimed, totalReward, newBalance, nil
}
