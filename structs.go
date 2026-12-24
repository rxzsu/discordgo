// Discordgo - Discord bindings for Go
// Available at https://github.com/rxzsu/discordgo

// Copyright 2015-2016 Bruce Marriner <bruce@sqls.net>.  All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// This file contains all structures for the discordgo package.  These
// may be moved about later into separate files but I find it easier to have
// them all located together.

package discordgo

import (
	"bytes"
	"github.com/coder/websocket"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// A Session represents a connection to the Discord API.
type Session struct {
	sync.RWMutex

	// General configurable settings.

	// Authentication token for this session
	// TODO: Remove Below, Deprecated, Use Identify struct
	Token string

	MFA bool

	// Debug for printing JSON request/responses
	Debug    bool // Deprecated, will be removed.
	LogLevel int

	// Should the session reconnect the websocket on errors.
	ShouldReconnectOnError bool

	// Should voice connections reconnect on a session reconnect.
	ShouldReconnectVoiceOnSessionError bool

	// Should the session retry requests when rate limited.
	ShouldRetryOnRateLimit bool

	// Identify is sent during initial handshake with the discord gateway.
	// https://discord.com/developers/docs/topics/gateway#identify
	Identify          Identify
	identifyScheduler *shardIdentifyScheduler
	gatewayMetrics    gatewayMetrics

	// TODO: Remove Below, Deprecated, Use Identify struct
	// Should the session request compressed websocket data.
	Compress bool

	// Sharding
	ShardID    int
	ShardCount int

	// Should state tracking be enabled.
	// State tracking is the best way for getting the users
	// active guilds and the members of the guilds.
	StateEnabled bool

	// Whether or not to call event handlers synchronously.
	// e.g. false = launch event handlers in their own goroutines.
	SyncEvents bool

	// Exposed but should not be modified by User.

	// Whether the Data Websocket is ready
	DataReady bool // NOTE: Maybe deprecated soon

	// Max number of REST API retries
	MaxRestRetries int

	// Status stores the current status of the websocket connection
	// this is being tested, may stay, may go away.
	status int32 //nolint:unused // kept for parity with the Discord API payload

	// Whether the Voice Websocket is ready
	VoiceReady bool // NOTE: Deprecated.

	// Whether the UDP Connection is ready
	UDPReady bool // NOTE: Deprecated

	// Stores a mapping of guild id's to VoiceConnections
	VoiceConnections map[string]*VoiceConnection

	// Managed state object, updated internally with events when
	// StateEnabled is true.
	State *State

	// The http client used for REST requests
	Client *http.Client

	// RequestObserver receives one completion record per REST request,
	// including its bucket waits and retries. Set it before making requests.
	// It runs synchronously after the bucket is released and may be called
	// concurrently by different requests; it should return quickly.
	RequestObserver func(RESTRequestMetrics) `json:"-"`

	// The timeout used when dialing WebSocket connections (gateway and voice).
	DialTimeout time.Duration

	// DispatchWorkers is the optional size of a fixed worker pool used to
	// run event handlers. When 0 (default), each event handler runs in
	// its own goroutine. Setting it (e.g. 64) bounds memory during event
	// storms; handlers still run concurrently with each other. Must be
	// set before Open().
	DispatchWorkers int

	// The user agent used for REST APIs
	UserAgent string

	// Stores the last HeartbeatAck that was received (in UTC)
	LastHeartbeatAck time.Time

	// Stores the last Heartbeat sent (in UTC)
	LastHeartbeatSent time.Time
	heartbeatSentAt   time.Time // Monotonic clock for measuring the round trip.

	// used to deal with rate limits
	Ratelimiter *RateLimiter

	// Event handlers
	handlersMu       sync.RWMutex
	handlers         map[string][]*eventHandlerInstance
	handlersSnapshot atomic.Pointer[map[string][]*eventHandlerInstance]
	// onceSnapshot holds an immutable map of once-only handlers updated via
	// CompareAndSwap so adding, removing, checking, and draining once-handlers
	// are completely lock-free and guarantee exactly-once delivery.
	onceSnapshot atomic.Pointer[map[string][]*eventHandlerInstance]
	onceCount    atomic.Int64

	// dispatch worker pool (active only when DispatchWorkers > 0)
	dispatchJobs atomic.Pointer[chan func()]
	dispatchStop chan struct{}

	// reusable zlib decompressor for compressed gateway frames; used by
	// the listen goroutine and Open; CloseWithCode tears it down under
	// zMu.
	zMu  sync.Mutex
	zr   io.ReadCloser
	zbuf bytes.Buffer

	// The websocket connection.
	wsConn *websocket.Conn

	// When nil, the session is not listening.
	listening chan interface{}

	// sequence tracks the current gateway api websocket sequence number
	sequence *int64

	// stores sessions current Discord Resume Gateway
	resumeGatewayURL string

	// stores sessions current Discord Gateway
	gateway string

	// stores session ID of current Gateway connection
	sessionID string

	// used to make sure gateway websocket writes do not happen concurrently
	wsMutex sync.Mutex
}
