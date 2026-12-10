package router

import (
	"testing"

	"github.com/rxzsu/discordgo/v2"
)

func TestRouterDispatchAndMiddleware(t *testing.T) {
	r := New()
	var order []string
	r.Use(func(next HandlerFunc) HandlerFunc {
		return func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			order = append(order, "mw1")
			next(s, i)
		}
	})
	r.Command("ping", func(s *discordgo.Session, i *discordgo.InteractionCreate) {
		order = append(order, "ping")
	})
	r.Component("btn:", func(s *discordgo.Session, i *discordgo.InteractionCreate) {
		order = append(order, i.MessageComponentData().CustomID)
	})
	r.Modal("modal:", func(s *discordgo.Session, i *discordgo.InteractionCreate) {
		order = append(order, i.ModalSubmitData().CustomID)
	})

	r.HandleInteraction(nil, &discordgo.InteractionCreate{
		Interaction: &discordgo.Interaction{
			Type: discordgo.InteractionApplicationCommand,
			Data: discordgo.ApplicationCommandInteractionData{Name: "ping"},
		},
	})
	r.HandleInteraction(nil, &discordgo.InteractionCreate{
		Interaction: &discordgo.Interaction{
			Type: discordgo.InteractionMessageComponent,
			Data: discordgo.MessageComponentInteractionData{CustomID: "btn:ok"},
		},
	})
	r.HandleInteraction(nil, &discordgo.InteractionCreate{
		Interaction: &discordgo.Interaction{
			Type: discordgo.InteractionModalSubmit,
			Data: discordgo.ModalSubmitInteractionData{CustomID: "modal:feedback"},
		},
	})

	want := []string{"mw1", "ping", "mw1", "btn:ok", "mw1", "modal:feedback"}
	if len(order) != len(want) {
		t.Fatalf("got %v, want %v", order, want)
	}
	for idx := range want {
		if order[idx] != want[idx] {
			t.Fatalf("order[%d] = %q, want %q", idx, order[idx], want[idx])
		}
	}
}
