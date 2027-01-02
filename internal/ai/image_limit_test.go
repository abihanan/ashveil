package ai

import (
	"context"
	"errors"
	"testing"
)

func TestAskImageRejectsEmptyAndOversized(t *testing.T) {
	c := New("kunci", "model")
	if _, err := c.AskImage(context.Background(), "apa?", nil, "image/png"); !errors.Is(err, ErrImageEmpty) {
		t.Errorf("gambar kosong err = %v", err)
	}
	if _, err := c.AskImage(context.Background(), "apa?", make([]byte, MaxImageBytes+1), "image/png"); !errors.Is(err, ErrImageTooLarge) {
		t.Errorf("gambar besar err = %v", err)
	}
}
