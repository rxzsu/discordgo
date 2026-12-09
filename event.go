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

// addEventHandler adds an event handler that will be fired anytime
// the Discord WSAPI matching eventHandler.Type() fires.
func (s *Session) addEventHandler(eventHandler EventHandler) func() {
	s.handlersMu.Lock()
	defer s.handlersMu.Unlock()

	if s.handlers == nil {
		s.handlers = map[string][]*eventHandlerInstance{}
	}

	ehi := &eventHandlerInstance{eventHandler}
	s.handlers[eventHandler.Type()] = append(s.handlers[eventHandler.Type()], ehi)

	return func() {
		s.removeEventHandlerInstance(eventHandler.Type(), ehi)
	}
}

// addEventHandler adds an event handler that will be fired the next time
// the Discord WSAPI matching eventHandler.Type() fires.
func (s *Session) addEventHandlerOnce(eventHandler EventHandler) func() {
	s.handlersMu.Lock()
	defer s.handlersMu.Unlock()

	s.onceMu.Lock()
	if s.onceHandlers == nil {
		s.onceHandlers = map[string][]*eventHandlerInstance{}
	}
	ehi := &eventHandlerInstance{eventHandler}
	s.onceHandlers[eventHandler.Type()] = append(s.onceHandlers[eventHandler.Type()], ehi)
	s.onceMu.Unlock()

	return func() {
		s.removeEventHandlerInstance(eventHandler.Type(), ehi)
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
			s.handlers[t] = append(handlers[:i], handlers[i+1:]...)
		}
	}

	// onceHandlers mutations are guarded by onceMu (see handle()).
	s.onceMu.Lock()
	onceHandlers := s.onceHandlers[t]
	for i := range onceHandlers {
		if onceHandlers[i] == ehi {
			s.onceHandlers[t] = append(onceHandlers[:i], onceHandlers[i+1:]...)
		}
	}
	s.onceMu.Unlock()
}

// hasHandlers reports whether any handler is registered for the event
// type. The dispatch cost of an event with no listeners is not zero
// (onInterface + handle chain), so the gateway hot path can skip it.
func (s *Session) hasHandlers(t string) bool {
	s.handlersMu.RLock()
	if len(s.handlers[t]) > 0 {
		s.handlersMu.RUnlock()
		return true
	}
	s.handlersMu.RUnlock()
	// Once-only handlers live in onceHandlers and would otherwise be
	// silently skipped by the raw-dispatch fast path.
	s.onceMu.Lock()
	defer s.onceMu.Unlock()
	return len(s.onceHandlers[t]) > 0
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
	s.dispatchJobs = make(chan func(), dispatchQueueSize)
	s.dispatchStop = make(chan struct{})
	jobs, stop := s.dispatchJobs, s.dispatchStop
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
	s.dispatchJobs = nil
	s.dispatchStop = nil
}

// submitDispatch runs f on the worker pool, falling back to a goroutine
// when the queue is full so that events are never dropped.
func (s *Session) submitDispatch(f func()) {
	select {
	case s.dispatchJobs <- f:
	default:
		go f()
	}
}

// Handles calling permanent and once handlers for an event type.
// handle dispatches one event to its handlers. It must be called with
// handlersMu (at least) RLock held by the caller; taking the read lock
// again here would deadlock against a concurrent AddHandler* writer
// (Go RWMutex writers block new readers, including the nested one).
func (s *Session) handle(t string, i interface{}) {
	pool := s.dispatchJobs != nil

	run := func(eh *eventHandlerInstance) func() {
		return func() { eh.eventHandler.Handle(s, i) }
	}

	for _, eh := range s.handlers[t] {
		switch {
		case pool:
			s.submitDispatch(run(eh))
		case s.SyncEvents:
			eh.eventHandler.Handle(s, i)
		default:
			go eh.eventHandler.Handle(s, i)
		}
	}

	// Drain once-handlers exclusively: handleEvent only holds
	// handlersMu.RLock (shared), so two concurrent events of the same
	// type could both pass the len check and mutate the map (fatal
	// concurrent map write) and double-fire the handler.
	s.onceMu.Lock()
	onceList := s.onceHandlers[t]
	if onceList != nil {
		s.onceHandlers[t] = nil
	}
	s.onceMu.Unlock()

	for _, eh := range onceList {
		switch {
		case pool:
			s.submitDispatch(run(eh))
		case s.SyncEvents:
			eh.eventHandler.Handle(s, i)
		default:
			go eh.eventHandler.Handle(s, i)
		}
	}
}

// Handles an event type by calling internal methods, firing handlers and firing the
// interface{} event.
// HandleEvent dispatches an event to registered handlers.
func (s *Session) HandleEvent(t string, i interface{}) {
	s.handleEvent(t, i)
}

func (s *Session) handleEvent(t string, i interface{}) {
	s.handlersMu.RLock()
	defer s.handlersMu.RUnlock()

	// All events are dispatched internally first.
	s.onInterface(i)

	// Then they are dispatched to anyone handling interface{} events.
	s.handle(interfaceEventType, i)

	// Finally they are dispatched to any typed handlers.
	s.handle(t, i)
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
	if err != nil {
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
