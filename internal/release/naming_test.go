package release

import (
	"reflect"
	"testing"
)

func TestArtifactNameUsesGitHubCLIExtensionConvention(t *testing.T) {
	tests := []struct {
		target Target
		want   string
	}{
		{Target{GOOS: "linux", GOARCH: "amd64"}, "gh-repo-manager-linux-amd64"},
		{Target{GOOS: "darwin", GOARCH: "arm64"}, "gh-repo-manager-darwin-arm64"},
		{Target{GOOS: "windows", GOARCH: "amd64"}, "gh-repo-manager-windows-amd64.exe"},
	}
	for _, tt := range tests {
		if got := ArtifactName(tt.target); got != tt.want {
			t.Fatalf("ArtifactName(%#v) = %q, want %q", tt.target, got, tt.want)
		}
	}
}

func TestDefaultTargetsCoverDesktopOSAndArchitectures(t *testing.T) {
	want := []Target{
		{GOOS: "linux", GOARCH: "amd64"},
		{GOOS: "linux", GOARCH: "arm64"},
		{GOOS: "darwin", GOARCH: "amd64"},
		{GOOS: "darwin", GOARCH: "arm64"},
		{GOOS: "windows", GOARCH: "amd64"},
		{GOOS: "windows", GOARCH: "arm64"},
	}
	if got := DefaultTargets(); !reflect.DeepEqual(got, want) {
		t.Fatalf("DefaultTargets() = %#v, want %#v", got, want)
	}
}
