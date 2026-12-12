package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseBoardsConfig(t *testing.T) {
	cfg, err := ParseConfig(Location{ConfigFlag: "testdata/boards-config.yml", SkipGlobalConfig: true})
	require.NoError(t, err)
	require.True(t, cfg.BoardsEnabled())
	require.Len(t, cfg.BoardsSections, 2)
	require.Equal(t, "Mine", cfg.BoardsSections[0].Title)
	require.Equal(t, "[System.AssignedTo] = @Me AND [System.State] NOT IN ('Closed', 'Removed')",
		cfg.BoardsSections[0].Filters)
	require.Equal(t, 30, *cfg.BoardsSections[0].Limit)
	require.Equal(t, "https://dev.azure.com/acme", cfg.Azure.Organization)
	require.Equal(t, "Web App", cfg.Azure.Project)
	require.Equal(t, BoardsView, cfg.Defaults.View)
	require.Len(t, cfg.Keybindings.Boards, 2)
	require.Equal(t, "task new-from-item {{.WorkItemId}}", cfg.Keybindings.Boards[0].Command)
	require.Equal(t, "assign", cfg.Keybindings.Boards[1].Builtin)

	sc := cfg.BoardsSections[1].ToSectionConfig()
	require.Equal(t, BoardsView, *sc.Type)
}

func TestBoardsViewFallsBackWithoutSections(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.yml")
	require.NoError(t, os.WriteFile(p, []byte("defaults:\n  view: boards\n"), 0o600))
	cfg, err := ParseConfig(Location{ConfigFlag: p, SkipGlobalConfig: true})
	require.NoError(t, err)
	require.False(t, cfg.BoardsEnabled())
	require.Equal(t, PRsView, cfg.Defaults.View, "boards without boardsSections opens PRs")

	var v ViewType
	require.NoError(t, v.UnmarshalJSON([]byte(`"boards"`)))
	require.Equal(t, BoardsView, v)
}
