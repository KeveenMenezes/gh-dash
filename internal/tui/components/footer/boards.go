package footer

// The Boards button of the view switcher (fork addition): only when the config has boardsSections.

import "github.com/dlvhdr/gh-dash/v4/internal/config"

func boardsButtonLabel() (string, string) {
	return "󰠿", " Boards"
}

func (m *Model) renderBoardsButton() string {
	if !m.ctx.Config.BoardsEnabled() {
		return ""
	}
	return m.ctx.Styles.ViewSwitcher.ViewsSeparator.Render(viewSeparator) + m.renderViewButton(config.BoardsView)
}
