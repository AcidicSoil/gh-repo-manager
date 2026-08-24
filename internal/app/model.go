package app

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/AcidicSoil/gh-repo-manager/internal/github"
)

type LoadFunc func(context.Context) (github.Context, error)
type OwnerLoadFunc func(context.Context, string) ([]github.Repository, error)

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

const (
	loadTimeout    = 30 * time.Second
	repoListStartY = 2
)

func NewLoadingModel(loader LoadFunc) Model {
	return NewLoadingModelWithOwnerLoader(loader, nil)
}

func NewLoadingModelWithOwnerLoader(loader LoadFunc, ownerLoader OwnerLoadFunc) Model {
	return Model{loader: loader, ownerLoader: ownerLoader, selected: make(map[string]struct{})}
}

func NewModel(data github.Context) Model {
	return NewModelWithOwnerLoader(data, nil)
}

func NewModelWithOwnerLoader(data github.Context, loader OwnerLoadFunc) Model {
	model := Model{
		data:        data,
		state:       stateLoaded,
		ownerLoader: loader,
		selected:    make(map[string]struct{}),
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
	case tea.WindowSizeMsg:
		m.width = message.Width
		m.height = message.Height
		return m, nil
	case tea.MouseClickMsg:
		if m.state == stateLoaded && m.dialog == dialogNone {
			m.handleMouse(message.Mouse())
		}
		return m, nil
	case tea.KeyPressMsg:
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
		"Visible: %d  Selected: %d  Visibility: %s  Archived: %s  Fork: %s  Search: %s  [j/k] move [space] select [a] all [c] clear [/] search [r] regex [tab] owner [q] quit",
		len(visible), len(m.selected), m.visibilityLabel(), m.archivedLabel(), m.forkLabel(), m.searchLabel(),
	)
	lines = append(lines, clip(footer, m.effectiveWidth()))
	if m.validation != "" {
		lines = append(lines, clip(m.validation, m.effectiveWidth()))
	}
	if m.dialog != dialogNone {
		lines = append(lines, "", m.dialogView())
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
