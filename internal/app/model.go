package app

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/AcidicSoil/gh-repo-manager/internal/github"
)

type LoadFunc func(context.Context) (github.Context, error)

type Model struct {
	loader LoadFunc
	data   github.Context
	state  state
}

type state uint8

const (
	stateLoading state = iota
	stateLoaded
	stateError
)

type LoadedMsg struct {
	Data github.Context
}

type LoadFailedMsg struct{}

const loadTimeout = 30 * time.Second

func NewLoadingModel(loader LoadFunc) Model {
	return Model{loader: loader}
}

func NewModel(data github.Context) Model {
	return Model{data: data, state: stateLoaded}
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
		return Model{loader: m.loader, data: message.Data, state: stateLoaded}, nil
	case LoadFailedMsg:
		return Model{loader: m.loader, state: stateError}, nil
	case tea.KeyPressMsg:
		switch message.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m Model) View() tea.View {
	switch m.state {
	case stateLoaded:
		return tea.NewView(m.loadedView())
	case stateError:
		return tea.NewView("gh-repo-manager\n\nUnable to load GitHub context. Check that gh is installed and authenticated.\n\nPress q to quit.\n")
	default:
		return tea.NewView("gh-repo-manager\n\nLoading GitHub context...\n")
	}
}

func (m Model) loadedView() string {
	var view strings.Builder
	fmt.Fprintf(&view, "gh-repo-manager\n\nSigned in as: %s\nActive owner: %s\n\n", safeText(m.data.CurrentUser), safeText(m.data.ActiveOwner))

	view.WriteString("Organizations:\n")
	if len(m.data.Organizations) == 0 {
		view.WriteString("  (none)\n")
	} else {
		for _, organization := range m.data.Organizations {
			fmt.Fprintf(&view, "  - %s\n", safeText(organization))
		}
	}

	fmt.Fprintf(&view, "\nRepositories for %s (%d):\n", safeText(m.data.ActiveOwner), len(m.data.Repositories))
	if len(m.data.Repositories) == 0 {
		view.WriteString("  (none)\n")
	} else {
		for _, repository := range m.data.Repositories {
			visibility := "public"
			if repository.IsPrivate {
				visibility = "private"
			}
			fmt.Fprintf(&view, "  - %s (%s)", safeText(repository.Name), visibility)
			if repository.Description != "" {
				fmt.Fprintf(&view, ": %s", safeText(repository.Description))
			}
			if repository.URL != "" {
				fmt.Fprintf(&view, "\n    URL: %s", safeText(repository.URL))
			}
			if repository.UpdatedAt != "" {
				fmt.Fprintf(&view, "\n    Updated: %s", safeText(repository.UpdatedAt))
			}
			view.WriteByte('\n')
		}
	}
	view.WriteString("\nPress q to quit.\n")
	return view.String()
}

func safeText(value string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, value)), " ")
}
