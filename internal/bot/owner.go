package bot

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"ashveil/internal/guard"
	"ashveil/internal/logx"
)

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
	if b.wa != nil {
		resolve = func(j types.JID) (types.JID, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			return b.wa.PhoneForLID(ctx, j)
		}
	}
	return ownerMatchesJIDs(cands, owner, resolve)
}

// requireOwner memeriksa apakah pengirim pemilik bot dan mencatat penolakan.
func (b *bot) requireOwner(r *cmdRequest) bool {
	if b.isOwner(r.evt.Info) {
		return true
	}
	logx.Warnf("perintah .%s ditolak: pengirim bukan owner chat=%s %s",
		r.cmd, chatKind(r.isGroup, r.chat), senderInfo(r.evt.Info))
	return false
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

func (b *bot) handleMode(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	if !b.requireOwner(r) {
		return nil
	}
	opt := strings.ToLower(strings.TrimSpace(args))
	if opt != "public" && opt != "self" {
		return b.replyText(ctx, chat, evt, "Pakai: .mode public / .mode self")
	}
	if err := b.settings.SetSetting(settingMode, opt); err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, "Mode bot sekarang: "+opt)
}

func (b *bot) handleAutoread(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	if !b.requireOwner(r) {
		return nil
	}
	opt := strings.ToLower(strings.TrimSpace(args))
	if opt != "on" && opt != "off" {
		return b.replyText(ctx, chat, evt, "Pakai: .autoread on / .autoread off")
	}
	if err := b.settings.SetSetting(settingAutoread, opt); err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, "Autoread sekarang: "+opt)
}

func (b *bot) handleAIChat(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	if !b.requireOwner(r) {
		return nil
	}
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(args)))
	if len(fields) > 0 && fields[0] == "tts" {
		state := "off"
		if b.aiSettings.chatTTS() {
			state = "on"
		}
		if len(fields) == 1 {
			return b.replyText(ctx, chat, evt, fmt.Sprintf(
				"TTS balasan chat AI sekarang: %s\nPakai: .aichat tts on / .aichat tts off", strings.ToUpper(state)))
		}
		if len(fields) != 2 || (fields[1] != "on" && fields[1] != "off") {
			return b.replyText(ctx, chat, evt, "Pakai: .aichat tts on / .aichat tts off")
		}
		if err := b.aiSettings.setChatTTS(fields[1] == "on"); err != nil {
			return err
		}
		if fields[1] == "on" {
			return b.replyText(ctx, chat, evt, "TTS balasan chat AI sekarang ON. Balasan chat AI (jawaban pendek) akan dikirim sebagai pesan suara.")
		}
		return b.replyText(ctx, chat, evt, "TTS balasan chat AI sekarang OFF. Balasan chat AI dikirim sebagai teks.")
	}
	opt := strings.Join(fields, " ")
	if opt != "on" && opt != "off" {
		return b.replyText(ctx, chat, evt, "Pakai: .aichat on / .aichat off / .aichat tts on / .aichat tts off")
	}
	if err := b.aiSettings.setChatEnabled(opt == "on"); err != nil {
		return err
	}
	statusMsg := "Chat AI sekarang ON."
	announce := announcementPrefix + "Chat AI diaktifkan kembali. Silakan chat seperti biasa."
	if opt == "off" {
		statusMsg = "Chat AI sekarang OFF. Perintah lain tetap jalan."
		announce = announcementPrefix + "Chat AI dinonaktifkan sementara oleh owner. Perintah lain tetap jalan."
	}
	if err := b.replyText(ctx, chat, evt, statusMsg); err != nil {
		return err
	}
	targets, err := b.joinedGroupJIDs(ctx)
	if err != nil {
		logx.Errorf("ambil daftar grup untuk pengumuman: %v", err)
		return nil
	}
	if len(targets) == 0 {
		return nil
	}
	sent, failed := b.broadcastToGroups(ctx, targets, announce)
	return b.sendText(ctx, chat, broadcastSummary("Pengumuman status AI dikirim", sent, failed))
}

func (b *bot) handleAINames(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	if !b.requireOwner(r) {
		return nil
	}
	s := b.aiSettings
	raw := strings.TrimSpace(args)
	if raw == "" {
		return b.replyText(ctx, chat, evt, fmt.Sprintf(
			"Nama AI sekarang: %s\nPakai: .setnamaai <nama1>, <nama2> (maks. %d nama) atau .setnamaai reset",
			strings.Join(s.names(), ", "), maxAINames))
	}
	switch strings.ToLower(raw) {
	case "reset", "default", "hapus":
		if err := s.resetNames(); err != nil {
			return err
		}
		names := []string{s.defaultAIName()}
		s.syncWithNames()
		b.refreshAIClient()
		return b.replyText(ctx, chat, evt, "Nama AI dikembalikan ke default: "+names[0])
	}
	names, err := normalizeAINames(raw)
	if err != nil {
		return b.replyText(ctx, chat, evt, "Gagal: "+err.Error()+".\nPakai: .setnamaai <nama1>, <nama2>")
	}
	if err := s.saveNames(names); err != nil {
		return err
	}
	s.syncWithNames()
	b.refreshAIClient()
	return b.replyText(ctx, chat, evt, "Nama AI sekarang: "+strings.Join(names, ", "))
}

func (b *bot) personalityListText() string {
	s := b.aiSettings
	names := s.names()
	personas := s.effectivePersonalities()
	_, sources := s.loadPersonalityBodies()
	var sb strings.Builder
	sb.WriteString("Kepribadian AI per nama:\n")
	for _, n := range names {
		key := strings.ToLower(n)
		p := personas[key]
		src := ""
		if path := sources[key]; path != "" {
			src = " (dari " + path + ")"
		}
		if p == "" {
			p = "(belum diatur)"
		} else {
			p = truncateRunesEllipsis(p, personalityDisplayRunes)
		}
		sb.WriteString("- " + n + ": " + p + src + "\n")
	}
	sb.WriteString("\nPakai: .setpersonality <nama> <kepribadian> | .setpersonality <nama> hapus | .setpersonality reset | .setpersonality reload")
	return sb.String()
}

func (b *bot) personalityForDisplay(name string, effective, sources map[string]string) string {
	p := effective[strings.ToLower(name)]
	if p == "" {
		return "(belum diatur)"
	}
	text := truncateRunesEllipsis(p, personalityDisplayRunes)
	if path := sources[strings.ToLower(name)]; path != "" {
		text += " (dari " + path + ")"
	}
	return text
}

func (b *bot) handleAIPersonality(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	if !b.requireOwner(r) {
		return nil
	}
	s := b.aiSettings
	names := s.names()
	personas := s.personalities()
	fileP, sources := s.loadPersonalityBodies()
	effective := personas
	if len(fileP) > 0 {
		effective = s.effectivePersonalities()
	}
	loadedNames := func() []string {
		var loaded []string
		for _, n := range names {
			if _, ok := fileP[strings.ToLower(n)]; ok {
				loaded = append(loaded, n)
			}
		}
		return loaded
	}
	raw := strings.TrimSpace(args)
	if raw == "" {
		return b.replyText(ctx, chat, evt, b.personalityListText())
	}
	if name := findAIName(raw, names); name != "" {
		return b.replyText(ctx, chat, evt, "Kepribadian "+name+": "+b.personalityForDisplay(name, effective, sources))
	}
	switch strings.ToLower(raw) {
	case "reload", "load", "refresh", "muat":
		b.refreshAIClient()
		loaded := loadedNames()
		if len(loaded) == 0 {
			return b.replyText(ctx, chat, evt, fmt.Sprintf(
				"File kepribadian untuk nama aktif (%s) tidak ditemukan. Buat %s/<nama>.md atau isi personalities.md, lalu jalankan .setpersonality reload.",
				strings.Join(names, ", "), s.personalityDirPath()))
		}
		var detail []string
		for _, n := range loaded {
			if path := sources[strings.ToLower(n)]; path != "" {
				detail = append(detail, n+" ("+path+")")
			} else {
				detail = append(detail, n)
			}
		}
		return b.replyText(ctx, chat, evt, fmt.Sprintf(
			"Kepribadian dimuat ulang untuk: %s", strings.Join(detail, ", ")))
	case "reset", "hapus", "default":
		if err := s.savePersonalities(map[string]string{}); err != nil {
			return err
		}
		b.refreshAIClient()
		if loaded := loadedNames(); len(loaded) > 0 {
			return b.replyText(ctx, chat, evt, "Kepribadian via perintah dihapus. Dari file masih aktif untuk: "+strings.Join(loaded, ", ")+".")
		}
		return b.replyText(ctx, chat, evt, "Semua kepribadian AI dihapus.")
	}
	name, rest := matchAINamePrefix(raw, names)
	if name == "" {
		return b.replyText(ctx, chat, evt, fmt.Sprintf(
			"Nama AI %q belum terdaftar. Nama aktif: %s.\nTambah nama dulu dengan .setnamaai, atau pakai .setpersonality <nama> <kepribadian>.",
			raw, strings.Join(names, ", ")))
	}
	key := strings.ToLower(name)
	if rest == "" {
		return b.replyText(ctx, chat, evt, "Kepribadian "+name+": "+b.personalityForDisplay(name, effective, sources))
	}
	if strings.EqualFold(rest, "hapus") || strings.EqualFold(rest, "reset") {
		delete(personas, key)
		if err := s.savePersonalities(personas); err != nil {
			return err
		}
		b.refreshAIClient()
		if path := sources[key]; path != "" {
			return b.replyText(ctx, chat, evt, "Kepribadian "+name+" dihapus dari pengaturan perintah, tapi masih diatur di "+path+". Edit atau hapus file/bagian itu, lalu .setpersonality reload.")
		}
		return b.replyText(ctx, chat, evt, "Kepribadian "+name+" dihapus.")
	}
	p := normalizePersonalityText(rest)
	if p == "" {
		return b.replyText(ctx, chat, evt, "Pakai: .setpersonality <nama> <kepribadian>")
	}
	if utf8.RuneCountInString(p) > maxAIPersonalityRunes {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Kepribadian maksimal %d karakter.", maxAIPersonalityRunes))
	}
	personas[key] = p
	if err := s.savePersonalities(personas); err != nil {
		return err
	}
	b.refreshAIClient()
	if path := sources[key]; path != "" {
		return b.replyText(ctx, chat, evt, "Kepribadian "+name+" disimpan, tapi masih ditimpa oleh "+path+" sampai file/bagian itu dihapus lalu .setpersonality reload.")
	}
	return b.replyText(ctx, chat, evt, "Kepribadian "+name+" disimpan: "+p)
}

func (b *bot) handleRestart(r *cmdRequest) error {
	ctx, evt, chat := r.ctx, r.evt, r.chat
	if !b.requireOwner(r) {
		return nil
	}
	if err := b.replyText(ctx, chat, evt, "Bot akan direstart..."); err != nil {
		return err
	}
	b.requestStop(true)
	return nil
}

func (b *bot) handleShutdown(r *cmdRequest) error {
	ctx, evt, chat := r.ctx, r.evt, r.chat
	if !b.requireOwner(r) {
		return nil
	}
	if err := b.replyText(ctx, chat, evt, "Bot dimatikan."); err != nil {
		return err
	}
	b.requestStop(false)
	return nil
}

func (b *bot) handleBackup(r *cmdRequest) error {
	ctx, evt, chat, isGroup := r.ctx, r.evt, r.chat, r.isGroup
	if !b.requireOwner(r) {
		return nil
	}
	if isGroup || chat.Server == types.GroupServer {
		return b.replyText(ctx, chat, evt, "Backup hanya bisa lewat chat pribadi pemilik.")
	}
	logx.Infof("backup: mulai menyiapkan")
	if err := b.replyText(ctx, chat, evt, "Menyiapkan backup data bot..."); err != nil {
		logx.Errorf("backup: gagal kirim pesan persiapan: %v", err)
		return err
	}
	tmp, err := os.CreateTemp("", "ashveil-backup-*.zip")
	if err != nil {
		logx.Errorf("backup: gagal buat file sementara: %v", err)
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	zw := zip.NewWriter(tmp)
	addFile := func(path, name string) error {
		f, err := os.Open(path)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		defer f.Close()
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, f)
		return err
	}
	if err := addFile("ashveil.db", "ashveil.db"); err != nil {
		zw.Close()
		tmp.Close()
		logx.Errorf("backup: gagal menyalin ashveil.db: %v", err)
		return err
	}
	_ = addFile("data.md", "data.md")
	if info, err := os.Stat("media"); err == nil && info.IsDir() {
		err := filepath.WalkDir("media", func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel("media", path)
			if err != nil {
				return err
			}
			return addFile(path, filepath.ToSlash(filepath.Join("media", rel)))
		})
		if err != nil {
			zw.Close()
			tmp.Close()
			logx.Errorf("backup: gagal menyalin media: %v", err)
			return err
		}
	}
	if err := zw.Close(); err != nil {
		tmp.Close()
		logx.Errorf("backup: gagal menutup zip: %v", err)
		return err
	}
	if err := tmp.Close(); err != nil {
		logx.Errorf("backup: gagal menutup file sementara: %v", err)
		return err
	}
	data, err := os.ReadFile(tmpName)
	if err != nil {
		logx.Errorf("backup: gagal membaca zip: %v", err)
		return err
	}
	logx.Infof("backup: zip siap (%d bytes), mengirim dokumen", len(data))
	if len(data) > maxMediaBytes {
		return b.replyText(ctx, chat, evt, "Backup terlalu besar (maksimal 50 MB).")
	}
	filename := "ashveil-backup-" + time.Now().In(wibLocation()).Format("20060102-150405") + ".zip"
	if err := b.sendDocument(ctx, chat, evt, data, "application/zip", filename, "Backup data bot (tanpa sesi WhatsApp, .env, auth)"); err != nil {
		logx.Errorf("backup: gagal kirim dokumen: %v", err)
		return err
	}
	logx.Infof("backup: dokumen terkirim")
	return nil
}

func (b *bot) handleBlock(r *cmdRequest, block bool) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	if !b.requireOwner(r) {
		return nil
	}
	ci := contextInfo(evt.Message)
	target, ok := guard.TargetJID(ci.GetParticipant(), ci.GetMentionedJID(), args)
	if !ok {
		cmd := ".block"
		if !block {
			cmd = ".unblock"
		}
		return b.replyText(ctx, chat, evt, "Pakai: "+cmd+" @member, reply pesan, atau "+cmd+" 628xxxx")
	}
	tj, err := types.ParseJID(target)
	if err != nil {
		return b.replyText(ctx, chat, evt, "Target tidak valid.")
	}
	if tj.Server == types.HiddenUserServer && (evt.Info.IsGroup || chat.Server == types.GroupServer) {
		if members, _, err := b.groupMembers(ctx, chat); err == nil {
			if m, found := guard.FindMember(members, []string{guard.UserPart(target)}); found {
				resolved := m.PhoneNumber
				if resolved == "" {
					resolved = m.JID
				}
				if pj, err := types.ParseJID(resolved); err == nil {
					tj = pj
				}
			}
		}
	}
	bctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	action := events.BlocklistChangeActionBlock
	if !block {
		action = events.BlocklistChangeActionUnblock
	}
	if _, err := b.wa.UpdateBlocklist(bctx, tj, action, ""); err != nil {
		logx.Errorf("ubah blocklist: %v", err)
		if block {
			return b.replyText(ctx, chat, evt, "Gagal memblokir kontak.")
		}
		return b.replyText(ctx, chat, evt, "Gagal membuka blokir kontak.")
	}
	if block {
		return b.replyText(ctx, chat, evt, "Kontak sudah diblokir.")
	}
	return b.replyText(ctx, chat, evt, "Blokir kontak sudah dibuka.")
}

func (b *bot) handleLeave(r *cmdRequest) error {
	ctx, evt, chat, isGroup := r.ctx, r.evt, r.chat, r.isGroup
	if !b.requireOwner(r) {
		return nil
	}
	if !isGroup {
		return b.replyText(ctx, chat, evt, "Perintah ini hanya bisa dipakai di grup.")
	}
	if err := b.replyText(ctx, chat, evt, "Dadah Semuanya 🥺"); err != nil {
		return err
	}
	lctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := b.wa.LeaveGroup(lctx, chat.ToNonAD()); err != nil {
		logx.Errorf("keluar grup: %v", err)
		return b.replyText(ctx, chat, evt, "Gagal keluar dari grup.")
	}
	return nil
}

func statusHasMedia(m *waE2E.Message) bool {
	if _, ok := videoSource(m); ok {
		return true
	}
	if _, ok := imageSource(m); ok {
		return true
	}
	if src, ok := findMedia(m); ok && src.kind == "audio" {
		return true
	}
	return false
}

func (b *bot) handleStatus(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	if !b.requireOwner(r) {
		return nil
	}
	caption := strings.TrimSpace(args)
	if caption == "" && !statusHasMedia(evt.Message) {
		if r.isGroup || evt.Info.IsGroup || chat.Server == types.GroupServer {
			return b.replyText(ctx, chat, evt, "Pakai: .status <teks>, atau kirim/reply gambar/video/audio dengan caption .status <teks>.")
		}
		return b.replyText(ctx, chat, evt, b.statusText())
	}
	if vs, ok := videoSource(evt.Message); ok {
		dctx, cancel := context.WithTimeout(ctx, 180*time.Second)
		defer cancel()
		buf, err := b.wa.Download(dctx, vs.media)
		if err != nil {
			return err
		}
		if len(buf) > maxMediaBytes {
			return b.replyText(ctx, chat, evt, "Media terlalu besar (maksimal 50 MB).")
		}
		if err := b.sendVideo(dctx, types.StatusBroadcastJID, nil, buf, "video/mp4", vs.seconds, caption, false); err != nil {
			return err
		}
		return b.replyText(ctx, chat, evt, "Status sudah dikirim.")
	}
	if src, ok := imageSource(evt.Message); ok {
		dctx, cancel := context.WithTimeout(ctx, 120*time.Second)
		defer cancel()
		buf, err := b.wa.Download(dctx, src.media)
		if err != nil {
			return err
		}
		if len(buf) > maxMediaBytes {
			return b.replyText(ctx, chat, evt, "Media terlalu besar (maksimal 50 MB).")
		}
		if err := b.sendImage(dctx, types.StatusBroadcastJID, nil, buf, src.mime, caption, false); err != nil {
			return err
		}
		return b.replyText(ctx, chat, evt, "Status sudah dikirim.")
	}
	if src, ok := findMedia(evt.Message); ok && src.kind == "audio" {
		dctx, cancel := context.WithTimeout(ctx, 120*time.Second)
		defer cancel()
		buf, err := b.wa.Download(dctx, src.media)
		if err != nil {
			return err
		}
		if len(buf) > maxMediaBytes {
			return b.replyText(ctx, chat, evt, "Media terlalu besar (maksimal 50 MB).")
		}
		if err := b.sendAudio(dctx, types.StatusBroadcastJID, nil, buf, src.mime); err != nil {
			return err
		}
		return b.replyText(ctx, chat, evt, "Status sudah dikirim.")
	}
	if caption == "" {
		return b.replyText(ctx, chat, evt, "Pakai: .status <teks>, atau kirim/reply gambar/video/audio dengan caption .status <teks>.")
	}
	if err := b.sendText(ctx, types.StatusBroadcastJID, caption); err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, "Status sudah dikirim.")
}
