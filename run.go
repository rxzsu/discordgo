package discordgo

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

// Run opens the gateway session, blocks until ctx is cancelled or an OS
// interrupt/SIGTERM signal is received, disconnects all active voice
// connections, and closes the session cleanly.
func (s *Session) Run(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	sigCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := s.OpenContext(sigCtx); err != nil {
		return err
	}

	<-sigCtx.Done()

	s.RLock()
	vcs := make([]*VoiceConnection, 0, len(s.VoiceConnections))
	for _, vc := range s.VoiceConnections {
		vcs = append(vcs, vc)
	}
	s.RUnlock()

	for _, vc := range vcs {
		_ = vc.Disconnect()
	}

	return s.Close()
}
