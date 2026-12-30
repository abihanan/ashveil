package bot

import (
	"strings"

	"go.mau.fi/whatsmeow/types"

	"ashveil/internal/guard"
)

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
