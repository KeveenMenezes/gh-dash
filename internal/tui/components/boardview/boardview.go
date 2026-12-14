// Package boardview is the sidebar of a work item in the Boards view (fork addition).
package boardview

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/dlvhdr/gh-dash/v4/internal/data"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/common"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/boardssection"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/context"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/markdown"
)

type Model struct {
	ctx   *context.ProgramContext
	item  *data.WorkItemData
	width int
	// the rendered description of the last item, so moving back and forth does not re-render Markdown
	cacheKey  string
	cacheBody string
}

func (m *Model) SetRow(ctx *context.ProgramContext, item *data.WorkItemData, width int) {
	m.ctx, m.item, m.width = ctx, item, width
}

func (m *Model) View() string {
	if m.item == nil || m.ctx == nil {
		return ""
	}
	it := m.item
	faint := lipgloss.NewStyle().Foreground(m.ctx.Theme.FaintText)
	var s strings.Builder
	s.WriteString(common.RenderPreviewHeader(m.ctx.Theme, m.width, fmt.Sprintf("#%d · %s", it.Id, it.Project)))
	s.WriteString("\n")
	s.WriteString(common.RenderPreviewTitle(m.ctx.Theme, m.ctx.Styles.Common, m.width, it.Title))
	s.WriteString("\n\n")

	assigned := "unassigned"
	if it.AssignedTo != "" {
		assigned = it.AssignedTo
	}
	s.WriteString(boardssection.TypeStyle(m.ctx, it.Type).Bold(true).Render(it.Type) + faint.Render(" · ") +
		boardssection.StateStyle(m.ctx, it.State).Bold(true).Render(it.State) + faint.Render(" · "+assigned))
	s.WriteString("\n")
	meta := []string{"changed " + it.ChangedDate.Local().Format("2006-01-02 15:04")}
	if it.Parent != 0 {
		meta = append(meta, fmt.Sprintf("parent #%d", it.Parent))
	}
	if it.CreatedBy != "" {
		meta = append(meta, "by "+it.CreatedBy)
	}
	s.WriteString(faint.Render(strings.Join(meta, " · ")))
	s.WriteString("\n")
	if it.IterationPath != "" {
		s.WriteString(faint.Render(it.IterationPath))
		s.WriteString("\n")
	}
	if it.Tags != "" {
		s.WriteString(faint.Render("tags: " + it.Tags))
		s.WriteString("\n")
	}
	s.WriteString("\n")
	s.WriteString(m.renderBody())
	return lipgloss.NewStyle().Padding(0, m.ctx.Styles.Sidebar.ContentPadding).Render(s.String())
}

func (m *Model) renderBody() string {
	width := m.width - 6
	key := fmt.Sprintf("%d/%d/%d", m.item.Id, m.item.ChangedDate.Unix(), width)
	if key == m.cacheKey {
		return m.cacheBody
	}
	body := data.HTMLToText(m.item.Description)
	var out string
	if body == "" {
		out = lipgloss.NewStyle().Italic(true).Foreground(m.ctx.Theme.FaintText).Render("No description provided.")
	} else {
		r := markdown.GetMarkdownRenderer(width, m.ctx)
		rendered, err := r.Render(body)
		if err != nil {
			rendered = body
		}
		out = lipgloss.NewStyle().Width(width).MaxWidth(width).Render(rendered)
	}
	m.cacheKey, m.cacheBody = key, out
	return out
}
