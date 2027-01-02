package bot

import (
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/types"

	"ashveil/internal/db"
)

const (
	testOwner = "628111111111"
	testUser  = "628222111222"
)

func TestModerationBanBlocksUserAndUnbanRestores(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	b.cfg.OwnerNumber = testOwner
	owner := types.NewJID(testOwner, types.DefaultUserServer)
	user := types.NewJID(testUser, types.DefaultUserServer)

	if err := b.processMessage(messageEvent(".ping", user)); err != nil {
		t.Fatal(err)
	}
	if got := len(wa.sent); got != 1 {
		t.Fatalf("ping awal = %d pesan", got)
	}

	if err := b.processMessage(messageEvent(".ban "+testUser+" spam", owner)); err != nil {
		t.Fatal(err)
	}
	reply := lastSentText(t, wa)
	if !strings.Contains(reply, "dibanned permanen") || !strings.Contains(reply, "Alasan: spam") {
		t.Errorf("balasan ban = %q", reply)
	}

	before := len(wa.sent)
	if err := b.processMessage(messageEvent(".ping", user)); err != nil {
		t.Fatal(err)
	}
	if err := b.processMessage(messageEvent("halo", user)); err != nil {
		t.Fatal(err)
	}
	if len(wa.sent) != before {
		t.Errorf("user dibanned harus diabaikan, terkirim %d pesan baru", len(wa.sent)-before)
	}

	if err := b.processMessage(messageEvent(".unban "+testUser, owner)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "sudah dicabut") {
		t.Errorf("balasan unban = %q", got)
	}
	if err := b.processMessage(messageEvent(".ping", user)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); got != "pong" {
		t.Errorf("setelah unban = %q", got)
	}
}

func TestModerationTimeoutExpiresAndCanBeCleared(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	b.cfg.OwnerNumber = testOwner
	owner := types.NewJID(testOwner, types.DefaultUserServer)
	user := types.NewJID(testUser, types.DefaultUserServer)

	if err := b.processMessage(messageEvent(".timeout "+testUser+" 10m ribut", owner)); err != nil {
		t.Fatal(err)
	}
	reply := lastSentText(t, wa)
	if !strings.Contains(reply, "di-timeout selama 10 menit") || !strings.Contains(reply, "Alasan: ribut") {
		t.Errorf("balasan timeout = %q", reply)
	}
	before := len(wa.sent)
	if err := b.processMessage(messageEvent(".ping", user)); err != nil {
		t.Fatal(err)
	}
	if len(wa.sent) != before {
		t.Fatal("user timeout harus diabaikan")
	}

	now := time.Now().UnixMilli()
	if err := b.moderation.SetSanction(testUser, db.SanctionTimeout, "ribut", now-1000, now-2000); err != nil {
		t.Fatal(err)
	}
	if err := b.processMessage(messageEvent(".ping", user)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); got != "pong" {
		t.Errorf("timeout kedaluwarsa harus boleh lagi, dapat %q", got)
	}

	if err := b.processMessage(messageEvent(".timeout "+testUser+" 1h", owner)); err != nil {
		t.Fatal(err)
	}
	if err := b.processMessage(messageEvent(".untimeout "+testUser, owner)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "Timeout") || !strings.Contains(got, "sudah dicabut") {
		t.Errorf("balasan untimeout = %q", got)
	}
}

func TestModerationWarningsAndCheckUser(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	b.cfg.OwnerNumber = testOwner
	owner := types.NewJID(testOwner, types.DefaultUserServer)

	if err := b.processMessage(messageEvent(".warn "+testUser+" kasar", owner)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "total 1") || !strings.Contains(got, "kasar") {
		t.Errorf("warn 1 = %q", got)
	}
	if err := b.processMessage(messageEvent(".warn "+testUser+" spam", owner)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "total 2") {
		t.Errorf("warn 2 = %q", got)
	}
	if err := b.processMessage(messageEvent(".warns "+testUser, owner)); err != nil {
		t.Fatal(err)
	}
	got := lastSentText(t, wa)
	if !strings.Contains(got, "(2)") || !strings.Contains(got, "spam") || !strings.Contains(got, "kasar") {
		t.Errorf("warns = %q", got)
	}
	if err := b.processMessage(messageEvent(".cekuser "+testUser, owner)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "Peringatan: 2") || !strings.Contains(got, "Sanksi: tidak ada") {
		t.Errorf("cekuser = %q", got)
	}
	if err := b.processMessage(messageEvent(".unwarn "+testUser, owner)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "2 peringatan") {
		t.Errorf("unwarn = %q", got)
	}
	if err := b.processMessage(messageEvent(".warns "+testUser, owner)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "tidak punya peringatan") {
		t.Errorf("warns kosong = %q", got)
	}
}

func TestModerationOwnerProtectedAndListSanction(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	b.cfg.OwnerNumber = testOwner
	owner := types.NewJID(testOwner, types.DefaultUserServer)
	user := types.NewJID(testUser, types.DefaultUserServer)

	if err := b.processMessage(messageEvent(".ban "+testOwner, owner)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "tidak bisa dibanned") {
		t.Errorf("ban owner = %q", got)
	}
	if err := b.processMessage(messageEvent(".ban "+testUser+" spam", owner)); err != nil {
		t.Fatal(err)
	}
	if err := b.processMessage(messageEvent(".listsanction", owner)); err != nil {
		t.Fatal(err)
	}
	got := lastSentText(t, wa)
	if !strings.Contains(got, testUser) || !strings.Contains(got, "Banned") {
		t.Errorf("listsanction = %q", got)
	}
	// Non-owner tidak boleh memakai perintah manajemen.
	before := len(wa.sent)
	if err := b.processMessage(messageEvent(".unban "+testUser, user)); err != nil {
		t.Fatal(err)
	}
	if len(wa.sent) != before {
		t.Error("non-owner tidak boleh mendapat balasan perintah owner")
	}
}
