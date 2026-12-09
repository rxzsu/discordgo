package discordgo

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// CachedSession wrapper
// ------------------------------------------------------------------------------------------------

// fireTTLCacheEvent dispatches a gateway event through the session's real
// handler path (SyncEvents makes it synchronous).
func fireTTLCacheEvent(t *testing.T, s *Session, eventType string, payload interface{}) {
	t.Helper()
	s.SyncEvents = true
	s.handleEvent(eventType, payload)
}

func TestCachedSessionChannelCaching(t *testing.T) {
	var hits atomic.Int64
	s, cleanup := newFeatureTestSession(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/channels/c1" {
			http.NotFound(w, r)
			return
		}
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id": "c1", "name": "general", "type": 0}`))
	}))
	defer cleanup()

	cs := NewCachedSession(s, CachedSessionOptions{
		ChannelTTL:            time.Minute,
		MemberTTL:             -1, // member cache disabled for this test
		DisableAutoInvalidate: true,
	})
	defer cs.Close()

	ctx := context.Background()
	ch1, err := cs.Channel(ctx, "c1")
	if err != nil {
		t.Fatalf("Channel: %v", err)
	}
	ch2, err := cs.Channel(ctx, "c1")
	if err != nil {
		t.Fatalf("Channel (cached): %v", err)
	}
	if ch1.Name != "general" || ch2.Name != ch1.Name {
		t.Fatalf("unexpected channels: %+v / %+v", ch1, ch2)
	}
	if n := hits.Load(); n != 1 {
		t.Fatalf("REST hits = %d, want 1 (second call served from cache)", n)
	}

	// Invalidate: next call goes to REST again.
	cs.InvalidateChannel("c1")
	if _, err := cs.Channel(ctx, "c1"); err != nil {
		t.Fatalf("Channel after invalidate: %v", err)
	}
	if n := hits.Load(); n != 2 {
		t.Fatalf("REST hits after invalidate = %d, want 2", n)
	}
}

func TestCachedSessionGuildMemberCaching(t *testing.T) {
	var hits atomic.Int64
	s, cleanup := newFeatureTestSession(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/guilds/g1/members/u1" {
			http.NotFound(w, r)
			return
		}
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"guild_id": "g1", "user": {"id": "u1", "username": "member"}, "nick": "nick"}`))
	}))
	defer cleanup()

	cs := NewCachedSession(s, CachedSessionOptions{
		ChannelTTL:            -1,
		MemberTTL:             time.Minute,
		DisableAutoInvalidate: true,
	})
	defer cs.Close()

	ctx := context.Background()
	m1, err := cs.GuildMember(ctx, "g1", "u1")
	if err != nil {
		t.Fatalf("GuildMember: %v", err)
	}
	if _, err := cs.GuildMember(ctx, "g1", "u1"); err != nil {
		t.Fatalf("GuildMember (cached): %v", err)
	}
	if m1.User == nil || m1.User.Username != "member" {
		t.Fatalf("unexpected member: %+v", m1)
	}
	if n := hits.Load(); n != 1 {
		t.Fatalf("REST hits = %d, want 1", n)
	}

	// Invalidate, then let concurrent GetOrLoad calls share one REST
	// fetch (singleflight deduplication on a cold key).
	cs.InvalidateMember("g1", "u1")
	var wg sync.WaitGroup
	hits.Store(0)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := cs.GuildMember(ctx, "g1", "u1"); err != nil {
				t.Errorf("concurrent GuildMember: %v", err)
			}
		}()
	}
	wg.Wait()
	if n := hits.Load(); n != 1 {
		t.Fatalf("concurrent REST hits = %d, want 1", n)
	}
}

func TestCachedSessionAutoInvalidate(t *testing.T) {
	var hits atomic.Int64
	s, cleanup := newFeatureTestSession(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id": "c1", "name": "renamed", "type": 0}`))
	}))
	defer cleanup()

	cs := NewCachedSession(s, CachedSessionOptions{
		ChannelTTL: time.Minute,
		MemberTTL:  time.Minute,
	})
	defer cs.Close()

	ctx := context.Background()
	if _, err := cs.Channel(ctx, "c1"); err != nil {
		t.Fatalf("Channel: %v", err)
	}
	if n := hits.Load(); n != 1 {
		t.Fatalf("REST hits = %d, want 1", n)
	}

	// A gateway CHANNEL_UPDATE must drop the cached channel.
	fireTTLCacheEvent(t, s, channelUpdateEventType, &ChannelUpdate{
		Channel: &Channel{ID: "c1", Name: "renamed", Type: ChannelTypeGuildText},
	})
	if _, err := cs.Channel(ctx, "c1"); err != nil {
		t.Fatalf("Channel after CHANNEL_UPDATE: %v", err)
	}
	if n := hits.Load(); n != 2 {
		t.Fatalf("REST hits after CHANNEL_UPDATE = %d, want 2", n)
	}
}

func TestCachedSessionMemberAutoInvalidate(t *testing.T) {
	var hits atomic.Int64
	s, cleanup := newFeatureTestSession(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"guild_id": "g1", "user": {"id": "u1", "username": "m"}, "nick": "n"}`))
	}))
	defer cleanup()

	cs := NewCachedSession(s, CachedSessionOptions{MemberTTL: time.Minute})
	defer cs.Close()

	ctx := context.Background()
	if _, err := cs.GuildMember(ctx, "g1", "u1"); err != nil {
		t.Fatalf("GuildMember: %v", err)
	}
	if n := hits.Load(); n != 1 {
		t.Fatalf("REST hits = %d, want 1", n)
	}

	// GuildMemberUpdate invalidates exactly that member.
	fireTTLCacheEvent(t, s, guildMemberUpdateEventType, &GuildMemberUpdate{
		Member: &Member{GuildID: "g1", User: &User{ID: "u1", Username: "m"}, Nick: "new"},
	})
	if _, err := cs.GuildMember(ctx, "g1", "u1"); err != nil {
		t.Fatalf("GuildMember after GUILD_MEMBER_UPDATE: %v", err)
	}
	if n := hits.Load(); n != 2 {
		t.Fatalf("REST hits after GUILD_MEMBER_UPDATE = %d, want 2", n)
	}
}

func TestCachedSessionInvalidateGuild(t *testing.T) {
	var hits atomic.Int64
	s, cleanup := newFeatureTestSession(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"guild_id": "g1", "user": {"id": "u1", "username": "m"}}`))
	}))
	defer cleanup()

	cs := NewCachedSession(s, CachedSessionOptions{
		ChannelTTL: -1,
		MemberTTL:  time.Hour,
		MaxMembers: 100,
	})
	defer cs.Close()

	ctx := context.Background()
	// Members of two guilds.
	if _, err := cs.GuildMember(ctx, "g1", "u1"); err != nil {
		t.Fatalf("GuildMember g1: %v", err)
	}
	if _, err := cs.GuildMember(ctx, "g2", "u1"); err != nil {
		t.Fatalf("GuildMember g2: %v", err)
	}
	if n := hits.Load(); n != 2 {
		t.Fatalf("REST hits = %d, want 2", n)
	}

	// Cache is warm: no new REST calls.
	if _, err := cs.GuildMember(ctx, "g1", "u1"); err != nil {
		t.Fatalf("cached GuildMember: %v", err)
	}
	if n := hits.Load(); n != 2 {
		t.Fatalf("REST hits after cached call = %d, want 2", n)
	}

	// GUILD_DELETE invalidates only that guild's members.
	fireTTLCacheEvent(t, s, guildDeleteEventType, &GuildDelete{
		Guild: &Guild{ID: "g1"},
	})
	if _, err := cs.GuildMember(ctx, "g1", "u1"); err != nil {
		t.Fatalf("GuildMember g1 after GUILD_DELETE: %v", err)
	}
	if n := hits.Load(); n != 3 {
		t.Fatalf("REST hits after GUILD_DELETE = %d, want 3", n)
	}
	// g2's member survived the guild-scoped invalidation.
	if _, err := cs.GuildMember(ctx, "g2", "u1"); err != nil {
		t.Fatalf("GuildMember g2 after GUILD_DELETE: %v", err)
	}
	if n := hits.Load(); n != 3 {
		t.Fatalf("REST hits for untouched guild = %d, want 3", n)
	}
}

func TestCachedSessionStatsAndDisabledCaches(t *testing.T) {
	s, cleanup := newFeatureTestSession(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id": "c1", "name": "x", "type": 0}`))
	}))
	defer cleanup()

	cs := NewCachedSession(s, CachedSessionOptions{
		ChannelTTL:            -1, // disabled
		MemberTTL:             -1, // disabled
		DisableAutoInvalidate: true,
	})
	defer cs.Close()

	if cs.ChannelCache() != nil || cs.MemberCache() != nil {
		t.Fatal("caches must be nil when disabled")
	}
	// Lookups pass straight through to the session.
	if _, err := cs.Channel(context.Background(), "c1"); err != nil {
		t.Fatalf("passthrough Channel: %v", err)
	}

	st := cs.Stats()
	if st.ChannelLen != 0 || st.MemberLen != 0 {
		t.Fatalf("stats = %+v", st)
	}
}

func TestTTLCacheInvalidationDetachesLoader(t *testing.T) {
	for _, action := range []string{"delete", "clear", "load JSON", "set", "guild invalidation"} {
		t.Run(action, func(t *testing.T) {
			cache := NewTTLCache(TTLCacheOptions[memberCacheKey, *Member]{JanitorInterval: -1})
			t.Cleanup(cache.Close)
			key := memberCacheKey{GuildID: "guild", UserID: "user"}
			otherKey := memberCacheKey{GuildID: "other", UserID: "user"}
			otherMember := &Member{Nick: "other"}
			cache.Set(otherKey, otherMember)

			startLoad := func(value *Member) (func(), <-chan *Member) {
				started := make(chan struct{})
				release := make(chan struct{})
				var finish sync.Once
				unblock := func() { finish.Do(func() { close(release) }) }
				t.Cleanup(unblock)
				result := make(chan *Member, 1)
				go func() {
					got, _ := cache.GetOrLoad(context.Background(), key, func(context.Context, memberCacheKey) (*Member, error) {
						close(started)
						<-release
						return value, nil
					})
					result <- got
				}()
				select {
				case <-started:
				case <-time.After(time.Second):
					t.Fatal("loader did not start")
				}
				return unblock, result
			}

			waitResult := func(result <-chan *Member, want *Member) {
				t.Helper()
				select {
				case got := <-result:
					if got != want {
						t.Fatalf("load returned %p, want %p", got, want)
					}
				case <-time.After(time.Second):
					t.Fatal("loader did not finish")
				}
			}

			oldMember := &Member{Nick: "old"}
			newMember := &Member{Nick: "new"}
			releaseOld, oldResult := startLoad(oldMember)
			switch action {
			case "delete":
				if cache.Delete(key) {
					t.Fatal("Delete reported a live entry for an in-flight load")
				}
			case "clear":
				cache.Clear()
			case "load JSON":
				if err := cache.LoadJSON([]byte("[]")); err != nil {
					t.Fatal(err)
				}
			case "set":
				cache.Set(key, newMember)
				releaseOld()
				waitResult(oldResult, oldMember)
				if got, ok := cache.Get(key); !ok || got != newMember {
					t.Fatalf("explicit write was overwritten: %p, %t", got, ok)
				}
				return
			case "guild invalidation":
				cachedSession := CachedSession{members: cache}
				cachedSession.InvalidateGuild(key.GuildID)
				if got, ok := cache.Get(otherKey); !ok || got != otherMember {
					t.Fatalf("other guild's value was removed: %p, %t", got, ok)
				}
			}
			releaseNew, newResult := startLoad(newMember)
			releaseOld()
			waitResult(oldResult, oldMember)
			if got, ok := cache.Get(key); ok {
				t.Fatalf("old load populated the cache with %p", got)
			}
			if !cache.HasInflight(key) {
				t.Fatal("old loader removed the new in-flight call")
			}
			releaseNew()
			waitResult(newResult, newMember)
			if got, ok := cache.Get(key); !ok || got != newMember {
				t.Fatalf("new load did not populate cache: %p, %t", got, ok)
			}
		})
	}
}

