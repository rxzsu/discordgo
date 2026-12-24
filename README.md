# DiscordGo (fork)

[![CI](https://github.com/rxzsu/discordgo/actions/workflows/ci.yml/badge.svg)](https://github.com/rxzsu/discordgo/actions/workflows/ci.yml) [![Go Reference](https://pkg.go.dev/badge/github.com/rxzsu/discordgo/v2.svg)](https://pkg.go.dev/github.com/rxzsu/discordgo/v2) [![Go Report Card](https://goreportcard.com/badge/github.com/rxzsu/discordgo)](https://goreportcard.com/report/github.com/rxzsu/discordgo) [![Website](https://img.shields.io/badge/Website-websiteds.vercel.app-0071E3?logo=vercel)](https://websiteds.vercel.app)

<img align="right" alt="DiscordGo logo" src="docs/img/discordgo.svg" width="400">

This is an actively maintained fork of [bwmarrin/discordgo](https://github.com/bwmarrin/discordgo) —
a [Go](https://golang.org/) package providing low-level bindings to the
[Discord](https://discord.com/) API (REST, Gateway websocket, and voice).

It keeps tracking upstream improvements while adding its own modernizations
and fixes on top. See **[WHY-FORK.md](WHY-FORK.md)** for the motivation and
measured numbers, and [CHANGELOG.md](CHANGELOG.md) for the full list of
differences from upstream.

## Differences from upstream (short version)

- **Go 1.27.4+** required; `github.com/coder/websocket` instead of the
  unmaintained `gorilla/websocket`.
- **Fixed spurious gateway reconnects** caused by a broken heartbeat-ACK
  timeout calculation in upstream.
- **Context-aware REST layer**: rate limit waits and 5xx retries abort as
  soon as the request context is cancelled or times out.
- **New request options**: `WithTimeout(d)`, `WithQuery(k, v)` — per-request
  timeout and query parameters for any REST method.
- **`RESTError.Code()`** — typed access to Discord API error codes.
- **Poll API methods**: `ChannelPollAnswerVoters`, `ChannelPollExpire`.
- **Voice reconnect loop stops** when the connection was manually
  disconnected instead of retrying forever.
- **Rate limiter**: context-aware bucket locking (`LockBucketContext`) and
  automatic pruning of stale buckets.
- **ShardManager** (`sharding.go`): multi-shard gateway support with
  shared handlers, automatic shard count/identify-delay discovery —
  upstream has none. See `examples/sharding`.
- **Cancellable startup**: `Session.OpenContext(ctx)` and
  `ShardManager.OpenContext(ctx)` cancel gateway discovery and handshakes;
  the manager also cancels identify delays and closes partially started
  shards. Existing `Open()` methods remain available. After a successful
  startup, use `Close()` to disconnect.
- **Per-shard configuration**: `ShardingConfig.ConfigureSession` sets
  intents, HTTP clients and other session options before connecting. It
  also configures the temporary session used for gateway discovery.
- **Gateway metrics**: `Session.GatewayMetrics()` and
  `ShardManager.GatewayMetrics()` expose connection and resume counters,
  identify scheduler wait time and budget rejections, and the latest
  acknowledged heartbeat latency for each shard.
- **`GuildBulkBan`**: ban up to 200 users in a single API call.
- **Stickers, guild widget, soundboard**: full REST coverage of APIs
  that upstream defined endpoints for but never implemented methods for.
- **Guild Incident Actions (raid panic mode)**: `GuildIncidentActionsEdit`
  and `GuildWithIncidentsData` — temporarily disable invites/DMs during a
  raid and read the current `IncidentsData`.
- **Extended audit log filters**: `GuildAuditLogsComplex` supports the full
  query set, including `after` and `application_id`.
- **Guild Member Verification API**: `GuildMemberVerification` and
  `GuildMemberVerificationEdit` read and update a community guild's
  verification form.
- **Guild Welcome Screen and Vanity URL APIs**: `GuildWelcomeScreen` /
  `GuildWelcomeScreenEdit` and `GuildVanityURL` / `GuildVanityURLEdit`
  manage the community welcome screen and the custom invite code.
  `GuildWelcomeScreenEnable` sets the welcome text and recommended channels
  and enables the screen in one request.
- **Partial onboarding edits**: `GuildOnboardingEditPartial` updates only
  the supplied onboarding fields (prompts, default channels, enabled flag)
  via `?partial=true` instead of rewriting the whole flow.
- **Typed event handlers (generics)**: `AddHandlerTyped` /
  `AddHandlerOnceTyped` accept `func(*Session, *E)` with the event type as
  a compile-time generic parameter — a handler registered for the wrong
  event type is a compile error instead of a handler that silently never
  fires. Zero-copy dispatch over the existing handler machinery;
  `WaitForEvent[E]` / `WaitForEventContext[E]` wait for a (filterable)
  event with a timeout. Upstream only offers `AddHandler(interface{})`.
- **Builders for messages, embeds, components and modals**: fluent DSL
  (`NewEmbed`, `NewMessage`, `NewRow`, `NewPrimaryButton`/...,
  `NewSelectMenu`, `NewModal`, ...) that constructs the regular library
  structs — no manual struct literals, and `MessageBuilder.Send(s, ch)`
  posts directly. Upstream requires hand-assembling `MessageSend`,
  `MessageEmbed`, `ActionsRow`, `Button`, `SelectMenu` and modal payloads.
- **Interaction reply helpers**: one-line `Reply` / `ReplyEphemeral` /
  `ReplyEmbeds` / `ReplyComponents` / `ReplyDeferred(+Ephemeral)` /
  `FollowUp(+Ephemeral)` / `ReplyAutocomplete` / `ReplyModal` on top of
  `InteractionRespond` / `FollowupMessageCreate` with the usual
  `RequestOption` support.
- **HTTP interaction server**: `InteractionServer` is a standalone
  `http.Handler` that receives Discord interactions over HTTP (webhook
  mode) instead of the gateway — Ed25519 signature verification,
  automatic PING handling, per-type handlers, optional auto-defer with
  REST followups, replay protection and panic recovery.
- **Application command sync**: `ApplicationCommandsSync` diffs the
  desired command set against the registered one and issues only the
  minimal create/update/delete batch (dry-run and report included); JSON
  snapshots (`SaveApplicationCommandSnapshot`) enable offline drift
  checks in CI.
- **Voice audio toolkit**: paced opus/PCM senders (`SendOpusFrames`,
  `SendOpusStream`, `SendPCMStream`, `SendPCM16`), stdlib-only DCA
  parsing (`DCAReader`, `ReadAllDCA`, `ReadDCAFile`) and a 16-bit PCM
  helper set (resample, mix, fades, silence) over the public
  VoiceConnection API.
- **Typed handler middleware**: composable `TypedMiddleware[E]` chains
  (`ChainTyped`, `TypedPipeline`) with builtin panic recovery, timing
  logs, scope filters, deduplication (`DedupTyped`) and anti-flood
  throttling (`ThrottleTyped`), applied via `AddHandlerTypedWith`.
- **OAuth2**: full authorization-code flow (`OAuth2Flow`,
  `ExchangeCode`, `RefreshToken`), `TokenManager` with mutex-guarded
  refresh, jittered auto-refresh and persistence, the `OAuth2Transport`
  RoundTripper and 23 scope helpers with presets.
- **Generic TTL cache**: `TTLCache[K, V]` (TTL jitter, singleflight
  `GetOrLoad`, janitor, metrics, persistence) and `CachedSession` for
  Channel/Member lookups automatically invalidated by gateway events.

### Breaking changes vs upstream

- `Session.Dialer *websocket.Dialer` was replaced with
  `Session.DialTimeout time.Duration` (default 10s).
- `IntentsAllWithoutPrivileged` now includes the poll intents
  (`MESSAGE_POLL_VOTE_ADD/REMOVE` events). Build your intent set manually
  if you want the old default.
- The import path is `github.com/rxzsu/discordgo/v2`.

## Performance tuning

The library exposes JSON hooks used by all encoding/decoding paths:

```go
discordgo.Marshal = json.Marshal   // default
discordgo.Unmarshal = json.Unmarshal
```

High-throughput bots can plug a faster implementation without forking.
Or import the optional `sonic` submodule for its side effect (it lives in its
own `go.mod` so the root module stays dependency-light):

```sh
go get github.com/rxzsu/discordgo/v2/sonic
```

```go
import _ "github.com/rxzsu/discordgo/v2/sonic"
```

Measured on this repo's benchmarks (Ryzen 5 5600X, Go 1.27.5), gateway event decode:

| JSON          | small event (368 B) | large event (4.2 KB)             |
|---------------|--------------------:|---------------------------------:|
| encoding/json | **2434 ns/op**      | 19291 ns/op (218 MB/s)           |
| sonic         | 2469 ns/op (+1%)    | **17164 ns/op** (-11%, 245 MB/s) |
| goccy/go-json | 6684 ns/op (+175%)  | 54616 ns/op (+183%, 77 MB/s)     |

On Go 1.27, stdlib `encoding/json` is already competitive on small events and
faster than `goccy/go-json` across the board. Importing
`github.com/rxzsu/discordgo/v2/sonic` sets the hooks before any session is
created, or set `discordgo.Marshal`/`Unmarshal` manually **before** calling
`discordgo.New()`.

Comparisons on real API payloads (`sonic/bench_test.go`, Ryzen 5 5600X, Go 1.27.5) show `sonic` is
**~3× faster on marshal** (`456–461 ns/op` vs `1361–1397 ns/op`), **~2× faster on envelope unmarshal**
(`372–384 ns/op` vs `765–779 ns/op`), and **~11% faster on full message unmarshal** (`2577–2673 ns/op`
vs `2877–3065 ns/op`) — at the cost of +2 allocs per call. The default stays stdlib;
`import _ "github.com/rxzsu/discordgo/v2/sonic"` is the recommended accelerator for throughput-sensitive
deployments on amd64.

![Benchmark Comparison](docs/img/benchmarks_v1.10.2.svg)

### Latest core optimizations (`v2.1.0` / `master`)

Measured on `AMD Ryzen 5 5600X`, `windows/amd64`, Go 1.27.5 (default `encoding/json`):

| Benchmark | Before | After | Improvement |
|---|---:|---:|---|
| `DispatchGoroutine` | 28.6–30.2 ns · 8 B · 1 alloc | **18.5–20.2 ns · 8 B · 1 alloc** | **~35% faster** (lock-free snapshot) |
| `DispatchWorkerPool` | 29.5–30.6 ns · 8 B · 1 alloc | **19.4–20.0 ns · 8 B · 1 alloc** | **~35% faster** (lock-free snapshot) |
| `OnEventCompressed` | 2,904–3,039 ns · 1,378 B · 8 allocs | **2,432–2,509 ns · 1,346 B · 6 allocs** | **−2 allocs, ~17% faster** |
| `OnEventLarge` (4.2 KB) | 16.1–16.9 µs · 5,480 B · 9 allocs | **13.3–14.0 µs · 5,446 B · 7 allocs** | **−2 allocs, ~20–24% faster (301–317 MB/s, SWAR `wsSkipString`)** |
| `wsSkipString` (CPU profile share) | 27.34% (760 ms) | **5.44% (160 ms)** | **~4.75× faster** (8-byte SWAR, zero `unsafe`) |
| `OnEventDispatch` | 2,434–2,806 ns · 1,377 B · 8 allocs | **2,185–2,338 ns · 1,345 B · 6 allocs** | **−2 allocs, ~8–10% faster** |
| `RequestPathNoOpts` | 1,312–1,347 ns · 2,280 B · 16 allocs | **1,278–1,296 ns · 2,233 B · 14 allocs** | **−2 allocs** |
| `RequestPathWithBody` | 3,540–3,691 ns · 11,752 B · 24 allocs | **3,349–3,552 ns · 11,710 B · 22 allocs** | **−2 allocs** |
| `MultipartPNG/1` | 40.5–41.4 µs · 273.6 KB · 52 allocs | **32.3–33.9 µs · 271.4 KB · 10 allocs** | **−81% allocs, ~20% faster** |
| `MultipartPNG/3` | 109–115 µs · 800.7 KB · 98 allocs | **89.7–90.1 µs · 796.2 KB · 18 allocs** | **−82% allocs, ~20% faster** |

### Fork vs Upstream (`bwmarrin/discordgo`)

Head-to-head benchmarks on the same machine (`AMD Ryzen 5 5600X`, `windows/amd64`, Go 1.27.5, medians of `-count=5`, default `encoding/json`):

| Benchmark | `rxzsu/discordgo` (fork) | `bwmarrin/discordgo` (upstream) | Speedup / Savings |
|---|---:|---:|---:|
| `OnEventCompressed` (zlib gateway event) | **2,646 ns** · 1,378 B · 8 allocs | 13,334 ns · 42,802 B · 23 allocs | **5.04× faster**, **31× less memory** |
| `RequestPathWithBody` (8 KiB REST + headers) | **3,457 ns** · 11,752 B · 24 allocs | 6,714 ns · 21,304 B · 42 allocs | **1.94× faster**, **−45% memory** |
| `OnEventDispatch` (text `MESSAGE_CREATE`) | **2,368 ns** · 1,377 B · 8 allocs | 3,496 ns · 2,155 B · 18 allocs | **1.48× faster**, **−56% allocs** |
| `RequestPathNoOpts` (empty REST request) | **1,267 ns** · 2,280 B · 16 allocs | 1,809 ns · 2,488 B · 25 allocs | **1.43× faster**, **−36% allocs** |
| `GetBucketConcurrent` (12-thread rate limiter) | **76.4 ns** · 48 B · 1 alloc | 93.1 ns · 48 B · 1 alloc | **1.22× faster** (16 shards) |
| `StateMessageAdd` (message state cache) | **167 ns** · 484 B · 2 allocs | 170 ns · 460 B · 3 allocs | ~equal time, **−1 alloc** |
| `GetBucketSerial` (single-thread rate limiter) | 11.4 ns · 0 B · 0 allocs | **10.9 ns** · 0 B · 0 allocs | Upstream ~5% faster uncontended |

> Plus fork-only optimizations: `BucketIDFromURL` runs in **4.08 ns / 0 allocs** (vs `25.7 ns / 1 alloc` for `strings.SplitN`), `MultipartBodyWithJSON` preallocates buffers for single-file uploads (`55.8 µs` vs `74.2 µs`), and `DispatchWorkers` bounds goroutines during event storms.

### Other Go Discord libraries

Decoding the same 1.2 KB `MESSAGE_CREATE` payload with `encoding/json`
(medians of 5–7 runs; full table and methodology in
[docs/benchmarks.mdx](docs/benchmarks.mdx)):

| Library | ns/op | B/op | allocs/op |
|---|---:|---:|---:|
| `diamondburned/arikawa/v3` | **8,750** | 2,027 | 17 |
| `andersfylling/disgord` | 11,700 | **1,676** | 26 |
| `disgoorg/disgo` | 12,650 | 2,788 | 25 |
| `bwmarrin/discordgo` (upstream) | 12,830 | 2,458 | 30 |
| `rxzsu/discordgo` (fork) | 12,900 | 2,618 | 30 |

The fork is on par with upstream on JSON decoding (the small gap is struct
size, not the decoder). Its wins are on the gateway dispatch and REST paths,
which are not directly comparable across libraries.

### Observing REST requests

Set `RequestObserver` before making requests to collect metrics without
adding a metrics backend dependency:

```go
s.RequestObserver = func(m discordgo.RESTRequestMetrics) {
    log.Printf("REST method=%s status=%d duration=%s retries=%d rate_limits=%d failed=%t",
        m.Method, m.StatusCode, m.Duration, m.Retries, m.RateLimits, m.Error != nil)
}
```

The callback runs once per completed REST operation, after releasing its
bucket, and includes bucket waits and automatic retries. It runs
synchronously and may be called concurrently; keep it short and protect
shared counters. The record describes the HTTP operation; high-level JSON
encoding and decoding are outside its scope. It has no URL, headers, or
payload fields.

For sharded bots, install the callback through
`ShardingConfig.ConfigureSession`.

### Event dispatch concurrency

By default every gateway event handler runs in its own goroutine, which
preserves handler isolation. For fine-grained control:

- `Session.SyncEvents = true` — dispatch synchronously (no goroutine
  per event); only for fully thread-safe handlers.
- `Session.DispatchWorkers = 64` (before `Open()`) — run handlers on a
  fixed worker pool of that size. Bounds memory during event storms
  (e.g. GUILD_CREATE on many servers); if the 1024-slot queue is full,
  jobs fall back to a goroutine so events are never dropped.

The rate limiter uses 16 independent shards (lock + map per shard), so
bucket lookups do not serialize REST traffic on a single mutex.

For maximum JSON throughput on amd64, import `_ "github.com/rxzsu/discordgo/v2/sonic"` (see above).

## Getting Started

### Installing

This assumes you already have a working Go environment, if not please see
[this page](https://golang.org/doc/install) first.

```sh
go get github.com/rxzsu/discordgo/v2
```

### Usage

Import the package into your project.

```go
import "github.com/rxzsu/discordgo/v2"
```

Construct a new Discord client which can be used to access the variety of
Discord API functions and to set callback functions for Discord events.

```go
discord, err := discordgo.New("Bot " + "authentication token")
```

The fork additionally provides compile-time typed event handlers, fluent
builders and one-line interaction replies:

```go
// Typed handler: wrong event type = compile error, not a silent no-op.
discordgo.AddHandlerTyped(discord, func(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}
	// One-line ephemeral reply, then the slow work, then a followup.
	if err := s.ReplyEphemeral(i.Interaction, "Work started"); err != nil {
		return
	}
	// Buttons via the fluent component builders.
	row := discordgo.NewRow().
		AddButton(discordgo.NewPrimaryButton("Accept", "role-accept")).
		AddButton(discordgo.NewDangerButton("Deny", "role-deny")).
		Build()
	_ = s.ReplyComponents(i.Interaction, []discordgo.MessageComponent{&row})
	_, _ = s.FollowUpEphemeral(i.Interaction, "Done")
})

// Sending messages with embeds:
_, _ = discordgo.NewMessage().
	Content("Release!").
	AddEmbed(discordgo.NewEmbed().Title("v1.8.0").Color(0x5865F2).
		Field("Typed handlers", "compile-time safe", true)).
	Send(discord, channelID)
```

See Documentation and Examples below for more detailed information.

## Documentation

**NOTICE**: This library and the Discord API are unfinished. Because of that
there may be major changes to both in the future.

The DiscordGo project has its own documentation page, generated from the
source with [Godoc](https://godoc.org):

- [Godoc for this fork](https://pkg.go.dev/github.com/rxzsu/discordgo/v2)
- [Upstream documentation site](https://bwmarrin.github.io/discordgo/)

The examples in [examples/](examples/) demonstrate the most common features,
including webhook-mode interactions (`examples/interaction_server`), the
fluent builders (`examples/builders`) and application command syncing
(`examples/commands_sync`).

## Roadmap to v1.0

The fork is currently at **v1.8.0**. The original v1.0 roadmap is retained
below as historical context:

- [x] Modern toolchain (Go 1.27.4) and maintained websocket dependency
- [x] Context-aware REST core (rate limit waits and retries respect
      cancellation); `WithContext`/`WithTimeout`/`WithQuery` are the
      official way to scope requests — the fork will **not** duplicate
      every REST method with a `*Context` variant
- [x] CI (build/vet/test -race on two Go versions, golangci-lint at
      0 issues)
- [x] Reproducible `go generate` for `eventhandlers.go` (verified
      byte-identical)
- [x] Deprecation audit: legacy APIs carry proper `// Deprecated:`
      godoc markers; dead aliases removed
- [ ] One release cycle (≈1 month) without breaking API changes
- [ ] Upstream sync check before final tag

### Stability promise (from v1.0.0 onward)

Semantic versioning: breaking API changes only in major versions,
deprecations get at least one minor release of overlap before removal.

## Keeping up with upstream

To pull in the latest upstream changes:

```sh
git remote add upstream https://github.com/bwmarrin/discordgo.git
git fetch upstream
git merge upstream/master
```

## Contributing

Issues and pull requests against this fork are welcome. Changes that also
apply to upstream are best sent to
[bwmarrin/discordgo](https://github.com/bwmarrin/discordgo) first.

## License

See [LICENSE](LICENSE) (BSD-3-Clause, same as upstream).
