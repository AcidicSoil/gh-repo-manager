package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	releasepkg "github.com/AcidicSoil/gh-repo-manager/internal/release"
)

func main() {
	outDir := flag.String("out", "dist", "output directory for release binaries")
	flag.Parse()

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fatal(err)
	}

	for _, target := range releasepkg.DefaultTargets() {
		if err := buildTarget(*outDir, target); err != nil {
			fatal(err)
		}
		fmt.Println(releasepkg.ArtifactName(target))
	}
}

func buildTarget(outDir string, target releasepkg.Target) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	output := filepath.Join(outDir, releasepkg.ArtifactName(target))
	cmd := exec.CommandContext(ctx, "go", "build", "-trimpath", "-o", output, "./cmd/gh-repo-manager")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+target.GOOS, "GOARCH="+target.GOARCH)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("build %s/%s: %w", target.GOOS, target.GOARCH, err)
	}
	return nil
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
