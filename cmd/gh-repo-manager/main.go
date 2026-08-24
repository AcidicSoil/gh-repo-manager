package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/AcidicSoil/gh-repo-manager/internal/app"
	"github.com/AcidicSoil/gh-repo-manager/internal/github"
)

func main() {
	loader := github.NewGHLoader()
	program := tea.NewProgram(app.NewLoadingModelWithOwnerLoader(loader.Load, loader.LoadOwner))
	if _, err := program.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
