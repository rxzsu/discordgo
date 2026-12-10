package discordgo

import "time"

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

// Latency returns the most recent gateway heartbeat round-trip latency, or 0
// if the session is nil or has not yet received a heartbeat ACK.
func (s *Session) Latency() time.Duration {
	if s == nil {
		return 0
	}
	return s.HeartbeatLatency()
}
