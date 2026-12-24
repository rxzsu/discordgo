package discordgo

// EventHandler is an interface for Discord events.
type EventHandler interface {
	// Type returns the type of event this handler belongs to.
	Type() string

	// Handle is called whenever an event of Type() happens.
	// It is the receivers responsibility to type assert that the interface
	// is the expected struct.
	Handle(*Session, interface{})
}

// EventInterfaceProvider is an interface for providing empty interfaces for
// Discord events.
type EventInterfaceProvider interface {
	// Type is the type of event this handler belongs to.
	Type() string

	// New returns a new instance of the struct this event handler handles.
	// This is called once per event.
	// The struct is provided to all handlers of the same Type().
	New() interface{}
}

// interfaceEventType is the event handler type for interface{} events.
const interfaceEventType = "__INTERFACE__"

// interfaceEventHandler is an event handler for interface{} events.
type interfaceEventHandler func(*Session, interface{})

// Type returns the event type for interface{} events.
func (eh interfaceEventHandler) Type() string {
	return interfaceEventType
}

// Handle is the handler for an interface{} event.
func (eh interfaceEventHandler) Handle(s *Session, i interface{}) {
	eh(s, i)
}

var registeredInterfaceProviders = map[string]EventInterfaceProvider{}

// registerInterfaceProvider registers a provider so that DiscordGo can
// access it's New() method.
func registerInterfaceProvider(eh EventInterfaceProvider) {
	if _, ok := registeredInterfaceProviders[eh.Type()]; ok {
		return
		// XXX:
		// if we should error here, we need to do something with it.
		// fmt.Errorf("event %s already registered", eh.Type())
	}
	registeredInterfaceProviders[eh.Type()] = eh
}

// eventHandlerInstance is a wrapper around an event handler, as functions
// cannot be compared directly.
type eventHandlerInstance struct {
	eventHandler EventHandler
}

// publishHandlersLocked stores an immutable snapshot of s.handlers for
// lock-free reads on the gateway dispatch hot path.
func (s *Session) publishHandlersLocked() {
	snap := make(map[string][]*eventHandlerInstance, len(s.handlers))
	for k, v := range s.handlers {
		if len(v) > 0 {
			snap[k] = v
		}
	}
	s.handlersSnapshot.Store(&snap)
}

// addEventHandler adds an event handler that will be fired anytime
// the Discord WSAPI matching eventHandler.Type() fires.
func (s *Session) addEventHandler(eventHandler EventHandler) func() {
	s.handlersMu.Lock()
	defer s.handlersMu.Unlock()

	if s.handlers == nil {
		s.handlers = map[string][]*eventHandlerInstance{}
	}

	t := eventHandler.Type()
	ehi := &eventHandlerInstance{eventHandler}
	old := s.handlers[t]
	next := make([]*eventHandlerInstance, len(old)+1)
	copy(next, old)
	next[len(old)] = ehi
	s.handlers[t] = next
	s.publishHandlersLocked()

	return func() {
		s.removeEventHandlerInstance(t, ehi)
	}
}

// addEventHandlerOnce adds an event handler that will be fired the next time
// the Discord WSAPI matching eventHandler.Type() fires.
func (s *Session) addEventHandlerOnce(eventHandler EventHandler) func() {
	t := eventHandler.Type()
	ehi := &eventHandlerInstance{eventHandler}

	// Increment before publishing so onceCount == 0 is never observed after
	// the new snapshot becomes visible.
	s.onceCount.Add(1)
	for {
		cur := s.onceSnapshot.Load()
		var next map[string][]*eventHandlerInstance
		if cur == nil {
			next = map[string][]*eventHandlerInstance{t: {ehi}}
		} else {
			next = make(map[string][]*eventHandlerInstance, len(*cur)+1)
			for k, v := range *cur {
				next[k] = v
			}
			old := (*cur)[t]
			slice := make([]*eventHandlerInstance, len(old)+1)
			copy(slice, old)
			slice[len(old)] = ehi
			next[t] = slice
		}
		if s.onceSnapshot.CompareAndSwap(cur, &next) {
			break
		}
	}

	return func() {
		s.removeEventHandlerInstance(t, ehi)
	}
}

// AddHandler allows you to add an event handler that will be fired anytime
// the Discord WSAPI event that matches the function fires.
// The first parameter is a *Session, and the second parameter is a pointer
// to a struct corresponding to the event for which you want to listen.
//
// eg:
//
//	Session.AddHandler(func(s *discordgo.Session, m *discordgo.MessageCreate) {
//	})
//
// or:
//
//	Session.AddHandler(func(s *discordgo.Session, m *discordgo.PresenceUpdate) {
//	})
//
// List of events can be found at this page, with corresponding names in the
// library for each event: https://discord.com/developers/docs/topics/gateway#event-names
// There are also synthetic events fired by the library internally which are
// available for handling, like Connect, Disconnect, and RateLimit.
// events.go contains all of the Discord WSAPI and synthetic events that can be handled.
//
// The return value of this method is a function, that when called will remove the
// event handler.
func (s *Session) AddHandler(handler interface{}) func() {
	eh := handlerForInterface(handler)

	if eh == nil {
		s.log(LogError, "Invalid handler type, handler will never be called")
		return func() {}
	}

	return s.addEventHandler(eh)
}

// AddHandlerOnce allows you to add an event handler that will be fired the next time
// the Discord WSAPI event that matches the function fires.
// See AddHandler for more details.
func (s *Session) AddHandlerOnce(handler interface{}) func() {
	eh := handlerForInterface(handler)

	if eh == nil {
		s.log(LogError, "Invalid handler type, handler will never be called")
		return func() {}
	}

	return s.addEventHandlerOnce(eh)
}

// removeEventHandler instance removes an event handler instance.
func (s *Session) removeEventHandlerInstance(t string, ehi *eventHandlerInstance) {
	s.handlersMu.Lock()
	defer s.handlersMu.Unlock()

	handlers := s.handlers[t]
	for i := range handlers {
		if handlers[i] == ehi {
			next := make([]*eventHandlerInstance, 0, len(handlers)-1)
			next = append(next, handlers[:i]...)
			next = append(next, handlers[i+1:]...)
			if len(next) == 0 {
				delete(s.handlers, t)
			} else {
				s.handlers[t] = next
			}
			s.publishHandlersLocked()
			break
		}
	}

	// Remove from onceSnapshot via lock-free CAS.
	if s.onceCount.Load() > 0 {
		for {
			cur := s.onceSnapshot.Load()
			if cur == nil {
				break
			}
			onceHandlers := (*cur)[t]
			found := -1
			for i := range onceHandlers {
				if onceHandlers[i] == ehi {
					found = i
					break
				}
			}
			if found < 0 {
				break
			}
			next := make(map[string][]*eventHandlerInstance, len(*cur))
			for k, v := range *cur {
				if k != t {
					next[k] = v
				}
			}
			if len(onceHandlers) > 1 {
				slice := make([]*eventHandlerInstance, 0, len(onceHandlers)-1)
				slice = append(slice, onceHandlers[:found]...)
				slice = append(slice, onceHandlers[found+1:]...)
				next[t] = slice
			}
			if s.onceSnapshot.CompareAndSwap(cur, &next) {
				s.onceCount.Add(-1)
				break
			}
		}
	}
}

// hasHandlers reports whether any handler is registered for the event
// type. The dispatch cost of an event with no listeners is not zero
// (onInterface + handle chain), so the gateway hot path can skip it.
func (s *Session) hasHandlers(t string) bool {
	if snap := s.handlersSnapshot.Load(); snap != nil {
		if len((*snap)[t]) > 0 {
			return true
		}
	}
	// Fast path: skip onceSnapshot load entirely when no once-handlers exist.
	if s.onceCount.Load() == 0 {
		return false
	}
	if snap := s.onceSnapshot.Load(); snap != nil {
		return len((*snap)[t]) > 0
	}
	return false
}

// dispatchQueueSize is the buffer size of the dispatch job queue when
// Session.DispatchWorkers is used. Jobs beyond the queue fall back to a
// goroutine so events are never dropped.
const dispatchQueueSize = 1024

// startDispatchWorkers spins up the fixed handler worker pool. It is
// called from Open when Session.DispatchWorkers > 0.
func (s *Session) startDispatchWorkers() {
	s.handlersMu.Lock()
	defer s.handlersMu.Unlock()
	jobs := make(chan func(), dispatchQueueSize)
	stop := make(chan struct{})
	s.dispatchJobs.Store(&jobs)
	s.dispatchStop = stop
	for i := 0; i < s.DispatchWorkers; i++ {
		go func() {
			for {
				select {
				case <-stop:
					return
				case f := <-jobs:
					f()
				}
			}
		}()
	}
}

// stopDispatchWorkers shuts the worker pool down.
func (s *Session) stopDispatchWorkers() {
	s.handlersMu.Lock()
	defer s.handlersMu.Unlock()
	if s.dispatchStop != nil {
		close(s.dispatchStop)
	}
	s.dispatchJobs.Store(nil)
	s.dispatchStop = nil
}

// submitDispatch runs f on the worker pool, falling back to a goroutine
// when the queue is full so that events are never dropped.
func (s *Session) submitDispatch(f func()) {
	jp := s.dispatchJobs.Load()
	if jp == nil {
		go f()
		return
	}
	select {
	case *jp <- f:
	default:
		go f()
	}
}

// handle dispatches one event to its permanent and once-only handlers
// using the immutable handlers snapshot (lock-free for permanent handlers).
func (s *Session) handle(t string, i interface{}) {
	s.handleWithSnapshot(s.handlersSnapshot.Load(), t, i)
}

func (s *Session) handleWithSnapshot(snap *map[string][]*eventHandlerInstance, t string, i interface{}) {
	pool := s.dispatchJobs.Load() != nil

	var permanent []*eventHandlerInstance
	if snap != nil {
		permanent = (*snap)[t]
	}

	for _, eh := range permanent {
		switch {
		case pool:
			eh := eh
			s.submitDispatch(func() { eh.eventHandler.Handle(s, i) })
		case s.SyncEvents:
			eh.eventHandler.Handle(s, i)
		default:
			go eh.eventHandler.Handle(s, i)
		}
	}

	// Fast path: skip onceSnapshot drain entirely when no once-handlers exist.
	if s.onceCount.Load() == 0 {
		return
	}

	// Atomically drain once-handlers via CAS so concurrent events of the same
	// type guarantee exactly-once delivery with zero mutexes.
	var onceList []*eventHandlerInstance
	for {
		cur := s.onceSnapshot.Load()
		if cur == nil {
			return
		}
		list := (*cur)[t]
		if len(list) == 0 {
			return
		}
		next := make(map[string][]*eventHandlerInstance, len(*cur)-1)
		for k, v := range *cur {
			if k != t {
				next[k] = v
			}
		}
		if s.onceSnapshot.CompareAndSwap(cur, &next) {
			s.onceCount.Add(-int64(len(list)))
			onceList = list
			break
		}
	}

	for _, eh := range onceList {
		switch {
		case pool:
			eh := eh
			s.submitDispatch(func() { eh.eventHandler.Handle(s, i) })
		case s.SyncEvents:
			eh.eventHandler.Handle(s, i)
		default:
			go eh.eventHandler.Handle(s, i)
		}
	}
}

// HandleEvent dispatches an event to registered handlers by calling internal
// methods and firing the interface{} event.
func (s *Session) HandleEvent(t string, i interface{}) {
	s.handleEvent(t, i)
}

func (s *Session) handleEvent(t string, i interface{}) {
	// All events are dispatched internally first.
	s.onInterface(i)

	snap := s.handlersSnapshot.Load()

	// Then they are dispatched to anyone handling interface{} events.
	s.handleWithSnapshot(snap, interfaceEventType, i)

	// Finally they are dispatched to any typed handlers.
	s.handleWithSnapshot(snap, t, i)
}

// setGuildIds will set the GuildID on all the members of a guild.
// This is done as event data does not have it set.
func setGuildIds(g *Guild) {
	for _, c := range g.Channels {
		c.GuildID = g.ID
	}

	for _, m := range g.Members {
		m.GuildID = g.ID
	}

	for _, vs := range g.VoiceStates {
		vs.GuildID = g.ID
	}
}

// onInterface handles all internal events and routes them to the appropriate internal handler.
func (s *Session) onInterface(i interface{}) {
	switch t := i.(type) {
	case *Ready:
		for _, g := range t.Guilds {
			setGuildIds(g)
		}
		s.onReady(t)
	case *GuildCreate:
		setGuildIds(t.Guild)
	case *GuildUpdate:
		setGuildIds(t.Guild)
	case *VoiceServerUpdate:
		go s.onVoiceServerUpdate(t)
	case *VoiceStateUpdate:
		go s.onVoiceStateUpdate(t)
	}
	err := s.State.OnInterface(s, i)
	if err != nil && s.LogLevel >= LogDebug {
		s.log(LogDebug, "error dispatching internal event, %s", err)
	}
}

// onReady handles the ready event.
func (s *Session) onReady(r *Ready) {

	// Store the SessionID within the Session struct.
	s.sessionID = r.SessionID

	// Store the ResumeGatewayURL within the Session struct.
	s.resumeGatewayURL = r.ResumeGatewayURL
}
