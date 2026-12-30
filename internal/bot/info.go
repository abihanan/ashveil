package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"ashveil/internal/commands"
	"ashveil/internal/config"
	"ashveil/internal/guard"
)

const (
	settingMode            = "mode"
	settingAutoread        = "autoread"
	settingAIChat          = "aichat"
	settingAIChatTTS       = "aichat_tts"
	settingAINames         = "ainames"
	settingAIPersonalities = "aipersonalities"
	settingPackname        = "packname"
	settingAuthor          = "author"

	maxAINames            = 5
	maxAINameRunes        = 20
	maxAIPersonalityRunes = 300

	personalityFilePath     = "personalities.md"
	maxFilePersonalityRunes = 12000
	personalityDisplayRunes = 300
)

func wibLocation() *time.Location {
	return time.FixedZone("WIB", 7*3600)
}

func (b *bot) isOwner(info types.MessageInfo) bool {
	owner := guard.UserPart(b.cfg.OwnerNumber)
	if owner == "" {
		return false
	}
	cands := []types.JID{info.Sender, info.SenderAlt}
	// di chat pribadi, lawan bicara adalah pengirim; ini juga menutup kasus
	// pesan @lid yang tidak membawa SenderAlt berisi nomor owner.
	if !info.IsGroup && info.Chat.Server != types.GroupServer {
		cands = append(cands, info.Chat)
	}
	var resolve func(types.JID) (types.JID, error)
	if b.client != nil && b.client.Store != nil && b.client.Store.LIDs != nil {
		resolve = func(j types.JID) (types.JID, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			return b.client.Store.LIDs.GetPNForLID(ctx, j.ToNonAD())
		}
	}
	return ownerMatchesJIDs(cands, owner, resolve)
}

func ownerMatchesJIDs(cands []types.JID, owner string, pnForLID func(types.JID) (types.JID, error)) bool {
	for _, j := range cands {
		if j.IsEmpty() {
			continue
		}
		if guard.UserPart(j.String()) == owner {
			return true
		}
		if j.Server == types.HiddenUserServer && pnForLID != nil {
			if pn, err := pnForLID(j); err == nil && guard.UserPart(pn.String()) == owner {
				return true
			}
		}
	}
	return false
}

func (b *bot) selfModeEnabled() bool {
	v, err := b.db.GetSetting(settingMode)
	return err == nil && v == "self"
}

func (b *bot) autoReadEnabled() bool {
	v, err := b.db.GetSetting(settingAutoread)
	return err == nil && v == "on"
}

// aiChatEnabled default-nya on; hanya setting "off" yang mematikan chat AI.
func (b *bot) aiChatEnabled() bool {
	v, err := b.db.GetSetting(settingAIChat)
	if err != nil {
		fmt.Println("[error] baca setting aichat:", err)
		return true
	}
	return v != "off"
}

// aiChatAllowed menggabungkan saklar owner dan pengaturan grup "ai".
func (b *bot) aiChatAllowed(chat types.JID, isGroup bool) bool {
	return b.aiChatEnabled() && b.groupCategoryOn(chat, isGroup, "ai")
}

// ttsChatEnabled default-nya off; hanya setting "on" yang mengirim balasan
// chat AI sebagai pesan suara.
func (b *bot) ttsChatEnabled() bool {
	v, err := b.db.GetSetting(settingAIChatTTS)
	if err != nil {
		fmt.Println("[error] baca setting aichat_tts:", err)
		return false
	}
	return v == "on"
}

func (b *bot) defaultAIName() string {
	if n := strings.TrimSpace(b.cfg.NamaBot); n != "" {
		return n
	}
	return config.DefaultNamaBot
}

// normalizeAINames merapikan daftar nama AI (dipisah koma/titik koma/baris baru),
// membuang duplikat tanpa peduli huruf besar-kecil, dan membatasi jumlahnya.
func normalizeAINames(raw string) ([]string, error) {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	})
	out := make([]string, 0, len(parts))
	seen := map[string]bool{}
	for _, p := range parts {
		name := strings.Join(strings.Fields(p), " ")
		if name == "" {
			continue
		}
		if strings.HasPrefix(name, ".") {
			return nil, fmt.Errorf("nama AI tidak boleh diawali titik")
		}
		if utf8.RuneCountInString(name) > maxAINameRunes {
			return nil, fmt.Errorf("nama AI maksimal %d karakter", maxAINameRunes)
		}
		hasWord := false
		for _, r := range name {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				hasWord = true
				break
			}
		}
		if !hasWord {
			return nil, fmt.Errorf("nama AI harus memuat huruf atau angka")
		}
		key := strings.ToLower(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, name)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("nama AI kosong")
	}
	if len(out) > maxAINames {
		return nil, fmt.Errorf("maksimal %d nama AI", maxAINames)
	}
	return out, nil
}

// aiNames mengembalikan nama AI aktif; default-nya NAMABOT.
func (b *bot) aiNames() []string {
	if b.db != nil {
		v, err := b.db.GetSetting(settingAINames)
		if err != nil {
			fmt.Println("[error] baca setting ainames:", err)
		} else if names, nerr := normalizeAINames(v); nerr == nil {
			return names
		}
	}
	return []string{b.defaultAIName()}
}

func normalizePersonalityText(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// aiPersonalities membaca peta nama AI (huruf kecil) -> kepribadian.
func (b *bot) aiPersonalities() map[string]string {
	out := map[string]string{}
	if b.db == nil {
		return out
	}
	raw, err := b.db.GetSetting(settingAIPersonalities)
	if err != nil {
		fmt.Println("[error] baca setting aipersonalities:", err)
		return out
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return out
	}
	var stored map[string]string
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		fmt.Println("[error] format setting aipersonalities rusak:", err)
		return out
	}
	for k, v := range stored {
		key := strings.ToLower(strings.TrimSpace(k))
		val := normalizePersonalityText(v)
		if key != "" && val != "" {
			out[key] = val
		}
	}
	return out
}

func cleanPersonalities(items map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range items {
		key := strings.ToLower(strings.TrimSpace(k))
		val := normalizePersonalityText(v)
		if key != "" && val != "" {
			out[key] = val
		}
	}
	return out
}

func (b *bot) saveAIPersonalities(items map[string]string) error {
	clean := cleanPersonalities(items)
	if len(clean) == 0 {
		return b.db.SetSetting(settingAIPersonalities, "")
	}
	data, err := json.Marshal(clean)
	if err != nil {
		return err
	}
	return b.db.SetSetting(settingAIPersonalities, string(data))
}

func (b *bot) applyAIPersonalities(items map[string]string) {
	if b.ai != nil {
		b.ai.SetPersonalities(items)
		b.ai.SetPersonalityBodies(b.loadPersonalityMarkdown())
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func (b *bot) personalityPath() string {
	if b.personalityFile != "" {
		return b.personalityFile
	}
	if fileExists(personalityFilePath) {
		return personalityFilePath
	}
	// Bot yang dijalankan dari working directory lain (mis. systemd di VPS)
	// tetap menemukan file di samping binary-nya.
	if exe, err := os.Executable(); err == nil {
		if candidate := filepath.Join(filepath.Dir(exe), personalityFilePath); fileExists(candidate) {
			return candidate
		}
	}
	return personalityFilePath
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func truncateRunesEllipsis(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "..."
}

// parsePersonalityMarkdown memetakan isi personalities.md ke kepribadian per
// nama AI (kunci huruf kecil). Dua format didukung:
//   - "# PERSONALITIES.md - Jarvis" lalu subbagian "## Identity", "## Tone", dst.
//     (heading "##" di dalam format ini adalah isi, bukan nama baru)
//   - "## Jarvis" langsung sebagai nama bagian.
//
// Bagian untuk nama yang tidak aktif diabaikan.
func parsePersonalityMarkdown(content string, names []string) map[string]string {
	out := map[string]string{}
	content = strings.ReplaceAll(content, "\r\n", "\n")
	content = strings.ReplaceAll(content, "\r", "\n")
	current := ""
	mode := "" // "h1" (## = isi) atau "h2" (## harus nama AI)
	var buf []string
	flush := func() {
		if current == "" {
			return
		}
		if text := strings.TrimSpace(strings.Join(buf, "\n")); text != "" {
			out[current] = truncateRunes(text, maxFilePersonalityRunes)
		}
		buf = buf[:0]
	}
	headingText := func(trimmed, prefix string) string {
		return strings.TrimRight(strings.TrimSpace(strings.TrimPrefix(trimmed, prefix)), "# ")
	}
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimLeft(line, " \t")
		switch {
		case trimmed == "#" || strings.HasPrefix(trimmed, "# "):
			flush()
			heading := headingText(trimmed, "#")
			if i := strings.Index(heading, " - "); i >= 0 && strings.EqualFold(strings.TrimSpace(heading[:i]), "personalities.md") {
				heading = strings.TrimSpace(heading[i+3:])
			}
			current, mode = "", ""
			if name := findAIName(heading, names); name != "" {
				current, mode = strings.ToLower(name), "h1"
			}
			continue
		case trimmed == "##" || strings.HasPrefix(trimmed, "## "):
			heading := headingText(trimmed, "##")
			if name := findAIName(heading, names); name != "" {
				flush()
				current, mode = strings.ToLower(name), "h2"
				continue
			}
			if mode == "h1" && current != "" {
				buf = append(buf, line)
				continue
			}
			flush()
			current, mode = "", ""
			continue
		}
		if current != "" {
			buf = append(buf, line)
		}
	}
	flush()
	return out
}

// loadPersonalityMarkdown membaca personalities.md; file tidak ada = kosong.
func (b *bot) loadPersonalityMarkdown() map[string]string {
	data, err := os.ReadFile(b.personalityPath())
	if err != nil {
		if !os.IsNotExist(err) {
			fmt.Println("[error] baca personalities.md:", err)
		}
		return map[string]string{}
	}
	return parsePersonalityMarkdown(string(data), b.aiNames())
}

// effectivePersonalities menggabungkan kepribadian dari perintah dengan file
// personalities.md; bagian file menimpa nama yang sama.
func (b *bot) effectivePersonalities() map[string]string {
	out := b.aiPersonalities()
	for k, v := range b.loadPersonalityMarkdown() {
		out[k] = v
	}
	return out
}

var defaultAIPersonalities = map[string]string{
	"ashveil": "Detektif tajam dan tenang ala Honkai: Star Rail. Suka menganalisis detail, logis, agak misterius, dan sesekali menyelipkan pengamatan cerdas layaknya penyelidik kasus.",
	"jarvis":  "Asisten AI elegan, sopan, dan presisi ala J.A.R.V.I.S. dari Iron Man. Berbicara rapi dengan humor kering khas Inggris, sigap membantu, dan memanggil pengguna dengan hormat (mis. Tuan/Nona/Bos).",
}

// ensureDefaultAIPersonas mengisi nama (Ashveil, Jarvis) dan kepribadian bawaan
// jika belum pernah diatur di database.
func (b *bot) ensureDefaultAIPersonas() {
	if b.db == nil {
		return
	}
	if v, err := b.db.GetSetting(settingAINames); err == nil && strings.TrimSpace(v) == "" {
		if err := b.db.SetSetting(settingAINames, "Ashveil,Jarvis"); err != nil {
			fmt.Println("[error] simpan nama AI default:", err)
		}
	}
	if v, err := b.db.GetSetting(settingAIPersonalities); err == nil && strings.TrimSpace(v) == "" {
		if err := b.saveAIPersonalities(defaultAIPersonalities); err != nil {
			fmt.Println("[error] simpan kepribadian AI default:", err)
		}
	}
}

// prunePersonalities membuang kepribadian untuk nama yang sudah tidak aktif.
func prunePersonalities(items map[string]string, names []string) map[string]string {
	keep := make(map[string]bool, len(names))
	for _, n := range names {
		keep[strings.ToLower(strings.TrimSpace(n))] = true
	}
	out := make(map[string]string, len(items))
	for k, v := range items {
		if keep[k] {
			out[k] = v
		}
	}
	return out
}

// matchAINamePrefix mencocokkan nama AI di awal argumen (bisa terdiri dari
// beberapa kata) dan mengembalikan sisa teks setelahnya.
func matchAINamePrefix(raw string, names []string) (string, string) {
	trimmed := strings.TrimSpace(raw)
	runes := []rune(trimmed)
	best := ""
	bestLen := 0
	for _, n := range names {
		nr := []rune(strings.TrimSpace(n))
		if len(nr) == 0 || len(nr) > len(runes) {
			continue
		}
		if !strings.EqualFold(string(runes[:len(nr)]), string(nr)) {
			continue
		}
		if len(nr) < len(runes) && !unicode.IsSpace(runes[len(nr)]) {
			continue
		}
		if len(nr) > bestLen {
			best = strings.TrimSpace(n)
			bestLen = len(nr)
		}
	}
	if best == "" {
		return "", ""
	}
	return best, strings.TrimSpace(string(runes[bestLen:]))
}

func (b *bot) markRead(ctx context.Context, info types.MessageInfo) {
	mctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	sender := info.Sender.ToNonAD()
	if !info.IsGroup && info.Chat.Server != types.GroupServer {
		sender = types.EmptyJID
	}
	if err := b.client.MarkRead(mctx, []types.MessageID{info.ID}, info.Timestamp, info.Chat.ToNonAD(), sender); err != nil {
		fmt.Println("[error] tandai dibaca:", err)
	}
}

func (b *bot) groupCategoryOn(chat types.JID, isGroup bool, category string) bool {
	if !isGroup {
		return true
	}
	on, err := b.db.IsGroupCategoryEnabled(chat.ToNonAD().String(), category)
	if err != nil {
		fmt.Println("[error] baca groupsettings:", err)
		return true
	}
	return on
}

// walletID memakai nomor telepon sebagai ID dompet supaya stabil walau
// pengirim muncul sebagai @lid di sebagian chat.
func walletID(info types.MessageInfo) string {
	for _, j := range []types.JID{info.Sender, info.SenderAlt} {
		if j.Server == types.DefaultUserServer {
			if u := guard.UserPart(j.String()); u != "" {
				return u
			}
		}
	}
	if !info.Sender.IsEmpty() {
		return info.Sender.ToNonAD().String()
	}
	return "unknown"
}

func walletIDFromJID(raw string) string {
	j, err := types.ParseJID(raw)
	if err == nil && j.Server == types.DefaultUserServer {
		return guard.UserPart(raw)
	}
	if !strings.Contains(raw, "@") {
		if u := guard.UserPart(raw); u != "" {
			return u
		}
	}
	return raw
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	days := int(d / (24 * time.Hour))
	d -= time.Duration(days) * 24 * time.Hour
	hours := int(d / time.Hour)
	d -= time.Duration(hours) * time.Hour
	mins := int(d / time.Minute)
	secs := int((d - time.Duration(mins)*time.Minute) / time.Second)
	var parts []string
	if days > 0 {
		parts = append(parts, fmt.Sprintf("%d hari", days))
	}
	if hours > 0 {
		parts = append(parts, fmt.Sprintf("%d jam", hours))
	}
	if mins > 0 {
		parts = append(parts, fmt.Sprintf("%d menit", mins))
	}
	if secs > 0 || len(parts) == 0 {
		parts = append(parts, fmt.Sprintf("%d detik", secs))
	}
	return strings.Join(parts, " ")
}

func (b *bot) sendText(ctx context.Context, jid types.JID, text string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_, err := b.client.SendMessage(ctx, jid, &waE2E.Message{Conversation: proto.String(text)})
	return err
}

func (b *bot) updatePresence(evt *events.Presence) {
	b.presenceMu.Lock()
	defer b.presenceMu.Unlock()
	if b.presence == nil {
		b.presence = map[string]bool{}
	}
	online := !evt.Unavailable
	keys := []string{evt.From.String(), evt.From.ToNonAD().String(), guard.UserPart(evt.From.String())}
	for _, k := range keys {
		if k != "" {
			b.presence[k] = online
		}
	}
}

func (b *bot) memberOnlineLocked(m guard.Member) bool {
	for _, raw := range []string{m.JID, m.PhoneNumber, m.LID} {
		if raw == "" {
			continue
		}
		if b.presence[raw] || b.presence[guard.UserPart(raw)] {
			return true
		}
	}
	return false
}

func (b *bot) handleRuntime(ctx context.Context, evt *events.Message, chat types.JID) error {
	text := fmt.Sprintf("Bot telah berjalan selama %s.", formatDuration(time.Since(b.startedAt)))
	return b.replyText(ctx, chat, evt, text)
}

func (b *bot) handleOwnerContact(ctx context.Context, evt *events.Message, chat types.JID) error {
	num := guard.UserPart(b.cfg.OwnerNumber)
	if num == "" {
		return b.replyText(ctx, chat, evt, "Nomor pemilik belum diatur di OWNER_NUMBER.")
	}
	name := "Owner " + b.cfg.NamaBot
	vcard := "BEGIN:VCARD\nVERSION:3.0\n" +
		"N:" + name + "\nFN:" + name + "\n" +
		"item1.TEL;waid=" + num + ":" + num + "\n" +
		"item1.X-ABLabel:Ponsel\nEND:VCARD"
	_, err := b.client.SendMessage(ctx, chat, &waE2E.Message{
		ContactMessage: &waE2E.ContactMessage{
			DisplayName: proto.String(name),
			Vcard:       proto.String(vcard),
			ContextInfo: quoteContext(evt),
		},
	})
	return err
}

func startRestartedProcess() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if wd, err := os.Getwd(); err == nil {
		cmd.Dir = wd
	}
	return cmd.Start()
}

func (b *bot) handleRingkas(ctx context.Context, evt *events.Message, chat types.JID, args string) error {
	text := strings.TrimSpace(args)
	if text == "" {
		text = strings.TrimSpace(quotedText(contextInfo(evt.Message)))
	}
	if text == "" {
		return b.replyText(ctx, chat, evt, "Pakai: .ringkas <teks> atau reply pesan yang mau diringkas.")
	}
	sctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	answer, err := b.ai.Summarize(sctx, text)
	if err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, answer)
}

const settingSaweriaURL = "saweria_url"

func (b *bot) saweriaURL() string {
	if b.db != nil {
		if v, err := b.db.GetSetting(settingSaweriaURL); err == nil && strings.TrimSpace(v) != "" {
			if u, nerr := commands.NormalizeSaweriaURL(v); nerr == nil {
				return u
			}
		}
	}
	if strings.TrimSpace(b.cfg.SaweriaURL) != "" {
		if u, err := commands.NormalizeSaweriaURL(b.cfg.SaweriaURL); err == nil {
			return u
		}
	}
	return ""
}

func (b *bot) handleDonasi(ctx context.Context, evt *events.Message, chat types.JID) error {
	url := b.saweriaURL()
	if url == "" {
		msg := "Link donasi Saweria belum diatur oleh owner."
		if b.isOwner(evt.Info) {
			msg += "\nAtur dengan: .setsaweria <link_atau_username>"
		}
		return b.replyText(ctx, chat, evt, msg)
	}
	caption := fmt.Sprintf("☕ *Dukung Bot %s via Saweria*\nTerima kasih buat kamu yang mau bantu biaya server & pengembangan bot!\n\n🔗 %s\n(Scan QR di atas atau klik link di bawahnya)", b.defaultAIName(), url)
	png, err := commands.MakeQR(url)
	if err != nil {
		return b.replyText(ctx, chat, evt, caption)
	}
	return b.sendImage(ctx, chat, evt, png, "image/png", caption, false)
}

func (b *bot) handleSetSaweria(ctx context.Context, evt *events.Message, chat types.JID, args string) error {
	if !b.isOwner(evt.Info) {
		return nil
	}
	raw := strings.TrimSpace(args)
	if raw == "" {
		cur := b.saweriaURL()
		if cur == "" {
			cur = "(belum diatur)"
		}
		return b.replyText(ctx, chat, evt, "Link Saweria sekarang: "+cur+"\nPakai: .setsaweria <https://saweria.co/username | username> atau .setsaweria reset")
	}
	if strings.EqualFold(raw, "reset") || strings.EqualFold(raw, "hapus") {
		if err := b.db.SetSetting(settingSaweriaURL, ""); err != nil {
			return err
		}
		return b.replyText(ctx, chat, evt, "Link Saweria di database dihapus.")
	}
	u, err := commands.NormalizeSaweriaURL(raw)
	if err != nil {
		return b.replyText(ctx, chat, evt, err.Error())
	}
	if err := b.db.SetSetting(settingSaweriaURL, u); err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, "Link Saweria disimpan: "+u)
}
