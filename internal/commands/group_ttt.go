package commands

import (
	"fmt"
	"strings"
	"time"
)

type tttDuel struct {
	ChallengerID   string
	ChallengerName string
	TargetID       string
	TargetName     string
	Bet            int64
	Board          [9]byte
	Turn           byte   // 'X' (challenger) | 'O' (target)
	Phase          string // waiting | playing
	upd            time.Time
}

func (s *tttDuel) updatedAt() time.Time { return s.upd }

type TttDuelResult struct {
	Text     string
	OK       bool
	Credits  []CoinCredit
	WinnerID string
	LoserID  string
	Draw     bool
	Stake    int64
}

func tttDuelKey(chatKey string) string { return "tttduel:" + chatKey }

func tttDuelStakeText(bet int64) string {
	if bet > 0 {
		return fmt.Sprintf(" dengan taruhan %d koin", bet)
	}
	return " tanpa taruhan"
}

func (g *GameManager) tttDuelWaitingTextLocked(d *tttDuel) string {
	return fmt.Sprintf("❌⭕ %s menantang %s main tic-tac-toe%s!\n%s ketik .ttt terima untuk menerima atau .ttt tolak untuk menolak.",
		d.ChallengerName, d.TargetName, tttDuelStakeText(d.Bet), d.TargetName)
}

func (g *GameManager) tttDuelPlayingTextLocked(d *tttDuel, note string) string {
	var sb strings.Builder
	if note != "" {
		sb.WriteString(note + "\n")
	}
	sb.WriteString(renderTTT(d.Board) + "\n")
	name, mark := d.ChallengerName, byte('X')
	if d.Turn != 'X' {
		name, mark = d.TargetName, 'O'
	}
	sb.WriteString(fmt.Sprintf("Giliran %s (%c): .ttt <1-9> atau .ttt nyerah untuk menyerah", name, mark))
	return sb.String()
}

func (g *GameManager) CreateTttDuel(chatKey, challengerID, challengerName, targetID, targetName string, bet int64) TttDuelResult {
	if bet < 0 {
		return TttDuelResult{Text: "Taruhan harus angka positif."}
	}
	if challengerID == targetID {
		return TttDuelResult{Text: "Tidak bisa menantang diri sendiri."}
	}
	if challengerName == "" {
		challengerName = "Pemain"
	}
	if targetName == "" {
		targetName = "Lawan"
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	key := tttDuelKey(chatKey)
	if g.getLocked(key) != nil {
		return TttDuelResult{Text: "Masih ada duel tic-tac-toe di grup ini. Tunggu selesai atau .ttt tolak."}
	}
	d := &tttDuel{
		ChallengerID:   challengerID,
		ChallengerName: challengerName,
		TargetID:       targetID,
		TargetName:     targetName,
		Bet:            bet,
		Turn:           'X',
		Phase:          "waiting",
		upd:            g.now(),
	}
	g.states[key] = d
	return TttDuelResult{Text: g.tttDuelWaitingTextLocked(d), OK: true}
}

func (g *GameManager) TttDuelChallengeInfo(chatKey string) (bet int64, targetID string, ok bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	d, ok := g.getLocked(tttDuelKey(chatKey)).(*tttDuel)
	if !ok || d.Phase != "waiting" {
		return 0, "", false
	}
	return d.Bet, d.TargetID, true
}

func (g *GameManager) TttDuelStatus(chatKey string) (string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	d, ok := g.getLocked(tttDuelKey(chatKey)).(*tttDuel)
	if !ok {
		return "", false
	}
	if d.Phase == "waiting" {
		return g.tttDuelWaitingTextLocked(d), true
	}
	return g.tttDuelPlayingTextLocked(d, ""), true
}

func (g *GameManager) AcceptTttDuel(chatKey, playerID, playerName string) TttDuelResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	d, ok := g.getLocked(tttDuelKey(chatKey)).(*tttDuel)
	if !ok {
		return TttDuelResult{Text: "Tidak ada tantangan tic-tac-toe di grup ini."}
	}
	if d.Phase != "waiting" {
		return TttDuelResult{Text: "Duel tic-tac-toe sudah berjalan."}
	}
	if playerID != d.TargetID {
		return TttDuelResult{Text: "Tantangan ini bukan untukmu."}
	}
	if playerName != "" {
		d.TargetName = playerName
	}
	d.Phase = "playing"
	d.Board = [9]byte{}
	d.Turn = 'X'
	d.upd = g.now()
	return TttDuelResult{
		Text: g.tttDuelPlayingTextLocked(d, "❌⭕ Duel tic-tac-toe dimulai!"),
		OK:   true,
	}
}

func (g *GameManager) RejectTttDuel(chatKey, playerID string) TttDuelResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	key := tttDuelKey(chatKey)
	d, ok := g.getLocked(key).(*tttDuel)
	if !ok {
		return TttDuelResult{Text: "Tidak ada tantangan tic-tac-toe di grup ini."}
	}
	if playerID != d.TargetID && playerID != d.ChallengerID {
		return TttDuelResult{Text: "Tantangan ini bukan untukmu."}
	}
	if d.Phase != "waiting" {
		return TttDuelResult{Text: "Duel tic-tac-toe sudah berjalan dan tidak bisa ditolak."}
	}
	delete(g.states, key)
	who := d.TargetName
	if playerID == d.ChallengerID {
		who = d.ChallengerName
	}
	text := fmt.Sprintf("❌ Tantangan tic-tac-toe dibatalkan oleh %s.", who)
	var credits []CoinCredit
	if d.Bet > 0 {
		credits = append(credits, CoinCredit{ID: d.ChallengerID, Amount: d.Bet})
		text += fmt.Sprintf(" Taruhan %d koin dikembalikan.", d.Bet)
	}
	return TttDuelResult{Text: text, OK: true, Credits: credits}
}

// ResignTttDuel membuat pemain yang sedang duel menyerah di tengah jalan;
// lawan menang dan mengambil pot taruhan.
func (g *GameManager) ResignTttDuel(chatKey, playerID string) TttDuelResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	key := tttDuelKey(chatKey)
	d, ok := g.getLocked(key).(*tttDuel)
	if !ok {
		return TttDuelResult{Text: "Belum ada duel tic-tac-toe di grup ini."}
	}
	if d.Phase != "playing" {
		return TttDuelResult{Text: "Duel belum dimulai. Pakai .ttt tolak untuk membatalkan tantangan."}
	}
	var loserName, winnerID, winnerName string
	switch playerID {
	case d.ChallengerID:
		loserName, winnerID, winnerName = d.ChallengerName, d.TargetID, d.TargetName
	case d.TargetID:
		loserName, winnerID, winnerName = d.TargetName, d.ChallengerID, d.ChallengerName
	default:
		return TttDuelResult{Text: "Kamu bukan pemain di duel ini."}
	}
	delete(g.states, key)
	text := renderTTT(d.Board) + fmt.Sprintf("\n🏳️ %s menyerah. %s menang!", loserName, winnerName)
	var credits []CoinCredit
	if d.Bet > 0 {
		credits = append(credits, CoinCredit{ID: winnerID, Amount: d.Bet * 2})
		text += fmt.Sprintf(" +%d koin.", d.Bet)
	}
	return TttDuelResult{
		Text:     text,
		OK:       true,
		Credits:  credits,
		WinnerID: winnerID,
		LoserID:  playerID,
		Stake:    d.Bet,
	}
}

func (g *GameManager) MoveTttDuel(chatKey, playerID string, pos int) TttDuelResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	key := tttDuelKey(chatKey)
	d, ok := g.getLocked(key).(*tttDuel)
	if !ok {
		return TttDuelResult{Text: "Belum ada duel tic-tac-toe di grup ini. Tantang dengan .tictactoe @lawan."}
	}
	if d.Phase != "playing" {
		return TttDuelResult{Text: "Duel belum dimulai. Tunggu lawan mengetik .ttt terima."}
	}
	var mark byte
	var moverName string
	switch playerID {
	case d.ChallengerID:
		mark, moverName = 'X', d.ChallengerName
	case d.TargetID:
		mark, moverName = 'O', d.TargetName
	default:
		return TttDuelResult{Text: "Kamu bukan pemain di duel ini."}
	}
	if d.Turn != mark {
		other := d.TargetName
		if mark == 'O' {
			other = d.ChallengerName
		}
		return TttDuelResult{Text: fmt.Sprintf("Bukan giliranmu. Giliran %s.", other)}
	}
	idx := pos - 1
	if idx < 0 || idx > 8 || d.Board[idx] != 0 {
		return TttDuelResult{Text: "Posisi tidak valid atau sudah terisi. Pilih 1-9 yang kosong."}
	}
	d.Board[idx] = mark
	d.upd = g.now()

	winnerID, winnerName, loserID := d.ChallengerID, d.ChallengerName, d.TargetID
	if mark == 'O' {
		winnerID, winnerName, loserID = d.TargetID, d.TargetName, d.ChallengerID
	}
	if tttWinner(d.Board) == mark {
		delete(g.states, key)
		text := renderTTT(d.Board) + fmt.Sprintf("\n🎉 %s menang!", winnerName)
		var credits []CoinCredit
		if d.Bet > 0 {
			credits = append(credits, CoinCredit{ID: winnerID, Amount: d.Bet * 2})
			text += fmt.Sprintf(" +%d koin.", d.Bet)
		}
		return TttDuelResult{
			Text:     text,
			OK:       true,
			Credits:  credits,
			WinnerID: winnerID,
			LoserID:  loserID,
			Stake:    d.Bet,
		}
	}
	if tttFull(d.Board) {
		delete(g.states, key)
		text := renderTTT(d.Board) + "\n🤝 Seri!"
		var credits []CoinCredit
		if d.Bet > 0 {
			credits = append(credits,
				CoinCredit{ID: d.ChallengerID, Amount: d.Bet},
				CoinCredit{ID: d.TargetID, Amount: d.Bet})
			text += " Taruhan dikembalikan."
		}
		return TttDuelResult{
			Text:    text,
			OK:      true,
			Credits: credits,
			Draw:    true,
			Stake:   d.Bet,
		}
	}
	if d.Turn == 'X' {
		d.Turn = 'O'
	} else {
		d.Turn = 'X'
	}
	return TttDuelResult{
		Text: g.tttDuelPlayingTextLocked(d, fmt.Sprintf("%s memilih %d.", moverName, pos)),
		OK:   true,
	}
}
