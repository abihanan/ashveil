package bot

import (
	"errors"
	"testing"

	"go.mau.fi/whatsmeow/types"

	"ashveil/internal/config"
)

func TestOwnerMatchesJIDs(t *testing.T) {
	const owner = "628111"
	noResolve := func(types.JID) (types.JID, error) { return types.EmptyJID, errors.New("tidak ada mapping") }

	if !ownerMatchesJIDs([]types.JID{types.NewJID(owner, types.DefaultUserServer)}, owner, noResolve) {
		t.Error("nomor owner harus cocok")
	}
	lid := types.NewJID("999", types.HiddenUserServer)
	if ownerMatchesJIDs([]types.JID{lid}, owner, noResolve) {
		t.Error("lid tanpa mapping bukan owner")
	}
	resolve := func(j types.JID) (types.JID, error) {
		if j.Server != types.HiddenUserServer {
			t.Errorf("resolver dipanggil untuk non-lid: %s", j)
		}
		return types.NewJID(owner, types.DefaultUserServer), nil
	}
	if !ownerMatchesJIDs([]types.JID{lid}, owner, resolve) {
		t.Error("lid yang dipetakan ke owner harus cocok")
	}
	if ownerMatchesJIDs(nil, owner, resolve) {
		t.Error("kandidat kosong bukan owner")
	}
}

func TestIsOwnerPrivateChatPeer(t *testing.T) {
	b := &bot{cfg: config.Config{OwnerNumber: "+628111"}}
	lidSender := types.NewJID("999", types.HiddenUserServer)
	// Pesan @lid tanpa SenderAlt di chat pribadi: chat berisi nomor owner.
	info := types.MessageInfo{
		MessageSource: types.MessageSource{
			Chat:   types.NewJID("628111", types.DefaultUserServer),
			Sender: lidSender,
		},
	}
	if !b.isOwner(info) {
		t.Error("owner di chat pribadi harus dikenali dari chat")
	}
	// Di grup, chat bukan pengirim: lid asing tidak boleh dianggap owner.
	info.IsGroup = true
	info.Chat = types.NewJID("123456", types.GroupServer)
	if b.isOwner(info) {
		t.Error("lid asing di grup bukan owner")
	}
	// SenderAlt nomor owner tetap dikenali.
	info.SenderAlt = types.NewJID("628111", types.DefaultUserServer)
	if !b.isOwner(info) {
		t.Error("owner lewat SenderAlt harus dikenali")
	}
	// Tanpa OWNER_NUMBER tidak ada owner.
	empty := &bot{}
	if empty.isOwner(types.MessageInfo{MessageSource: types.MessageSource{Chat: types.NewJID("628111", types.DefaultUserServer)}}) {
		t.Error("owner kosong harus false")
	}
}
