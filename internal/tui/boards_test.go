package tui

import (
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/dlvhdr/gh-dash/v4/internal/config"
	"github.com/dlvhdr/gh-dash/v4/internal/data"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/boardssection"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/footer"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/prview"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/section"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/sidebar"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/tabs"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/context"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/keys"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/theme"
)

func boardsTestModel(t *testing.T, cfgPath string, view config.ViewType) Model {
	t.Helper()
	cfg, err := config.ParseConfig(config.Location{ConfigFlag: cfgPath, SkipGlobalConfig: true})
	require.NoError(t, err)
	ctx := &context.ProgramContext{
		Config:      &cfg,
		View:        view,
		ScreenWidth: 160,
		StartTask:   func(task context.Task) tea.Cmd { return nil },
	}
	ctx.Theme = theme.ParseTheme(ctx.Config)
	ctx.Styles = context.InitStyles(ctx.Theme)
	sb := sidebar.NewModel()
	sb.UpdateProgramContext(ctx)
	m := Model{
		ctx:     ctx,
		keys:    keys.Keys,
		prView:  prview.NewModel(ctx),
		sidebar: sb,
		footer:  footer.NewModel(ctx),
		tabs:    tabs.NewModel(ctx),
	}
	for i, sc := range cfg.BoardsSections {
		s := boardssection.NewModel(i, ctx, sc, time.Now(), time.Now())
		m.boards = append(m.boards, &s)
	}
	return m
}

func TestBoardsViewCycle(t *testing.T) {
	t.Setenv(config.FF_REPO_VIEW, "")
	m := boardsTestModel(t, "../config/testdata/boards-config.yml", config.PRsView)
	m.ctx.View = config.IssuesView
	m.switchSelectedView()
	require.Equal(t, config.BoardsView, m.ctx.View, "Issues → Boards")
	m.switchSelectedView()
	require.Equal(t, config.RepoView, m.ctx.View, "Boards → Repo with the repo view flag")
}

func TestBoardsViewCycleWithoutRepoView(t *testing.T) {
	m := boardsTestModel(t, "../config/testdata/boards-config.yml", config.BoardsView)
	m.switchSelectedView()
	require.Equal(t, config.NotificationsView, m.ctx.View, "Boards → Notifications")
}

func TestNoBoardsViewWithoutSections(t *testing.T) {
	m := boardsTestModel(t, "../config/testdata/test-config.yml", config.IssuesView)
	m.switchSelectedView()
	require.Equal(t, config.NotificationsView, m.ctx.View, "upstream cycle when Boards is off")
	require.Empty(t, m.boards)
}

func TestBoardsSectionRowsAndSidebar(t *testing.T) {
	m := boardsTestModel(t, "../config/testdata/boards-config.yml", config.BoardsView)
	s := m.boards[0].(*boardssection.Model)
	require.Equal(t, "[System.AssignedTo] = @Me AND [System.State] NOT IN ('Closed', 'Removed')", s.GetFilters(),
		"WIQL is kept as typed, without a repo: filter")

	cmds := s.FetchNextPageSectionRows()
	require.NotEmpty(t, cmds)
	items := []data.WorkItemData{
		{Id: 30, Type: "Bug", State: "Active", Title: "Login fails", AssignedTo: "Ana", Project: "Web App",
			Description: "<p>Steps</p>", ChangedDate: time.Now(), Url: "https://dev.azure.com/acme/Web%20App/_workitems/edit/30"},
		{Id: 10, Type: "User Story", State: "New", Title: "Profile page", Project: "Web App", ChangedDate: time.Now()},
	}
	m.updateSection(0, boardssection.SectionType,
		boardssection.SectionWorkItemsFetchedMsg{Items: items, TaskId: s.LastFetch.TaskId})
	require.Equal(t, 2, s.NumRows())
	require.Len(t, s.BuildRows(), 2)
	require.Contains(t, s.BuildRows()[1][4], "unassigned")

	row, ok := m.getCurrRowData().(*data.WorkItemData)
	require.True(t, ok)
	require.Equal(t, 30, row.Id)
	require.Equal(t, "https://dev.azure.com/acme/Web%20App/_workitems/edit/30", row.GetUrl())

	m.syncBoardSidebar(row)
	view := m.boardSidebar.View()
	require.Contains(t, view, "Login fails")
	require.Contains(t, view, "Steps")

	m.updateSection(0, boardssection.SectionType,
		boardssection.WorkItemUpdatedMsg{Item: data.WorkItemData{Id: 10, AssignedTo: "Me", State: "Active"}})
	require.Equal(t, "Me", s.Items[1].AssignedTo)

	// a stale answer (an older fetch) does not replace the rows
	m.updateSection(0, boardssection.SectionType,
		boardssection.SectionWorkItemsFetchedMsg{Items: nil, TaskId: "old"})
	require.Equal(t, 2, s.NumRows())
}

func TestBoardKeybindingTemplate(t *testing.T) {
	m := boardsTestModel(t, "../config/testdata/boards-config.yml", config.BoardsView)
	require.True(t, m.isUserDefinedBoardKeybinding("T"))
	require.False(t, m.isUserDefinedBoardKeybinding("a"), "builtin assign is not a custom command")
	m.ctx.View = config.IssuesView
	require.False(t, m.isUserDefinedBoardKeybinding("T"), "boards keys only in the Boards view")

	out, err := executeCommandTemplate(t, m.ctx.Config.Keybindings.Boards[0].Command,
		map[string]any{"WorkItemId": 30})
	require.NoError(t, err)
	require.Equal(t, "task new-from-item 30", strings.TrimSpace(out))
}

func TestBoardsStatePicker(t *testing.T) {
	m := boardsTestModel(t, "../config/testdata/boards-config.yml", config.BoardsView)
	s := m.boards[0].(*boardssection.Model)
	s.FetchNextPageSectionRows()
	m.updateSection(0, boardssection.SectionType, boardssection.SectionWorkItemsFetchedMsg{
		Items: []data.WorkItemData{{Id: 30, Type: "Bug", State: "Active", Title: "Login fails"}}, TaskId: s.LastFetch.TaskId})
	require.False(t, s.IsPromptConfirmationFocused())

	m.updateSection(0, boardssection.SectionType, boardssection.StatesLoadedMsg{Id: 99, States: []string{"New"}})
	require.False(t, s.IsPromptConfirmationFocused(), "states of another item (the selection moved) are dropped")

	m.updateSection(0, boardssection.SectionType, boardssection.StatesLoadedMsg{Id: 30, States: []string{"New", "Resolved"}})
	require.True(t, s.IsPromptConfirmationFocused())
	require.Contains(t, s.GetPromptConfirmation(), "Move #30 to: 1 New · 2 Resolved")

	_, cmd := s.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	require.Nil(t, cmd, "other keys do nothing while picking")
	require.True(t, s.IsPromptConfirmationFocused())
	_, cmd = s.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	require.NotNil(t, cmd)
	require.False(t, s.IsPromptConfirmationFocused(), "esc closes it")

	m.updateSection(0, boardssection.SectionType, boardssection.StatesLoadedMsg{Id: 30, States: []string{"New", "Resolved"}})
	_, cmd = s.Update(tea.KeyPressMsg{Code: '2', Text: "2"})
	require.NotNil(t, cmd, "a number starts the PATCH")
	require.False(t, s.IsPromptConfirmationFocused())

	require.True(t, key.Matches(tea.KeyPressMsg{Code: 'e', Text: "e"}, keys.BoardKeys.State))
}

func TestLocalTicketMarks(t *testing.T) {
	data.LoadLocalTickets(`echo AB#30`)
	data.WaitLocalTickets(2 * time.Second)
	t.Cleanup(func() { data.LoadLocalTickets("") })
	m := boardsTestModel(t, "../config/testdata/boards-config.yml", config.BoardsView)
	s := m.boards[0].(*boardssection.Model)
	s.FetchNextPageSectionRows()
	m.updateSection(0, boardssection.SectionType, boardssection.SectionWorkItemsFetchedMsg{
		Items: []data.WorkItemData{{Id: 30, Title: "With task"}, {Id: 31, Title: "Without"}}, TaskId: s.LastFetch.TaskId})
	rows := s.BuildRows()
	require.Contains(t, rows[0][3], components.LocalTicketIcon)
	require.NotContains(t, rows[1][3], components.LocalTicketIcon)
}

var _ section.Section = (*boardssection.Model)(nil)
