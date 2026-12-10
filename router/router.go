package router

import (
	"strings"

	"github.com/rxzsu/discordgo"
)

// HandlerFunc handles a routed Discord interaction.
type HandlerFunc func(s *discordgo.Session, i *discordgo.InteractionCreate)

// Middleware wraps a HandlerFunc.
type Middleware func(HandlerFunc) HandlerFunc

// Router dispatches Discord interactions (slash commands, components,
// autocomplete, and modals) to registered handlers.
type Router struct {
	middlewares  []Middleware
	commands     map[string]HandlerFunc
	autocomplete map[string]HandlerFunc
	components   []prefixHandler
	modals       []prefixHandler
	notFound     HandlerFunc
}

type prefixHandler struct {
	prefix  string
	handler HandlerFunc
}

// New creates a new interaction Router.
func New() *Router {
	return &Router{
		commands:     make(map[string]HandlerFunc),
		autocomplete: make(map[string]HandlerFunc),
	}
}

// Use appends middleware to the router. Middlewares run in registration order.
func (r *Router) Use(mw ...Middleware) {
	r.middlewares = append(r.middlewares, mw...)
}

// Command registers a handler for an application command by name.
func (r *Router) Command(name string, h HandlerFunc) {
	r.commands[name] = h
}

// Autocomplete registers a handler for an application command autocomplete by name.
func (r *Router) Autocomplete(name string, h HandlerFunc) {
	r.autocomplete[name] = h
}

// Component registers a handler for message components whose custom_id starts
// with prefix (use an exact custom_id or a prefix like "btn:").
func (r *Router) Component(prefix string, h HandlerFunc) {
	r.components = append(r.components, prefixHandler{prefix: prefix, handler: h})
}

// Modal registers a handler for modal submissions whose custom_id starts with prefix.
func (r *Router) Modal(prefix string, h HandlerFunc) {
	r.modals = append(r.modals, prefixHandler{prefix: prefix, handler: h})
}

// NotFound sets a fallback handler when no route matches.
func (r *Router) NotFound(h HandlerFunc) {
	r.notFound = h
}

// HandleInteraction implements discordgo's InteractionCreate event handler.
func (r *Router) HandleInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i == nil || i.Interaction == nil {
		return
	}

	var h HandlerFunc
	switch i.Type {
	case discordgo.InteractionApplicationCommand:
		h = r.commands[i.ApplicationCommandData().Name]
	case discordgo.InteractionApplicationCommandAutocomplete:
		h = r.autocomplete[i.ApplicationCommandData().Name]
	case discordgo.InteractionMessageComponent:
		h = matchPrefix(r.components, i.MessageComponentData().CustomID)
	case discordgo.InteractionModalSubmit:
		h = matchPrefix(r.modals, i.ModalSubmitData().CustomID)
	}

	if h == nil {
		h = r.notFound
	}
	if h == nil {
		return
	}

	for idx := len(r.middlewares) - 1; idx >= 0; idx-- {
		h = r.middlewares[idx](h)
	}
	h(s, i)
}

func matchPrefix(list []prefixHandler, id string) HandlerFunc {
	for _, item := range list {
		if strings.HasPrefix(id, item.prefix) {
			return item.handler
		}
	}
	return nil
}
