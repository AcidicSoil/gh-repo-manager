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
type ActionRunFunc func(context.Context, actions.Request, []string) error

type Model struct {
	loader      LoadFunc
	ownerLoader OwnerLoadFunc
	data        github.Context
	state       state

	selected map[string]struct{}
	cursor   int
	width    int
	height   int

	query      string
	regexMode  bool
	dialog     dialogMode
	input      string
	validation string

	visibility visibilityFilter
	archived   boolFilter
	fork       boolFilter

	ownerIndex   int
	pendingOwner string

	actionRunner     ActionRunFunc
	actionStage      actionStage
	actionIndex      int
	actionValueIndex int
	actionInput      string
	customTemplate   []string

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
	Error      string
}

type BatchRepositoryCompletedMsg struct {
	Index int
	Err   error
}

const (
	loadTimeout    = 30 * time.Second
	actionTimeout  = 2 * time.Minute
	repoListStartY = 2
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
		selected:     make(map[string]struct{}),
	}
	model.ownerIndex = model.indexForOwner(data.ActiveOwner)
	return model
}

func (m Model) Init() tea.Cmd {
	if m.loader == nil {
		return nil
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
		m.normalizeCursor()
		return m, nil
	case OwnerLoadFailedMsg:
		m.pendingOwner = ""
		m.ownerIndex = m.indexForOwner(m.data.ActiveOwner)
		m.validation = fmt.Sprintf("Unable to load %s: %v", safeText(message.Owner), message.Err)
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
		}
		next := message.Index + 1
		if next < len(m.batch) {
			m.batch[next].Status = batchRunning
			return m, m.runBatchItem(next)
		}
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
	case " ", "space":
		m.toggleFocused()
	case "a":
		m.selectAllVisible()
	case "c":
		m.selected = make(map[string]struct{})
	case "g":
		if len(m.selected) == 0 {
			m.validation = "Select at least one repository before opening actions"
			return m, nil
		}
		m.actionStage = actionPalette
		m.actionIndex = 0
		m.actionValueIndex = 0
		m.validation = ""
	case "/":
		m.dialog = dialogPlainSearch
		m.input = m.query
		m.validation = ""
	case "r":
		m.dialog = dialogRegexSearch
		m.input = m.query
		m.validation = ""
	case "v":
		m.visibility = (m.visibility + 1) % 3
		m.normalizeCursor()
	case "x":
		m.archived = (m.archived + 1) % 3
		m.normalizeCursor()
	case "f":
		m.fork = (m.fork + 1) % 3
		m.normalizeCursor()
	case "tab", "]":
		return m.switchOwner(1)
	case "[":
		return m.switchOwner(-1)
	}
	return m, nil
}

func (m Model) handleDialogKey(message tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := message.Key()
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
		m.query = m.input
		m.regexMode = m.dialog == dialogRegexSearch
		m.dialog = dialogNone
		m.validation = ""
		m.cursor = 0
		m.normalizeCursor()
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
			if definition.Destructive {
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
			m.validation = ""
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
		ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
		defer cancel()
		err := runner(ctx, request, []string{repository})
		return BatchRepositoryCompletedMsg{Index: index, Err: err}
	}
}

func (m *Model) handleMouse(mouse tea.Mouse) {
	if mouse.Button != tea.MouseLeft || mouse.X < 0 || mouse.X >= m.leftWidth() {
		return
	}
	visible := m.visibleRepositories()
	start, displayed := m.viewport(visible)
	index := mouse.Y - repoListStartY
	if index < 0 || index >= len(displayed) {
		return
	}
	m.cursor = start + index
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
		view = tea.NewView("gh-repo-manager\n\nUnable to load GitHub context. Check that gh is installed and authenticated.\n\nPress q to quit.\n")
	default:
		view = tea.NewView("gh-repo-manager\n\nLoading GitHub context...\n")
	}
	return view
}

func (m Model) loadedView() string {
	visible := m.visibleRepositories()
	leftWidth := m.leftWidth()
	rightWidth := m.effectiveWidth() - leftWidth - 3
	if rightWidth < 24 {
		rightWidth = 24
	}

	owners := strings.Join(m.ownerNames(), ", ")
	top := fmt.Sprintf("gh-repo-manager  Owner: %s  Owners: %s", safeText(m.data.ActiveOwner), safeText(owners))
	if m.pendingOwner != "" {
		top += "  Loading: " + safeText(m.pendingOwner)
	}

	lines := []string{clip(top, m.effectiveWidth())}
	lines = append(lines, columns("Repositories", "Details", leftWidth, rightWidth))

	start, displayed := m.viewport(visible)
	details := m.detailLines(visible)
	capacity := m.listCapacity()
	rowCount := len(displayed)
	if detailCount := minInt(len(details), capacity); detailCount > rowCount {
		rowCount = detailCount
	}
	if rowCount == 0 {
		rowCount = 1
	}
	for index := 0; index < rowCount; index++ {
		left := ""
		if index < len(displayed) {
			repository := displayed[index]
			cursor := " "
			if start+index == m.cursor {
				cursor = ">"
			}
			mark := "[ ]"
			if m.isSelected(repository) {
				mark = "[x]"
			}
			left = fmt.Sprintf("%s %s %s", cursor, mark, safeText(repository.Name))
		} else if len(visible) == 0 && index == 0 {
			left = "  (no matching repositories)"
		}
		right := ""
		if index < len(details) {
			right = details[index]
		}
		lines = append(lines, columns(left, right, leftWidth, rightWidth))
	}

	footer := fmt.Sprintf(
		"Visible: %d  Selected: %d  Visibility: %s  Archived: %s  Fork: %s  Search: %s  [j/k] move [space] select [a] all [c] clear [g] actions [/] search [r] regex [tab] owner [q] quit",
		len(visible), len(m.selected), m.visibilityLabel(), m.archivedLabel(), m.forkLabel(), m.searchLabel(),
	)
	lines = append(lines, clip(footer, m.effectiveWidth()))
	if m.validation != "" {
		lines = append(lines, clip(m.validation, m.effectiveWidth()))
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
	if m.height <= 0 {
		return 12
	}
	capacity := m.height - 4
	if m.validation != "" {
		capacity--
	}
	if m.dialog != dialogNone {
		capacity -= 5
	}
	if m.actionStage != actionNone {
		capacity -= 8
	}
	if capacity < 3 {
		capacity = 3
	}
	return capacity
}

func (m Model) viewport(visible []github.Repository) (int, []github.Repository) {
	if len(visible) == 0 {
		return 0, nil
	}
	capacity := m.listCapacity()
	if capacity >= len(visible) {
		return 0, visible
	}
	start := 0
	if m.cursor >= capacity {
		start = m.cursor - capacity + 1
	}
	if maxStart := len(visible) - capacity; start > maxStart {
		start = maxStart
	}
	return start, visible[start : start+capacity]
}

func (m Model) detailLines(visible []github.Repository) []string {
	if len(visible) == 0 || m.cursor < 0 || m.cursor >= len(visible) {
		return []string{"No repository focused"}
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
		"Name: " + safeText(repository.Name),
		"Owner: " + safeText(repository.Owner),
		"Visibility: " + visibility,
		"Archived: " + archived,
		"Fork: " + fork,
	}
	if repository.Description != "" {
		lines = append(lines, "Description: "+safeText(repository.Description))
	}
	if repository.URL != "" {
		lines = append(lines, "URL: "+safeText(repository.URL))
	}
	if repository.UpdatedAt != "" {
		lines = append(lines, "Updated: "+safeText(repository.UpdatedAt))
	}
	return lines
}

func (m Model) dialogView() string {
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
	if len([]rune(content)) > inner-2 {
		content = clip(content, inner-2)
	}
	top := "┌" + strings.Repeat("─", width-2) + "┐"
	titleLine := "│" + pad(" "+title, inner) + "│"
	inputLine := "│" + pad(" "+content, inner) + "│"
	bottom := "└" + strings.Repeat("─", width-2) + "┘"
	dialogLines := []string{top, titleLine, inputLine}
	if m.validation != "" {
		dialogLines = append(dialogLines, "│"+pad(" "+clip(m.validation, inner-2), inner)+"│")
	}
	dialogLines = append(dialogLines, bottom)
	prefix := strings.Repeat(" ", maxInt(0, (m.effectiveWidth()-width)/2))
	for index := range dialogLines {
		dialogLines[index] = prefix + dialogLines[index]
	}
	return strings.Join(dialogLines, "\n")
}

func (m Model) actionView() string {
	definitions := actions.Definitions()
	if len(definitions) == 0 {
		return ""
	}
	index := m.actionIndex
	if index < 0 || index >= len(definitions) {
		index = 0
	}
	definition := definitions[index]
	request := m.currentActionRequest(definition)
	selected := m.selectedRepositoryKeys()

	switch m.actionStage {
	case actionPalette:
		lines := make([]string, 0, len(definitions)+1)
		for i, candidate := range definitions {
			cursor := "  "
			if i == index {
				cursor = "> "
			}
			lines = append(lines, cursor+candidate.Label)
		}
		lines = append(lines, "[j/k] choose  [enter] continue  [esc] cancel")
		return m.modalView("Bulk Actions", lines)
	case actionParameter:
		value := ""
		if len(definition.Values) > 0 {
			valueIndex := m.actionValueIndex
			if valueIndex < 0 || valueIndex >= len(definition.Values) {
				valueIndex = 0
			}
			value = definition.Values[valueIndex]
		}
		return m.modalView("Parameter", []string{
			"Action: " + definition.Label,
			"Value: " + value,
			"[←/→] change  [enter] review  [esc] back",
		})
	case actionCustomInput:
		lines := []string{
			"Enter a JSON array of gh arguments with exactly one {repo} item.",
			"> " + m.actionInput,
		}
		if m.validation != "" {
			lines = append(lines, "Validation: "+m.validation)
		}
		lines = append(lines, "[enter] review  [esc] back")
		return m.modalView("Custom gh argv", lines)
	case actionReview:
		lines := []string{
			"Action: " + definition.Label,
			fmt.Sprintf("Selected repositories: %d", len(selected)),
		}
		if request.Value != "" {
			lines = append(lines, "Parameter: "+request.Value)
		}
		if len(selected) > 0 {
			if args, err := request.Args(selected[0]); err == nil {
				lines = append(lines, "Command: gh "+strings.Join(args, " "))
			}
		}
		if definition.Destructive {
			lines = append(lines, "[enter] continue to destructive confirmation  [esc] cancel")
		} else {
			lines = append(lines, "[enter] execute  [esc] cancel")
		}
		return m.modalView("Review Action", lines)
	case actionConfirm:
		return m.modalView("Confirm Destructive Action", []string{
			"Action: " + definition.Label,
			fmt.Sprintf("Selected repositories: %d", len(selected)),
			"Press y to execute. Press esc to cancel.",
		})
	case actionResults:
		lines := []string{"Action: " + m.batchLabel}
		successes := 0
		failures := 0
		for _, item := range m.batch {
			line := item.Repository + "  " + string(item.Status)
			if item.Error != "" {
				line += "  " + item.Error
			}
			lines = append(lines, line)
			if item.Status == batchSuccess {
				successes++
			}
			if item.Status == batchFailure {
				failures++
			}
		}
		complete := successes+failures == len(m.batch)
		if complete {
			lines = append(lines, fmt.Sprintf("Success: %d  Failed: %d", successes, failures), "[enter/esc] return to browser")
		} else {
			lines = append(lines, fmt.Sprintf("Success: %d  Failed: %d  Remaining: %d", successes, failures, len(m.batch)-successes-failures))
		}
		return m.modalView("Batch Results", lines)
	default:
		return ""
	}
}

func (m Model) modalView(title string, lines []string) string {
	width := 96
	if effective := m.effectiveWidth(); width > effective-4 {
		width = effective - 4
	}
	if width < 30 {
		width = 30
	}
	inner := width - 2
	border := strings.Repeat("─", width-2)
	result := []string{
		"┌" + border + "┐",
		"│" + pad(" "+title, inner) + "│",
	}
	for _, line := range lines {
		for _, wrapped := range wrapWords(line, inner-2) {
			result = append(result, "│"+pad(" "+wrapped, inner)+"│")
		}
	}
	result = append(result, "└"+border+"┘")
	prefix := strings.Repeat(" ", maxInt(0, (m.effectiveWidth()-width)/2))
	for i := range result {
		result[i] = prefix + result[i]
	}
	return strings.Join(result, "\n")
}

func wrapWords(value string, width int) []string {
	if width <= 0 {
		return []string{""}
	}
	words := strings.Fields(value)
	if len(words) == 0 {
		return []string{""}
	}
	lines := []string{}
	current := ""
	for _, word := range words {
		if current == "" {
			current = word
			continue
		}
		if len([]rune(current))+1+len([]rune(word)) <= width {
			current += " " + word
			continue
		}
		lines = append(lines, current)
		current = word
	}
	lines = append(lines, current)
	return lines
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
	result := make([]github.Repository, 0, len(m.data.Repositories))
	var pattern *regexp.Regexp
	if m.regexMode && m.query != "" {
		pattern, _ = regexp.Compile(m.query)
	}
	plain := strings.ToLower(m.query)
	for _, repository := range m.data.Repositories {
		if m.visibility == visibilityPublic && repository.IsPrivate {
			continue
		}
		if m.visibility == visibilityPrivate && !repository.IsPrivate {
			continue
		}
		if m.archived == boolFalse && repository.IsArchived {
			continue
		}
		if m.archived == boolTrue && !repository.IsArchived {
			continue
		}
		if m.fork == boolFalse && repository.IsFork {
			continue
		}
		if m.fork == boolTrue && !repository.IsFork {
			continue
		}
		if m.query != "" {
			haystack := repository.Owner + "/" + repository.Name + " " + repository.Description + " " + repository.URL
			if m.regexMode {
				if pattern == nil || !pattern.MatchString(haystack) {
					continue
				}
			} else if !strings.Contains(strings.ToLower(haystack), plain) {
				continue
			}
		}
		result = append(result, repository)
	}
	return result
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
	if m.width >= 60 {
		return m.width
	}
	return 100
}

func (m Model) leftWidth() int {
	width := m.effectiveWidth() * 52 / 100
	if width < 30 {
		return 30
	}
	return width
}

func columns(left, right string, leftWidth, rightWidth int) string {
	return pad(clip(left, leftWidth), leftWidth) + " │ " + clip(right, rightWidth)
}

func pad(value string, width int) string {
	runes := []rune(value)
	if len(runes) >= width {
		return string(runes[:width])
	}
	return value + strings.Repeat(" ", width-len(runes))
}

func clip(value string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= width {
		return value
	}
	if width == 1 {
		return string(runes[:1])
	}
	return string(runes[:width-1]) + "…"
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
