package app

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/AcidicSoil/gh-repo-manager/internal/actions"
	"github.com/AcidicSoil/gh-repo-manager/internal/github"
)

type LoadFunc func(context.Context) (github.Context, error)
type OwnerLoadFunc func(context.Context, string) ([]github.Repository, error)
type ActionRunFunc func(context.Context, actions.Request, []string) (actions.Result, error)

type Model struct {
	loader      LoadFunc
	ownerLoader OwnerLoadFunc
	data        github.Context
	state       state
	theme       theme

	selected map[string]struct{}
	cursor   int
	width    int
	height   int

	query      string
	regexMode  bool
	dialog     dialogMode
	input      string
	validation string

	visibility    visibilityFilter
	archived      boolFilter
	fork          boolFilter
	sortField     sortField
	sortDirection sortDirection

	ownerIndex   int
	pendingOwner string

	actionRunner       ActionRunFunc
	actionStage        actionStage
	actionIndex        int
	actionValueIndex   int
	actionInput        string
	customTemplate     []string
	actionResultOffset int

	batch        []batchItem
	batchRequest actions.Request
	batchLabel   string
}

type state uint8

const (
	stateLoading state = iota
	stateLoaded
	stateError
)

type dialogMode uint8

const (
	dialogNone dialogMode = iota
	dialogPlainSearch
	dialogRegexSearch
	dialogHelp
)

type actionStage uint8

const (
	actionNone actionStage = iota
	actionPalette
	actionParameter
	actionCustomInput
	actionReview
	actionConfirm
	actionResults
)

type visibilityFilter uint8

const (
	visibilityAny visibilityFilter = iota
	visibilityPublic
	visibilityPrivate
)

type boolFilter uint8

const (
	boolAny boolFilter = iota
	boolFalse
	boolTrue
)

type LoadedMsg struct {
	Data github.Context
}

type LoadFailedMsg struct{}

type OwnerLoadedMsg struct {
	Owner        string
	Repositories []github.Repository
}

type OwnerLoadFailedMsg struct {
	Owner string
	Err   error
}

type batchStatus string

const (
	batchQueued  batchStatus = "queued"
	batchRunning batchStatus = "running"
	batchSuccess batchStatus = "success"
	batchFailure batchStatus = "failure"
)

type batchItem struct {
	Repository string
	Status     batchStatus
	Detail     string
	Error      string
}

type BatchRepositoryCompletedMsg struct {
	Index  int
	Result actions.Result
	Err    error
}

const (
	loadTimeout   = 30 * time.Second
	actionTimeout = 2 * time.Minute
)

func NewLoadingModel(loader LoadFunc) Model {
	return NewLoadingModelWithOwnerLoader(loader, nil)
}

func NewLoadingModelWithOwnerLoader(loader LoadFunc, ownerLoader OwnerLoadFunc) Model {
	return NewLoadingModelWithServices(loader, ownerLoader, nil)
}

func NewLoadingModelWithServices(loader LoadFunc, ownerLoader OwnerLoadFunc, actionRunner ActionRunFunc) Model {
	return Model{
		loader:       loader,
		ownerLoader:  ownerLoader,
		actionRunner: actionRunner,
		theme:        newTheme(true, colorEnabledFromEnvironment()),
		selected:     make(map[string]struct{}),
	}
}

func NewModel(data github.Context) Model {
	return NewModelWithOwnerLoader(data, nil)
}

func NewModelWithOwnerLoader(data github.Context, loader OwnerLoadFunc) Model {
	return NewModelWithServices(data, loader, nil)
}

func NewModelWithServices(data github.Context, loader OwnerLoadFunc, actionRunner ActionRunFunc) Model {
	model := Model{
		data:         data,
		state:        stateLoaded,
		ownerLoader:  loader,
		actionRunner: actionRunner,
		theme:        newTheme(true, colorEnabledFromEnvironment()),
		selected:     make(map[string]struct{}),
	}
	model.ownerIndex = model.indexForOwner(data.ActiveOwner)
	return model
}

func (m Model) Init() tea.Cmd {
	if m.loader == nil {
		return tea.RequestBackgroundColor
	}
	loader := m.loader
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), loadTimeout)
		defer cancel()
		data, err := loader(ctx)
		if err != nil {
			return LoadFailedMsg{}
		}
		return LoadedMsg{Data: data}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch message := msg.(type) {
	case LoadedMsg:
		m.data = message.Data
		m.state = stateLoaded
		m.ownerIndex = m.indexForOwner(message.Data.ActiveOwner)
		m.ensureSelection()
		m.normalizeCursor()
		return m, tea.RequestBackgroundColor
	case tea.BackgroundColorMsg:
		m.theme = newTheme(message.IsDark(), colorEnabledFromEnvironment())
		return m, nil
	case LoadFailedMsg:
		m.state = stateError
		return m, nil
	case OwnerLoadedMsg:
		m.data.ActiveOwner = message.Owner
		m.data.Repositories = message.Repositories
		m.pendingOwner = ""
		m.validation = ""
		m.ownerIndex = m.indexForOwner(message.Owner)
		m.cursor = 0
		m.normalizeCursor()
		return m, nil
	case OwnerLoadFailedMsg:
		m.pendingOwner = ""
		m.ownerIndex = m.indexForOwner(m.data.ActiveOwner)
		m.validation = safeText(fmt.Sprintf("Unable to load %s: %v", safeText(message.Owner), message.Err))
		return m, nil
	case BatchRepositoryCompletedMsg:
		if message.Index < 0 || message.Index >= len(m.batch) {
			return m, nil
		}
		if message.Err != nil {
			m.batch[message.Index].Status = batchFailure
			m.batch[message.Index].Error = safeText(message.Err.Error())
		} else {
			m.batch[message.Index].Status = batchSuccess
			m.batch[message.Index].Detail = safeText(message.Result.Detail)
		}
		next := message.Index + 1
		if next < len(m.batch) {
			m.batch[next].Status = batchRunning
			m.ensureResultVisible(next)
			return m, m.runBatchItem(next)
		}
		m.ensureResultVisible(message.Index)
		return m, nil
	case tea.WindowSizeMsg:
		m.width = message.Width
		m.height = message.Height
		return m, nil
	case tea.MouseClickMsg:
		if m.state == stateLoaded && m.dialog == dialogNone && m.actionStage == actionNone {
			m.handleMouse(message.Mouse())
		}
		return m, nil
	case tea.KeyPressMsg:
		if m.actionStage != actionNone {
			return m.handleActionKey(message)
		}
		if m.dialog != dialogNone {
			return m.handleDialogKey(message)
		}
		return m.handleKey(message)
	}
	return m, nil
}

func (m Model) handleKey(message tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.state != stateLoaded {
		switch message.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		}
		return m, nil
	}

	switch message.String() {
	case "q", "esc", "ctrl+c":
		return m, tea.Quit
	case "down", "j":
		m.moveCursor(1)
	case "up", "k":
		m.moveCursor(-1)
	case "pgdown":
		m.movePage(1)
	case "pgup":
		m.movePage(-1)
	case "home":
		m.moveTo(0)
	case "end":
		m.moveTo(len(m.transformedRepositories()) - 1)
	case " ", "space":
		m.toggleFocused()
	case "a":
		m.selectAllVisible()
	case "c":
		m.selected = make(map[string]struct{})
	case "enter":
		if len(m.selected) == 0 {
			m.toggleFocused()
		}
		if len(m.selected) == 0 {
			m.validation = "No repository available to manage"
			return m, nil
		}
		m.actionStage = actionPalette
		m.actionIndex = 0
		m.actionValueIndex = 0
		m.validation = ""
	case "g":
		if len(m.selected) == 0 {
			m.validation = "No repository selected. Press Space to select the focused repository, then g for actions"
			return m, nil
		}
		m.actionStage = actionPalette
		m.actionIndex = 0
		m.actionValueIndex = 0
		m.validation = ""
	case "b":
		if !m.openDirectAction(actions.Backup) {
			m.validation = "No repository available to back up"
		}
	case "d":
		if !m.openDirectAction(actions.BackupDelete) {
			m.validation = "No repository available to back up and delete"
		}
	case "/":
		m.dialog = dialogPlainSearch
		m.input = m.query
		m.validation = ""
	case "r":
		m.dialog = dialogRegexSearch
		m.input = m.query
		m.validation = ""
	case "?":
		m.dialog = dialogHelp
		m.validation = ""
	case "v":
		m.mutateBrowserView(func() { m.visibility = (m.visibility + 1) % 3 })
	case "x":
		m.mutateBrowserView(func() { m.archived = (m.archived + 1) % 3 })
	case "f":
		m.mutateBrowserView(func() { m.fork = (m.fork + 1) % 3 })
	case "s":
		m.mutateBrowserView(func() { m.sortField = (m.sortField + 1) % sortFieldCount })
	case "S":
		m.mutateBrowserView(func() {
			if m.sortDirection == sortAscending {
				m.sortDirection = sortDescending
			} else {
				m.sortDirection = sortAscending
			}
		})
	case "tab", "]":
		return m.switchOwner(1)
	case "[":
		return m.switchOwner(-1)
	}
	return m, nil
}

func (m *Model) openDirectAction(kind actions.Kind) bool {
	if len(m.selected) == 0 {
		m.toggleFocused()
	}
	if len(m.selected) == 0 {
		return false
	}
	for index, definition := range actions.Definitions() {
		if definition.Kind != kind {
			continue
		}
		if definition.SingleRepository && len(m.selected) != 1 {
			m.validation = definition.Label + " requires exactly one selected repository"
			return false
		}
		m.actionIndex = index
		m.actionValueIndex = 0
		m.validation = ""
		m.actionStage = actionReview
		return true
	}
	return false
}

func (m Model) handleDialogKey(message tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := message.Key()
	if m.dialog == dialogHelp {
		if key.Code == tea.KeyEsc || message.String() == "?" {
			m.dialog = dialogNone
		}
		return m, nil
	}
	switch key.Code {
	case tea.KeyEsc:
		m.dialog = dialogNone
		m.validation = ""
		return m, nil
	case tea.KeyEnter:
		if m.dialog == dialogRegexSearch && m.input != "" {
			if _, err := regexp.Compile(m.input); err != nil {
				m.validation = fmt.Sprintf("Invalid regex: %v", err)
				return m, nil
			}
		}
		nextQuery := m.input
		nextRegexMode := m.dialog == dialogRegexSearch
		m.mutateBrowserView(func() {
			m.query = nextQuery
			m.regexMode = nextRegexMode
		})
		m.dialog = dialogNone
		m.validation = ""
		return m, nil
	case tea.KeyBackspace:
		if m.input != "" {
			_, size := utf8.DecodeLastRuneInString(m.input)
			m.input = m.input[:len(m.input)-size]
		}
		return m, nil
	}
	if key.Text != "" {
		m.input += key.Text
	}
	return m, nil
}

func (m Model) handleActionKey(message tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	definitions := actions.Definitions()
	if len(definitions) == 0 {
		m.actionStage = actionNone
		return m, nil
	}
	m.normalizeActionIndex(len(definitions))
	definition := definitions[m.actionIndex]

	switch m.actionStage {
	case actionPalette:
		switch message.String() {
		case "esc", "q":
			m.actionStage = actionNone
		case "down", "j":
			m.actionIndex = (m.actionIndex + 1) % len(definitions)
			m.actionValueIndex = 0
		case "up", "k":
			m.actionIndex = (m.actionIndex - 1 + len(definitions)) % len(definitions)
			m.actionValueIndex = 0
		case "enter":
			m.actionValueIndex = 0
			m.validation = ""
			if definition.SingleRepository && len(m.selected) != 1 {
				m.validation = definition.Label + " requires exactly one selected repository"
				return m, nil
			}
			if definition.Kind == actions.Custom {
				m.actionInput = ""
				m.customTemplate = nil
				m.actionStage = actionCustomInput
			} else if len(definition.Values) > 0 {
				m.actionStage = actionParameter
			} else {
				m.actionStage = actionReview
			}
		}
	case actionParameter:
		if len(definition.Values) == 0 {
			m.actionStage = actionReview
			return m, nil
		}
		switch message.String() {
		case "esc":
			m.actionStage = actionPalette
		case "right", "down", "l", "j":
			m.actionValueIndex = (m.actionValueIndex + 1) % len(definition.Values)
		case "left", "up", "h", "k":
			m.actionValueIndex = (m.actionValueIndex - 1 + len(definition.Values)) % len(definition.Values)
		case "enter":
			m.actionStage = actionReview
		}
	case actionCustomInput:
		key := message.Key()
		switch key.Code {
		case tea.KeyEsc:
			m.actionStage = actionPalette
			m.validation = ""
			return m, nil
		case tea.KeyEnter:
			template, err := actions.ParseTemplateJSON(m.actionInput)
			if err != nil {
				m.validation = err.Error()
				return m, nil
			}
			m.customTemplate = template
			m.validation = ""
			m.actionStage = actionReview
			return m, nil
		case tea.KeyBackspace:
			if m.actionInput != "" {
				_, size := utf8.DecodeLastRuneInString(m.actionInput)
				m.actionInput = m.actionInput[:len(m.actionInput)-size]
			}
			return m, nil
		}
		if key.Text != "" {
			m.actionInput += key.Text
		}
		return m, nil
	case actionReview:
		switch message.String() {
		case "esc":
			m.actionStage = actionNone
		case "enter":
			if actionNeedsConfirmation(definition, m.currentActionRequest(definition)) {
				m.actionStage = actionConfirm
				return m, nil
			}
			return m.startAction(definition)
		}
	case actionConfirm:
		switch message.String() {
		case "esc":
			m.actionStage = actionNone
		case "y", "Y":
			return m.startAction(definition)
		}
	case actionResults:
		switch message.String() {
		case "esc", "enter":
			m.actionStage = actionNone
			m.batch = nil
			m.actionResultOffset = 0
			m.validation = ""
		case "down", "j":
			m.moveResultOffset(1)
		case "up", "k":
			m.moveResultOffset(-1)
		case "pgdown":
			m.moveResultOffset(m.resultListCapacity(m.batchComplete()))
		case "pgup":
			m.moveResultOffset(-m.resultListCapacity(m.batchComplete()))
		case "home":
			m.actionResultOffset = 0
		case "end":
			m.actionResultOffset = len(m.batch)
			m.clampResultOffset()
		}
	}
	return m, nil
}

func (m *Model) normalizeActionIndex(length int) {
	if length <= 0 {
		m.actionIndex = 0
		return
	}
	if m.actionIndex < 0 || m.actionIndex >= length {
		m.actionIndex = 0
	}
}

func (m Model) currentActionRequest(definition actions.Definition) actions.Request {
	request := actions.Request{Kind: definition.Kind}
	if definition.Kind == actions.Custom {
		request.Template = append([]string(nil), m.customTemplate...)
	}
	if len(definition.Values) > 0 {
		index := m.actionValueIndex
		if index < 0 || index >= len(definition.Values) {
			index = 0
		}
		request.Value = definition.Values[index]
	}
	return request
}

func (m Model) startAction(definition actions.Definition) (tea.Model, tea.Cmd) {
	if m.actionRunner == nil {
		m.actionStage = actionNone
		m.validation = "Action runner is not configured"
		return m, nil
	}
	repositories := m.selectedRepositoryKeys()
	if len(repositories) == 0 {
		m.actionStage = actionNone
		m.validation = "No repositories selected"
		return m, nil
	}
	m.batch = make([]batchItem, len(repositories))
	for index, repository := range repositories {
		m.batch[index] = batchItem{Repository: repository, Status: batchQueued}
	}
	m.batch[0].Status = batchRunning
	m.batchRequest = m.currentActionRequest(definition)
	m.batchLabel = definition.Label
	m.actionResultOffset = 0
	m.actionStage = actionResults
	m.validation = ""
	return m, m.runBatchItem(0)
}

func (m Model) runBatchItem(index int) tea.Cmd {
	if index < 0 || index >= len(m.batch) || m.actionRunner == nil {
		return nil
	}
	repository := m.batch[index].Repository
	request := m.batchRequest
	runner := m.actionRunner
	return func() tea.Msg {
		timeout := actionTimeout
		if actions.IsLifecycle(request.Kind) {
			timeout = 10 * time.Minute
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		result, err := runner(ctx, request, []string{repository})
		return BatchRepositoryCompletedMsg{Index: index, Result: result, Err: err}
	}
}

func (m *Model) handleMouse(mouse tea.Mouse) {
	metrics := m.layout()
	if metrics.TooSmall || mouse.Button != tea.MouseLeft || mouse.X < 0 || mouse.X >= metrics.LeftWidth {
		return
	}
	index, ok := m.repositoryRowAtMouseY(mouse.Y)
	if !ok {
		return
	}
	m.cursor = index
	m.toggleFocused()
}

func (m Model) switchOwner(delta int) (tea.Model, tea.Cmd) {
	owners := m.ownerNames()
	if len(owners) < 2 || m.ownerLoader == nil {
		return m, nil
	}
	nextIndex := (m.ownerIndex + delta) % len(owners)
	if nextIndex < 0 {
		nextIndex += len(owners)
	}
	owner := owners[nextIndex]
	m.ownerIndex = nextIndex
	m.pendingOwner = owner
	m.validation = ""
	loader := m.ownerLoader
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), loadTimeout)
		defer cancel()
		repositories, err := loader(ctx, owner)
		if err != nil {
			return OwnerLoadFailedMsg{Owner: owner, Err: err}
		}
		return OwnerLoadedMsg{Owner: owner, Repositories: repositories}
	}
}

func (m Model) View() tea.View {
	var view tea.View
	switch m.state {
	case stateLoaded:
		view = tea.NewView(m.loadedView())
		view.MouseMode = tea.MouseModeCellMotion
		view.AltScreen = true
	case stateError:
		content := m.theme.header.Render("gh-repo-manager") + "\n\n" +
			m.theme.danger.Render("Unable to load GitHub context.") + " " + m.theme.muted.Render("Check that gh is installed and authenticated.") +
			"\n\n" + m.theme.shortcut("q", "quit") + "\n"
		view = tea.NewView(content)
	default:
		view = tea.NewView(m.theme.header.Render("gh-repo-manager") + "\n\n" + m.theme.muted.Render("Loading GitHub context…") + "\n")
	}
	return view
}

func (m Model) loadedView() string {
	metrics := m.layout()
	if metrics.TooSmall {
		return m.undersizedView()
	}
	if m.dialog == dialogHelp {
		return m.dialogView() + "\n"
	}
	visible := m.visibleRepositories()
	ownerCount := len(m.ownerNames())
	top := m.theme.header.Render("gh-repo-manager") + m.theme.subtle.Render("  •  ") +
		m.theme.muted.Render("owner ") + m.theme.text.Render(safeText(m.data.ActiveOwner))
	if ownerCount > 1 {
		top += m.theme.subtle.Render("  •  ") + m.theme.muted.Render(fmt.Sprintf("%d owners", ownerCount))
	}
	if m.pendingOwner != "" {
		top += m.theme.subtle.Render("  •  ") + m.theme.warning.Render("loading "+safeText(m.pendingOwner))
	}

	lines := []string{clipDisplay(top, metrics.Width)}
	if metrics.Wide {
		lines = append(lines, columns(m.theme.paneTitle.Render("Repositories"), m.theme.paneTitle.Render("Details"), metrics.LeftWidth, metrics.RightWidth))
	} else {
		lines = append(lines, clipDisplay(m.theme.paneTitle.Render("Repositories"), metrics.Width))
	}

	start, displayed := m.viewport(visible)
	var details []string
	if metrics.Wide {
		details = m.detailLines(visible)
	}
	rowCount := len(displayed)
	if metrics.Wide {
		if detailCount := minInt(len(details), metrics.ListCapacity); detailCount > rowCount {
			rowCount = detailCount
		}
	}
	if rowCount == 0 && metrics.ListCapacity > 0 {
		rowCount = 1
	}
	if rowCount > metrics.ListCapacity {
		rowCount = metrics.ListCapacity
	}
	for index := 0; index < rowCount; index++ {
		left := ""
		if index < len(displayed) {
			repository := displayed[index]
			focused := start+index == m.cursor
			cursor := " "
			if focused {
				cursor = ">"
			}
			mark := "[ ]"
			if m.isSelected(repository) {
				mark = m.theme.selectedMark.Render("[x]")
			}
			left = fmt.Sprintf("%s %s %s", cursor, mark, safeText(repository.Name))
			if focused {
				left = m.theme.focusedRow.Render(padDisplay(left, metrics.LeftWidth))
			}
		} else if len(visible) == 0 && index == 0 {
			left = m.theme.muted.Render("  (no matching repositories)")
		}
		right := ""
		if index < len(details) {
			right = details[index]
		}
		if metrics.Wide {
			lines = append(lines, columns(left, right, metrics.LeftWidth, metrics.RightWidth))
		} else {
			lines = append(lines, clipDisplay(left, metrics.Width))
		}
	}
	status := m.statusLines()
	if m.statusRowCount() == 1 {
		status = status[:1]
	}
	lines = append(lines, status...)
	if m.validation != "" {
		lines = append(lines, clipDisplay(m.theme.warning.Render(m.validation), metrics.Width))
	}
	if m.dialog != dialogNone {
		lines = append(lines, "", m.dialogView())
	}
	if m.actionStage != actionNone {
		lines = append(lines, "", m.actionView())
	}
	return strings.Join(lines, "\n") + "\n"
}

func (m Model) listCapacity() int {
	return m.layout().ListCapacity
}

func (m Model) viewport(visible []github.Repository) (int, []github.Repository) {
	start, end := viewportBounds(len(visible), m.cursor, m.listCapacity())
	if start == end {
		return 0, nil
	}
	return start, visible[start:end]
}

func (m Model) detailLines(visible []github.Repository) []string {
	if len(visible) == 0 || m.cursor < 0 || m.cursor >= len(visible) {
		return []string{m.theme.muted.Render("No repository focused")}
	}
	repository := visible[m.cursor]
	visibility := "public"
	if repository.IsPrivate {
		visibility = "private"
	}
	archived := "no"
	if repository.IsArchived {
		archived = "yes"
	}
	fork := "no"
	if repository.IsFork {
		fork = "yes"
	}
	lines := []string{
		m.theme.detail("Name", safeText(repository.Name)),
		m.theme.detail("Owner", safeText(repository.Owner)),
		m.theme.detail("Visibility", visibility),
		m.theme.detail("Archived", archived),
		m.theme.detail("Fork", fork),
	}
	if repository.Description != "" {
		lines = append(lines, m.theme.detail("Description", safeText(repository.Description)))
	}
	if repository.URL != "" {
		lines = append(lines, m.theme.detail("URL", safeText(repository.URL)))
	}
	if repository.UpdatedAt != "" {
		lines = append(lines, m.theme.detail("Updated", safeText(repository.UpdatedAt)))
	}
	lines = append(lines, "", m.theme.paneTitle.Render("Quick actions"))
	if m.isSelected(repository) {
		lines = append(lines,
			m.theme.success.Render("Selected for action"),
			m.theme.shortcut("Enter", "Manage selection"),
			m.theme.shortcut("Space", "Deselect"),
			m.theme.shortcut("g", "Open actions"),
			m.theme.shortcut("b", "Backup selection"),
			m.theme.shortcut("d", "Backup + delete"),
			m.theme.shortcut("c", "Clear selection"),
			m.theme.shortcut("?", "Full help"),
		)
	} else {
		lines = append(lines,
			m.theme.shortcut("Enter", "Manage this repository"),
			m.theme.shortcut("Space", "Select this repository"),
			m.theme.shortcut("b", "Backup this repository"),
			m.theme.shortcut("d", "Backup + delete"),
			m.theme.shortcut("g", "Open all actions"),
			m.theme.shortcut("?", "Full help"),
		)
	}
	return lines
}

func (m Model) dialogView() string {
	if m.dialog == dialogHelp {
		return m.modalView("Help", m.helpLines())
	}
	title := "Search"
	if m.dialog == dialogRegexSearch {
		title = "Regex Search"
	}
	width := 46
	if effective := m.effectiveWidth(); width > effective-4 {
		width = effective - 4
	}
	if width < 24 {
		width = 24
	}
	inner := width - 2
	content := "> " + m.input
	border := strings.Repeat("─", width-2)
	top := m.theme.modalBorder.Render("┌" + border + "┐")
	titleLine := m.theme.modalBorder.Render("│") + padDisplay(" "+m.theme.modalTitle.Render(title), inner) + m.theme.modalBorder.Render("│")
	inputLine := m.theme.modalBorder.Render("│") + padDisplay(" "+m.theme.text.Render(content), inner) + m.theme.modalBorder.Render("│")
	bottom := m.theme.modalBorder.Render("└" + border + "┘")
	dialogLines := []string{top, titleLine, inputLine}
	if m.validation != "" {
		dialogLines = append(dialogLines, m.theme.modalBorder.Render("│")+padDisplay(" "+m.theme.danger.Render(clipDisplay(m.validation, inner-2)), inner)+m.theme.modalBorder.Render("│"))
	}
	dialogLines = append(dialogLines, bottom)
	prefix := strings.Repeat(" ", maxInt(0, (m.effectiveWidth()-width)/2))
	for index := range dialogLines {
		dialogLines[index] = prefix + dialogLines[index]
	}
	return strings.Join(dialogLines, "\n")
}

func (m Model) selectedRepositoryKeys() []string {
	result := make([]string, 0, len(m.selected))
	for repository := range m.selected {
		result = append(result, repository)
	}
	sort.Strings(result)
	return result
}

func (m Model) visibleRepositories() []github.Repository {
	return m.transformedRepositories()
}

func (m *Model) moveCursor(delta int) {
	visible := m.visibleRepositories()
	if len(visible) == 0 {
		m.cursor = 0
		return
	}
	m.cursor = (m.cursor + delta) % len(visible)
	if m.cursor < 0 {
		m.cursor += len(visible)
	}
}

func (m *Model) normalizeCursor() {
	visible := m.visibleRepositories()
	if len(visible) == 0 {
		m.cursor = 0
		return
	}
	if m.cursor >= len(visible) {
		m.cursor = len(visible) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

func (m *Model) toggleFocused() {
	visible := m.visibleRepositories()
	if len(visible) == 0 || m.cursor < 0 || m.cursor >= len(visible) {
		return
	}
	m.ensureSelection()
	key := repositoryKey(visible[m.cursor])
	if _, exists := m.selected[key]; exists {
		delete(m.selected, key)
	} else {
		m.selected[key] = struct{}{}
	}
}

func (m *Model) selectAllVisible() {
	m.ensureSelection()
	for _, repository := range m.visibleRepositories() {
		m.selected[repositoryKey(repository)] = struct{}{}
	}
}

func (m *Model) ensureSelection() {
	if m.selected == nil {
		m.selected = make(map[string]struct{})
	}
}

func (m Model) isSelected(repository github.Repository) bool {
	_, ok := m.selected[repositoryKey(repository)]
	return ok
}

func repositoryKey(repository github.Repository) string {
	return repository.Owner + "/" + repository.Name
}

func (m Model) ownerNames() []string {
	owners := make([]string, 0, 1+len(m.data.Organizations))
	seen := make(map[string]struct{})
	add := func(owner string) {
		owner = strings.TrimSpace(owner)
		if owner == "" {
			return
		}
		if _, ok := seen[owner]; ok {
			return
		}
		seen[owner] = struct{}{}
		owners = append(owners, owner)
	}
	add(m.data.CurrentUser)
	for _, organization := range m.data.Organizations {
		add(organization)
	}
	if len(owners) == 0 {
		add(m.data.ActiveOwner)
	}
	return owners
}

func (m Model) indexForOwner(owner string) int {
	for index, candidate := range m.ownerNames() {
		if candidate == owner {
			return index
		}
	}
	return 0
}

func (m Model) visibilityLabel() string {
	switch m.visibility {
	case visibilityPublic:
		return "public"
	case visibilityPrivate:
		return "private"
	default:
		return "any"
	}
}

func (m Model) archivedLabel() string {
	switch m.archived {
	case boolFalse:
		return "active"
	case boolTrue:
		return "archived"
	default:
		return "any"
	}
}

func (m Model) forkLabel() string {
	switch m.fork {
	case boolFalse:
		return "source"
	case boolTrue:
		return "fork"
	default:
		return "any"
	}
}

func (m Model) searchLabel() string {
	if m.query == "" {
		return "(none)"
	}
	if m.regexMode {
		return "regex:" + safeText(m.query)
	}
	return safeText(m.query)
}

func (m Model) effectiveWidth() int {
	return m.layout().Width
}

func (m Model) leftWidth() int {
	return m.layout().LeftWidth
}

func columns(left, right string, leftWidth, rightWidth int) string {
	leftColumn := padDisplay(clipDisplay(left, leftWidth), leftWidth)
	if rightWidth <= 0 {
		return leftColumn
	}
	return leftColumn + " │ " + clipDisplay(right, rightWidth)
}

func maxInt(left, right int) int {
	if left > right {
		return left
	}
	return right
}

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}

func safeText(value string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, value)), " ")
}
