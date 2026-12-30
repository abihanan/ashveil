package bot

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// waTransport adalah seam antara modul bot dan WhatsApp. Semua handler hanya
// memanggil antarmuka ini, jadi di tes bisa diganti adapter palsu tanpa
// koneksi jaringan.
type waTransport interface {
	SendMessage(ctx context.Context, to types.JID, msg *waE2E.Message) error
	Download(ctx context.Context, msg whatsmeow.DownloadableMessage) ([]byte, error)
	Upload(ctx context.Context, plaintext []byte, appInfo whatsmeow.MediaType) (whatsmeow.UploadResponse, error)
	IsConnected() bool

	GetGroupInfo(ctx context.Context, jid types.JID) (*types.GroupInfo, error)
	GetJoinedGroups(ctx context.Context) ([]*types.GroupInfo, error)
	UpdateGroupParticipants(ctx context.Context, jid types.JID, participantChanges []types.JID, action whatsmeow.ParticipantChange) ([]types.GroupParticipant, error)
	SetGroupName(ctx context.Context, jid types.JID, name string) error
	SetGroupTopic(ctx context.Context, jid types.JID, previousID, newID, topic string) error
	SetGroupPhoto(ctx context.Context, jid types.JID, avatar []byte) (string, error)
	SetGroupLocked(ctx context.Context, jid types.JID, locked bool) error
	SetGroupAnnounce(ctx context.Context, jid types.JID, announce bool) error
	GetGroupInviteLink(ctx context.Context, jid types.JID, reset bool) (string, error)
	LeaveGroup(ctx context.Context, jid types.JID) error
	SendPresence(ctx context.Context, state types.Presence) error
	SubscribePresence(ctx context.Context, jid types.JID) error
	UpdateBlocklist(ctx context.Context, jid types.JID, action events.BlocklistChangeAction, dhash string) (*types.Blocklist, error)
	MarkRead(ctx context.Context, ids []types.MessageID, timestamp time.Time, chat, sender types.JID) error

	OwnJID() types.JID
	OwnLID() types.JID
	PhoneForLID(ctx context.Context, jid types.JID) (types.JID, error)
	SetProfilePhoto(ctx context.Context, jpeg []byte) error
}

// waClient adalah adapter produksi: meneruskan panggilan ke whatsmeow.Client.
type waClient struct {
	*whatsmeow.Client
}

func newWAClient(c *whatsmeow.Client) *waClient {
	return &waClient{Client: c}
}

func (w *waClient) SendMessage(ctx context.Context, to types.JID, msg *waE2E.Message) error {
	_, err := w.Client.SendMessage(ctx, to, msg)
	return err
}

func (w *waClient) MarkRead(ctx context.Context, ids []types.MessageID, timestamp time.Time, chat, sender types.JID) error {
	return w.Client.MarkRead(ctx, ids, timestamp, chat, sender)
}

func (w *waClient) OwnJID() types.JID {
	if w.Client == nil || w.Client.Store == nil {
		return types.EmptyJID
	}
	return w.Client.Store.GetJID()
}

func (w *waClient) OwnLID() types.JID {
	if w.Client == nil || w.Client.Store == nil {
		return types.EmptyJID
	}
	return w.Client.Store.GetLID()
}

func (w *waClient) PhoneForLID(ctx context.Context, jid types.JID) (types.JID, error) {
	if w.Client == nil || w.Client.Store == nil || w.Client.Store.LIDs == nil {
		return types.EmptyJID, errors.New("mapping LID tidak tersedia")
	}
	return w.Client.Store.LIDs.GetPNForLID(ctx, jid.ToNonAD())
}

// SetProfilePhoto mengganti foto profil bot lewat IQ mentah karena whatsmeow
// versi ini belum menyediakan fungsi publik untuk foto profil sendiri.
func (w *waClient) SetProfilePhoto(ctx context.Context, jpeg []byte) error {
	di := w.Client.DangerousInternals()
	id := w.Client.GenerateMessageID()
	ch := di.WaitResponse(id)
	attrs := binary.Attrs{
		"id":    id,
		"to":    types.ServerJID.String(),
		"type":  "set",
		"xmlns": "w:profile:picture",
	}
	if own := w.Client.Store.GetJID(); !own.IsEmpty() {
		attrs["target"] = own.ToNonAD().String()
	}
	node := binary.Node{
		Tag:   "iq",
		Attrs: attrs,
		Content: []binary.Node{{
			Tag:     "picture",
			Attrs:   binary.Attrs{"type": "image"},
			Content: jpeg,
		}},
	}
	if err := di.SendNode(ctx, node); err != nil {
		di.CancelResponse(id, ch)
		return err
	}
	select {
	case resp := <-ch:
		if resp == nil {
			return fmt.Errorf("respons kosong")
		}
		if typ, _ := resp.Attrs["type"].(string); typ == "error" {
			return fmt.Errorf("IQ error")
		}
		return nil
	case <-ctx.Done():
		di.CancelResponse(id, ch)
		return ctx.Err()
	}
}
