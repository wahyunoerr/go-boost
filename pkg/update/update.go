package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	ModulePath    = "github.com/wahyunoerr/go-boost/v2"
	ToolPath      = ModulePath + "/cmd/go-boost"
	CheckInterval = 24 * time.Hour
	CheckTimeout  = 3 * time.Second
	childWait     = 500 * time.Millisecond
)

var releasePattern = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

type Status struct {
	Latest    string    `json:"latest"`
	CheckedAt time.Time `json:"checked_at"`
	Error     string    `json:"error,omitempty"`
}

type Checker struct {
	Current   string
	CachePath string
	Now       func() time.Time
	Fetch     func(ctx context.Context) (string, error)
}

func NewChecker(current string) *Checker {
	path := ""
	if dir, err := os.UserCacheDir(); err == nil {
		path = filepath.Join(dir, "go-boost", "update.json")
	}
	return &Checker{Current: current, CachePath: path, Now: time.Now, Fetch: latestFromGoProxy}
}

func IsRelease(version string) bool {
	return releasePattern.MatchString(version)
}

func Newer(latest, current string) bool {
	if !IsRelease(latest) || !IsRelease(current) {
		return false
	}
	a, b := numbers(latest), numbers(current)
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

func numbers(version string) [3]int {
	var out [3]int
	for i, part := range strings.SplitN(strings.TrimPrefix(version, "v"), ".", 3) {
		out[i], _ = strconv.Atoi(part)
	}
	return out
}

func Enabled(getenv func(string) string) bool {
	if getenv("GO_BOOST_NO_UPDATE_CHECK") == "1" {
		return false
	}
	if ci := strings.ToLower(getenv("CI")); ci == "true" || ci == "1" {
		return false
	}
	return getenv("GOPROXY") != "off"
}

func (c *Checker) Cached() (Status, bool) {
	if c.CachePath == "" {
		return Status{}, false
	}
	data, err := os.ReadFile(c.CachePath)
	if err != nil {
		return Status{}, false
	}
	var status Status
	if err := json.Unmarshal(data, &status); err != nil {
		return Status{}, false
	}
	return status, true
}

func (c *Checker) Available() (string, bool) {
	status, ok := c.Cached()
	if !ok || !Newer(status.Latest, c.Current) {
		return "", false
	}
	return status.Latest, true
}

func (c *Checker) Refresh(ctx context.Context) Status {
	if c.CachePath == "" {
		return Status{Error: "no user cache directory, so the update check was skipped"}
	}
	cached, found := c.Cached()
	if age := c.Now().Sub(cached.CheckedAt); found && age >= 0 && age < CheckInterval {
		return cached
	}
	if err := c.ensureWritable(); err != nil {
		return Status{Latest: cached.Latest, CheckedAt: cached.CheckedAt, Error: err.Error()}
	}

	status := Status{Latest: cached.Latest, CheckedAt: c.Now()}
	if latest, err := c.Fetch(ctx); err != nil {
		status.Error = err.Error()
	} else {
		status.Latest = latest
	}

	if err := c.save(status); err != nil {
		status.Error = strings.TrimPrefix(status.Error+"; "+err.Error(), "; ")
	}
	return status
}

func (c *Checker) ensureWritable() error {
	dir := filepath.Dir(c.CachePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("update cache is not writable, so the check was skipped: %w", err)
	}
	probe, err := os.CreateTemp(dir, "probe-*.tmp")
	if err != nil {
		return fmt.Errorf("update cache is not writable, so the check was skipped: %w", err)
	}
	probe.Close()
	if err := os.Remove(probe.Name()); err != nil {
		return fmt.Errorf("remove update cache probe: %w", err)
	}
	return nil
}

func (c *Checker) save(status Status) error {
	if c.CachePath == "" {
		return fmt.Errorf("no user cache directory for the update check")
	}
	if err := os.MkdirAll(filepath.Dir(c.CachePath), 0o755); err != nil {
		return fmt.Errorf("create update cache directory: %w", err)
	}
	data, err := json.Marshal(status)
	if err != nil {
		return fmt.Errorf("encode update cache: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(c.CachePath), "update-*.json.tmp")
	if err != nil {
		return fmt.Errorf("create update cache: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return fmt.Errorf("write update cache: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("close update cache: %w", err)
	}
	if err := replaceFile(tmp.Name(), c.CachePath); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("replace update cache: %w", err)
	}
	return nil
}

func replaceFile(from, to string) error {
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return err
}

func goListCommand(ctx context.Context) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "go", "list", "-m", "-json", ModulePath+"@latest")
	cmd.Dir = os.TempDir()
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off")
	cmd.WaitDelay = childWait
	return cmd
}

func latestFromGoProxy(ctx context.Context) (string, error) {
	out, err := goListCommand(ctx).Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			if detail := strings.TrimSpace(string(exitErr.Stderr)); detail != "" {
				return "", fmt.Errorf("go list %s@latest: %w: %s", ModulePath, err, detail)
			}
		}
		return "", fmt.Errorf("go list %s@latest: %w", ModulePath, err)
	}
	var info struct{ Version string }
	if err := json.Unmarshal(out, &info); err != nil {
		return "", fmt.Errorf("read go list output: %w", err)
	}
	if !IsRelease(info.Version) {
		return "", fmt.Errorf("go list returned %q, which is not a release", info.Version)
	}
	return info.Version, nil
}

func UpgradeSteps(viaTool, insideModule bool) [][]string {
	if viaTool {
		return [][]string{
			{"go", "get", "-tool", ToolPath + "@latest"},
			{"go", "tool", "go-boost", "update"},
		}
	}
	steps := [][]string{{"go", "install", ToolPath + "@latest"}}
	if insideModule {
		steps = append(steps, []string{"go", "run", ToolPath + "@latest", "update"})
	}
	return steps
}
