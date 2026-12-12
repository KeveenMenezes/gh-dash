package keys

// Keys of the Boards view (fork addition). Rebound from keybindings.boards by RebindBoardKeys, called next to
// Rebind so its signature stays upstream's.

import (
	"fmt"

	"charm.land/bubbles/v2/key"

	"github.com/dlvhdr/gh-dash/v4/internal/config"
)

type BoardKeyMap struct {
	Assign   key.Binding
	State    key.Binding
	ViewNext key.Binding
}

var BoardKeys = BoardKeyMap{
	Assign: key.NewBinding(
		key.WithKeys("a"),
		key.WithHelp("a", "assign to me"),
	),
	State: key.NewBinding(
		key.WithKeys("e"),
		key.WithHelp("e", "change state"),
	),
	ViewNext: key.NewBinding(
		key.WithKeys("s"),
		key.WithHelp("s", "switch view"),
	),
}

var CustomBoardBindings []key.Binding

func BoardFullHelp() []key.Binding {
	return []key.Binding{BoardKeys.Assign, BoardKeys.State, BoardKeys.ViewNext}
}

func RebindBoardKeys(boardKeys []config.Keybinding) error {
	CustomBoardBindings = []key.Binding{}
	for _, bk := range boardKeys {
		if bk.Builtin == "" {
			if bk.Command != "" {
				name := bk.Name
				if name == "" {
					name = config.TruncateCommand(bk.Command)
				}
				CustomBoardBindings = append(CustomBoardBindings,
					key.NewBinding(key.WithKeys(bk.Key), key.WithHelp(bk.Key, name)))
			}
			continue
		}
		var k *key.Binding
		switch bk.Builtin {
		case "assign":
			k = &BoardKeys.Assign
		case "state":
			k = &BoardKeys.State
		case "viewNext":
			k = &BoardKeys.ViewNext
		default:
			return fmt.Errorf("unknown built-in boards key: '%s'", bk.Builtin)
		}
		k.SetKeys(bk.Key)
		desc := k.Help().Desc
		if bk.Name != "" {
			desc = bk.Name
		}
		k.SetHelp(bk.Key, desc)
	}
	return nil
}
