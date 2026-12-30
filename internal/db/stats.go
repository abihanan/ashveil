package db

import (
	"database/sql"
	"errors"
)

type UserStats struct {
	UserID   string
	GameWin  int64
	GameLoss int64
	BetWin   int64
	BetLoss  int64
}

// StatsStore mencatat statistik menang/kalah game dan taruhan.
type StatsStore interface {
	RecordGameResult(userID string, won bool) error
	RecordBetResult(userID string, won bool) error
	GetUserStats(userID string) (UserStats, error)
}

func (db *DB) RecordGameResult(userID string, won bool) error {
	if won {
		_, err := db.sql.Exec(`INSERT INTO user_stats (user_id, game_win) VALUES (?, 1)
			ON CONFLICT(user_id) DO UPDATE SET game_win = game_win + 1`, userID)
		return err
	}
	_, err := db.sql.Exec(`INSERT INTO user_stats (user_id, game_loss) VALUES (?, 1)
		ON CONFLICT(user_id) DO UPDATE SET game_loss = game_loss + 1`, userID)
	return err
}

func (db *DB) RecordBetResult(userID string, won bool) error {
	if won {
		_, err := db.sql.Exec(`INSERT INTO user_stats (user_id, bet_win) VALUES (?, 1)
			ON CONFLICT(user_id) DO UPDATE SET bet_win = bet_win + 1`, userID)
		return err
	}
	_, err := db.sql.Exec(`INSERT INTO user_stats (user_id, bet_loss) VALUES (?, 1)
		ON CONFLICT(user_id) DO UPDATE SET bet_loss = bet_loss + 1`, userID)
	return err
}

func (db *DB) GetUserStats(userID string) (UserStats, error) {
	s := UserStats{UserID: userID}
	err := db.sql.QueryRow(`SELECT game_win, game_loss, bet_win, bet_loss FROM user_stats WHERE user_id = ?`, userID).
		Scan(&s.GameWin, &s.GameLoss, &s.BetWin, &s.BetLoss)
	if errors.Is(err, sql.ErrNoRows) {
		return s, nil
	}
	return s, err
}
