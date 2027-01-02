package bot

import (
	"context"
	"errors"
	"testing"

	"go.mau.fi/whatsmeow/types"

	"ashveil/internal/commands"
	"ashveil/internal/db"
)

func commandsMissionRewardsForTest() map[string]commands.MissionReward {
	return commands.DailyMissionRewards()
}

// fakeSettings adalah adapter in-memory untuk SettingsStore.
type fakeSettings struct {
	values map[string]string
	groups map[string]bool
	modes  map[string]string
	err    error
}

func (f *fakeSettings) GetSetting(key string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return f.values[key], nil
}

func (f *fakeSettings) SetSetting(key, value string) error {
	if f.err != nil {
		return f.err
	}
	if f.values == nil {
		f.values = map[string]string{}
	}
	f.values[key] = value
	return nil
}

func (f *fakeSettings) SetGroupSetting(jid, category string, enabled bool) error {
	if f.err != nil {
		return f.err
	}
	if f.groups == nil {
		f.groups = map[string]bool{}
	}
	f.groups[jid+"|"+category] = enabled
	return nil
}

func (f *fakeSettings) IsGroupCategoryEnabled(jid, category string) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	v, ok := f.groups[jid+"|"+category]
	if !ok {
		return true, nil
	}
	return v, nil
}

func (f *fakeSettings) SetGroupMode(jid, mode string) error {
	if f.err != nil {
		return f.err
	}
	if f.modes == nil {
		f.modes = map[string]string{}
	}
	f.modes[jid] = mode
	return nil
}

func (f *fakeSettings) GetGroupMode(jid string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return f.modes[jid], nil
}

// fakeWallet adalah adapter in-memory untuk WalletStore.
type fakeWallet struct {
	coins map[string]int64
	pool  int64
	added []int64
	err   error
}

func (f *fakeWallet) Wallet(userID string) (int64, error) { return f.coins[userID], nil }

func (f *fakeWallet) AddCoins(userID string, amount int64) error {
	if f.err != nil {
		return f.err
	}
	if f.coins == nil {
		f.coins = map[string]int64{}
	}
	f.coins[userID] += amount
	f.added = append(f.added, amount)
	return nil
}

func (f *fakeWallet) AddCoinsWithCap(userID string, amount int64, exempt bool) (int64, bool, error) {
	if f.err != nil {
		return 0, false, f.err
	}
	if f.coins == nil {
		f.coins = map[string]int64{}
	}
	f.coins[userID] += amount
	f.added = append(f.added, amount)
	return f.coins[userID], false, nil
}

func (f *fakeWallet) DebitCoins(userID string, amount int64) error {
	if f.coins[userID] < amount {
		return db.ErrInsufficient
	}
	f.coins[userID] -= amount
	return nil
}

func (f *fakeWallet) DailyClaim(userID, date string, base, bonus, maxBonusDays int64) (db.DailyResult, error) {
	return db.DailyResult{Coins: f.coins[userID], Streak: 1}, nil
}

func (f *fakeWallet) TransferCoins(from, to string, amount, tax int64) error { return nil }
func (f *fakeWallet) Ledger(userID string, limit int) ([]db.LedgerEntry, error) {
	return nil, nil
}
func (f *fakeWallet) AdjustPool(delta int64, source string) (int64, error) {
	f.pool += delta
	return f.pool, nil
}
func (f *fakeWallet) WithdrawCoins(userID string, amount int64) (int64, error) {
	if f.coins[userID] < amount {
		return 0, db.ErrInsufficient
	}
	f.coins[userID] -= amount
	return f.coins[userID], nil
}
func (f *fakeWallet) RecordTax(amount int64) error      { return nil }
func (f *fakeWallet) Bank(userID string) (int64, error) { return 0, nil }
func (f *fakeWallet) DepositBank(userID string, amount int64) (int64, int64, error) {
	return f.coins[userID], 0, nil
}
func (f *fakeWallet) WithdrawBank(userID string, amount int64) (int64, int64, error) {
	return f.coins[userID], 0, nil
}
func (f *fakeWallet) TopWallets(limit int) ([]db.Wallet, error) { return nil, nil }

func (f *fakeWallet) WalletRank(userID string) (rank, total int, err error) { return 1, 1, nil }

func (f *fakeWallet) BotPool() (int64, error) { return f.pool, nil }

func (f *fakeWallet) AddBotPool(amount int64) error {
	f.pool += amount
	return nil
}

func (f *fakeWallet) RobPenaltyToPool(attackerID string, penalty int64) (int64, error) {
	return f.coins[attackerID], nil
}

func (f *fakeWallet) MintCoins(userID string, amount int64, source string) error {
	return f.AddCoins(userID, amount)
}

func (f *fakeWallet) ApplyWealthTax(userID, date string, threshold, percent int64) (int64, int64, error) {
	if f.err != nil {
		return 0, 0, f.err
	}
	bal := f.coins[userID]
	if bal <= threshold {
		return 0, bal, nil
	}
	tax := (bal - threshold) * percent / 100
	if tax < 1 {
		tax = 1
	}
	f.coins[userID] -= tax
	f.pool += tax
	return tax, f.coins[userID], nil
}

func (f *fakeWallet) StakeToPool(userID string, stake, maxPayout int64, source string) error {
	if f.err != nil {
		return f.err
	}
	if f.coins[userID] < stake {
		return db.ErrInsufficient
	}
	if maxPayout > 0 && f.pool+stake < maxPayout {
		return db.ErrPoolInsufficient
	}
	f.coins[userID] -= stake
	f.pool += stake
	return nil
}

func (f *fakeWallet) CreditFromPool(userID string, amount int64, source string) (int64, error) {
	if f.err != nil {
		return 0, f.err
	}
	granted := amount
	if granted > f.pool {
		granted = f.pool
	}
	if granted <= 0 {
		return 0, nil
	}
	f.pool -= granted
	if f.coins == nil {
		f.coins = map[string]int64{}
	}
	f.coins[userID] += granted
	return granted, nil
}

func (f *fakeWallet) ClaimFreeGameReward(userID, date string, amount, cap int64) (int64, error) {
	if f.err != nil {
		return 0, f.err
	}
	if f.coins == nil {
		f.coins = map[string]int64{}
	}
	f.coins[userID] += amount
	f.added = append(f.added, amount)
	return amount, nil
}

func (f *fakeWallet) EconomyStats(dayStartMs, dayEndMs int64) (db.EconomyStats, error) {
	return db.EconomyStats{PoolTotal: f.pool}, nil
}

func (f *fakeWallet) GetBusinessMigrated(userID string) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	return false, nil
}

func (f *fakeWallet) SetBusinessMigrated(userID string) error {
	if f.err != nil {
		return f.err
	}
	return nil
}

func (f *fakeWallet) GetNetWorth(userID string) (netWorth int64, err error) {
	if f.err != nil {
		return 0, f.err
	}
	if f.coins == nil {
		return 0, nil
	}
	return f.coins[userID], nil
}

func (f *fakeWallet) GetDailyJob(userID string) (jobID string, lastClaim int64, err error) {
	if f.err != nil {
		return "", 0, f.err
	}
	return "", 0, nil
}

func (f *fakeWallet) SetDailyJob(userID, jobID string, nowMs int64) error {
	if f.err != nil {
		return f.err
	}
	return nil
}

func (f *fakeWallet) ResetDailyJob(userID string) error {
	if f.err != nil {
		return f.err
	}
	return nil
}

func (f *fakeWallet) IncrementJobProgress(userID, date, jobID string) error {
	if f.err != nil {
		return f.err
	}
	return nil
}

func (f *fakeWallet) GetRobberyOffenseCount(userID string) (count int, lastAt int64, err error) {
	if f.err != nil {
		return 0, 0, f.err
	}
	return 0, 0, nil
}

func (f *fakeWallet) RecordRobberyAttempt(robberID, victimID, groupJID string, success, caught, fine int64, nowMs int64) error {
	if f.err != nil {
		return f.err
	}
	return nil
}

func TestSettingsSeamDrivesTTSChatToggle(t *testing.T) {
	store := &fakeSettings{}
	s := newAISettings(configForTest(), store, nil)
	if s.chatTTS() {
		t.Fatal("default tts chat AI harus off")
	}
	if err := store.SetSetting(settingAIChatTTS, "on"); err != nil {
		t.Fatal(err)
	}
	if !s.chatTTS() {
		t.Error("chatTTS harus membaca SettingsStore palsu")
	}
}

func TestSettingsSeamErrorDefaults(t *testing.T) {
	store := &fakeSettings{err: errors.New("rusak")}
	b := &bot{settings: store}
	b.aiSettings = newAISettings(configForTest(), store, nil)
	if !b.aiSettings.chatEnabled() {
		t.Error("error baca aichat harus default on")
	}
	if b.aiSettings.chatTTS() {
		t.Error("error baca aichat_tts harus default off")
	}
	if !b.aiChatAllowed(types.NewJID("123", types.GroupServer), true) {
		t.Error("error baca setting grup harus default on (selama aichat on)")
	}
}

func TestWalletSeamDrivesAddKoin(t *testing.T) {
	w := &fakeWallet{coins: map[string]int64{"628222": 50}}
	wa := &fakeWA{}
	b := &bot{wallet: w, settings: &fakeSettings{}, wa: wa, presence: map[string]bool{}}
	b.cfg.OwnerNumber = "628222"
	chat := types.NewJID("628222", types.DefaultUserServer)
	evt := messageEvent(".addkoin 25", chat)
	evt.Info.Sender = chat

	if err := b.handleAddCoins(&cmdRequest{ctx: context.Background(), evt: evt, chat: chat, args: "628222 25", info: evt.Info}); err != nil {
		t.Fatalf("handleAddCoins: %v", err)
	}
	if len(w.added) != 1 || w.added[0] != 25 {
		t.Errorf("AddCoins dipanggil dengan %v, mau [25]", w.added)
	}
	if w.coins["628222"] != 75 {
		t.Errorf("saldo = %d, mau 75", w.coins["628222"])
	}
	if len(wa.sent) != 1 {
		t.Errorf("pesan terkirim = %d, mau 1", len(wa.sent))
	}
}

func TestWalletSeamInsufficientError(t *testing.T) {
	w := &fakeWallet{coins: map[string]int64{"628222": 0}}
	if err := w.DebitCoins("628222", 10); !errors.Is(err, db.ErrInsufficient) {
		t.Fatalf("err = %v, mau ErrInsufficient", err)
	}
}

func TestCommandsMissionRewardOwnedByCommands(t *testing.T) {
	// commands.MissionReward tidak bergantung pada paket db.
	rewards := commandsMissionRewardsForTest()
	if len(rewards) == 0 {
		t.Fatal("hadiah misi harian kosong")
	}
	for key, r := range rewards {
		if key == "" || r.Target <= 0 || r.Reward <= 0 {
			t.Errorf("hadiah misi %q tidak valid: %+v", key, r)
		}
	}
}
