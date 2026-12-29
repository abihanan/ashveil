package commands

import (
	"errors"
	"strings"

	"rsc.io/qr"
)

const MaxQRText = 1500

var ErrQRText = errors.New("teks QR tidak valid")

// MakeQR membuat gambar QR (PNG) dari teks.
func MakeQR(text string) ([]byte, error) {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > MaxQRText {
		return nil, ErrQRText
	}
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return nil, ErrQRText
	}
	return code.PNG(), nil
}
