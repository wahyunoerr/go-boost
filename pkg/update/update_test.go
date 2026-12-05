package update

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestIsRelease(t *testing.T) {
	cases := map[string]bool{
		"v2.5.1":                             true,
		"v10.0.12":                           true,
		"(devel)":                            false,
		"":                                   false,
		"v2.6.0-rc.1":                        false,
		"v2.0.0-20261205162917-c4c655ccedb9": false,
		"2.5.1":                              false,
	}
	for version, want := range cases {
		if got := IsRelease(version); got != want {
			t.Errorf("IsRelease(%q) = %v, want %v", version, got, want)
		}
	}
}

func TestNewerComparesVersionsNumerically(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"v2.6.0", "v2.5.1", true},
		{"v2.10.0", "v2.9.9", true},
		{"v3.0.0", "v2.9.9", true},
		{"v2.5.1", "v2.5.1", false},
		{"v2.5.0", "v2.5.1", false},
		{"v2.6.0-rc.1", "v2.5.1", false},
		{"", "v2.5.1", false},
		{"v2.6.0", "(devel)", false},
	}
	for _, c := range cases {
		if got := Newer(c.latest, c.current); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.latest, c.current, got, c.want)
		}
	}
}

func TestEnabledRespectsOptOutCIAndOfflineProxy(t *testing.T) {
	env := func(pairs map[string]string) func(string) string {
		return func(key string) string { return pairs[key] }
	}

	if !Enabled(env(map[string]string{})) {
		t.Error("the check should run by default")
	}
	for _, pairs := range []map[string]string{
		{"GO_BOOST_NO_UPDATE_CHECK": "1"},
		{"CI": "true"},
		{"CI": "1"},
		{"GOPROXY": "off"},
	} {
		if Enabled(env(pairs)) {
			t.Errorf("the check must be skipped for %v", pairs)
		}
	}
}

func newTestChecker(t *testing.T, now time.Time, fetch func(context.Context) (string, error)) *Checker {
	t.Helper()
	return &Checker{
		Current:   "v2.5.1",
		CachePath: filepath.Join(t.TempDir(), "go-boost", "update.json"),
		Now:       func() time.Time { return now },
		Fetch:     fetch,
	}
}

func TestRefreshUsesAFreshCacheWithoutTouchingTheNetwork(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	calls := 0
	c := newTestChecker(t, now, func(context.Context) (string, error) {
		calls++
		return "v2.6.0", nil
	})

	c.Refresh(context.Background())
	c.Now = func() time.Time { return now.Add(23 * time.Hour) }
	status := c.Refresh(context.Background())

	if calls != 1 {
		t.Errorf("fetched %d times within 24 hours, want 1", calls)
	}
	if status.Latest != "v2.6.0" {
		t.Errorf("Latest = %q, want v2.6.0 from the cache", status.Latest)
	}
}

func TestRefreshChecksAgainAfterADayAndPersistsTheResult(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	answers := []string{"v2.6.0", "v2.7.0"}
	c := newTestChecker(t, now, func(context.Context) (string, error) {
		next := answers[0]
		answers = answers[1:]
		return next, nil
	})

	c.Refresh(context.Background())
	c.Now = func() time.Time { return now.Add(25 * time.Hour) }
	if status := c.Refresh(context.Background()); status.Latest != "v2.7.0" {
		t.Errorf("Latest = %q, want v2.7.0 after the cache expired", status.Latest)
	}

	reread := &Checker{Current: "v2.5.1", CachePath: c.CachePath}
	if cached, ok := reread.Cached(); !ok || cached.Latest != "v2.7.0" {
		t.Errorf("the result was not persisted: %+v %v", cached, ok)
	}
}

func TestRefreshRecordsFailuresAndKeepsTheLastKnownVersion(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	calls := 0
	c := newTestChecker(t, now, func(context.Context) (string, error) {
		calls++
		if calls == 1 {
			return "v2.6.0", nil
		}
		return "", errors.New("proxy unreachable")
	})

	c.Refresh(context.Background())
	c.Now = func() time.Time { return now.Add(25 * time.Hour) }
	status := c.Refresh(context.Background())

	if status.Error == "" {
		t.Error("a failed check must record why it failed")
	}
	if status.Latest != "v2.6.0" {
		t.Errorf("Latest = %q, want the last known v2.6.0", status.Latest)
	}

	c.Now = func() time.Time { return now.Add(26 * time.Hour) }
	c.Refresh(context.Background())
	if calls != 2 {
		t.Errorf("a failed check was retried immediately: %d fetches, want 2", calls)
	}
}

func TestRefreshGivesUpWhenTheProxyDoesNotAnswer(t *testing.T) {
	c := newTestChecker(t, time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC), func(ctx context.Context) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	status := c.Refresh(ctx)

	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("Refresh waited %v for an unresponsive proxy", elapsed)
	}
	if status.Error == "" {
		t.Error("a timed out check must record why it failed")
	}
}

func TestAvailableReadsOnlyTheCache(t *testing.T) {
	c := newTestChecker(t, time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC), func(context.Context) (string, error) {
		t.Fatal("Available must not touch the network")
		return "", nil
	})

	if _, ok := c.Available(); ok {
		t.Error("nothing should be available before any check ran")
	}

	if err := os.MkdirAll(filepath.Dir(c.CachePath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(c.CachePath, []byte(`{"latest":"v2.6.0","checked_at":"2026-12-05T12:00:00Z"}`), 0o644); err != nil {
		t.Fatalf("write cache: %v", err)
	}
	if latest, ok := c.Available(); !ok || latest != "v2.6.0" {
		t.Errorf("Available() = %q, %v, want v2.6.0, true", latest, ok)
	}
}

func TestRefreshTreatsAFutureTimestampAsStale(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	calls := 0
	c := newTestChecker(t, now, func(context.Context) (string, error) {
		calls++
		return "v2.6.0", nil
	})
	if err := c.save(Status{Latest: "v2.5.1", CheckedAt: now.AddDate(3, 0, 0)}); err != nil {
		t.Fatalf("seed cache: %v", err)
	}

	c.Refresh(context.Background())
	if calls != 1 {
		t.Errorf("a timestamp from the future blocked the check: %d fetches, want 1", calls)
	}
}

func TestRefreshSkipsTheNetworkWithoutACacheDirectory(t *testing.T) {
	c := newTestChecker(t, time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC), func(context.Context) (string, error) {
		t.Fatal("without a cache every command would hit the network, so the check must be skipped")
		return "", nil
	})
	c.CachePath = ""

	if status := c.Refresh(context.Background()); status.Error == "" {
		t.Error("a skipped check must say why")
	}
}

func TestRefreshSkipsTheNetworkWhenTheCacheCannotBeWritten(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs POSIX permissions and a non-root user")
	}
	readOnly := filepath.Join(t.TempDir(), "read-only")
	if err := os.MkdirAll(readOnly, 0o500); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	t.Cleanup(func() { os.Chmod(readOnly, 0o700) })

	c := newTestChecker(t, time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC), func(context.Context) (string, error) {
		t.Fatal("an unwritable cache would make every command hit the network, so the check must be skipped")
		return "", nil
	})
	c.CachePath = filepath.Join(readOnly, "go-boost", "update.json")

	if status := c.Refresh(context.Background()); status.Error == "" {
		t.Error("a skipped check must say why")
	}
}

func TestConcurrentWritersNeverLeaveACorruptCache(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	c := newTestChecker(t, now, nil)
	if err := c.save(Status{Latest: "v2.6.0", CheckedAt: now}); err != nil {
		t.Fatalf("seed cache: %v", err)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	failures := 0
	for writer := 0; writer < 4; writer++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 150; i++ {
				if err := c.save(Status{Latest: "v2.6.0", CheckedAt: now}); err != nil {
					mu.Lock()
					failures++
					mu.Unlock()
				}
			}
		}()
	}
	corrupt := 0
	for i := 0; i < 600; i++ {
		data, err := os.ReadFile(c.CachePath)
		if err != nil {
			continue
		}
		var status Status
		if json.Unmarshal(data, &status) != nil || status.Latest != "v2.6.0" {
			corrupt++
		}
	}
	wg.Wait()

	if corrupt != 0 {
		t.Errorf("concurrent writers left %d corrupt cache files behind", corrupt)
	}
	if failures != 0 && runtime.GOOS != "windows" {
		t.Errorf("concurrent writers: %d failed saves", failures)
	}
}

func installFakeGo(t *testing.T, script string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake go command is a POSIX shell script")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatalf("write fake go: %v", err)
	}
	t.Setenv("PATH", dir)
}

func TestFetchReadsTheReleaseFromGoList(t *testing.T) {
	installFakeGo(t, `if [ "$GOFLAGS" = "-mod=mod" ]; then echo '{"Version":"v2.6.0"}'; else echo '{"Version":"wrong-goflags"}'; fi`+"\n")

	latest, err := latestFromGoProxy(context.Background())
	if err != nil || latest != "v2.6.0" {
		t.Errorf("latestFromGoProxy() = %q, %v; want v2.6.0 with GOFLAGS forced to -mod=mod", latest, err)
	}
}

func TestFetchErrorCarriesWhatGoListSaid(t *testing.T) {
	installFakeGo(t, "echo 'go: module lookup disabled by GOPROXY=off' >&2\nexit 1\n")

	_, err := latestFromGoProxy(context.Background())
	if err == nil || !strings.Contains(err.Error(), "module lookup disabled by GOPROXY=off") {
		t.Errorf("the recorded error hides why go list failed: %v", err)
	}
}

func TestFetchRejectsSomethingThatIsNotARelease(t *testing.T) {
	installFakeGo(t, `echo '{"Version":"v2.6.0-rc.1"}'`+"\n")

	if latest, err := latestFromGoProxy(context.Background()); err == nil {
		t.Errorf("accepted %q as a release", latest)
	}
}

func TestGoListCommandBoundsTheWaitAndNeutralisesUserFlags(t *testing.T) {
	cmd := goListCommand(context.Background())

	if cmd.WaitDelay <= 0 {
		t.Error("without WaitDelay a child process of go that keeps stdout open makes the check outlive its timeout")
	}
	env := strings.Join(cmd.Env, "\n")
	for _, want := range []string{"GOFLAGS=-mod=mod", "GOWORK=off"} {
		if !strings.Contains(env, want) {
			t.Errorf("go list does not run with %s", want)
		}
	}
	if got := strings.Join(cmd.Args, " "); got != "go list -m -json "+ModulePath+"@latest" {
		t.Errorf("go list arguments = %q", got)
	}
}

func TestUpgradeStepsFollowHowGoBoostWasInstalled(t *testing.T) {
	tool := UpgradeSteps(true, true)
	if want := [][]string{{"go", "get", "-tool", ToolPath + "@latest"}, {"go", "tool", "go-boost", "update"}}; !reflect.DeepEqual(tool, want) {
		t.Errorf("tool install: got %v, want %v", tool, want)
	}

	installed := UpgradeSteps(false, true)
	if want := [][]string{{"go", "install", ToolPath + "@latest"}, {"go", "run", ToolPath + "@latest", "update"}}; !reflect.DeepEqual(installed, want) {
		t.Errorf("go install inside a module: got %v, want %v", installed, want)
	}

	outside := UpgradeSteps(false, false)
	if want := [][]string{{"go", "install", ToolPath + "@latest"}}; !reflect.DeepEqual(outside, want) {
		t.Errorf("go install outside a module: got %v, want %v", outside, want)
	}
}
