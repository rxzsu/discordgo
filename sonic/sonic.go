// Package sonic wires github.com/bytedance/sonic into discordgo's JSON hooks.
//
// Import it for its side effect from your main package:
//
//	import _ "github.com/rxzsu/discordgo/v2/sonic"
//
// Keeping this in a separate Go module avoids pulling sonic and its assembly
// dependencies into the root github.com/rxzsu/discordgo/v2 module for users
// who stick with encoding/json.
package sonic

import (
	"github.com/bytedance/sonic"
	"github.com/rxzsu/discordgo/v2"
)

func init() {
	discordgo.Marshal = sonic.Marshal
	discordgo.Unmarshal = sonic.Unmarshal
}
