package components

// Fork addition: the mark of a row whose issue / work item already has local work (data.HasLocalTicket).

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/dlvhdr/gh-dash/v4/internal/data"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/context"
)

const LocalTicketIcon = "\uf0ae" // nf-fa-tasks

// RenderLocalTicketMark is the icon and a space when the ticket has local work, else "". Without its reset, like
// RenderIssueTitle's number, so a selected row keeps its background.
func RenderLocalTicketMark(ctx *context.ProgramContext, ticket string) string {
	if !data.HasLocalTicket(ticket) {
		return ""
	}
	mark := lipgloss.NewStyle().Foreground(ctx.Theme.SuccessText).Render(LocalTicketIcon + " ")
	mark = strings.ReplaceAll(mark, "\x1b[0m", "")
	return strings.ReplaceAll(mark, "\x1b[m", "")
}
