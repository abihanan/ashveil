package bot

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"ashveil/internal/commands"
	"ashveil/internal/guard"
	"ashveil/internal/logx"
)

func (b *bot) groupMembers(ctx context.Context, chat types.JID) ([]guard.Member, *types.GroupInfo, error) {
	ginfo, err := b.wa.GetGroupInfo(ctx, chat.ToNonAD())
	if err != nil {
		return nil, nil, err
	}
	return toMembers(ginfo.Participants), ginfo, nil
}

// cekAdminGrup memeriksa chat grup dan pengirim admin grup atau owner.
// Bot belum tentu harus admin (mis. groupsettings).
func (b *bot) cekAdminGrup(ctx context.Context, evt *events.Message, chat types.JID) ([]guard.Member, *types.GroupInfo, bool, error) {
	info := evt.Info
	if !(info.IsGroup || chat.Server == types.GroupServer) {
		return nil, nil, false, b.replyText(ctx, chat, evt, "Perintah ini hanya bisa dipakai di grup.")
	}
	members, ginfo, err := b.groupMembers(ctx, chat)
	if err != nil {
		logx.Errorf("ambil info grup: %v", err)
		return nil, nil, false, b.replyText(ctx, chat, evt, "Gagal membaca info grup. Coba lagi sebentar lagi ya.")
	}
	senderUsers := senderUserParts(info)
	if !guard.IsOwner(senderUsers, b.cfg.OwnerNumber) && !guard.IsGroupAdmin(members, senderUsers) {
		logx.Warnf("aksi grup ditolak: pengirim bukan admin chat=%s %s", chatKind(true, chat), senderInfo(info))
		return nil, nil, false, b.replyText(ctx, chat, evt, "Hanya admin grup atau pemilik bot yang bisa memakai perintah ini.")
	}
	return members, ginfo, true, nil
}

// cekAksiGrup memeriksa syarat umum aksi grup: chat grup, pengirim admin
// grup atau owner, bot admin. Kalau gagal, pesan penjelasan sudah dibalas.
func (b *bot) cekAksiGrup(ctx context.Context, evt *events.Message, chat types.JID, aksi string) ([]guard.Member, *types.GroupInfo, bool, error) {
	members, ginfo, ok, err := b.cekAdminGrup(ctx, evt, chat)
	if !ok {
		return nil, nil, false, err
	}
	botMember, okBot := guard.FindMember(members, b.botUserParts())
	if !okBot || !(botMember.IsAdmin || botMember.IsSuperAdmin) {
		logx.Warnf("aksi grup ditolak: bot bukan admin untuk %s chat=%s", aksi, chatKind(true, chat))
		return nil, nil, false, b.replyText(ctx, chat, evt, "Bot harus jadi admin grup dulu untuk "+aksi+".")
	}
	return members, ginfo, true, nil
}

func (b *bot) handleKick(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	if !(evt.Info.IsGroup || chat.Server == types.GroupServer) {
		return b.replyText(ctx, chat, evt, "Perintah ini hanya bisa dipakai di grup.")
	}
	ci := contextInfo(evt.Message)
	target, ok := guard.TargetJID(ci.GetParticipant(), ci.GetMentionedJID(), args)
	if !ok {
		return b.replyText(ctx, chat, evt, "Pakai: .kick @member, reply pesan member, atau .kick 628xxxx")
	}
	gctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	members, _, ok, err := b.cekAksiGrup(gctx, evt, chat, "mengeluarkan member")
	if !ok {
		return err
	}
	botUsers := b.botUserParts()
	targetMember, found := guard.FindMember(members, []string{guard.UserPart(target)})
	if !found {
		return b.replyText(ctx, chat, evt, "Member tidak ditemukan di grup ini.")
	}
	if guard.MatchesMember(targetMember, botUsers) {
		return b.replyText(ctx, chat, evt, "Bot tidak bisa mengeluarkan dirinya sendiri.")
	}
	targetJID, err := types.ParseJID(targetMember.JID)
	if err != nil {
		return err
	}
	res, err := b.wa.UpdateGroupParticipants(gctx, chat.ToNonAD(), []types.JID{targetJID}, whatsmeow.ParticipantChangeRemove)
	if err != nil {
		logx.Errorf("keluarkan member: %v", err)
		return b.replyText(ctx, chat, evt, "Gagal mengeluarkan member. Pastikan bot masih admin grup.")
	}
	if len(res) > 0 && res[0].Error != 0 {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Gagal mengeluarkan member (kode %d).", res[0].Error))
	}
	return b.replyText(ctx, chat, evt, "Member sudah dikeluarkan.")
}

func (b *bot) handleAdd(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	if !(evt.Info.IsGroup || chat.Server == types.GroupServer) {
		return b.replyText(ctx, chat, evt, "Perintah ini hanya bisa dipakai di grup.")
	}
	target, ok := guard.PhoneJID(args)
	if !ok {
		return b.replyText(ctx, chat, evt, "Pakai: .add 628xxxx")
	}
	gctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	members, _, ok, err := b.cekAksiGrup(gctx, evt, chat, "menambah member")
	if !ok {
		return err
	}
	if _, exists := guard.FindMember(members, []string{guard.UserPart(target)}); exists {
		return b.replyText(ctx, chat, evt, "Nomor itu sudah ada di grup.")
	}
	targetJID, err := types.ParseJID(target)
	if err != nil {
		return err
	}
	res, err := b.wa.UpdateGroupParticipants(gctx, chat.ToNonAD(), []types.JID{targetJID}, whatsmeow.ParticipantChangeAdd)
	if err != nil {
		logx.Errorf("tambah member: %v", err)
		return b.replyText(ctx, chat, evt, "Gagal menambah member. Pastikan bot masih admin grup dan nomor valid.")
	}
	if len(res) > 0 && res[0].Error != 0 {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Gagal menambah member (kode %d).", res[0].Error))
	}
	return b.replyText(ctx, chat, evt, "Member sudah ditambahkan ke grup.")
}

func (b *bot) handleRole(r *cmdRequest) error {
	ctx, evt, chat, args, cmd := r.ctx, r.evt, r.chat, r.args, r.cmd
	if !(evt.Info.IsGroup || chat.Server == types.GroupServer) {
		return b.replyText(ctx, chat, evt, "Perintah ini hanya bisa dipakai di grup.")
	}
	promote := cmd == "promote" || cmd == "prom"
	usage := "Pakai: .demote @member, reply pesan member, atau .demote 628xxxx"
	aksi := "menurunkan admin"
	action := whatsmeow.ParticipantChangeDemote
	if promote {
		usage = "Pakai: .promote @member, reply pesan member, atau .promote 628xxxx"
		aksi = "mengangkat admin"
		action = whatsmeow.ParticipantChangePromote
	}
	ci := contextInfo(evt.Message)
	target, ok := guard.TargetJID(ci.GetParticipant(), ci.GetMentionedJID(), args)
	if !ok {
		return b.replyText(ctx, chat, evt, usage)
	}
	gctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	members, _, ok, err := b.cekAksiGrup(gctx, evt, chat, aksi)
	if !ok {
		return err
	}
	botUsers := b.botUserParts()
	targetMember, found := guard.FindMember(members, []string{guard.UserPart(target)})
	if !found {
		return b.replyText(ctx, chat, evt, "Member tidak ditemukan di grup ini.")
	}
	if promote {
		if targetMember.IsAdmin || targetMember.IsSuperAdmin {
			return b.replyText(ctx, chat, evt, "Member itu sudah admin.")
		}
	} else {
		if guard.MatchesMember(targetMember, botUsers) {
			return b.replyText(ctx, chat, evt, "Bot tidak bisa menurunkan dirinya sendiri.")
		}
		if targetMember.IsSuperAdmin {
			return b.replyText(ctx, chat, evt, "Tidak bisa menurunkan pembuat grup.")
		}
		if !targetMember.IsAdmin {
			return b.replyText(ctx, chat, evt, "Member itu bukan admin.")
		}
	}
	targetJID, err := types.ParseJID(targetMember.JID)
	if err != nil {
		return err
	}
	res, err := b.wa.UpdateGroupParticipants(gctx, chat.ToNonAD(), []types.JID{targetJID}, action)
	if err != nil {
		logx.Errorf("ubah peran member: %v", err)
		return b.replyText(ctx, chat, evt, "Gagal mengubah peran member. Pastikan bot masih admin grup.")
	}
	if len(res) > 0 && res[0].Error != 0 {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Gagal mengubah peran member (kode %d).", res[0].Error))
	}
	if promote {
		return b.replyText(ctx, chat, evt, "Member sudah dijadikan admin.")
	}
	return b.replyText(ctx, chat, evt, "Member sudah diturunkan dari admin.")
}

func (b *bot) handleTagAll(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	gctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	members, _, ok, err := b.cekAksiGrup(gctx, evt, chat, "menandai semua member")
	if !ok {
		return err
	}
	msg := strings.TrimSpace(args)
	if msg == "" {
		msg = "kosong"
	}
	var sb strings.Builder
	sb.WriteString("📢 *TAG ALL*\nPesan: " + msg + "\n\n")
	var mentions []string
	for _, m := range members {
		jid := m.JID
		if jid == "" {
			jid = m.PhoneNumber
		}
		if jid == "" {
			continue
		}
		part := guard.UserPart(jid)
		if part == "" {
			continue
		}
		mentions = append(mentions, jid)
		sb.WriteString("• @" + part + "\n")
	}
	ci := quoteContext(evt)
	if ci == nil {
		ci = &waE2E.ContextInfo{}
	}
	ci.MentionedJID = mentions
	err = b.wa.SendMessage(gctx, chat, &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text:        proto.String(sb.String()),
			ContextInfo: ci,
		},
	})
	return err
}

func (b *bot) handleSetName(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	name := strings.TrimSpace(args)
	if name == "" {
		return b.replyText(ctx, chat, evt, "Pakai: .setname <nama grup>")
	}
	if utf8.RuneCountInString(name) > 100 {
		return b.replyText(ctx, chat, evt, "Nama grup maksimal 100 karakter.")
	}
	gctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if _, _, ok, err := b.cekAksiGrup(gctx, evt, chat, "mengganti nama grup"); !ok {
		return err
	}
	if err := b.wa.SetGroupName(gctx, chat.ToNonAD(), name); err != nil {
		logx.Errorf("ganti nama grup: %v", err)
		return b.replyText(ctx, chat, evt, "Gagal mengganti nama grup. Pastikan bot masih admin grup.")
	}
	return b.replyText(ctx, chat, evt, "Nama grup sudah diganti.")
}

func (b *bot) handleSetDesc(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	desc := strings.TrimSpace(args)
	if desc == "" {
		return b.replyText(ctx, chat, evt, "Pakai: .setdesc <deskripsi grup>")
	}
	if utf8.RuneCountInString(desc) > 512 {
		return b.replyText(ctx, chat, evt, "Deskripsi grup maksimal 512 karakter.")
	}
	gctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if _, _, ok, err := b.cekAksiGrup(gctx, evt, chat, "mengganti deskripsi grup"); !ok {
		return err
	}
	if err := b.wa.SetGroupTopic(gctx, chat.ToNonAD(), "", "", desc); err != nil {
		logx.Errorf("ganti deskripsi grup: %v", err)
		return b.replyText(ctx, chat, evt, "Gagal mengganti deskripsi grup. Pastikan bot masih admin grup.")
	}
	return b.replyText(ctx, chat, evt, "Deskripsi grup sudah diganti.")
}

func (b *bot) handleSetPPGroup(r *cmdRequest) error {
	ctx, evt, chat := r.ctx, r.evt, r.chat
	if !(evt.Info.IsGroup || chat.Server == types.GroupServer) {
		return b.replyText(ctx, chat, evt, "Perintah ini hanya bisa dipakai di grup.")
	}
	src, ok := imageSource(evt.Message)
	if !ok {
		return b.replyText(ctx, chat, evt, "Kirim gambar dengan caption .setppgroup atau reply gambar dengan .setppgroup.")
	}
	gctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	if _, _, ok, err := b.cekAksiGrup(gctx, evt, chat, "mengganti foto grup"); !ok {
		return err
	}
	buf, err := b.wa.Download(gctx, src.media)
	if err != nil {
		return err
	}
	jpeg, err := commands.ToJPEG(buf)
	if err != nil {
		return b.replyText(ctx, chat, evt, "Gambar tidak bisa dipakai sebagai foto grup.")
	}
	if _, err := b.wa.SetGroupPhoto(gctx, chat.ToNonAD(), jpeg); err != nil {
		logx.Errorf("ganti foto grup: %v", err)
		return b.replyText(ctx, chat, evt, "Gagal mengganti foto grup. Pastikan bot masih admin grup.")
	}
	return b.replyText(ctx, chat, evt, "Foto grup sudah diganti.")
}

func (b *bot) handleEditInfo(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	opt := strings.ToLower(strings.TrimSpace(args))
	if opt != "open" && opt != "close" {
		return b.replyText(ctx, chat, evt, "Pakai: .editinfo open / .editinfo close")
	}
	gctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if _, _, ok, err := b.cekAksiGrup(gctx, evt, chat, "mengatur info grup"); !ok {
		return err
	}
	locked := opt == "close"
	if err := b.wa.SetGroupLocked(gctx, chat.ToNonAD(), locked); err != nil {
		logx.Errorf("atur edit info grup: %v", err)
		return b.replyText(ctx, chat, evt, "Gagal mengatur info grup. Pastikan bot masih admin grup.")
	}
	if locked {
		return b.replyText(ctx, chat, evt, "Info grup sekarang hanya bisa diedit admin.")
	}
	return b.replyText(ctx, chat, evt, "Info grup sekarang bisa diedit semua member.")
}

func (b *bot) handleGroupOpenClose(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	opt := strings.ToLower(strings.TrimSpace(args))
	if opt != "open" && opt != "close" {
		return b.replyText(ctx, chat, evt, "Pakai: .group open / .group close")
	}
	gctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if _, _, ok, err := b.cekAksiGrup(gctx, evt, chat, "membuka/menutup grup"); !ok {
		return err
	}
	closeGroup := opt == "close"
	if err := b.wa.SetGroupAnnounce(gctx, chat.ToNonAD(), closeGroup); err != nil {
		logx.Errorf("atur buka/tutup grup: %v", err)
		return b.replyText(ctx, chat, evt, "Gagal mengatur grup. Pastikan bot masih admin grup.")
	}
	if closeGroup {
		return b.replyText(ctx, chat, evt, "Grup sudah ditutup; hanya admin yang bisa mengirim pesan.")
	}
	return b.replyText(ctx, chat, evt, "Grup sudah dibuka; semua member bisa mengirim pesan.")
}

func inviteLink(link string) string {
	if link == "" || strings.HasPrefix(link, "http") {
		return link
	}
	return "https://chat.whatsapp.com/" + link
}

func (b *bot) handleLinkGroup(r *cmdRequest) error {
	ctx, evt, chat := r.ctx, r.evt, r.chat
	gctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_, ginfo, ok, err := b.cekAksiGrup(gctx, evt, chat, "melihat link grup")
	if !ok {
		return err
	}
	link, err := b.wa.GetGroupInviteLink(gctx, chat.ToNonAD(), false)
	if err != nil {
		logx.Errorf("ambil link grup: %v", err)
		return b.replyText(ctx, chat, evt, "Gagal mengambil link grup. Pastikan bot masih admin grup.")
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("Link grup %s:\n%s", ginfo.Name, inviteLink(link)))
}

func (b *bot) handleRevoke(r *cmdRequest) error {
	ctx, evt, chat := r.ctx, r.evt, r.chat
	gctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if _, _, ok, err := b.cekAksiGrup(gctx, evt, chat, "mereset link grup"); !ok {
		return err
	}
	link, err := b.wa.GetGroupInviteLink(gctx, chat.ToNonAD(), true)
	if err != nil {
		logx.Errorf("reset link grup: %v", err)
		return b.replyText(ctx, chat, evt, "Gagal mereset link grup. Pastikan bot masih admin grup.")
	}
	return b.replyText(ctx, chat, evt, "Link lama sudah tidak berlaku. Link baru:\n"+inviteLink(link))
}

func (b *bot) handleOpenCloseTime(r *cmdRequest) error {
	ctx, evt, chat, args, cmd := r.ctx, r.evt, r.chat, r.args, r.cmd
	closing := cmd == "closetime" || cmd == "ctime"
	if !(evt.Info.IsGroup || chat.Server == types.GroupServer) {
		return b.replyText(ctx, chat, evt, "Perintah ini hanya bisa dipakai di grup.")
	}
	d, err := commands.ParseDurationID(args)
	if err != nil {
		return b.replyText(ctx, chat, evt, "Pakai: ."+cmd+" <angka> <detik|menit|jam|hari>\nContoh: ."+cmd+" 10 menit")
	}
	gctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if _, _, ok, err := b.cekAksiGrup(gctx, evt, chat, "menjadwalkan buka/tutup grup"); !ok {
		return err
	}
	label := "Open time"
	if closing {
		label = "Close time"
	}
	if err := b.replyText(ctx, chat, evt, fmt.Sprintf("%s %s dimulai dari sekarang.", label, commands.FormatDurationID(d))); err != nil {
		return err
	}
	jid := chat.ToNonAD()
	time.AfterFunc(d, func() {
		tctx, tcancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer tcancel()
		if err := b.wa.SetGroupAnnounce(tctx, jid, closing); err != nil {
			logx.Errorf("jadwal buka/tutup grup: %v", err)
			return
		}
		text := "*Tepat waktu* grup dibuka oleh admin\nsekarang member dapat mengirim pesan"
		if closing {
			text = "*Tepat waktu* grup ditutup oleh admin\nsekarang hanya admin yang dapat mengirim pesan"
		}
		if err := b.sendText(tctx, jid, text); err != nil {
			logx.Errorf("kirim pesan jadwal grup: %v", err)
		}
	})
	return nil
}

func (b *bot) handleGroupSettings(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	gctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if _, _, ok, err := b.cekAdminGrup(gctx, evt, chat); !ok {
		return err
	}
	fields := strings.Fields(strings.ToLower(args))
	statusLine := func(cat string) string {
		on, err := b.settings.IsGroupCategoryEnabled(chat.ToNonAD().String(), cat)
		if err != nil {
			return fmt.Sprintf("- %s: ?", cat)
		}
		if on {
			return fmt.Sprintf("- %s: on", cat)
		}
		return fmt.Sprintf("- %s: off", cat)
	}
	if len(fields) == 0 {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Pengaturan kategori grup ini:\n%s\n%s\n%s\n\nContoh: .groupsettings ai off",
			statusLine("game"), statusLine("media"), statusLine("ai")))
	}
	cat := fields[0]
	if cat != "game" && cat != "media" && cat != "ai" {
		return b.replyText(ctx, chat, evt, "Kategori tidak dikenal. Pilihan: game, media, ai")
	}
	if len(fields) < 2 {
		return b.replyText(ctx, chat, evt, statusLine(cat))
	}
	opt := fields[1]
	if opt != "on" && opt != "off" {
		return b.replyText(ctx, chat, evt, statusLine(cat))
	}
	enabled := opt == "on"
	if err := b.settings.SetGroupSetting(chat.ToNonAD().String(), cat, enabled); err != nil {
		return err
	}
	if enabled {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Kategori %s di grup ini sekarang ON", cat))
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("Kategori %s di grup ini sekarang OFF", cat))
}

func (b *bot) handleListOnline(r *cmdRequest) error {
	ctx, evt, chat := r.ctx, r.evt, r.chat
	if !(evt.Info.IsGroup || chat.Server == types.GroupServer) {
		return b.replyText(ctx, chat, evt, "Perintah ini hanya bisa dipakai di grup.")
	}
	gctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	members, _, err := b.groupMembers(gctx, chat)
	if err != nil {
		logx.Errorf("ambil info grup: %v", err)
		return b.replyText(ctx, chat, evt, "Gagal membaca info grup. Coba lagi sebentar lagi ya.")
	}
	_ = b.wa.SendPresence(gctx, types.PresenceAvailable)
	for _, m := range members {
		jid := m.JID
		if jid == "" {
			jid = m.PhoneNumber
		}
		j, err := types.ParseJID(jid)
		if err != nil {
			continue
		}
		_ = b.wa.SubscribePresence(gctx, j.ToNonAD())
	}

	collectOnline := func() ([]string, []string) {
		b.presenceMu.Lock()
		defer b.presenceMu.Unlock()
		var online, mentions []string
		for _, m := range members {
			if !b.memberOnlineLocked(m) {
				continue
			}
			part := guard.UserPart(m.JID)
			if part == "" {
				part = guard.UserPart(m.PhoneNumber)
			}
			if part == "" {
				continue
			}
			online = append(online, "@"+part)
			mentions = append(mentions, m.JID)
		}
		return online, mentions
	}
	// Event presence datang belakangan setelah SubscribePresence; tunggu
	// sebentar supaya daftar tidak kosong terus.
	online, mentions := collectOnline()
	for i := 0; len(online) == 0 && i < 10; i++ {
		select {
		case <-gctx.Done():
			i = 10
		case <-time.After(200 * time.Millisecond):
		}
		online, mentions = collectOnline()
	}
	if len(online) == 0 {
		return b.replyText(ctx, chat, evt, "Tidak ada member yang terdeteksi online saat ini (presence WhatsApp kosong).")
	}
	ci := quoteContext(evt)
	if ci == nil {
		ci = &waE2E.ContextInfo{}
	}
	ci.MentionedJID = mentions
	err = b.wa.SendMessage(gctx, chat, &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text:        proto.String("⏰ List Online:\n\n" + strings.Join(online, "\n")),
			ContextInfo: ci,
		},
	})
	return err
}
