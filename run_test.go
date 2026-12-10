package discordgo

import (
	"context"
	"testing"
)

func TestSessionRunCancelledContext(t *testing.T) {
	s, err := New("Bot test")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := s.Run(ctx); err == nil {
		t.Fatal("expected error when Run is called with already-cancelled context")
	}
}
