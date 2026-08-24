package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/AcidicSoil/gh-repo-manager/internal/actions"
	"github.com/AcidicSoil/gh-repo-manager/internal/app"
	"github.com/AcidicSoil/gh-repo-manager/internal/github"
)

func main() {
	loader := github.NewGHLoader()
	executor := actions.NewGHExecutor()
	program := tea.NewProgram(app.NewLoadingModelWithServices(loader.Load, loader.LoadOwner, executor.Execute))
	if _, err := program.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
