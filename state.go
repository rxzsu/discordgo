// Discordgo - Discord bindings for Go
// Available at https://github.com/rxzsu/discordgo

// Copyright 2015-2016 Bruce Marriner <bruce@sqls.net>.  All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// This file contains code related to state tracking.  If enabled, state
// tracking will capture the initial READY packet and many other websocket
// events and maintain an in-memory state of guilds, channels, users, and
// so forth.  This information can be accessed through the Session.State struct.

package discordgo

import (
	"errors"
	"sort"
	"sync"
)

// ErrNilState is returned when the state is nil.
var ErrNilState = errors.New("state not instantiated, please use discordgo.New() or assign Session.State")

// ErrStateNotFound is returned when the state cache
// requested is not found
var ErrStateNotFound = errors.New("state cache not found")

// ErrMessageIncompletePermissions is returned when the message
// requested for permissions does not contain enough data to
// generate the permissions.
var ErrMessageIncompletePermissions = errors.New("message incomplete, unable to determine permissions")

// A State contains the current known state.
// As discord sends this in a READY blob, it seems reasonable to simply
// use that struct as the data store.
type State struct {
	sync.RWMutex
	Ready

	// MaxMessageCount represents how many messages per channel the state will store.
	MaxMessageCount    int
	TrackChannels      bool
	TrackThreads       bool
	TrackEmojis        bool
	TrackStickers      bool
	TrackMembers       bool
	TrackThreadMembers bool
	TrackRoles         bool
	TrackVoice         bool
	TrackPresences     bool

	guildMap   map[string]*Guild
	channelMap map[string]*Channel
	memberMap  map[string]map[string]*Member

	// messageIndex maps channelID -> messageID -> *Message and mirrors
	// Channel.Messages, turning O(n) scans in MessageAdd/Message/
	// messageRemoveByID into O(1) lookups on the hottest state path.
	messageIndex map[string]map[string]*Message
	// presenceIndex maps guildID -> userID -> *Presence and mirrors
	// Guild.Presences; presence updates are the highest-volume event type
	// on large guilds.
	presenceIndex map[string]map[string]*Presence
	// voiceStateIndex maps guildID -> userID -> *VoiceState and mirrors
	// Guild.VoiceStates; VoiceState() was an O(n) scan per lookup and is
	// called by every VoiceStateUpdate event on voice-heavy guilds.
	voiceStateIndex map[string]map[string]*VoiceState
}

// NewState creates an empty state.
func NewState() *State {
	return &State{
		Ready: Ready{
			PrivateChannels: []*Channel{},
			Guilds:          []*Guild{},
		},
		TrackChannels:      true,
		TrackThreads:       true,
		TrackEmojis:        true,
		TrackStickers:      true,
		TrackMembers:       true,
		TrackThreadMembers: true,
		TrackRoles:         true,
		TrackVoice:         true,
		TrackPresences:     true,
		// Cap the per-channel message cache: 0 would mean "keep
		// everything", which grows without bound on busy servers.
		MaxMessageCount: 1000,
		guildMap:        make(map[string]*Guild),
		channelMap:      make(map[string]*Channel),
		memberMap:       make(map[string]map[string]*Member),
		messageIndex:    make(map[string]map[string]*Message),
		presenceIndex:   make(map[string]map[string]*Presence),
		voiceStateIndex: make(map[string]map[string]*VoiceState),
	}
}

func (s *State) createMemberMap(guild *Guild) {
	members := make(map[string]*Member, len(guild.Members))
	for _, m := range guild.Members {
		members[m.User.ID] = m
	}
	s.memberMap[guild.ID] = members
}

// indexVoiceStates rebuilds the per-guild voice-state index from the guild's
// current VoiceStates. Called with the state write lock held.
func (s *State) indexVoiceStates(guildID string, states []*VoiceState) {
	if len(states) == 0 {
		return
	}
	vidx := s.voiceStateIndex[guildID]
	if vidx == nil {
		vidx = make(map[string]*VoiceState, len(states))
		s.voiceStateIndex[guildID] = vidx
	}
	for _, vs := range states {
		vidx[vs.UserID] = vs
	}
}

// GuildAdd adds a guild to the current world state, or
// updates it if it already exists.
func (s *State) GuildAdd(guild *Guild) error {
	if s == nil {
		return ErrNilState
	}

	s.Lock()
	defer s.Unlock()

	// Update the channels to point to the right guild, adding them to the channelMap as we go
	for _, c := range guild.Channels {
		s.channelMap[c.ID] = c
	}

	// Add all the threads to the state in case of thread sync list.
	for _, t := range guild.Threads {
		s.channelMap[t.ID] = t
	}

	// If this guild contains a new member slice, we must regenerate the member map so the pointers stay valid
	if guild.Members != nil {
		s.createMemberMap(guild)
	} else if _, ok := s.memberMap[guild.ID]; !ok {
		// Even if we have no new member slice, we still initialize the member map for this guild if it doesn't exist
		s.memberMap[guild.ID] = make(map[string]*Member)
	}

	if g, ok := s.guildMap[guild.ID]; ok {
		// We are about to replace `g` in the state with `guild`, but first we need to
		// make sure we preserve any fields that the `guild` doesn't contain from `g`.
		if guild.MemberCount == 0 {
			guild.MemberCount = g.MemberCount
		}
		if guild.Roles == nil {
			guild.Roles = g.Roles
		}
		if guild.Emojis == nil {
			guild.Emojis = g.Emojis
		}
		if guild.Members == nil {
			guild.Members = g.Members
		}
		if guild.Presences == nil {
			guild.Presences = g.Presences
		}
		if guild.Channels == nil {
			guild.Channels = g.Channels
		}
		if guild.Threads == nil {
			guild.Threads = g.Threads
		}
		if guild.VoiceStates == nil {
			guild.VoiceStates = g.VoiceStates
		}
		*g = *guild
		// VoiceStates may have been replaced wholesale; the index must
		// follow the new slice.
		s.indexVoiceStates(guild.ID, guild.VoiceStates)
		return nil
	}

	s.Guilds = append(s.Guilds, guild)
	s.guildMap[guild.ID] = guild
	s.indexVoiceStates(guild.ID, guild.VoiceStates)

	// Index presences carried by GUILD_CREATE, mirroring onReady.
	if len(guild.Presences) > 0 {
		pidx := s.presenceIndex[guild.ID]
		if pidx == nil {
			pidx = make(map[string]*Presence)
			s.presenceIndex[guild.ID] = pidx
		}
		for _, p := range guild.Presences {
			if p.User != nil {
				pidx[p.User.ID] = p
			}
		}
	}

	return nil
}

// GuildRemove removes a guild from current world state.
func (s *State) GuildRemove(guild *Guild) error {
	if s == nil {
		return ErrNilState
	}

	s.Lock()
	defer s.Unlock()

	g, ok := s.guildMap[guild.ID]
	if !ok {
		return ErrStateNotFound
	}

	// Clean the per-guild indexes too, otherwise Channel()/Member()
	// keep returning entities of a departed guild and memberMap leaks.
	for _, c := range g.Channels {
		delete(s.channelMap, c.ID)
		delete(s.messageIndex, c.ID)
	}
	for _, t := range g.Threads {
		delete(s.channelMap, t.ID)
		delete(s.messageIndex, t.ID)
	}
	delete(s.memberMap, guild.ID)
	delete(s.presenceIndex, guild.ID)
	delete(s.voiceStateIndex, guild.ID)
	delete(s.guildMap, guild.ID)

	for i, gi := range s.Guilds {
		if gi.ID == guild.ID {
			s.Guilds = append(s.Guilds[:i], s.Guilds[i+1:]...)
			return nil
		}
	}

	return nil
}

// Guild gets a guild by ID.
// Useful for querying if @me is in a guild:
//
//	   _, err := discordgo.Session.State.Guild(guildID)
//		  isInGuild := err == nil
func (s *State) Guild(guildID string) (*Guild, error) {
	if s == nil {
		return nil, ErrNilState
	}

	s.RLock()
	defer s.RUnlock()

	if g, ok := s.guildMap[guildID]; ok {
		return g, nil
	}

	return nil, ErrStateNotFound
}

func (s *State) presenceAdd(guildID string, presence *Presence) error {
	guild, ok := s.guildMap[guildID]
	if !ok {
		return ErrStateNotFound
	}

	// Index lookup instead of an O(n) scan over guild.Presences:
	// presence updates are the highest-volume event type on large guilds.
	pidx := s.presenceIndex[guildID]
	if pidx == nil {
		pidx = make(map[string]*Presence)
		s.presenceIndex[guildID] = pidx
	}
	if p, ok := pidx[presence.User.ID]; ok {
		// guild.Presences holds the same pointer, so updating in place
		// keeps both views in sync.
		//Update status
		p.Activities = presence.Activities
		if presence.Status != "" {
			p.Status = presence.Status
		}
		if presence.ClientStatus.Desktop != "" {
			p.ClientStatus.Desktop = presence.ClientStatus.Desktop
		}
		if presence.ClientStatus.Mobile != "" {
			p.ClientStatus.Mobile = presence.ClientStatus.Mobile
		}
		if presence.ClientStatus.Web != "" {
			p.ClientStatus.Web = presence.ClientStatus.Web
		}

		//Update the optionally sent user information
		if p.User == nil {
			p.User = &User{ID: presence.User.ID}
		}
		if presence.User.Avatar != "" {
			p.User.Avatar = presence.User.Avatar
		}
		if presence.User.Discriminator != "" {
			p.User.Discriminator = presence.User.Discriminator
		}
		if presence.User.Email != "" {
			p.User.Email = presence.User.Email
		}
		if presence.User.Token != "" {
			p.User.Token = presence.User.Token
		}
		if presence.User.Username != "" {
			p.User.Username = presence.User.Username
		}

		return nil
	}

	guild.Presences = append(guild.Presences, presence)
	pidx[presence.User.ID] = presence
	return nil
}

// PresenceAdd adds a presence to the current world state, or
// updates it if it already exists.
func (s *State) PresenceAdd(guildID string, presence *Presence) error {
	if s == nil {
		return ErrNilState
	}

	s.Lock()
	defer s.Unlock()

	return s.presenceAdd(guildID, presence)
}

// PresenceRemove removes a presence from the current world state.
func (s *State) PresenceRemove(guildID string, presence *Presence) error {
	if s == nil {
		return ErrNilState
	}

	guild, err := s.Guild(guildID)
	if err != nil {
		return err
	}

	s.Lock()
	defer s.Unlock()

	if pidx := s.presenceIndex[guildID]; pidx != nil {
		p, ok := pidx[presence.User.ID]
		if !ok {
			return ErrStateNotFound
		}
		delete(pidx, presence.User.ID)
		for i := range guild.Presences {
			if guild.Presences[i] == p {
				guild.Presences = append(guild.Presences[:i], guild.Presences[i+1:]...)
				break
			}
		}
		return nil
	}

	for i, p := range guild.Presences {
		if p.User.ID == presence.User.ID {
			guild.Presences = append(guild.Presences[:i], guild.Presences[i+1:]...)
			return nil
		}
	}

	return ErrStateNotFound
}

// Presence gets a presence by ID from a guild.
func (s *State) Presence(guildID, userID string) (*Presence, error) {
	if s == nil {
		return nil, ErrNilState
	}

	s.RLock()
	defer s.RUnlock()

	if pidx := s.presenceIndex[guildID]; pidx != nil {
		if p, ok := pidx[userID]; ok {
			return p, nil
		}
		return nil, ErrStateNotFound
	}

	guild, ok := s.guildMap[guildID]
	if !ok {
		return nil, ErrStateNotFound
	}
	for _, p := range guild.Presences {
		if p.User.ID == userID {
			return p, nil
		}
	}

	return nil, ErrStateNotFound
}

// TODO: Consider moving Guild state update methods onto *Guild.

func (s *State) memberAdd(member *Member) error {
	guild, ok := s.guildMap[member.GuildID]
	if !ok {
		return ErrStateNotFound
	}

	members, ok := s.memberMap[member.GuildID]
	if !ok {
		return ErrStateNotFound
	}

	m, ok := members[member.User.ID]
	if !ok {
		members[member.User.ID] = member
		guild.Members = append(guild.Members, member)
	} else {
		// We are about to replace `m` in the state with `member`, but first we need to
		// make sure we preserve any fields that the `member` doesn't contain from `m`.
		if member.JoinedAt.IsZero() {
			member.JoinedAt = m.JoinedAt
		}
		*m = *member
	}
	return nil
}

// MemberAdd adds a member to the current world state, or
// updates it if it already exists.
func (s *State) MemberAdd(member *Member) error {
	if s == nil {
		return ErrNilState
	}

	s.Lock()
	defer s.Unlock()

	return s.memberAdd(member)
}

// MemberRemove removes a member from current world state.
func (s *State) MemberRemove(member *Member) error {
	if s == nil {
		return ErrNilState
	}

	guild, err := s.Guild(member.GuildID)
	if err != nil {
		return err
	}

	s.Lock()
	defer s.Unlock()

	members, ok := s.memberMap[member.GuildID]
	if !ok {
		return ErrStateNotFound
	}

	_, ok = members[member.User.ID]
	if !ok {
		return ErrStateNotFound
	}
	delete(members, member.User.ID)

	for i, m := range guild.Members {
		if m.User.ID == member.User.ID {
			guild.Members = append(guild.Members[:i], guild.Members[i+1:]...)
			return nil
		}
	}

	return ErrStateNotFound
}

// Member gets a member by ID from a guild.
func (s *State) Member(guildID, userID string) (*Member, error) {
	if s == nil {
		return nil, ErrNilState
	}

	s.RLock()
	defer s.RUnlock()

	members, ok := s.memberMap[guildID]
	if !ok {
		return nil, ErrStateNotFound
	}

	m, ok := members[userID]
	if ok {
		return m, nil
	}

	return nil, ErrStateNotFound
}

// RoleAdd adds a role to the current world state, or
// updates it if it already exists.
func (s *State) RoleAdd(guildID string, role *Role) error {
	if s == nil {
		return ErrNilState
	}

	guild, err := s.Guild(guildID)
	if err != nil {
		return err
	}

	s.Lock()
	defer s.Unlock()

	for i, r := range guild.Roles {
		if r.ID == role.ID {
			guild.Roles[i] = role
			return nil
		}
	}

	guild.Roles = append(guild.Roles, role)
	return nil
}

// RoleRemove removes a role from current world state by ID.
func (s *State) RoleRemove(guildID, roleID string) error {
	if s == nil {
		return ErrNilState
	}

	guild, err := s.Guild(guildID)
	if err != nil {
		return err
	}

	s.Lock()
	defer s.Unlock()

	for i, r := range guild.Roles {
		if r.ID == roleID {
			guild.Roles = append(guild.Roles[:i], guild.Roles[i+1:]...)
			return nil
		}
	}

	return ErrStateNotFound
}

// Role gets a role by ID from a guild.
func (s *State) Role(guildID, roleID string) (*Role, error) {
	if s == nil {
		return nil, ErrNilState
	}

	guild, err := s.Guild(guildID)
	if err != nil {
		return nil, err
	}

	s.RLock()
	defer s.RUnlock()

	for _, r := range guild.Roles {
		if r.ID == roleID {
			return r, nil
		}
	}

	return nil, ErrStateNotFound
}

// ChannelAdd adds a channel to the current world state, or
// updates it if it already exists.
// Channels may exist either as PrivateChannels or inside
// a guild.
func (s *State) ChannelAdd(channel *Channel) error {
	if s == nil {
		return ErrNilState
	}

	s.Lock()
	defer s.Unlock()

	// If the channel exists, replace it
	if c, ok := s.channelMap[channel.ID]; ok {
		if channel.Messages == nil {
			channel.Messages = c.Messages
		}
		if channel.PermissionOverwrites == nil {
			channel.PermissionOverwrites = c.PermissionOverwrites
		}
		if channel.ThreadMetadata == nil {
			channel.ThreadMetadata = c.ThreadMetadata
		}

		*c = *channel
		// If fresh channel data replaced the message list, the index for
		// this channel must be rebuilt to match.
		if idx := s.messageIndex[channel.ID]; idx != nil {
			for id := range idx {
				delete(idx, id)
			}
			for _, m := range channel.Messages {
				idx[m.ID] = m
			}
		}
		return nil
	}

	if channel.Type == ChannelTypeDM || channel.Type == ChannelTypeGroupDM {
		s.PrivateChannels = append(s.PrivateChannels, channel)
		s.channelMap[channel.ID] = channel
		return nil
	}

	guild, ok := s.guildMap[channel.GuildID]
	if !ok {
		return ErrStateNotFound
	}

	if channel.IsThread() {
		guild.Threads = append(guild.Threads, channel)
	} else {
		guild.Channels = append(guild.Channels, channel)
	}

	s.channelMap[channel.ID] = channel

	return nil
}

// ChannelRemove removes a channel from current world state.
func (s *State) ChannelRemove(channel *Channel) error {
	if s == nil {
		return ErrNilState
	}

	_, err := s.Channel(channel.ID)
	if err != nil {
		return err
	}

	if channel.Type == ChannelTypeDM || channel.Type == ChannelTypeGroupDM {
		s.Lock()
		defer s.Unlock()

		for i, c := range s.PrivateChannels {
			if c.ID == channel.ID {
				s.PrivateChannels = append(s.PrivateChannels[:i], s.PrivateChannels[i+1:]...)
				break
			}
		}
		delete(s.channelMap, channel.ID)
		delete(s.messageIndex, channel.ID)
		return nil
	}

	guild, err := s.Guild(channel.GuildID)
	if err != nil {
		return err
	}

	s.Lock()
	defer s.Unlock()

	if channel.IsThread() {
		for i, t := range guild.Threads {
			if t.ID == channel.ID {
				guild.Threads = append(guild.Threads[:i], guild.Threads[i+1:]...)
				break
			}
		}
	} else {
		for i, c := range guild.Channels {
			if c.ID == channel.ID {
				guild.Channels = append(guild.Channels[:i], guild.Channels[i+1:]...)
				break
			}
		}
	}

	delete(s.channelMap, channel.ID)
	// Messages of a removed channel are unreachable; dropping the index
	// entry prevents it from leaking for the session's lifetime.
	delete(s.messageIndex, channel.ID)

	return nil
}

// ThreadListSync syncs guild threads with provided ones.
func (s *State) ThreadListSync(tls *ThreadListSync) error {
	guild, err := s.Guild(tls.GuildID)
	if err != nil {
		return err
	}

	s.Lock()
	defer s.Unlock()

	// This algorithm filters out archived or
	// threads which are children of channels in channelIDs
	// and then it adds all synced threads to guild threads and cache
	index := 0
outer:
	for _, t := range guild.Threads {
		if !t.ThreadMetadata.Archived && tls.ChannelIDs != nil {
			for _, v := range tls.ChannelIDs {
				if t.ParentID == v {
					delete(s.channelMap, t.ID)
					continue outer
				}
			}
			guild.Threads[index] = t
			index++
		} else {
			delete(s.channelMap, t.ID)
		}
	}
	guild.Threads = guild.Threads[:index]
	for _, t := range tls.Threads {
		s.channelMap[t.ID] = t
		guild.Threads = append(guild.Threads, t)
	}

	for _, m := range tls.Members {
		if c, ok := s.channelMap[m.ID]; ok {
			c.Member = m
		}
	}

	return nil
}

// ThreadMembersUpdate updates thread members list
func (s *State) ThreadMembersUpdate(tmu *ThreadMembersUpdate) error {
	thread, err := s.Channel(tmu.ID)
	if err != nil {
		return err
	}
	s.Lock()
	defer s.Unlock()

	// Iterate backwards: removing while ranging forward invalidates the
	// indices of the slice being ranged over (out-of-range panic with
	// 2+ removed members). RemovedMembers are user IDs, so compare
	// against UserID (ThreadMember.ID is the thread ID).
	for idx := len(thread.Members) - 1; idx >= 0; idx-- {
		for _, removedMember := range tmu.RemovedMembers {
			if thread.Members[idx].UserID == removedMember {
				thread.Members = append(thread.Members[:idx], thread.Members[idx+1:]...)
				break
			}
		}
	}

	for _, addedMember := range tmu.AddedMembers {
		thread.Members = append(thread.Members, addedMember.ThreadMember)
		if addedMember.Member != nil {
			err = s.memberAdd(addedMember.Member)
			if err != nil {
				return err
			}
		}
		if addedMember.Presence != nil {
			err = s.presenceAdd(tmu.GuildID, addedMember.Presence)
			if err != nil {
				return err
			}
		}
	}
	thread.MemberCount = tmu.MemberCount

	return nil
}

// ThreadMemberUpdate sets or updates member data for the current user.
func (s *State) ThreadMemberUpdate(mu *ThreadMemberUpdate) error {
	s.Lock()
	defer s.Unlock()

	thread, ok := s.channelMap[mu.ID]
	if !ok {
		return ErrStateNotFound
	}

	// Mutate under the write lock: the *Channel is shared with all
	// readers of the state maps.
	thread.Member = mu.ThreadMember
	return nil
}

// Channel gets a channel by ID, it will look in all guilds and private channels.
func (s *State) Channel(channelID string) (*Channel, error) {
	if s == nil {
		return nil, ErrNilState
	}

	s.RLock()
	defer s.RUnlock()

	if c, ok := s.channelMap[channelID]; ok {
		return c, nil
	}

	return nil, ErrStateNotFound
}

// Emoji returns an emoji for a guild and emoji id.
func (s *State) Emoji(guildID, emojiID string) (*Emoji, error) {
	if s == nil {
		return nil, ErrNilState
	}

	guild, err := s.Guild(guildID)
	if err != nil {
		return nil, err
	}

	s.RLock()
	defer s.RUnlock()

	for _, e := range guild.Emojis {
		if e.ID == emojiID {
			return e, nil
		}
	}

	return nil, ErrStateNotFound
}

// EmojiAdd adds an emoji to the current world state.
func (s *State) EmojiAdd(guildID string, emoji *Emoji) error {
	if s == nil {
		return ErrNilState
	}

	guild, err := s.Guild(guildID)
	if err != nil {
		return err
	}

	s.Lock()
	defer s.Unlock()

	for i, e := range guild.Emojis {
		if e.ID == emoji.ID {
			guild.Emojis[i] = emoji
			return nil
		}
	}

	guild.Emojis = append(guild.Emojis, emoji)
	return nil
}

// EmojisAdd adds multiple emojis to the world state.
func (s *State) EmojisAdd(guildID string, emojis []*Emoji) error {
	for _, e := range emojis {
		if err := s.EmojiAdd(guildID, e); err != nil {
			return err
		}
	}
	return nil
}

// MessageAdd adds a message to the current world state, or updates it if it exists.
// If the channel cannot be found, the message is discarded.
// Messages are kept in state up to s.MaxMessageCount per channel.
func (s *State) MessageAdd(message *Message) error {
	if s == nil {
		return ErrNilState
	}

	s.Lock()
	defer s.Unlock()

	// Channel lookup under the write lock: the old code took a read lock
	// via Channel() first and then re-acquired the write lock, two lock
	// round-trips per message event.
	c, ok := s.channelMap[message.ChannelID]
	if !ok {
		return ErrStateNotFound
	}

	// If the message exists, merge in the new message contents.
	// The index makes this an O(1) lookup instead of a full scan.
	idx := s.messageIndex[message.ChannelID]
	if idx == nil {
		idx = make(map[string]*Message)
		s.messageIndex[message.ChannelID] = idx
	}
	if m, ok := idx[message.ID]; ok {
		if message.Content != "" {
			m.Content = message.Content
		}
		if message.EditedTimestamp != nil {
			m.EditedTimestamp = message.EditedTimestamp
		}
		if message.Mentions != nil {
			m.Mentions = message.Mentions
		}
		if message.Embeds != nil {
			m.Embeds = message.Embeds
		}
		if message.Attachments != nil {
			m.Attachments = message.Attachments
		}
		if !message.Timestamp.IsZero() {
			m.Timestamp = message.Timestamp
		}
		if message.Author != nil {
			m.Author = message.Author
		}
		if message.Components != nil {
			m.Components = message.Components
		}

		return nil
	}

	if s.MaxMessageCount > 0 && len(c.Messages) >= s.MaxMessageCount {
		if len(c.Messages) == s.MaxMessageCount {
			// Shift in-place when at capacity: avoids reslicing the slice header
			// forward (which leaks evicted *Message pointers in the backing array
			// and forces periodic 2x reallocations).
			delete(idx, c.Messages[0].ID)
			copy(c.Messages, c.Messages[1:])
			c.Messages[len(c.Messages)-1] = message
			idx[message.ID] = message
			return nil
		}

		// MaxMessageCount was lowered after messages were already buffered.
		c.Messages = append(c.Messages, message)
		idx[message.ID] = message
		excess := len(c.Messages) - s.MaxMessageCount
		for _, evicted := range c.Messages[:excess] {
			delete(idx, evicted.ID)
		}
		copy(c.Messages, c.Messages[excess:])
		clear(c.Messages[s.MaxMessageCount:])
		c.Messages = c.Messages[:s.MaxMessageCount]
		return nil
	}

	c.Messages = append(c.Messages, message)
	idx[message.ID] = message

	return nil
}

// MessageRemove removes a message from the world state.
func (s *State) MessageRemove(message *Message) error {
	if s == nil {
		return ErrNilState
	}

	return s.messageRemoveByID(message.ChannelID, message.ID)
}

// messageRemoveByID removes a message by channelID and messageID from the world state.
func (s *State) messageRemoveByID(channelID, messageID string) error {
	s.Lock()
	defer s.Unlock()

	// Channel lookup under the write lock (see MessageAdd): one lock
	// round-trip instead of a read lock followed by a write lock.
	c, ok := s.channelMap[channelID]
	if !ok {
		return ErrStateNotFound
	}

	if idx := s.messageIndex[channelID]; idx != nil {
		if _, ok := idx[messageID]; !ok {
			return ErrStateNotFound
		}
		for i, m := range c.Messages {
			if m.ID == messageID {
				delete(idx, messageID)
				copy(c.Messages[i:], c.Messages[i+1:])
				c.Messages[len(c.Messages)-1] = nil
				c.Messages = c.Messages[:len(c.Messages)-1]
				return nil
			}
		}
		// Stale index entry (e.g. ChannelAdd replaced the channel with
		// fresh data): drop it so the channel cannot wedge forever.
		delete(idx, messageID)
		return ErrStateNotFound
	}

	// No index (state built before tracking started): fall back to scan.
	for i, m := range c.Messages {
		if m.ID == messageID {
			copy(c.Messages[i:], c.Messages[i+1:])
			c.Messages[len(c.Messages)-1] = nil
			c.Messages = c.Messages[:len(c.Messages)-1]
			return nil
		}
	}

	return ErrStateNotFound
}

func (s *State) voiceStateUpdate(update *VoiceStateUpdate) error {
	// Everything runs under one write lock: the old code took a read lock
	// via Guild() first and then re-acquired the write lock.
	s.Lock()
	defer s.Unlock()

	guild, ok := s.guildMap[update.GuildID]
	if !ok {
		return ErrStateNotFound
	}

	vidx := s.voiceStateIndex[update.GuildID]

	// Handle Leaving Channel
	if update.ChannelID == "" {
		for i, state := range guild.VoiceStates {
			if state.UserID == update.UserID {
				guild.VoiceStates = append(guild.VoiceStates[:i], guild.VoiceStates[i+1:]...)
				if vidx != nil {
					delete(vidx, update.UserID)
				}
				return nil
			}
		}
	} else {
		for i, state := range guild.VoiceStates {
			if state.UserID == update.UserID {
				guild.VoiceStates[i] = update.VoiceState
				if vidx != nil {
					vidx[update.UserID] = update.VoiceState
				}
				return nil
			}
		}

		guild.VoiceStates = append(guild.VoiceStates, update.VoiceState)
		if vidx == nil {
			vidx = make(map[string]*VoiceState)
			s.voiceStateIndex[update.GuildID] = vidx
		}
		vidx[update.UserID] = update.VoiceState
	}

	return nil
}

// VoiceState gets a VoiceState by guild and user ID.
func (s *State) VoiceState(guildID, userID string) (*VoiceState, error) {
	if s == nil {
		return nil, ErrNilState
	}

	// One read lock covers both the guild check and the index/scan: the
	// scan over guild.VoiceStates used to run without any lock at all,
	// racing with voiceStateUpdate on concurrent events.
	s.RLock()
	defer s.RUnlock()

	if _, ok := s.guildMap[guildID]; !ok {
		return nil, ErrStateNotFound
	}

	if vidx := s.voiceStateIndex[guildID]; vidx != nil {
		if vs, ok := vidx[userID]; ok {
			return vs, nil
		}
		return nil, ErrStateNotFound
	}

	// No index for this guild (state predates the index): scan.
	if guild, ok := s.guildMap[guildID]; ok {
		for _, state := range guild.VoiceStates {
			if state.UserID == userID {
				return state, nil
			}
		}
	}

	return nil, ErrStateNotFound
}

// Message gets a message by channel and message ID.
func (s *State) Message(channelID, messageID string) (*Message, error) {
	if s == nil {
		return nil, ErrNilState
	}

	// One read lock covers channel and message lookup (the old code took
	// the read lock twice: once via Channel(), once for the index/scan).
	s.RLock()
	defer s.RUnlock()

	c, ok := s.channelMap[channelID]
	if !ok {
		return nil, ErrStateNotFound
	}

	if idx := s.messageIndex[channelID]; idx != nil {
		if m, ok := idx[messageID]; ok {
			return m, nil
		}
		return nil, ErrStateNotFound
	}

	for _, m := range c.Messages {
		if m.ID == messageID {
			return m, nil
		}
	}

	return nil, ErrStateNotFound
}

// OnReady takes a Ready event and updates all internal state.
func (s *State) onReady(se *Session, r *Ready) (err error) {
	if s == nil {
		return ErrNilState
	}

	s.Lock()
	defer s.Unlock()

	// We must track at least the current user for Voice, even
	// if state is disabled, store the bare essentials.
	if !se.StateEnabled {
		ready := Ready{
			Version:     r.Version,
			SessionID:   r.SessionID,
			User:        r.User,
			Shard:       r.Shard,
			Application: r.Application,
		}

		s.Ready = ready

		return nil
	}

	s.Ready = *r

	// Reset the indexes: a fresh READY (e.g. after a non-resumable
	// reconnect) is the authoritative world state; keeping entries from
	// the previous session leaves phantom guilds/channels behind.
	s.guildMap = make(map[string]*Guild, len(s.Guilds))
	s.channelMap = make(map[string]*Channel)
	s.memberMap = make(map[string]map[string]*Member, len(s.Guilds))
	s.messageIndex = make(map[string]map[string]*Message)
	s.presenceIndex = make(map[string]map[string]*Presence)
	s.voiceStateIndex = make(map[string]map[string]*VoiceState)

	for _, g := range s.Guilds {
		s.guildMap[g.ID] = g
		s.createMemberMap(g)
		s.indexVoiceStates(g.ID, g.VoiceStates)

		// READY carries presences: index them, otherwise presenceAdd
		// would append duplicates instead of updating in place, and
		// Presence() would miss READY-provided entries entirely.
		if len(g.Presences) > 0 {
			pidx := s.presenceIndex[g.ID]
			if pidx == nil {
				pidx = make(map[string]*Presence)
				s.presenceIndex[g.ID] = pidx
			}
			for _, p := range g.Presences {
				if p.User != nil {
					pidx[p.User.ID] = p
				}
			}
		}

		for _, c := range g.Channels {
			s.channelMap[c.ID] = c
		}
	}

	for _, c := range s.PrivateChannels {
		s.channelMap[c.ID] = c
	}

	return nil
}

// OnInterface handles all events related to states.
func (s *State) OnInterface(se *Session, i interface{}) (err error) {
	if s == nil {
		return ErrNilState
	}

	r, ok := i.(*Ready)
	if ok {
		return s.onReady(se, r)
	}

	if !se.StateEnabled {
		return nil
	}

	switch t := i.(type) {
	case *GuildCreate:
		err = s.GuildAdd(t.Guild)
	case *GuildUpdate:
		err = s.GuildAdd(t.Guild)
	case *GuildDelete:
		var old *Guild
		old, err = s.Guild(t.ID)
		if err == nil {
			oldCopy := *old
			t.BeforeDelete = &oldCopy
		}

		err = s.GuildRemove(t.Guild)
	case *GuildMemberAdd:
		// Update MemberCount under the write lock: the read-modify-write
		// races with concurrent member events (DispatchWorkers, other
		// goroutines calling into the state).
		s.Lock()
		if guild, ok := s.guildMap[t.Member.GuildID]; ok {
			guild.MemberCount++
		}
		s.Unlock()

		// Caches member if tracking is enabled.
		if s.TrackMembers {
			err = s.MemberAdd(t.Member)
		}
	case *GuildMemberUpdate:
		if s.TrackMembers {
			var old *Member
			old, err = s.Member(t.GuildID, t.User.ID)
			if err == nil {
				oldCopy := *old
				t.BeforeUpdate = &oldCopy
			}

			err = s.MemberAdd(t.Member)
		}
	case *GuildMemberRemove:
		// Update MemberCount under the write lock (see GuildMemberAdd).
		s.Lock()
		if guild, ok := s.guildMap[t.Member.GuildID]; ok {
			guild.MemberCount--
		}
		s.Unlock()

		// Removes member from the cache if tracking is enabled.
		if s.TrackMembers {
			old, err := s.Member(t.Member.GuildID, t.Member.User.ID)
			if err == nil {
				oldCopy := *old
				t.BeforeDelete = &oldCopy
			}

			_ = s.MemberRemove(t.Member)
		}
	case *GuildMembersChunk:
		if s.TrackMembers {
			for i := range t.Members {
				t.Members[i].GuildID = t.GuildID
				err = s.MemberAdd(t.Members[i])
			}
		}

		if s.TrackPresences {
			for _, p := range t.Presences {
				err = s.PresenceAdd(t.GuildID, p)
			}
		}
	case *GuildRoleCreate:
		if s.TrackRoles {
			_ = s.RoleAdd(t.GuildID, t.Role)
		}
	case *GuildRoleUpdate:
		if s.TrackRoles {
			old, err := s.Role(t.GuildID, t.Role.ID)
			if err == nil {
				oldCopy := *old
				t.BeforeUpdate = &oldCopy
			}

			_ = s.RoleAdd(t.GuildID, t.Role)
		}
	case *GuildRoleDelete:
		if s.TrackRoles {
			old, err := s.Role(t.GuildID, t.RoleID)
			if err == nil {
				oldCopy := *old
				t.BeforeDelete = &oldCopy
			}

			_ = s.RoleRemove(t.GuildID, t.RoleID)
		}
	case *GuildEmojisUpdate:
		if s.TrackEmojis {
			var guild *Guild
			guild, gerr := s.Guild(t.GuildID)
			if gerr != nil {
				return gerr
			}
			s.Lock()
			defer s.Unlock()
			guild.Emojis = t.Emojis
		}
	case *GuildStickersUpdate:
		if s.TrackStickers {
			var guild *Guild
			guild, gerr := s.Guild(t.GuildID)
			if gerr != nil {
				return gerr
			}
			s.Lock()
			defer s.Unlock()
			guild.Stickers = t.Stickers
		}
	case *ChannelCreate:
		if s.TrackChannels {
			_ = s.ChannelAdd(t.Channel)
		}
	case *ChannelUpdate:
		if s.TrackChannels {
			old, err := s.Channel(t.ID)
			if err == nil {
				oldCopy := *old
				t.BeforeUpdate = &oldCopy
			}
			_ = s.ChannelAdd(t.Channel)
		}
	case *ChannelDelete:
		if s.TrackChannels {
			old, err := s.Channel(t.ID)
			if err == nil {
				oldCopy := *old
				t.BeforeDelete = &oldCopy
			}
			_ = s.ChannelRemove(t.Channel)
		}
	case *ThreadCreate:
		if s.TrackThreads {
			_ = s.ChannelAdd(t.Channel)
		}
	case *ThreadUpdate:
		if s.TrackThreads {
			old, err := s.Channel(t.ID)
			if err == nil {
				oldCopy := *old
				t.BeforeUpdate = &oldCopy
			}
			_ = s.ChannelAdd(t.Channel)
		}
	case *ThreadDelete:
		if s.TrackThreads {
			old, err := s.Channel(t.ID)
			if err == nil {
				oldCopy := *old
				t.BeforeDelete = &oldCopy
			}
			_ = s.ChannelRemove(t.Channel)
		}
	case *ThreadMemberUpdate:
		if s.TrackThreads {
			err = s.ThreadMemberUpdate(t)
		}
	case *ThreadMembersUpdate:
		if s.TrackThreadMembers {
			err = s.ThreadMembersUpdate(t)
		}
	case *ThreadListSync:
		if s.TrackThreads {
			err = s.ThreadListSync(t)
		}
	case *MessageCreate:
		if s.MaxMessageCount != 0 {
			err = s.MessageAdd(t.Message)
		}
	case *MessageUpdate:
		if s.MaxMessageCount != 0 {
			var old *Message
			old, err = s.Message(t.ChannelID, t.ID)
			if err == nil {
				oldCopy := *old
				t.BeforeUpdate = &oldCopy
			}

			err = s.MessageAdd(t.Message)
		}
	case *MessageDelete:
		if s.MaxMessageCount != 0 {
			var old *Message
			old, err = s.Message(t.ChannelID, t.ID)
			if err == nil {
				oldCopy := *old
				t.BeforeDelete = &oldCopy
			}

			err = s.MessageRemove(t.Message)
		}
	case *MessageDeleteBulk:
		if s.MaxMessageCount != 0 {
			for _, mID := range t.Messages {
				_ = s.messageRemoveByID(t.ChannelID, mID)
			}
		}
	case *VoiceStateUpdate:
		if s.TrackVoice {
			var old *VoiceState
			old, err = s.VoiceState(t.GuildID, t.UserID)
			if err == nil {
				oldCopy := *old
				t.BeforeUpdate = &oldCopy
			}

			err = s.voiceStateUpdate(t)
		}
	case *PresenceUpdate:
		if s.TrackPresences {
			_ = s.PresenceAdd(t.GuildID, &t.Presence)
		}
		if s.TrackMembers {
			if t.Status == StatusOffline {
				return
			}

			var m *Member
			m, err = s.Member(t.GuildID, t.User.ID)

			if err != nil {
				// Member not found; this is a user coming online
				m = &Member{
					GuildID: t.GuildID,
					User:    t.User,
				}
			} else {
				if t.User.Username != "" {
					m.User.Username = t.User.Username
				}
			}

			err = s.MemberAdd(m)
		}

	}

	return
}

// UserChannelPermissions returns the permission of a user in a channel.
// userID    : The ID of the user to calculate permissions for.
// channelID : The ID of the channel to calculate permission for.
func (s *State) UserChannelPermissions(userID, channelID string) (apermissions int64, err error) {
	if s == nil {
		return 0, ErrNilState
	}

	channel, err := s.Channel(channelID)
	if err != nil {
		return
	}

	guild, err := s.Guild(channel.GuildID)
	if err != nil {
		return
	}

	member, err := s.Member(guild.ID, userID)
	if err != nil {
		return
	}

	return memberPermissions(guild, channel, userID, member.Roles), nil
}

// MessagePermissions returns the permissions of the author of the message
// in the channel in which it was sent.
func (s *State) MessagePermissions(message *Message) (apermissions int64, err error) {
	if s == nil {
		return 0, ErrNilState
	}

	if message.Author == nil || message.Member == nil {
		return 0, ErrMessageIncompletePermissions
	}

	channel, err := s.Channel(message.ChannelID)
	if err != nil {
		return
	}

	guild, err := s.Guild(channel.GuildID)
	if err != nil {
		return
	}

	return memberPermissions(guild, channel, message.Author.ID, message.Member.Roles), nil
}

// UserColor returns the color of a user in a channel.
// While colors are defined at a Guild level, determining for a channel is more useful in message handlers.
// 0 is returned in cases of error, which is the color of @everyone.
// userID    : The ID of the user to calculate the color for.
// channelID   : The ID of the channel to calculate the color for.
func (s *State) UserColor(userID, channelID string) int {
	if s == nil {
		return 0
	}

	channel, err := s.Channel(channelID)
	if err != nil {
		return 0
	}

	guild, err := s.Guild(channel.GuildID)
	if err != nil {
		return 0
	}

	member, err := s.Member(guild.ID, userID)
	if err != nil {
		return 0
	}

	return firstRoleColorColor(guild, member.Roles)
}

// MessageColor returns the color of the author's name as displayed
// in the client associated with this message.
func (s *State) MessageColor(message *Message) int {
	if s == nil {
		return 0
	}

	if message.Member == nil || message.Member.Roles == nil {
		return 0
	}

	channel, err := s.Channel(message.ChannelID)
	if err != nil {
		return 0
	}

	guild, err := s.Guild(channel.GuildID)
	if err != nil {
		return 0
	}

	return firstRoleColorColor(guild, message.Member.Roles)
}

func firstRoleColorColor(guild *Guild, memberRoles []string) int {
	// Sort a COPY of guild.Roles: sorting the shared slice in place would
	// race with concurrent state writers (RoleAdd writes guild.Roles[i]
	// under the state lock) and reorder the slice every call. The color
	// selection result is identical.
	roles := make(Roles, len(guild.Roles))
	copy(roles, guild.Roles)
	sort.Sort(roles)

	for _, role := range roles {
		for _, roleID := range memberRoles {
			if role.ID == roleID {
				if role.Color != 0 {
					return role.Color
				}
			}
		}
	}

	for _, role := range roles {
		if role.ID == guild.ID {
			return role.Color
		}
	}

	return 0
}
