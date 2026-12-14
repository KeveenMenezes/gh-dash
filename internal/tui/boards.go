package tui

// The Boards view's glue (fork addition), kept out of ui.go so upstream changes there rebase cleanly: ui.go
// only calls these.

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/dlvhdr/gh-dash/v4/internal/config"
	"github.com/dlvhdr/gh-dash/v4/internal/data"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/boardssection"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/keys"
)

// nextViewWithBoards puts Boards in the `s` cycle right after Issues: … → Issues → Boards → (Repo) → Notifications.
func (m *Model) nextViewWithBoards(prev, next config.ViewType) config.ViewType {
	if !m.ctx.Config.BoardsEnabled() {
		return next
	}
	switch prev {
	case config.IssuesView:
		return config.BoardsView
	case config.BoardsView:
		if config.IsFeatureEnabled(config.FF_REPO_VIEW) {
			return config.RepoView
		}
		return config.NotificationsView
	}
	return next
}

// updateBoardsKeys: the built-in keys of the Boards view (the custom ones run before, in executeKeybinding).
func (m *Model) updateBoardsKeys(msg tea.KeyMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.OpenGithub):
		return m.openBrowser()
	case key.Matches(msg, keys.BoardKeys.Assign):
		if s, ok := m.getCurrSection().(*boardssection.Model); ok {
			return s.AssignToMe()
		}
	case key.Matches(msg, keys.BoardKeys.State):
		if s, ok := m.getCurrSection().(*boardssection.Model); ok {
			return s.OpenStatePicker()
		}
	case key.Matches(msg, keys.BoardKeys.ViewNext):
		return m.switchSelectedView()
	}
	return nil
}

func (m *Model) syncBoardSidebar(row *data.WorkItemData) {
	m.boardSidebar.SetRow(m.ctx, row, m.sidebar.GetSidebarContentWidth())
	m.sidebar.SetContent(m.boardSidebar.View())
}

func (m *Model) isUserDefinedBoardKeybinding(k string) bool {
	if m.ctx.View != config.BoardsView {
		return false
	}
	for _, kb := range m.ctx.Config.Keybindings.Boards {
		if kb.Builtin == "" && kb.Key == k {
			return true
		}
	}
	return false
}

// executeBoardKeybinding runs a keybindings.boards command; templates get WorkItemId, WorkItemTitle,
// WorkItemType, WorkItemUrl, Project and RepoPath.
func (m *Model) executeBoardKeybinding(k string) tea.Cmd {
	it, _ := m.getCurrRowData().(*data.WorkItemData)
	for _, kb := range m.ctx.Config.Keybindings.Boards {
		if kb.Key != k || kb.Command == "" {
			continue
		}
		input := map[string]any{"RepoPath": m.ctx.RepoPath}
		if it != nil {
			input["WorkItemId"] = it.Id
			input["WorkItemTitle"] = it.Title
			input["WorkItemType"] = it.Type
			input["WorkItemUrl"] = it.Url
			input["Project"] = it.Project
		}
		return m.runCustomCommand(kb.Command, &input)
	}
	return nil
}
