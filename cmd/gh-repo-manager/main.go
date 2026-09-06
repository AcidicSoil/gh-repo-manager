package main

import (
	"context"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/AcidicSoil/gh-repo-manager/internal/actions"
	"github.com/AcidicSoil/gh-repo-manager/internal/app"
	"github.com/AcidicSoil/gh-repo-manager/internal/command"
	"github.com/AcidicSoil/gh-repo-manager/internal/github"
	"github.com/AcidicSoil/gh-repo-manager/internal/lifecycle"
)

func main() {
	manager, err := lifecycle.NewDefaultManager()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if handled, code := command.Run(context.Background(), os.Args[1:], os.Stdout, os.Stderr, manager); handled {
		if code != 0 {
			os.Exit(code)
		}
		return
	}

	loader := github.NewGHLoader()
	executor := actions.NewGHExecutor(manager)
	program := tea.NewProgram(app.NewLoadingModelWithServices(loader.Load, loader.LoadOwner, executor.Execute))
	if _, err := program.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
