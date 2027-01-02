package bot

import (
	"strings"
	"testing"

	"go.mau.fi/whatsmeow/types"

	"ashveil/internal/commands"
)

func ownerJID() types.JID {
	return types.NewJID("628111", types.DefaultUserServer)
}

func TestModeRegistryRules(t *testing.T) {
	uni := modeLookup[modeUniversal]
	mc := modeLookup[modeMinecraft]
	if uni == nil || mc == nil {
		t.Fatal("mode universal dan minecraft harus terdaftar")
	}
	if len(uni.infos) != len(commandRegistry) {
		t.Fatalf("mode universal harus memuat semua perintah: %d != %d", len(uni.infos), len(commandRegistry))
	}
	for _, name := range []string{"ping", "menu", "help", "setmode"} {
		if _, ok := mc.lookup[name]; !ok {
			t.Errorf("perintah inti .%s harus aktif di mode minecraft", name)
		}
	}
	for _, e := range commandRegistry {
		if alwaysActiveCategory(e.Info.Category) {
			if got, ok := mc.lookup[e.Info.Name]; !ok || got.Info.Name != e.Info.Name {
				t.Errorf("perintah %s kategori %s harus selalu aktif di mode minecraft", e.Info.Name, e.Info.Category)
			}
		}
	}
	for _, name := range []string{"saldo", "stiker", "tebak", "bj", "download", "daily"} {
		if _, ok := mc.lookup[name]; ok {
			t.Errorf("perintah universal .%s tidak boleh aktif di mode minecraft", name)
		}
	}
	// Setiap metadata di menu mode harus bisa dijalankan lewat lookup mode itu.
	full := commands.MenuText(mc.infos, "lengkap")
	for _, info := range mc.infos {
		if info.Name == "" || info.Usage == "" || info.Help == "" || info.Category == "" {
			t.Errorf("metadata perintah mode belum lengkap: %+v", info)
		}
		for _, tok := range append([]string{info.Name}, info.Aliases...) {
			if e, ok := mc.lookup[tok]; !ok || e.Info.Name != info.Name {
				t.Errorf("token %q di mode minecraft tidak mengarah ke %q", tok, info.Name)
			}
		}
		token := info.Menu
		if token == "" {
			token = "." + info.Name
		}
		if !strings.Contains(full, token) {
			t.Errorf("menu lengkap mode minecraft tidak memuat %s", token)
		}
	}
	// Mode tak dikenal jatuh ke universal.
	if got := modeInfos("tidakada"); len(got) != len(commandInfoList) {
		t.Errorf("mode tak dikenal harus memakai menu universal")
	}
}

func TestSetModeByOwnerAndBack(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	group := types.NewJID("12345", types.GroupServer)

	if err := b.processMessage(groupMessage(".setmode", group, ownerJID(), "Owner")); err != nil {
		t.Fatalf("processMessage .setmode: %v", err)
	}
	info := lastSentText(t, wa)
	if !strings.Contains(info, "Mode grup ini: universal") || !strings.Contains(info, "- minecraft:") || !strings.Contains(info, ".setmode <nama>") {
		t.Errorf("info mode = %q", info)
	}

	if err := b.processMessage(groupMessage(".setmode minecraft", group, ownerJID(), "Owner")); err != nil {
		t.Fatalf("processMessage .setmode minecraft: %v", err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "Mode grup ini sekarang: minecraft") {
		t.Errorf("balasan ganti mode = %q", got)
	}
	if got := b.groupMode(group, true); got != modeMinecraft {
		t.Errorf("groupMode = %q, mau minecraft", got)
	}

	// Ganti ke mode yang sama tidak menulis ulang, cukup memberi tahu.
	if err := b.processMessage(groupMessage(".setmode minecraft", group, ownerJID(), "Owner")); err != nil {
		t.Fatalf("processMessage setmode sama: %v", err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "sudah memakai mode minecraft") {
		t.Errorf("balasan mode sama = %q", got)
	}

	if err := b.processMessage(groupMessage(".setmode UNIVERSAL", group, ownerJID(), "Owner")); err != nil {
		t.Fatalf("processMessage .setmode universal: %v", err)
	}
	if got := b.groupMode(group, true); got != modeUniversal {
		t.Errorf("groupMode setelah kembali = %q, mau universal", got)
	}

	if err := b.processMessage(groupMessage(".setmode ngawur", group, ownerJID(), "Owner")); err != nil {
		t.Fatalf("processMessage .setmode ngawur: %v", err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "Mode tidak dikenal: ngawur") || !strings.Contains(got, "universal, minecraft") {
		t.Errorf("balasan mode tak dikenal = %q", got)
	}
	if got := b.groupMode(group, true); got != modeUniversal {
		t.Errorf("mode tak dikenal tidak boleh mengubah mode aktif: %q", got)
	}
}

func TestSetModePermissionAndPrivate(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	group := types.NewJID("12345", types.GroupServer)

	// Anggota biasa (bukan owner, bukan admin) ditolak.
	member := types.NewJID("628222", types.DefaultUserServer)
	if err := b.processMessage(groupMessage(".setmode minecraft", group, member, "Member")); err != nil {
		t.Fatalf("processMessage member: %v", err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "Hanya admin grup atau pemilik bot") {
		t.Errorf("balasan anggota biasa = %q", got)
	}
	if got := b.groupMode(group, true); got != modeUniversal {
		t.Errorf("mode tidak boleh berubah oleh anggota biasa: %q", got)
	}

	// Di chat pribadi perintah ini ditolak dengan pesan khusus grup.
	private := types.NewJID("628111", types.DefaultUserServer)
	if err := b.processMessage(messageEvent(".setmode minecraft", private)); err != nil {
		t.Fatalf("processMessage pribadi: %v", err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "hanya bisa dipakai di grup") {
		t.Errorf("balasan chat pribadi = %q", got)
	}
}

func TestMinecraftModeRoutingMenuAndHelp(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	group := types.NewJID("12345", types.GroupServer)
	member := types.NewJID("628222", types.DefaultUserServer)
	if err := b.settings.SetGroupMode(group.ToNonAD().String(), modeMinecraft); err != nil {
		t.Fatal(err)
	}

	// Perintah universal non-inti ditolak jelas (bukan diam).
	if err := b.processMessage(groupMessage(".saldo", group, member, "Member")); err != nil {
		t.Fatalf("processMessage .saldo: %v", err)
	}
	if got := lastSentText(t, wa); got != "Perintah .saldo tidak tersedia di mode minecraft. Ketik .menu untuk lihat perintah mode ini." {
		t.Errorf("balasan .saldo di mode minecraft = %q", got)
	}

	// Perintah inti tetap jalan.
	if err := b.processMessage(groupMessage(".ping", group, member, "Member")); err != nil {
		t.Fatalf("processMessage .ping: %v", err)
	}
	if got := lastSentText(t, wa); got != "pong" {
		t.Errorf("balasan .ping = %q", got)
	}

	// Menu dan help membaca registry mode aktif.
	if err := b.processMessage(groupMessage(".menu", group, member, "Member")); err != nil {
		t.Fatalf("processMessage .menu: %v", err)
	}
	menu := lastSentText(t, wa)
	for _, want := range []string{".ping", ".menu", ".help", ".setmode"} {
		if !strings.Contains(menu, want) {
			t.Errorf("menu mode minecraft tidak memuat %s: %q", want, menu)
		}
	}
	for _, notWant := range []string{".saldo", ".stiker", ".tebak ", ".download"} {
		if strings.Contains(menu, notWant) {
			t.Errorf("menu mode minecraft tidak boleh memuat %s: %q", notWant, menu)
		}
	}

	if err := b.processMessage(groupMessage(".help setmode", group, member, "Member")); err != nil {
		t.Fatalf("processMessage .help setmode: %v", err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, ".setmode [nama]") {
		t.Errorf("help setmode di mode minecraft = %q", got)
	}
	if err := b.processMessage(groupMessage(".help saldo", group, member, "Member")); err != nil {
		t.Fatalf("processMessage .help saldo: %v", err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "tidak tersedia di mode minecraft") {
		t.Errorf("help saldo di mode minecraft = %q", got)
	}

	// Perintah yang memang tak dikenal di grup tetap diam.
	before := len(wa.sent)
	if err := b.processMessage(groupMessage(".ngawur", group, member, "Member")); err != nil {
		t.Fatalf("processMessage .ngawur: %v", err)
	}
	if len(wa.sent) != before {
		t.Errorf("perintah tak dikenal di grup harus diam, terkirim %d pesan", len(wa.sent)-before)
	}
}

func TestUniversalModeBehaviorUnchanged(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	group := types.NewJID("12345", types.GroupServer)
	member := types.NewJID("628222", types.DefaultUserServer)

	if err := b.processMessage(groupMessage(".saldo", group, member, "Member")); err != nil {
		t.Fatalf("processMessage .saldo: %v", err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "Saldo koin kamu: 0") {
		t.Errorf("grup universal .saldo = %q", got)
	}
	if err := b.processMessage(groupMessage(".menu", group, member, "Member")); err != nil {
		t.Fatalf("processMessage .menu: %v", err)
	}
	if menu := lastSentText(t, wa); !strings.Contains(menu, ".saldo") {
		t.Errorf("menu universal harus tetap memuat .saldo: %q", menu)
	}

	// Chat pribadi selalu universal walau grup memakai mode lain.
	if err := b.settings.SetGroupMode(group.ToNonAD().String(), modeMinecraft); err != nil {
		t.Fatal(err)
	}
	private := types.NewJID("628222", types.DefaultUserServer)
	if err := b.processMessage(messageEvent(".saldo", private)); err != nil {
		t.Fatalf("processMessage pribadi .saldo: %v", err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "Saldo koin kamu: 0") {
		t.Errorf("chat pribadi harus tetap universal: %q", got)
	}
	if got := b.groupMode(private, false); got != modeUniversal {
		t.Errorf("groupMode chat pribadi = %q, mau universal", got)
	}
}

func TestAIMenuOverrideFollowsMode(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)

	uni := b.aiMenuFor(modeUniversal)
	if !strings.Contains(uni.MenuSummary, ".saldo") || !strings.Contains(uni.Menu, ".saldo") {
		t.Errorf("menu AI universal harus memuat .saldo")
	}
	mc := b.aiMenuFor(modeMinecraft)
	if strings.Contains(mc.MenuSummary, ".saldo") || strings.Contains(mc.Menu, ".saldo") {
		t.Errorf("menu AI mode minecraft tidak boleh memuat .saldo: %q", mc.MenuSummary)
	}
	for _, want := range []string{".ping", ".menu", ".help", ".setmode"} {
		if !strings.Contains(mc.MenuSummary, want) {
			t.Errorf("ringkasan menu AI mode minecraft tidak memuat %s: %q", want, mc.MenuSummary)
		}
		if !strings.Contains(mc.Menu, want) {
			t.Errorf("menu lengkap AI mode minecraft tidak memuat %s", want)
		}
	}
}
