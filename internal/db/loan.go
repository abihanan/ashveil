package db

import (
	"database/sql"
	"errors"
	"time"
)

type Loan struct {
	UserID         string
	Principal      int64
	TotalDue       int64
	Paid           int64
	BorrowedAt     int64
	DueAt          int64
	PenaltyDays    int
	LastRemindedAt int64
	ChatJID        string
}

// LoanStore menyimpan pinjaman koin dari kas bot.
type LoanStore interface {
	GetLoan(userID string) (Loan, bool, error)
	SetLoanChatJID(userID, chatJID string) error
	ApplyLoanPenalty(userID string, nowMs int64) (Loan, bool, int64, error)
	CollectOverdueLoan(userID string, maxTake, nowMs int64) (collected, remaining int64, err error)
	DueLoans(nowMs int64) ([]Loan, error)
	MarkLoanReminded(userID string, nowMs int64) error
	BorrowCoins(userID string, amount, totalDue, now, dueAt int64) (int64, error)
	RepayLoan(userID string, amount int64) (paidNow, remaining, newBalance int64, err error)
}

func (db *DB) GetLoan(userID string) (Loan, bool, error) {
	l := Loan{UserID: userID}
	err := db.sql.QueryRow(`SELECT principal, total_due, paid, borrowed_at, due_at, penalty_days, last_reminded_at, chat_jid FROM loans WHERE user_id = ?`, userID).
		Scan(&l.Principal, &l.TotalDue, &l.Paid, &l.BorrowedAt, &l.DueAt, &l.PenaltyDays, &l.LastRemindedAt, &l.ChatJID)
	if errors.Is(err, sql.ErrNoRows) {
		return l, false, nil
	}
	if err != nil {
		return Loan{}, false, err
	}
	return l, true, nil
}

func (db *DB) SetLoanChatJID(userID, chatJID string) error {
	_, err := db.sql.Exec(`UPDATE loans SET chat_jid = ? WHERE user_id = ?`, chatJID, userID)
	return err
}

const loanDayMs int64 = 24 * 3600 * 1000

// ApplyLoanPenalty menambahkan denda +5% per hari telat (maks. 10 hari) secara atomik.
func (db *DB) ApplyLoanPenalty(userID string, nowMs int64) (Loan, bool, int64, error) {
	tx, err := db.sql.Begin()
	if err != nil {
		return Loan{}, false, 0, err
	}
	defer tx.Rollback()

	l := Loan{UserID: userID}
	err = tx.QueryRow(`SELECT principal, total_due, paid, borrowed_at, due_at, penalty_days, last_reminded_at, chat_jid FROM loans WHERE user_id = ?`, userID).
		Scan(&l.Principal, &l.TotalDue, &l.Paid, &l.BorrowedAt, &l.DueAt, &l.PenaltyDays, &l.LastRemindedAt, &l.ChatJID)
	if errors.Is(err, sql.ErrNoRows) {
		return l, false, 0, nil
	}
	if err != nil {
		return Loan{}, false, 0, err
	}
	if nowMs <= l.DueAt {
		return l, true, 0, nil
	}
	daysLate := int((nowMs - l.DueAt) / loanDayMs)
	if daysLate > 10 {
		daysLate = 10
	}
	if daysLate <= l.PenaltyDays {
		return l, true, 0, nil
	}
	var addedTotal int64
	for d := l.PenaltyDays; d < daysLate; d++ {
		rem := l.TotalDue - l.Paid
		if rem <= 0 {
			break
		}
		pen := rem * 5 / 100
		if pen < 1 {
			pen = 1
		}
		l.TotalDue += pen
		addedTotal += pen
	}
	l.PenaltyDays = daysLate
	if _, err := tx.Exec(`UPDATE loans SET total_due = ?, penalty_days = ? WHERE user_id = ?`, l.TotalDue, l.PenaltyDays, userID); err != nil {
		return Loan{}, false, 0, err
	}
	if err := tx.Commit(); err != nil {
		return Loan{}, false, 0, err
	}
	return l, true, addedTotal, nil
}

// CollectOverdueLoan memotong otomatis pemasukan pengguna untuk melunasi pinjaman yang telat.
func (db *DB) CollectOverdueLoan(userID string, maxTake, nowMs int64) (collected, remaining int64, err error) {
	if maxTake <= 0 {
		return 0, 0, nil
	}
	if _, _, _, err := db.ApplyLoanPenalty(userID, nowMs); err != nil {
		return 0, 0, err
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()

	var totalDue, paid, dueAt int64
	err = tx.QueryRow(`SELECT total_due, paid, due_at FROM loans WHERE user_id = ?`, userID).
		Scan(&totalDue, &paid, &dueAt)
	if errors.Is(err, sql.ErrNoRows) || nowMs <= dueAt {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, err
	}
	owed := totalDue - paid
	if owed <= 0 {
		_, _ = tx.Exec(`DELETE FROM loans WHERE user_id = ?`, userID)
		return 0, 0, tx.Commit()
	}

	var bal int64
	_ = tx.QueryRow(`SELECT COALESCE((SELECT coins FROM wallets WHERE user_id = ?), 0)`, userID).Scan(&bal)
	take := owed
	if maxTake < take {
		take = maxTake
	}
	if bal < take {
		take = bal
	}
	if take <= 0 {
		return 0, owed, nil
	}

	if _, err := tx.Exec(`UPDATE wallets SET coins = coins - ? WHERE user_id = ? AND coins >= ?`, take, userID, take); err != nil {
		return 0, 0, err
	}
	if _, err := tx.Exec(`INSERT INTO bot_pool (id, coins) VALUES (1, ?)
		ON CONFLICT(id) DO UPDATE SET coins = coins + excluded.coins`, take); err != nil {
		return 0, 0, err
	}
	if err := recordLedgerTx(tx, userID, "bayar_pinjam", -take, nowMs); err != nil {
		return 0, 0, err
	}
	remaining = owed - take
	if remaining <= 0 {
		if _, err := tx.Exec(`DELETE FROM loans WHERE user_id = ?`, userID); err != nil {
			return 0, 0, err
		}
		remaining = 0
	} else {
		if _, err := tx.Exec(`UPDATE loans SET paid = paid + ? WHERE user_id = ?`, take, userID); err != nil {
			return 0, 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return take, remaining, nil
}

func (db *DB) DueLoans(nowMs int64) ([]Loan, error) {
	cutoff := nowMs - loanDayMs
	rows, err := db.sql.Query(`SELECT user_id, principal, total_due, paid, borrowed_at, due_at, penalty_days, last_reminded_at, chat_jid
		FROM loans WHERE due_at <= ? AND chat_jid != '' AND (last_reminded_at = 0 OR last_reminded_at <= ?)`, nowMs, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Loan
	for rows.Next() {
		var l Loan
		if err := rows.Scan(&l.UserID, &l.Principal, &l.TotalDue, &l.Paid, &l.BorrowedAt, &l.DueAt, &l.PenaltyDays, &l.LastRemindedAt, &l.ChatJID); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (db *DB) MarkLoanReminded(userID string, nowMs int64) error {
	_, err := db.sql.Exec(`UPDATE loans SET last_reminded_at = ? WHERE user_id = ?`, nowMs, userID)
	return err
}

// BorrowCoins meminjamkan koin dari kas bot ke dompet pengguna secara atomik.
func (db *DB) BorrowCoins(userID string, amount, totalDue, now, dueAt int64) (int64, error) {
	if amount <= 0 || totalDue < amount {
		return 0, ErrInvalidAmount
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var exists int
	err = tx.QueryRow(`SELECT 1 FROM loans WHERE user_id = ?`, userID).Scan(&exists)
	if err == nil {
		return 0, ErrLoanActive
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}

	res, err := tx.Exec(`UPDATE bot_pool SET coins = coins - ? WHERE id = 1 AND coins >= ?`, amount, amount)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, ErrPoolInsufficient
	}

	if _, err := tx.Exec(`INSERT INTO loans (user_id, principal, total_due, paid, borrowed_at, due_at) VALUES (?, ?, ?, 0, ?, ?)`,
		userID, amount, totalDue, now, dueAt); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`INSERT INTO wallets (user_id, coins, last_daily) VALUES (?, ?, '')
		ON CONFLICT(user_id) DO UPDATE SET coins = coins + excluded.coins`, userID, amount); err != nil {
		return 0, err
	}
	if err := recordLedgerTx(tx, userID, "pinjam", amount, now); err != nil {
		return 0, err
	}
	var balance int64
	if err := tx.QueryRow(`SELECT coins FROM wallets WHERE user_id = ?`, userID).Scan(&balance); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return balance, nil
}

// RepayLoan membayar sebagian atau seluruh pinjaman secara atomik dan mengembalikan
// koin ke kas bot. Jika amount <= 0, seluruh sisa hutang dilunasi.
func (db *DB) RepayLoan(userID string, amount int64) (paidNow, remaining, newBalance int64, err error) {
	tx, err := db.sql.Begin()
	if err != nil {
		return 0, 0, 0, err
	}
	defer tx.Rollback()

	var totalDue, paid int64
	err = tx.QueryRow(`SELECT total_due, paid FROM loans WHERE user_id = ?`, userID).Scan(&totalDue, &paid)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, 0, ErrLoanNotFound
	}
	if err != nil {
		return 0, 0, 0, err
	}
	owed := totalDue - paid
	if owed <= 0 {
		owed = 0
	}
	pay := owed
	if amount > 0 && amount < owed {
		pay = amount
	}
	if pay <= 0 {
		if _, err := tx.Exec(`DELETE FROM loans WHERE user_id = ?`, userID); err != nil {
			return 0, 0, 0, err
		}
		var bal int64
		_ = tx.QueryRow(`SELECT coins FROM wallets WHERE user_id = ?`, userID).Scan(&bal)
		return 0, 0, bal, tx.Commit()
	}

	res, err := tx.Exec(`UPDATE wallets SET coins = coins - ? WHERE user_id = ? AND coins >= ?`, pay, userID, pay)
	if err != nil {
		return 0, 0, 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, 0, 0, err
	}
	if n == 0 {
		return 0, 0, 0, ErrInsufficient
	}

	if _, err := tx.Exec(`INSERT INTO bot_pool (id, coins) VALUES (1, ?)
		ON CONFLICT(id) DO UPDATE SET coins = coins + excluded.coins`, pay); err != nil {
		return 0, 0, 0, err
	}
	if err := recordLedgerTx(tx, userID, "bayar_pinjam", -pay, time.Now().UnixMilli()); err != nil {
		return 0, 0, 0, err
	}

	remaining = owed - pay
	if remaining <= 0 {
		if _, err := tx.Exec(`DELETE FROM loans WHERE user_id = ?`, userID); err != nil {
			return 0, 0, 0, err
		}
		remaining = 0
	} else {
		if _, err := tx.Exec(`UPDATE loans SET paid = paid + ? WHERE user_id = ?`, pay, userID); err != nil {
			return 0, 0, 0, err
		}
	}

	if err := tx.QueryRow(`SELECT coins FROM wallets WHERE user_id = ?`, userID).Scan(&newBalance); err != nil {
		return 0, 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, 0, err
	}
	return pay, remaining, newBalance, nil
}
