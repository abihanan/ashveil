package bot

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow/types"

	"ashveil/internal/commands"
)

func sentTexts(wa *fakeWA) []string {
	out := make([]string, 0, len(wa.sent))
	for _, m := range wa.sent {
		out = append(out, m.GetExtendedTextMessage().GetText())
	}
	return out
}

var kuismathPromptRe = regexp.MustCompile(`Berapa (\d+) ([+\-]) (\d+)\?`)

func TestHandleGameKuismathWinThroughPlainTextRewards(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	chat := types.NewJID("628333", types.DefaultUserServer)

	var want string
	for i := 0; i < 100 && want == ""; i++ {
		if err := b.processMessage(messageEvent(".kuismath mudah", chat)); err != nil {
			t.Fatalf("mulai kuismath: %v", err)
		}
		prompt := sentTexts(wa)[len(wa.sent)-1]
		m := kuismathPromptRe.FindStringSubmatch(prompt)
		if m == nil {
			// Soal jenis lain: tutup dengan jawaban salah lalu coba lagi.
			if err := b.processMessage(messageEvent("-999999", chat)); err != nil {
				t.Fatalf("tutup kuismath: %v", err)
			}
			continue
		}
		a, _ := strconv.Atoi(m[1])
		c, _ := strconv.Atoi(m[3])
		n := a + c
		if m[2] == "-" {
			n = a - c
		}
		want = strconv.Itoa(n)
	}
	if want == "" {
		t.Fatal("tidak mendapat soal aritmetika dalam 100 percobaan")
	}
	before := len(wa.sent)
	if err := b.processMessage(messageEvent(want, chat)); err != nil {
		t.Fatalf("jawab kuismath: %v", err)
	}
	if len(wa.sent) != before+1 {
		t.Fatalf("pesan terkirim = %d, mau %d", len(wa.sent), before+1)
	}
	reply := sentTexts(wa)[len(wa.sent)-1]
	if !strings.Contains(reply, "🎉 Benar!") || !strings.Contains(reply, "+5 koin") {
		t.Errorf("balasan benar = %q", reply)
	}
	coins, err := b.wallet.Wallet(walletID(messageEvent(".", chat).Info))
	if err != nil {
		t.Fatal(err)
	}
	if coins != commands.DifficultyMudah.RewardCoins() {
		t.Errorf("saldo = %d, mau %d", coins, commands.DifficultyMudah.RewardCoins())
	}
	if b.games.Active(historyKey(messageEvent(".", chat).Info)) {
		t.Error("state harus terhapus setelah menang")
	}
}

func TestHandleGameWrongAnswerKeepsState(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	chat := types.NewJID("628444", types.DefaultUserServer)

	if err := b.processMessage(messageEvent(".tebakbendera mudah", chat)); err != nil {
		t.Fatalf("mulai tebakbendera: %v", err)
	}
	if err := b.processMessage(messageEvent(".tebakbendera pasti salah xyz", chat)); err != nil {
		t.Fatalf("jawab salah: %v", err)
	}
	reply := sentTexts(wa)[1]
	if reply != "❌ Bukan, coba lagi! Sisa 4 kesempatan." {
		t.Errorf("balasan salah = %q", reply)
	}
	key := historyKey(messageEvent(".", chat).Info)
	if !b.games.Active(key) {
		t.Error("state harus tetap aktif setelah jawaban salah")
	}
	if coins, _ := b.wallet.Wallet(walletID(messageEvent(".", chat).Info)); coins != 0 {
		t.Errorf("saldo salah = %d, mau 0", coins)
	}
}

func TestHandleGameActiveEmptyArgsAndInvalidNumber(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	chat := types.NewJID("628555", types.DefaultUserServer)

	if err := b.processMessage(messageEvent(".tebakangka", chat)); err != nil {
		t.Fatalf("mulai tebakangka: %v", err)
	}
	if err := b.processMessage(messageEvent(".tebakangka", chat)); err != nil {
		t.Fatalf("tebakangka kosong: %v", err)
	}
	if err := b.processMessage(messageEvent(".tebakangka abc", chat)); err != nil {
		t.Fatalf("tebakangka bukan angka: %v", err)
	}
	// Perintah game lain tidak boleh menimpa state; argumennya diproses sebagai
	// jawaban game tebakangka yang sedang berjalan.
	if err := b.processMessage(messageEvent(".tebak abc", chat)); err != nil {
		t.Fatalf("perintah lain: %v", err)
	}
	got := sentTexts(wa)
	if len(got) != 4 {
		t.Fatalf("pesan terkirim = %d, mau 4: %v", len(got), got)
	}
	if !strings.Contains(got[0], "Tebak angka 1-100") {
		t.Errorf("prompt = %q", got[0])
	}
	if got[1] != "Masih ada game tebak angka berjalan. Kirim tebakanmu." {
		t.Errorf("pesan game berjalan = %q", got[1])
	}
	if got[2] != "Tebakan harus berupa angka." {
		t.Errorf("pesan bukan angka = %q", got[2])
	}
	if got[3] != "Tebakan harus berupa angka." {
		t.Errorf("perintah game lain tidak boleh menimpa state: %q", got[3])
	}
}

func TestHandleGameDisabledInGroup(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	chat := types.NewJID("12345", types.GroupServer)
	if err := b.settings.SetGroupSetting(chat.ToNonAD().String(), "game", false); err != nil {
		t.Fatal(err)
	}
	evt := messageEvent(".tebak", chat)
	evt.Info.IsGroup = true
	if err := b.processMessage(evt); err != nil {
		t.Fatalf("processMessage: %v", err)
	}
	if got := sentTexts(wa); len(got) != 1 || got[0] != "Fitur game sedang dimatikan di grup ini oleh admin." {
		t.Errorf("balasan grup = %v", got)
	}
	if b.games.Active(historyKey(evt.Info)) {
		t.Error("game tidak boleh dimulai saat fitur dimatikan")
	}
}
