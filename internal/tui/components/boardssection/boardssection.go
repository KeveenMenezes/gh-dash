// Package boardssection is a section of the Boards view (fork addition): Azure DevOps work items, modelled on
// issuessection. One fetch is two REST calls (WIQL, then the items); nothing is called while moving around.
package boardssection

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/dlvhdr/gh-dash/v4/internal/config"
	"github.com/dlvhdr/gh-dash/v4/internal/data"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/section"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/table"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/constants"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/context"
	"github.com/dlvhdr/gh-dash/v4/internal/utils"
)

const SectionType = "board"

const defaultLimit = 50

type Model struct {
	section.BaseModel
	Items  []data.WorkItemData
	picker *statePicker // the footer's state picker, when open
}

// statePicker: the states the item can move to, chosen by number (1-9) in the footer.
type statePicker struct {
	id     int
	states []string
}

func NewModel(
	id int,
	ctx *context.ProgramContext,
	cfg config.BoardsSectionConfig,
	lastUpdated time.Time,
	createdAt time.Time,
) Model {
	m := Model{}
	m.BaseModel = section.NewModel(
		ctx,
		section.NewSectionOptions{
			Id:          id,
			Config:      cfg.ToSectionConfig(),
			Type:        SectionType,
			Columns:     GetSectionColumns(),
			Singular:    m.GetItemSingularForm(),
			Plural:      m.GetItemPluralForm(),
			LastUpdated: lastUpdated,
			CreatedAt:   createdAt,
		},
	)
	// WIQL, not a GitHub search: no repo: smart filter
	m.SearchValue = cfg.Filters
	m.SearchBar.SetValue(cfg.Filters)
	m.IsFilteredByCurrentRemote = false
	m.Items = []data.WorkItemData{}
	return m
}

func (m *Model) Update(msg tea.Msg) (section.Section, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if m.picker != nil {
			return m, m.pickState(msg.String())
		}
		if m.IsSearchFocused() {
			switch msg.String() {
			case "ctrl+c", "esc":
				m.SearchBar.SetValue(m.SearchValue)
				return m, m.SetIsSearching(false)
			case "enter":
				m.SearchValue = m.SearchBar.Value()
				m.SetIsSearching(false)
				m.ResetRows()
				return m, tea.Batch(m.FetchNextPageSectionRows()...)
			}
		}

	case SectionWorkItemsFetchedMsg:
		if m.LastFetch.TaskId == msg.TaskId {
			m.Items = msg.Items
			m.TotalCount = len(msg.Items)
			m.PageInfo = &data.PageInfo{HasNextPage: false}
			m.SetIsLoading(false)
			m.Table.SetRows(m.BuildRows())
			m.UpdateLastUpdated(time.Now())
			m.UpdateTotalItemsCount(m.TotalCount)
		}

	case StatesLoadedMsg:
		if row, ok := m.GetCurrRow().(*data.WorkItemData); ok && row.Id == msg.Id && len(msg.States) > 0 {
			m.picker = &statePicker{id: msg.Id, states: msg.States}
			cmd = m.SetIsPromptConfirmationShown(true)
		}

	case WorkItemUpdatedMsg:
		for i := range m.Items {
			if m.Items[i].Id == msg.Item.Id {
				m.Items[i].AssignedTo = msg.Item.AssignedTo
				m.Items[i].AssignedLogin = msg.Item.AssignedLogin
				m.Items[i].State = msg.Item.State
				m.Items[i].ChangedDate = msg.Item.ChangedDate
				m.Table.SetRows(m.BuildRows())
				break
			}
		}
	}

	search, searchCmd := m.SearchBar.Update(msg)
	m.SearchBar = search
	m.Table.SetRows(m.BuildRows())

	table, tableCmd := m.Table.Update(msg)
	m.Table = table

	return m, tea.Batch(cmd, searchCmd, tableCmd)
}

// GetFilters: the WIQL condition as typed (the base model's would reflow it as GitHub search tokens).
func (m *Model) GetFilters() string {
	return m.SearchValue
}

func (m *Model) ResetFilters() {
	m.SearchBar.SetValue(m.SearchValue)
}

func GetSectionColumns() []table.Column {
	return []table.Column{
		{Title: "#", Width: utils.IntPtr(6)},
		{Title: "Type", Width: utils.IntPtr(11)},
		{Title: "State", Width: utils.IntPtr(10)},
		{Title: "Title", Grow: utils.BoolPtr(true)},
		{Title: "Assigned", Width: utils.IntPtr(18)},
		{Title: "󱦻", Width: utils.IntPtr(5)},
	}
}

func (m Model) BuildRows() []table.Row {
	rows := []table.Row{}
	for _, it := range m.Items {
		rows = append(rows, m.toRow(it))
	}
	return rows
}

func (m Model) toRow(it data.WorkItemData) table.Row {
	text := components.GetIssueTextStyle(m.Ctx)
	faint := lipgloss.NewStyle().Foreground(m.Ctx.Theme.FaintText)
	assigned := faint.Render("unassigned")
	if it.AssignedTo != "" {
		assigned = text.Render(it.AssignedTo)
	}
	updated := utils.TimeElapsed(it.ChangedDate)
	if f := m.Ctx.Config.Defaults.DateFormat; f != "" && f != "relative" {
		updated = it.ChangedDate.Format(f)
	}
	return table.Row{
		faint.Render(fmt.Sprint(it.Id)),
		TypeStyle(m.Ctx, it.Type).Render(it.Type),
		StateStyle(m.Ctx, it.State).Render(it.State),
		components.RenderLocalTicketMark(m.Ctx, data.WorkItemTicket(it.Id)) + text.Render(it.Title),
		assigned,
		faint.Render(updated),
	}
}

// TypeStyle colours a work item type: bugs red, stories accent, tasks faint, the rest warning.
func TypeStyle(ctx *context.ProgramContext, t string) lipgloss.Style {
	s := lipgloss.NewStyle()
	switch strings.ToLower(t) {
	case "bug":
		return s.Foreground(ctx.Theme.ErrorText)
	case "user story", "product backlog item", "feature", "epic":
		return s.Foreground(ctx.Theme.SecondaryText)
	case "task":
		return s.Foreground(ctx.Theme.FaintText)
	}
	return s.Foreground(ctx.Theme.WarningText)
}

// StateStyle: active green, new/ready faint, the rest warning.
func StateStyle(ctx *context.ProgramContext, state string) lipgloss.Style {
	s := lipgloss.NewStyle()
	switch strings.ToLower(state) {
	case "active", "in progress", "committed", "doing":
		return s.Foreground(ctx.Theme.SuccessText)
	case "new", "ready", "to do", "proposed":
		return s.Foreground(ctx.Theme.FaintText)
	}
	return s.Foreground(ctx.Theme.WarningText)
}

func (m *Model) NumRows() int {
	return len(m.Items)
}

func (m *Model) GetCurrRow() data.RowData {
	idx := m.Table.GetCurrItem()
	if idx < 0 || idx >= len(m.Items) {
		return nil
	}
	it := m.Items[idx]
	return &it
}

func (m *Model) boards() (*data.AzureBoards, error) {
	return data.NewAzureBoards(m.Ctx.Config.Azure.Organization, m.Ctx.Config.Azure.Project)
}

func (m *Model) FetchNextPageSectionRows() []tea.Cmd {
	if m == nil {
		return nil
	}
	if m.PageInfo != nil && !m.PageInfo.HasNextPage {
		return nil // one page: the query's first `limit` items
	}

	taskId := fmt.Sprintf("fetching_boards_%d_%d", m.Id, time.Now().UnixNano())
	m.LastFetch.TaskId = taskId
	m.LastFetch.At = time.Now()
	startCmd := m.Ctx.StartTask(context.Task{
		Id:           taskId,
		StartText:    fmt.Sprintf(`Fetching work items for "%s"`, m.Config.Title),
		FinishedText: fmt.Sprintf(`Work items for "%s" have been fetched`, m.Config.Title),
		State:        context.TaskStart,
	})

	limit := defaultLimit
	if m.Config.Limit != nil {
		limit = *m.Config.Limit
	}
	filters := m.GetFilters()
	fetchCmd := func() tea.Msg {
		var items []data.WorkItemData
		b, err := m.boards()
		if err == nil {
			items, err = b.FetchWorkItems(filters, limit)
		}
		data.WaitLocalTickets(time.Second) // started with the program, local: long done by now
		return constants.TaskFinishedMsg{
			SectionId:   m.Id,
			SectionType: SectionType,
			TaskId:      taskId,
			Err:         err,
			// also on error, so the section stops loading
			Msg: SectionWorkItemsFetchedMsg{Items: items, TaskId: taskId},
		}
	}
	return []tea.Cmd{startCmd, fetchCmd, m.SetIsLoading(true)}
}

// AssignToMe assigns the selected work item to the signed-in user.
func (m *Model) AssignToMe() tea.Cmd {
	row, ok := m.GetCurrRow().(*data.WorkItemData)
	if !ok || row == nil {
		return nil
	}
	id := row.Id
	taskId := fmt.Sprintf("board_assign_%d_%d", id, time.Now().UnixNano())
	startCmd := m.Ctx.StartTask(context.Task{
		Id:           taskId,
		StartText:    fmt.Sprintf("Assigning #%d to you", id),
		FinishedText: fmt.Sprintf("#%d is assigned to you", id),
		State:        context.TaskStart,
	})
	sid := m.Id
	return tea.Batch(startCmd, func() tea.Msg {
		b, err := m.boards()
		var item data.WorkItemData
		if err == nil {
			item, err = b.AssignToMe(id)
		}
		msg := constants.TaskFinishedMsg{SectionId: sid, SectionType: SectionType, TaskId: taskId, Err: err}
		if err == nil {
			msg.Msg = WorkItemUpdatedMsg{Item: item}
		}
		return msg
	})
}

// OpenStatePicker loads the states of the selected item's type (once per type and run) and shows them in the
// footer; a number moves the item, esc closes it.
func (m *Model) OpenStatePicker() tea.Cmd {
	row, ok := m.GetCurrRow().(*data.WorkItemData)
	if !ok || row == nil {
		return nil
	}
	id, typ, current := row.Id, row.Type, row.State
	taskId := fmt.Sprintf("board_states_%d_%d", id, time.Now().UnixNano())
	startCmd := m.Ctx.StartTask(context.Task{
		Id:           taskId,
		StartText:    fmt.Sprintf("Reading the states of %s", typ),
		FinishedText: fmt.Sprintf("States of %s", typ),
		State:        context.TaskStart,
	})
	sid := m.Id
	return tea.Batch(startCmd, func() tea.Msg {
		b, err := m.boards()
		var states []string
		if err == nil {
			states, err = b.States(typ)
		}
		others := make([]string, 0, len(states))
		for _, s := range states {
			if !strings.EqualFold(s, current) && len(others) < 9 {
				others = append(others, s)
			}
		}
		return constants.TaskFinishedMsg{
			SectionId: sid, SectionType: SectionType, TaskId: taskId, Err: err,
			Msg: StatesLoadedMsg{Id: id, States: others},
		}
	})
}

func (m *Model) pickState(k string) tea.Cmd {
	p := m.picker
	n := 0
	if len(k) == 1 && k[0] >= '1' && k[0] <= '9' {
		n = int(k[0] - '0')
	}
	switch {
	case n > 0 && n <= len(p.states):
		m.closeStatePicker()
		return m.setState(p.id, p.states[n-1])
	case k == "esc" || k == "ctrl+c" || k == "q":
		m.closeStatePicker()
		return func() tea.Msg { return StatePickerClosedMsg{} } // a message, so the footer redraws
	}
	return nil
}

func (m *Model) closeStatePicker() {
	m.picker = nil
	m.SetIsPromptConfirmationShown(false)
}

func (m *Model) setState(id int, state string) tea.Cmd {
	taskId := fmt.Sprintf("board_state_%d_%d", id, time.Now().UnixNano())
	startCmd := m.Ctx.StartTask(context.Task{
		Id:           taskId,
		StartText:    fmt.Sprintf("Moving #%d to %s", id, state),
		FinishedText: fmt.Sprintf("#%d is %s", id, state),
		State:        context.TaskStart,
	})
	sid := m.Id
	return tea.Batch(startCmd, func() tea.Msg {
		b, err := m.boards()
		var item data.WorkItemData
		if err == nil {
			item, err = b.SetState(id, state)
		}
		msg := constants.TaskFinishedMsg{SectionId: sid, SectionType: SectionType, TaskId: taskId, Err: err}
		if err == nil {
			msg.Msg = WorkItemUpdatedMsg{Item: item}
		}
		return msg
	})
}

// IsPromptConfirmationFocused: the state picker takes the keys, like the base model's confirmation prompt.
func (m *Model) IsPromptConfirmationFocused() bool {
	return m.picker != nil || m.BaseModel.IsPromptConfirmationFocused()
}

func (m *Model) GetPromptConfirmation() string {
	if m.picker == nil {
		return m.BaseModel.GetPromptConfirmation()
	}
	opts := make([]string, 0, len(m.picker.states))
	for i, s := range m.picker.states {
		opts = append(opts, fmt.Sprintf("%d %s", i+1, s))
	}
	return m.Ctx.Styles.ListViewPort.PagerStyle.Render(
		fmt.Sprintf("Move #%d to: %s  (esc)", m.picker.id, strings.Join(opts, " · ")))
}

func (m *Model) UpdateLastUpdated(t time.Time) {
	m.Table.SetLastUpdated(t)
}

func (m *Model) ResetRows() {
	m.Items = nil
	m.BaseModel.ResetRows()
}

func InitSections(ctx *context.ProgramContext) []section.Section {
	data.LoadLocalTickets(ctx.Config.TicketsCommand) // for the marks of Issues and Boards rows; local, in the background
	if !ctx.Config.BoardsEnabled() {
		return nil
	}
	data.WarmAzToken()
	sections := make([]section.Section, len(ctx.Config.BoardsSections))
	for i, cfg := range ctx.Config.BoardsSections {
		sections[i] = new(NewModel(i, ctx, cfg, time.Now(), time.Now()))
	}
	return sections
}

func FetchAllSections(ctx *context.ProgramContext, existing []section.Section) tea.Cmd {
	cmds := make([]tea.Cmd, 0)
	for _, s := range section.ToImplSections[*Model](existing) {
		s.SetLastUpdated(time.Now())
		s.SetCreatedAt(time.Now())
		s.PageInfo = nil
		cmds = append(cmds, s.FetchNextPageSectionRows()...)
	}
	return tea.Batch(cmds...)
}

type SectionWorkItemsFetchedMsg struct {
	Items  []data.WorkItemData
	TaskId string
}

type StatesLoadedMsg struct {
	Id     int
	States []string
}

type StatePickerClosedMsg struct{}

type WorkItemUpdatedMsg struct {
	Item data.WorkItemData
}

func (m Model) GetItemSingularForm() string { return "Work item" }
func (m Model) GetItemPluralForm() string   { return "Work items" }
func (m Model) GetTotalCount() int          { return m.TotalCount }

func (m Model) GetPagerContent() string {
	pagerContent := ""
	if m.TotalCount > 0 {
		pagerContent = fmt.Sprintf(
			"%v %v • %v %v/%v",
			constants.WaitingIcon,
			m.LastUpdated().Format("01/02 15:04:05"),
			m.SingularForm,
			m.Table.GetCurrItem()+1,
			m.TotalCount,
		)
	}
	return m.Ctx.Styles.ListViewPort.PagerStyle.Render(pagerContent)
}
