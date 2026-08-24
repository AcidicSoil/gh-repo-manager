package release

const binaryName = "gh-repo-manager"

type Target struct {
	GOOS   string
	GOARCH string
}

func DefaultTargets() []Target {
	return []Target{
		{GOOS: "linux", GOARCH: "amd64"},
		{GOOS: "linux", GOARCH: "arm64"},
		{GOOS: "darwin", GOARCH: "amd64"},
		{GOOS: "darwin", GOARCH: "arm64"},
		{GOOS: "windows", GOARCH: "amd64"},
		{GOOS: "windows", GOARCH: "arm64"},
	}
}

func ArtifactName(target Target) string {
	name := binaryName + "-" + target.GOOS + "-" + target.GOARCH
	if target.GOOS == "windows" {
		name += ".exe"
	}
	return name
}
