package bot

import (
	"fmt"
	"os"
	"os/exec"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"

	"ashveil/internal/guard"
)

const (
	settingMode     = "mode"
	settingAutoread = "autoread"
)

func (b *bot) selfModeEnabled() bool {
	v, err := b.settings.GetSetting(settingMode)
	return err == nil && v == "self"
}

func (b *bot) autoReadEnabled() bool {
	v, err := b.settings.GetSetting(settingAutoread)
	return err == nil && v == "on"
}

func (b *bot) handleRuntime(r *cmdRequest) error {
	ctx, evt, chat := r.ctx, r.evt, r.chat
	text := fmt.Sprintf("Bot telah berjalan selama %s.", formatDuration(time.Since(b.startedAt)))
	return b.replyText(ctx, chat, evt, text)
}

func (b *bot) handleOwnerContact(r *cmdRequest) error {
	ctx, evt, chat := r.ctx, r.evt, r.chat
	num := guard.UserPart(b.cfg.OwnerNumber)
	if num == "" {
		return b.replyText(ctx, chat, evt, "Nomor pemilik belum diatur di OWNER_NUMBER.")
	}
	name := "Owner " + b.cfg.NamaBot
	vcard := "BEGIN:VCARD\nVERSION:3.0\n" +
		"N:" + name + "\nFN:" + name + "\n" +
		"item1.TEL;waid=" + num + ":" + num + "\n" +
		"item1.X-ABLabel:Ponsel\nEND:VCARD"
	err := b.wa.SendMessage(ctx, chat, &waE2E.Message{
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
