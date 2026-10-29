package command

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/AcidicSoil/gh-repo-manager/internal/github"
)

const actionsHelp = `Usage: gh repo-manager actions <enable|disable|status> <repo...|all> [options]

Options:
  -o, --owner OWNER  Override the authenticated owner
  -n, --dry-run      Preview without changing permissions
  -y, --yes          Skip mutation confirmation
  -h, --help         Show this help

Targets may be names, OWNER/repo, or GitHub repository URLs.`

// RunActions executes the GitHub Actions permission workflow through an injectable
// gh boundary, without modifying repository settings until confirmed.
func RunActions(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer, exec github.ExecFunc) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, actionsHelp)
		return 2
	}
	action := args[0]
	if action == "-h" || action == "--help" {
		fmt.Fprintln(out, actionsHelp)
		return 0
	}
	if action != "enable" && action != "disable" && action != "status" {
		fmt.Fprintf(errOut, "Unknown action: %s\n%s\n", action, actionsHelp)
		return 2
	}

	owner := ""
	dryRun, assumeYes, all := false, false, false
	var targets []string
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "-o", "--owner":
			if i+1 >= len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "-") {
				fmt.Fprintf(errOut, "Missing value for %s\n", args[i])
				return 2
			}
			i++
			owner = args[i]
		case "-n", "--dry-run":
			dryRun = true
		case "-y", "--yes":
			assumeYes = true
		case "-h", "--help":
			fmt.Fprintln(out, actionsHelp)
			return 0
		case "all":
			all = true
		default:
			if strings.HasPrefix(args[i], "-") {
				fmt.Fprintf(errOut, "Unknown option: %s\n", args[i])
				return 2
			}
			targets = append(targets, args[i])
		}
	}
	if all && len(targets) > 0 {
		fmt.Fprintln(errOut, "'all' cannot be combined with individual repositories")
		return 2
	}
	if !all && len(targets) == 0 {
		fmt.Fprintln(errOut, "No repository target supplied")
		return 2
	}

	if owner == "" {
		stdout, stderr, err := exec(ctx, "api", "user", "--jq", ".login")
		if err != nil {
			fmt.Fprintf(errOut, "Unable to determine authenticated GitHub owner: %v %s\n", err, strings.TrimSpace(stderr.String()))
			return 1
		}
		owner = strings.TrimSpace(stdout.String())
		if owner == "" {
			fmt.Fprintln(errOut, "GitHub returned an empty owner name")
			return 1
		}
	}

	fmt.Fprintf(out, "GitHub owner: %s\nAction: %s\n", owner, action)
	if all {
		fmt.Fprintf(out, "Targets: all repositories owned by %s\n", owner)
	} else {
		fmt.Fprintf(out, "Targets: %s\n", strings.Join(targets, ", "))
	}
	if dryRun {
		fmt.Fprintln(out, "Mode: dry-run")
	}
	if action != "status" && !dryRun && !assumeYes {
		fmt.Fprint(out, "Is this correct? [y/N] ")
		answer, _ := bufio.NewReader(in).ReadString('\n')
		switch strings.TrimSpace(strings.ToLower(answer)) {
		case "y", "yes":
		default:
			fmt.Fprintln(out, "Cancelled.")
			return 0
		}
	}

	var repositories []string
	if all {
		stdout, stderr, err := exec(ctx, "repo", "list", owner, "--limit", "1000", "--json", "nameWithOwner", "--jq", ".[].nameWithOwner")
		if err != nil {
			fmt.Fprintf(errOut, "Unable to list repositories: %v %s\n", err, strings.TrimSpace(stderr.String()))
			return 1
		}
		repositories = strings.Fields(stdout.String())
	} else {
		for _, target := range targets {
			repository, err := normalizeRepository(owner, target)
			if err != nil {
				fmt.Fprintln(errOut, err)
				return 2
			}
			repositories = append(repositories, repository)
		}
	}
	if len(repositories) == 0 {
		fmt.Fprintln(errOut, "No repositories found")
		return 1
	}

	failures := 0
	for _, repository := range repositories {
		switch action {
		case "status":
			stdout, stderr, err := exec(ctx, "api", "repos/"+repository+"/actions/permissions", "--jq", ".enabled")
			if err != nil {
				fmt.Fprintf(errOut, "ERROR          %s: %v %s\n", repository, err, strings.TrimSpace(stderr.String()))
				failures++
				continue
			}
			switch strings.TrimSpace(stdout.String()) {
			case "true":
				fmt.Fprintf(out, "ENABLED        %s\n", repository)
			case "false":
				fmt.Fprintf(out, "DISABLED       %s\n", repository)
			default:
				fmt.Fprintf(errOut, "ERROR          %s: invalid permissions response\n", repository)
				failures++
			}
		default:
			verb := strings.ToUpper(action) + "D"
			if action == "disable" {
				verb = "DISABLED"
			}
			if dryRun {
				fmt.Fprintf(out, "WOULD %s   %s\n", strings.ToUpper(action), repository)
				continue
			}
			enabled := "true"
			if action == "disable" {
				enabled = "false"
			}
			_, stderr, err := exec(ctx, "api", "--method", "PUT", "repos/"+repository+"/actions/permissions", "-F", "enabled="+enabled)
			if err != nil {
				fmt.Fprintf(errOut, "ERROR          %s: %v %s\n", repository, err, strings.TrimSpace(stderr.String()))
				failures++
				continue
			}
			fmt.Fprintf(out, "%-15s%s\n", verb, repository)
		}
	}
	if failures > 0 {
		return 1
	}
	return 0
}

func normalizeRepository(owner, target string) (string, error) {
	target = strings.TrimPrefix(target, "https://github.com/")
	target = strings.TrimPrefix(target, "http://github.com/")
	target = strings.TrimSuffix(strings.TrimSuffix(target, "/"), ".git")
	if !strings.Contains(target, "/") {
		target = owner + "/" + target
	}
	parts := strings.Split(target, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", fmt.Errorf("invalid repository target %q", target)
	}
	for _, part := range parts {
		if part == "." || part == ".." || strings.ContainsAny(part, " \t\r\n?#") {
			return "", fmt.Errorf("invalid repository target %q", target)
		}
	}
	return target, nil
}
