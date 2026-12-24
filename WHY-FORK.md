# Why this fork?

`rxzsu/discordgo` is an actively maintained fork of
[bwmarrin/discordgo](https://github.com/bwmarrin/discordgo) — the most
popular Go library for the Discord API. Upstream is great but has been
accumulating technical debt: a frozen toolchain, an unmaintained
websocket dependency, and a handful of genuine bugs. This fork fixes
those and adds capabilities upstream lacks.

## Real bugs fixed

| Bug | Upstream behavior | Fork behavior |
|---|---|---|
| State memory leak | Default state kept **every received message forever** (`MaxMessageCount` defaulted to 0 = unlimited) — gigabytes of RAM on busy bots | Defaults to 1000 messages per channel |
| Voice RTP timestamp overflow | The wrap-around check was dead code (`uint32 >= 0xFFFFFFFF` unreachable); long voice sessions could corrupt the RTP timestamp after ~13h | Correct overflow detection |
| Voice reconnect loop | Retried forever even after the user called `Disconnect()` | Stops when the connection is no longer registered |

## Features upstream doesn't have

- **ShardManager** — multi-shard gateway support with shared handlers and
  automatic shard-count/identify-delay discovery. Upstream has no
  sharding support at all.
- **Context-aware REST** — rate limit waits and 5xx retries abort as soon
  as the request context is cancelled; `WithContext`/`WithTimeout`/
  `WithQuery` options on every REST method.
- **REST APIs upstream defined endpoints for but never implemented**:
  Stickers, Guild Widget, Soundboard, `GuildBulkBan`, Poll API methods.
- **Typed errors** — `RESTError.Code()` for Discord API error codes
  (e.g. 50013 Missing Permissions) without string parsing.
- **Rate limiter hygiene** — context-aware bucket locking, stale-bucket
  pruning, `RemoveBucket`.
- **Observability** — `VoiceHeartbeatLatency()` in addition to the
  gateway one; `RESTError` and `RateLimitError` carry full context.

## Measured performance (benchmarks in `bench_test.go`)

- Rate limit bucket key: **4.1ns / 0 allocs** vs upstream's 25.7ns / 1
  alloc per REST request (6.3× faster, allocation-free).
- Lock-free gateway dispatch (`handlersSnapshot` + CAS `onceSnapshot` +
  `onceCount` fast path): **18.5–20.2ns** on `DispatchGoroutine` /
  `DispatchWorkerPool` (down from ~29–30ns, ~35% faster).
- Gateway event dispatch (`OnEventDispatch`): **2,185–2,338ns / 6 allocs**
  vs upstream's 3,496ns / 18 allocs (**~1.5× faster, −67% allocs**).
- Compressed gateway events (`OnEventCompressed`): **2,432–2,509ns / 1.3KB / 6 allocs**
  vs upstream's 13,334ns / 42.8KB (**~5.3× faster, 32× less memory per zlib frame**).
- Large gateway events (`OnEventLarge`, 4.2 KB): **13.3–14.0µs (301–317 MB/s) / 7 allocs**
  after replacing byte-by-byte `wsSkipString` with an 8-byte SWAR scanner
  (zero `unsafe`, CPU share cut from **27.34% → 5.44%**, **~4.75× faster**).
- Direct RFC 2046 multipart writer (`MultipartBodyWithJSON`):
  `MultipartPNG/1` **52 → 10 allocs (-81%)**, `MultipartPNG/3`
  **98 → 18 allocs (-82%)**, **~20% faster**.
- REST allocation cuts (`sync.Pool` for `RequestConfig`, packed header
  slice): `RequestPathNoOpts` **16 → 14 allocs**, `RequestPathWithBody`
  **24 → 22 allocs**.
- Optional `github.com/rxzsu/discordgo/v2/sonic` submodule: **~3× faster
  on marshal**, **~2× faster on envelope unmarshal**, and **~11% faster
  on full message unmarshal** (`sonic/bench_test.go`, Ryzen 5 5600X, Go 1.27.5).

## Modern foundation

- Go 1.27, CI: build + vet + `go test -race` on Go 1.26/1.27,
  golangci-lint at **0 issues**, CodeQL.
- `github.com/coder/websocket` instead of the unmaintained
  `gorilla/websocket`.
- Dependency count: **1 required** (`coder/websocket`); `bytedance/sonic` lives in the optional `github.com/rxzsu/discordgo/v2/sonic` submodule so default installs stay lean.
- Every release CI-verified and tagged; deprecations carry proper
  godoc markers; SemVer promised from v1.0.0.

## Staying compatible

The fork tracks upstream: no gratuitous API breaks, only two (both
documented in README) since the fork point, and upstream commits are
merged in regularly.
