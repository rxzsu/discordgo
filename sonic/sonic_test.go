package sonic_test

import (
	"testing"

	"github.com/rxzsu/discordgo/v2"
	_ "github.com/rxzsu/discordgo/v2/sonic"
)

func TestSonicHooksInstalled(t *testing.T) {
	input := map[string]string{"hello": "world"}
	b, err := discordgo.Marshal(input)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}
	var out map[string]string
	if err := discordgo.Unmarshal(b, &out); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if out["hello"] != "world" {
		t.Fatalf("got %q, want %q", out["hello"], "world")
	}
}
