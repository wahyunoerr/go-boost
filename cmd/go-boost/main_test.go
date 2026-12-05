package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wahyunoerr/go-boost/v2/pkg/update"
)

func TestMain(m *testing.M) {
	if os.Getenv("GO_BOOST_RUN_CLI") == "1" {
		os.Exit(run())
	}
	os.Setenv("GO_BOOST_NO_UPDATE_CHECK", "1")
	os.Exit(m.Run())
}

func captureOutput(t *testing.T, fn func()) (string, string) {
	t.Helper()
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}

	origOut, origErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = outW, errW

	var wg sync.WaitGroup
	var stdout, stderr []byte
	wg.Add(2)
	go func() { defer wg.Done(); stdout, _ = io.ReadAll(outR) }()
	go func() { defer wg.Done(); stderr, _ = io.ReadAll(errR) }()

	fn()

	os.Stdout, os.Stderr = origOut, origErr
	outW.Close()
	errW.Close()
	wg.Wait()
	return string(stdout), string(stderr)
}

func useUpdateCache(t *testing.T, latest string) {
	t.Helper()
	t.Setenv("GO_BOOST_NO_UPDATE_CHECK", "")
	t.Setenv("CI", "")
	t.Setenv("GO_BOOST_AUTO_UPGRADE", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("LocalAppData", home)

	origRelease := currentRelease
	currentRelease = func() string { return "v2.5.1" }
	t.Cleanup(func() { currentRelease = origRelease })

	checker := update.NewChecker("v2.5.1")
	if checker.CachePath == "" {
		t.Fatal("no user cache directory for the update check")
	}
	if err := os.MkdirAll(filepath.Dir(checker.CachePath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	cache := `{"latest":"` + latest + `","checked_at":"` + time.Now().UTC().Format(time.RFC3339) + `"}`
	if err := os.WriteFile(checker.CachePath, []byte(cache), 0o644); err != nil {
		t.Fatalf("write cache: %v", err)
	}
}

func recordExternal(t *testing.T) (*[][]string, *[]string) {
	t.Helper()
	var calls [][]string
	var dirs []string
	orig := runExternal
	runExternal = func(dir string, out io.Writer, args ...string) error {
		calls = append(calls, append([]string{"go"}, args...))
		dirs = append(dirs, dir)
		return nil
	}
	t.Cleanup(func() { runExternal = orig })
	return &calls, &dirs
}

func runAs(t *testing.T, binary string) {
	t.Helper()
	t.Setenv("GOBIN", "")
	t.Setenv("GOENV", "off")
	t.Setenv("GOPATH", filepath.Join(t.TempDir(), "gopath"))
	orig := executablePath
	executablePath = func() (string, error) {
		if binary == "go-install" {
			return filepath.Join(os.Getenv("GOPATH"), "bin", "go-boost"), nil
		}
		return filepath.Join(t.TempDir(), "go-build", "3e", binary), nil
	}
	t.Cleanup(func() { executablePath = orig })
}

const toolGoMod = "module example.com/app\n\ngo 1.24\n\ntool github.com/wahyunoerr/go-boost/v2/cmd/go-boost\n"

func runInProcess(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	origArgs := os.Args
	os.Args = append([]string{"go-boost"}, args...)
	defer func() { os.Args = origArgs }()
	code := 0
	stdout, stderr := captureOutput(t, func() { code = run() })
	return code, stdout, stderr
}

func TestUpdateNoticeGoesToStderrOnly(t *testing.T) {
	useUpdateCache(t, "v99.0.0")
	t.Chdir(t.TempDir())

	code, stdout, stderr := runInProcess(t, "version")
	if code != exitOK {
		t.Fatalf("version exited %d", code)
	}
	if !strings.Contains(stderr, "v99.0.0 is available") || !strings.Contains(stderr, "go-boost upgrade") {
		t.Errorf("stderr does not announce v99.0.0 and how to upgrade:\n%s", stderr)
	}
	if strings.Contains(stdout, "is available") || strings.Contains(stdout, "v99.0.0") {
		t.Errorf("the notice leaked into stdout, where JSON output and MCP traffic live:\n%s", stdout)
	}
}

func TestUpdateNoticeStaysQuietWhenAlreadyCurrent(t *testing.T) {
	useUpdateCache(t, "v2.5.1")
	t.Chdir(t.TempDir())

	if _, _, stderr := runInProcess(t, "version"); strings.Contains(stderr, "available") {
		t.Errorf("announced an update that does not exist:\n%s", stderr)
	}
}

func TestUpdateNoticeIsNeverPrintedByMCPRunOrUpgrade(t *testing.T) {
	for _, command := range []string{"mcp", "run", "upgrade"} {
		if announcesUpdates(command) {
			t.Errorf("%s must not print update notices", command)
		}
	}
	for _, command := range []string{"version", "init", "update", "routes", "check"} {
		if !announcesUpdates(command) {
			t.Errorf("%s should print update notices", command)
		}
	}
}

func TestUpgradeUsesGoGetToolInsideAToolProject(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "go.mod"), "module example.com/app\n\ngo 1.24\n\ntool github.com/wahyunoerr/go-boost/v2/cmd/go-boost\n")
	t.Chdir(dir)
	runAs(t, "go-boost")
	calls, _ := recordExternal(t)

	if code, _, stderr := runInProcess(t, "upgrade"); code != exitOK {
		t.Fatalf("upgrade exited %d: %s", code, stderr)
	}
	want := [][]string{{"go", "get", "-tool", update.ToolPath + "@latest"}, {"go", "tool", "go-boost", "update"}}
	if !reflect.DeepEqual(*calls, want) {
		t.Errorf("upgrade ran %v, want %v", *calls, want)
	}
}

func TestUpgradeUsesGoInstallOtherwise(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "go.mod"), "module example.com/app\n\ngo 1.24\n")
	t.Chdir(dir)
	runAs(t, "go-install")
	calls, _ := recordExternal(t)

	if code, _, stderr := runInProcess(t, "upgrade"); code != exitOK {
		t.Fatalf("upgrade exited %d: %s", code, stderr)
	}
	want := [][]string{{"go", "install", update.ToolPath + "@latest"}, {"go", "run", update.ToolPath + "@latest", "update"}}
	if !reflect.DeepEqual(*calls, want) {
		t.Errorf("upgrade ran %v, want %v", *calls, want)
	}
}

func TestUpgradeFromASubfolderOfAToolProjectUpdatesTheModule(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "go.mod"), toolGoMod)
	sub := filepath.Join(root, "internal", "api")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	t.Chdir(sub)
	runAs(t, "go-boost")
	calls, dirs := recordExternal(t)

	if code, _, stderr := runInProcess(t, "upgrade"); code != exitOK {
		t.Fatalf("upgrade exited %d: %s", code, stderr)
	}
	want := [][]string{{"go", "get", "-tool", update.ToolPath + "@latest"}, {"go", "tool", "go-boost", "update"}}
	if !reflect.DeepEqual(*calls, want) {
		t.Errorf("upgrade from a subfolder ran %v, want %v", *calls, want)
	}
	for _, dir := range *dirs {
		if dir != root {
			t.Errorf("upgrade ran in %s, want the module root %s", dir, root)
		}
	}
}

func TestGoInstallBinaryUpgradesItselfInsideAToolProject(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "go.mod"), toolGoMod)
	t.Chdir(dir)
	runAs(t, "go-install")
	calls, _ := recordExternal(t)

	if code, _, stderr := runInProcess(t, "upgrade"); code != exitOK {
		t.Fatalf("upgrade exited %d: %s", code, stderr)
	}
	if len(*calls) == 0 || (*calls)[0][1] != "install" {
		t.Errorf("a go install binary must upgrade itself with go install, ran %v", *calls)
	}
}

func TestGoInstallDetectionReadsGOBINFromTheGoEnvFile(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "custom-bin")
	envFile := filepath.Join(t.TempDir(), "env")
	writeTestFile(t, envFile, "GOBIN="+bin+"\n")
	t.Setenv("GOBIN", "")
	t.Setenv("GOENV", envFile)
	t.Setenv("GOPATH", filepath.Join(t.TempDir(), "gopath"))
	orig := executablePath
	executablePath = func() (string, error) { return filepath.Join(bin, "go-boost"), nil }
	t.Cleanup(func() { executablePath = orig })

	if !installedWithGoInstall() {
		t.Error("a binary in the GOBIN set with go env -w was not recognised as installed with go install")
	}
}

func TestUpgradeReportsAFailedStep(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "go.mod"), "module example.com/app\n\ngo 1.24\n")
	t.Chdir(dir)
	runAs(t, "go-install")
	orig := runExternal
	runExternal = func(dir string, out io.Writer, args ...string) error { return io.ErrUnexpectedEOF }
	t.Cleanup(func() { runExternal = orig })

	code, stdout, stderr := runInProcess(t, "upgrade")
	if code != exitError || !strings.Contains(stderr, "go install") {
		t.Errorf("a failed step must exit %d and name the step, got %d:\n%s", exitError, code, stderr)
	}
	if strings.Contains(stdout, "up to date") {
		t.Errorf("upgrade claimed success after a failed step:\n%s", stdout)
	}
}

func TestAutoUpgradeOnlyReplacesAGoInstallBinaryWhenOptedIn(t *testing.T) {
	useUpdateCache(t, "v99.0.0")
	runAs(t, "go-install")
	calls, _ := recordExternal(t)

	plain := t.TempDir()
	writeTestFile(t, filepath.Join(plain, "go.mod"), "module example.com/app\n\ngo 1.24\n")
	t.Chdir(plain)
	runInProcess(t, "version")
	if len(*calls) != 0 {
		t.Fatalf("upgraded without GO_BOOST_AUTO_UPGRADE: %v", *calls)
	}

	t.Setenv("GO_BOOST_AUTO_UPGRADE", "1")
	runInProcess(t, "version")
	if want := [][]string{{"go", "install", update.ToolPath + "@latest"}}; !reflect.DeepEqual(*calls, want) {
		t.Errorf("auto-upgrade ran %v, want %v", *calls, want)
	}

	pinned := t.TempDir()
	writeTestFile(t, filepath.Join(pinned, "go.mod"), toolGoMod)
	t.Chdir(pinned)
	runAs(t, "go-boost")
	*calls = nil
	runInProcess(t, "version")
	if len(*calls) != 0 {
		t.Errorf("auto-upgrade touched a project that pins go-boost in go.mod: %v", *calls)
	}

	runAs(t, "elsewhere")
	executablePath = func() (string, error) { return filepath.Join(t.TempDir(), "usr", "local", "bin", "go-boost"), nil }
	t.Chdir(plain)
	runInProcess(t, "version")
	if len(*calls) != 0 {
		t.Errorf("auto-upgrade replaced a binary that was not installed with go install: %v", *calls)
	}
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
