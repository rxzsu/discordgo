export type Lang = 'ru' | 'en'

export interface BenchmarkRow {
  id: string
  name: string
  label: Record<Lang, string>
  forkNs: number
  upstreamNs: number
  forkBytes: number
  upstreamBytes: number
  speedBadge: Record<Lang, string>
  memBadge: Record<Lang, string>
}

export const benchmarkData: BenchmarkRow[] = [
  {
    id: 'on-event-compressed',
    name: 'OnEventCompressed',
    label: { ru: 'Сжатые Gateway-события (zlib)', en: 'Compressed Gateway events (zlib)' },
    forkNs: 2954,
    upstreamNs: 12973,
    forkBytes: 1378,
    upstreamBytes: 42850,
    speedBadge: { ru: '4.39× быстрее', en: '4.39× faster' },
    memBadge: { ru: '31× меньше памяти', en: '31× less memory' },
  },
  {
    id: 'request-path-body',
    name: 'RequestPathWithBody',
    label: { ru: 'REST-запрос с телом 8 KiB', en: '8 KiB REST response + headers' },
    forkNs: 3820,
    upstreamNs: 9654,
    forkBytes: 11752,
    upstreamBytes: 21304,
    speedBadge: { ru: '2.53× быстрее', en: '2.53× faster' },
    memBadge: { ru: '−45% памяти', en: '−45% memory' },
  },
  {
    id: 'get-bucket-concurrent',
    name: 'GetBucketConcurrent',
    label: { ru: 'RateLimiter (12 потоков)', en: 'Concurrent RateLimiter (12 threads)' },
    forkNs: 37.2,
    upstreamNs: 93.21,
    forkBytes: 48,
    upstreamBytes: 48,
    speedBadge: { ru: '2.51× быстрее', en: '2.51× faster' },
    memBadge: { ru: '16 шардов', en: '16 shards' },
  },
  {
    id: 'on-event-dispatch',
    name: 'OnEventDispatch',
    label: { ru: 'Обработка MESSAGE_CREATE', en: 'MESSAGE_CREATE event dispatch' },
    forkNs: 2475,
    upstreamNs: 4334,
    forkBytes: 1377,
    upstreamBytes: 2203,
    speedBadge: { ru: '1.75× быстрее', en: '1.75× faster' },
    memBadge: { ru: '−37% памяти', en: '−37% memory' },
  },
  {
    id: 'state-message-add',
    name: 'StateMessageAdd',
    label: { ru: 'Кэш сообщений в State', en: 'State message cache upsert' },
    forkNs: 154.4,
    upstreamNs: 181.9,
    forkBytes: 484,
    upstreamBytes: 460,
    speedBadge: { ru: '1.18× быстрее', en: '1.18× faster' },
    memBadge: { ru: 'O(1) индекс', en: 'O(1) index' },
  },
]

export const bentoFeatures = [
  {
    title: { ru: 'Живой WebSocket и Go 1.27', en: 'Modern WebSocket & Go 1.27' },
    desc: {
      ru: 'coder/websocket вместо заброшенного gorilla/websocket. Context-aware запросы и таймауты из коробки.',
      en: 'coder/websocket instead of unmaintained gorilla/websocket. Context-aware requests and timeouts built in.',
    },
  },
  {
    title: { ru: 'Встроенный ShardManager', en: 'Built-in ShardManager' },
    desc: {
      ru: 'Автоматическое определение числа шардов, общие обработчики и метрики Gateway. В bwmarrin этого нет.',
      en: 'Automatic shard discovery, shared handlers, and Gateway metrics. Not available in bwmarrin.',
    },
  },
  {
    title: { ru: '16-шардовый RateLimiter', en: '16-Shard RateLimiter' },
    desc: {
      ru: 'Запросы в разные каналы не блокируют друг друга на одном общем мьютексе. Быстрее в 2.5× под нагрузкой.',
      en: 'Requests across channels never block on a single global mutex. 2.5× faster under concurrency.',
    },
  },
  {
    title: { ru: 'Без утечек памяти', en: 'Zero Memory Leaks' },
    desc: {
      ru: 'Лимит сообщений в State по умолчанию (1000 вместо бесконечности), очистка буферов и фиксы Voice-соединений.',
      en: 'Bounded State message cache (1000 vs unlimited in upstream), clean buffer eviction, and Voice reconnect fixes.',
    },
  },
  {
    title: { ru: 'Типизация и билдеры', en: 'Typed Handlers & Builders' },
    desc: {
      ru: 'AddHandlerTyped[E], fluent-билдеры для эмбедов/кнопок/модалок и HTTP-сервер для Interactions.',
      en: 'Compile-time safe AddHandlerTyped[E], fluent builders for embeds/buttons/modals, and HTTP Interaction server.',
    },
  },
  {
    title: { ru: 'Drop-in миграция', en: 'Drop-in Replacement' },
    desc: {
      ru: 'Совместимый API. Просто поменяй import на github.com/rxzsu/discordgo и при желании добавь -tags goccy.',
      en: 'API-compatible with upstream. Swap your import path to github.com/rxzsu/discordgo and optionally build with -tags goccy.',
    },
  },
]

export interface DocSection {
  id: string
  tab: Record<Lang, string>
  title: Record<Lang, string>
  summary: Record<Lang, string>
  code: string
}

export const docSections: DocSection[] = [
  {
    id: 'quickstart',
    tab: { ru: 'Старт', en: 'Quick Start' },
    title: { ru: 'Установка и первая сессия', en: 'Install & First Session' },
    summary: {
      ru: 'Используй OpenContext для отмены запуска по таймауту и AddHandlerTyped для проверки типа события при компиляции.',
      en: 'Use OpenContext for cancellable startup and AddHandlerTyped for compile-time event type safety.',
    },
    code: `package main

import (
    "context"
    "log"
    "time"

    "github.com/rxzsu/discordgo"
)

func main() {
    s, err := discordgo.New("Bot " + token)
    if err != nil {
        log.Fatal(err)
    }
    s.Identify.Intents = discordgo.IntentsGuildMessages

    discordgo.AddHandlerTyped(s, func(s *discordgo.Session, m *discordgo.MessageCreate) {
        if m.Content == "!ping" {
            _, _ = s.ChannelMessageSend(m.ChannelID, "Pong!")
        }
    })

    ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
    defer cancel()
    if err := s.OpenContext(ctx); err != nil {
        log.Fatal(err)
    }
    defer s.Close()
    select {}
}`,
  },
  {
    id: 'sharding',
    tab: { ru: 'Шардинг', en: 'Sharding' },
    title: { ru: 'ShardManager и метрики', en: 'ShardManager & Metrics' },
    summary: {
      ru: 'Автоматически запрашивает число шардов, настраивает каждую сессию и собирает метрики Gateway.',
      en: 'Automatically discovers shard count, configures each session, and exposes Gateway metrics.',
    },
    code: `mgr, err := discordgo.NewShardManager("Bot "+token, discordgo.ShardingConfig{
    ConfigureSession: func(s *discordgo.Session) {
        s.Identify.Intents = discordgo.IntentsGuilds | discordgo.IntentsGuildMessages
        s.DispatchWorkers = 64
    },
})
if err != nil {
    log.Fatal(err)
}

mgr.AddHandlerTyped(func(s *discordgo.Session, m *discordgo.MessageCreate) {
    // Runs for events from every shard
})

if err := mgr.OpenContext(ctx); err != nil {
    log.Fatal(err)
}
defer mgr.Close()`,
  },
  {
    id: 'builders',
    tab: { ru: 'Билдеры', en: 'Builders' },
    title: { ru: 'Ответы на слэш-команды и кнопки', en: 'Interaction Replies & Components' },
    summary: {
      ru: 'Однострочные ответы ReplyEphemeral / FollowUp и fluent-конструкторы без ручных литералов структур.',
      en: 'One-line ReplyEphemeral / FollowUp helpers and fluent builders without verbose struct literals.',
    },
    code: `discordgo.AddHandlerTyped(s, func(s *discordgo.Session, i *discordgo.InteractionCreate) {
    if i.Type != discordgo.InteractionApplicationCommand {
        return
    }
    _ = s.ReplyEphemeral(i.Interaction, "Processing...")

    row := discordgo.NewRow().
        AddButton(discordgo.NewPrimaryButton("Confirm", "ok")).
        AddButton(discordgo.NewDangerButton("Cancel", "no")).
        Build()

    embed := discordgo.NewEmbed().
        Title("Ready").
        Color(0x0071E3).
        Field("Status", "Done", true).
        Build()

    _, _ = s.FollowUpEmbeds(i.Interaction, []*discordgo.MessageEmbed{embed})
    _ = s.ReplyComponents(i.Interaction, []discordgo.MessageComponent{&row})
})`,
  },
  {
    id: 'tuning',
    tab: { ru: 'Тюнинг', en: 'Tuning' },
    title: { ru: 'Ускорение JSON и контекстные опции', en: 'JSON Acceleration & Request Options' },
    summary: {
      ru: 'Включи goccy/go-json тегом сборки для −61% задержки декодирования и ограничивай REST-запросы через WithTimeout.',
      en: 'Enable goccy/go-json via build tag for −61% decode latency and scope REST calls with WithTimeout.',
    },
    code: `// 1. Build with fast JSON (optional):
//    go build -tags goccy ./...

// 2. Bound goroutines during event storms:
s.DispatchWorkers = 64

// 3. Per-request timeout & query params on any REST call:
msg, err := s.ChannelMessageSend(
    channelID,
    "Hello",
    discordgo.WithTimeout(3*time.Second),
)`,
  },
]
