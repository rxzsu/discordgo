package discordgo

import (
	"context"
	"errors"
	"time"
)

// IsReady reports whether the gateway session has completed its handshake and
// is currently connected.
func (s *Session) IsReady() bool {
	if s == nil {
		return false
	}
	s.RLock()
	ready := s.DataReady && s.wsConn != nil
	s.RUnlock()
	return ready
}

// WaitForReady blocks until the gateway session completes its Ready handshake
// or ctx is cancelled. It returns immediately if the session is already ready.
func (s *Session) WaitForReady(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if s == nil {
		return errors.New("discordgo: nil session")
	}
	if s.IsReady() {
		return nil
	}

	readyCh := make(chan struct{})
	remove := s.AddHandlerOnce(func(_ *Session, _ *Ready) {
		close(readyCh)
	})
	defer remove()

	// Re-check after registering to avoid a lost wakeup if Ready fired between
	// the initial check and AddHandlerOnce.
	if s.IsReady() {
		return nil
	}

	select {
	case <-readyCh:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Latency returns the most recent gateway heartbeat round-trip latency, or 0
// if the session is nil or has not yet received a heartbeat ACK.
func (s *Session) Latency() time.Duration {
	if s == nil {
		return 0
	}
	return s.HeartbeatLatency()
}
