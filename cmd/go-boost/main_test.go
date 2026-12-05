package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	if os.Getenv("GO_BOOST_RUN_CLI") == "1" {
		os.Exit(run())
	}
	os.Exit(m.Run())
}

func runCLI(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Dir = dir
	cmd.Env = append(append(os.Environ(), "GO_BOOST_RUN_CLI=1"), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go-boost %s failed: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestHelpFlagHasNoSideEffects(t *testing.T) {
	for _, command := range []string{"init", "install", "update", "migrate"} {
		t.Run(command, func(t *testing.T) {
			dir := t.TempDir()
			writeTestFile(t, filepath.Join(dir, "go.mod"), "module example.com/app\n\ngo 1.22\n")

			out := runCLI(t, dir, nil, command, "--help")
			if !strings.Contains(out, "Usage of "+command) {
				t.Errorf("%s --help did not print usage:\n%s", command, out)
			}

			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatalf("read dir: %v", err)
			}
			for _, entry := range entries {
				if entry.Name() != "go.mod" {
					t.Errorf("%s --help created %s", command, entry.Name())
				}
			}
		})
	}
}

func TestInitExplainsWhyRepositoryRootIsNotConfigured(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeTestFile(t, filepath.Join(root, "backend", "go.mod"), "module example.com/app\n\ngo 1.22\n")

	out := runCLI(t, filepath.Join(root, "backend"), []string{"PATH=" + t.TempDir()}, "init")

	if !strings.Contains(out, "go get -tool github.com/wahyunoerr/go-boost/v2/cmd/go-boost") {
		t.Errorf("init did not explain how to configure the repository root:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(root, ".mcp.json")); !os.IsNotExist(err) {
		t.Error("init must not write a root config that would start the server outside the module")
	}
}

func TestInitRefusesOutsideAGoModule(t *testing.T) {
	dir := t.TempDir()

	cmd := exec.Command(os.Args[0], "init")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GO_BOOST_RUN_CLI=1")
	out, err := cmd.CombinedOutput()

	if err == nil {
		t.Fatalf("init succeeded in a folder without go.mod:\n%s", out)
	}
	if !strings.Contains(string(out), "go.mod") {
		t.Errorf("init did not explain that it needs go.mod:\n%s", out)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("init wrote %d entries outside a Go module", len(entries))
	}
}

const sponsorsURL = "https://github.com/sponsors/wahyunoerr"

func TestInitOutputInvitesSponsorship(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "go.mod"), "module example.com/app\n\ngo 1.22\n")

	if out := runCLI(t, dir, nil, "init"); !strings.Contains(out, sponsorsURL) {
		t.Errorf("init output does not point at %s:\n%s", sponsorsURL, out)
	}
}

func TestFundingFileUsesOnlyDocumentedPlatforms(t *testing.T) {
	documented := map[string]bool{
		"github": true, "patreon": true, "open_collective": true, "ko_fi": true, "tidelift": true,
		"community_bridge": true, "liberapay": true, "issuehunt": true, "polar": true,
		"buy_me_a_coffee": true, "thanks_dev": true, "custom": true,
	}

	data, err := os.ReadFile(filepath.Join("..", "..", ".github", "FUNDING.yml"))
	if err != nil {
		t.Fatalf("the repository needs .github/FUNDING.yml for the GitHub Sponsor button: %v", err)
	}

	sponsorsAccount := ""
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key, value, found := strings.Cut(line, ":")
		if !found || !documented[strings.TrimSpace(key)] {
			t.Errorf("FUNDING.yml line %q does not use a platform key from GitHub's documentation", line)
			continue
		}
		if strings.TrimSpace(key) == "github" {
			sponsorsAccount = strings.TrimSpace(value)
		}
	}
	if sponsorsAccount != "wahyunoerr" {
		t.Errorf("FUNDING.yml must list the GitHub Sponsors account wahyunoerr, got %q", sponsorsAccount)
	}
}

func TestInitOutputAdvertisesNothingPaid(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "go.mod"), "module example.com/app\n\ngo 1.22\n")

	out := runCLI(t, dir, nil, "init")
	lower := strings.ToLower(out)

	for _, word := range []string{"agensi", "$9.99"} {
		if strings.Contains(lower, word) {
			t.Errorf("init output still advertises %q:\n%s", word, out)
		}
	}
	for _, file := range []string{"CLAUDE.md", ".cursorrules", "AGENTS.md"} {
		if !strings.Contains(out, file) {
			t.Errorf("init output does not mention the generated %s:\n%s", file, out)
		}
	}
}

func TestCLICommandsExecuteWithoutActivation(t *testing.T) {
	origArgs := os.Args
	defer func() { os.Args = origArgs }()

	commands := [][]string{
		{"go-boost", "version"},
		{"go-boost", "help"},
		{"go-boost", "status"},
		{"go-boost", "routes"},
	}

	for _, args := range commands {
		os.Args = args
		if code := run(); code != exitOK {
			t.Errorf("expected command %v to succeed (exitOK=%d), got %d", args, exitOK, code)
		}
	}
}

func TestUnknownCommandReturnsExitError(t *testing.T) {
	origArgs := os.Args
	defer func() { os.Args = origArgs }()

	os.Args = []string{"go-boost", "nonexistent-command"}
	if code := run(); code != exitError {
		t.Fatalf("expected unknown command to return exitError (%d), got %d", exitError, code)
	}
}
