package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/build"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"

	"github.com/wahyunoerr/go-boost/v2/pkg/astparser"
	"github.com/wahyunoerr/go-boost/v2/pkg/database"
	"github.com/wahyunoerr/go-boost/v2/pkg/detector"
	"github.com/wahyunoerr/go-boost/v2/pkg/generator"
	"github.com/wahyunoerr/go-boost/v2/pkg/mcp"
	"github.com/wahyunoerr/go-boost/v2/pkg/runner"
	"github.com/wahyunoerr/go-boost/v2/pkg/security"
	"github.com/wahyunoerr/go-boost/v2/pkg/update"
)

const (
	Version = "2.6.1"
	Banner  = `
   ____ _       ____                  _   
  / ___/___    | __ )  ___   ___  ___| |_ 
 | |  _/ _ \---|  _ \ / _ \ / _ \/ __| __|
 | |_| | (_) |---| |_) | (_) | (_) \__ \ |_ 
  \____|\___/  |____/ \___/ \___/|___/\__|
  The AI Acceleration & MCP Suite for Go (v` + Version + `)
`
)

const (
	exitOK       = 0
	exitError    = 1
	exitFindings = 2
)

func main() {
	os.Exit(run())
}

func run() int {
	if len(os.Args) < 2 {
		printHelp()
		return exitOK
	}

	code := dispatch(os.Args[1])
	if announcesUpdates(os.Args[1]) {
		announceUpdate()
	}
	return code
}

func dispatch(command string) int {
	switch command {
	case "run":
		return runSupervisedApp()
	case "mcp":
		return runMCPServer()
	case "init", "install":
		return runInit()
	case "status":
		return runStatus()
	case "routes":
		return runRoutes()
	case "schema":
		return runSchema()
	case "inspect":
		return runInspect()
	case "check":
		return runCheck()
	case "bench":
		return runBench()
	case "security":
		return runSecurity()
	case "mock":
		return runMock()
	case "openapi":
		return runOpenAPI()
	case "migrate":
		return runMigrate()
	case "deadcode":
		return runDeadCode()
	case "update":
		return runInit()
	case "upgrade":
		return runUpgrade()
	case "version", "-v", "--version":
		fmt.Printf("go-boost v%s\n", Version)
		return exitOK
	case "help", "-h", "--help":
		printHelp()
		return exitOK
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", os.Args[1])
		printHelp()
		return exitError
	}
}

func fail(format string, args ...any) int {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	return exitError
}

var currentRelease = func() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || !update.IsRelease(info.Main.Version) {
		return ""
	}
	return info.Main.Version
}

var runExternal = func(dir string, out io.Writer, args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Stdout = out
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func announcesUpdates(command string) bool {
	switch command {
	case "mcp", "run", "upgrade":
		return false
	}
	return true
}

var executablePath = os.Executable

func goEnvSetting(key string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	path := os.Getenv("GOENV")
	if path == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return ""
		}
		path = filepath.Join(dir, "go", "env")
	}
	if path == "off" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if name, value, found := strings.Cut(strings.TrimSpace(line), "="); found && name == key {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func goInstallDirs() []string {
	var dirs []string
	if gobin := goEnvSetting("GOBIN"); gobin != "" {
		dirs = append(dirs, gobin)
	}
	gopath := goEnvSetting("GOPATH")
	if gopath == "" {
		gopath = build.Default.GOPATH
	}
	for _, entry := range filepath.SplitList(gopath) {
		if entry != "" {
			dirs = append(dirs, filepath.Join(entry, "bin"))
		}
	}
	return dirs
}

func resolvedDir(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(path)
}

func installedWithGoInstall() bool {
	exe, err := executablePath()
	if err != nil {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	dir := resolvedDir(filepath.Dir(exe))
	for _, bin := range goInstallDirs() {
		if resolvedDir(bin) == dir {
			return true
		}
	}
	return false
}

func moduleRoot(dir string) string {
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func installedAsModuleTool(cwd string) (string, bool) {
	root := moduleRoot(cwd)
	if root == "" || installedWithGoInstall() {
		return root, false
	}
	return root, generator.HasToolDirective(root)
}

func upgradeHint(viaTool bool) string {
	if viaTool {
		return "go tool go-boost upgrade"
	}
	return "go-boost upgrade"
}

func announceUpdate() {
	current := currentRelease()
	if current == "" || !update.Enabled(os.Getenv) {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), update.CheckTimeout)
	defer cancel()
	status := update.NewChecker(current).Refresh(ctx)
	if !update.Newer(status.Latest, current) {
		return
	}

	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	_, viaTool := installedAsModuleTool(cwd)

	if os.Getenv("GO_BOOST_AUTO_UPGRADE") == "1" && installedWithGoInstall() {
		fmt.Fprintf(os.Stderr, "\n⬆️  Upgrading go-boost %s to %s (GO_BOOST_AUTO_UPGRADE=1)\n", current, status.Latest)
		if err := runExternal(cwd, os.Stderr, "install", update.ToolPath+"@latest"); err != nil {
			fmt.Fprintf(os.Stderr, "go-boost auto-upgrade failed: %v\n", err)
		}
		return
	}
	fmt.Fprintf(os.Stderr, "\n⬆️  go-boost %s is available (you have %s). Upgrade with: %s\n", status.Latest, current, upgradeHint(viaTool))
}

func updateNoticeFor(cwd string) func() *mcp.UpdateNotice {
	return func() *mcp.UpdateNotice {
		current := currentRelease()
		if current == "" || !update.Enabled(os.Getenv) {
			return nil
		}
		latest, ok := update.NewChecker(current).Available()
		if !ok {
			return nil
		}
		_, viaTool := installedAsModuleTool(cwd)
		return &mcp.UpdateNotice{Current: current, Latest: latest, Upgrade: upgradeHint(viaTool)}
	}
}

func refreshUpdateStatus(ctx context.Context) {
	current := currentRelease()
	if current == "" || !update.Enabled(os.Getenv) {
		return
	}
	go func() {
		checkCtx, cancel := context.WithTimeout(ctx, update.CheckTimeout)
		defer cancel()
		update.NewChecker(current).Refresh(checkCtx)
	}()
}

func runUpgrade() int {
	fs := flag.NewFlagSet("upgrade", flag.ExitOnError)
	_ = fs.Parse(os.Args[2:])

	cwd, code := workingDir()
	if code != exitOK {
		return code
	}
	root, viaTool := installedAsModuleTool(cwd)
	dir := cwd
	if root != "" {
		dir = root
	}

	for _, step := range update.UpgradeSteps(viaTool, root != "") {
		if step[0] != "go" {
			return fail("refusing to run %q: upgrade only runs the go command", step[0])
		}
		fmt.Printf("$ %s\n", strings.Join(step, " "))
		if err := runExternal(dir, os.Stdout, step[1:]...); err != nil {
			return fail("%s failed: %v", strings.Join(step, " "), err)
		}
	}
	fmt.Println("✨ go-boost is up to date.")
	return exitOK
}

func workingDir() (string, int) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", fail("failed to get current working directory: %v", err)
	}
	return cwd, exitOK
}

func printHelp() {
	fmt.Print(Banner)
	fmt.Print(`
USAGE:
  go-boost <command> [flags]

COMMANDS:
  run [cmd...]     Supervise command with live error interception & instant diagnostics
  init, install    Initialize go-boost, generate AI guidelines, skills & MCP config
  mcp              Run Model Context Protocol (MCP) server over stdio for AI agents
  status           Analyze current Go project and print stack diagnostics
  routes           Scan and list all detected HTTP routes from AST
  schema           Inspect database schema from discovered connections
  inspect <symbol> Find and inspect a Go struct or interface statically
  check            Run static concurrency hazard audit and go vet
  bench [pkg]      Run benchmarks with memory allocation profiling (-benchmem)
  security         Audit codebase for SQL injection, hardcoded secrets & TLS risks
  mock <interface> Generate a pure-Go unit test mock struct for an interface
  openapi          Generate OpenAPI 3.0 specification JSON from AST routes
  migrate          Generate SQL up/down migrations from schema-struct diffs
  deadcode         Detect unused structs, functions, or interfaces statically
  update           Re-scan project and synchronize AI guidelines, skills & MCP configs
  upgrade          Install the latest go-boost release, then run update
  version          Display go-boost version
  help             Show this help menu

EXAMPLES:
  # Run application with instant error diagnostics
  $ go-boost run make run
  $ go-boost run go run ./...

  # Initialize AI guidelines and MCP configs in your project
  $ go-boost init

  # Start MCP server (used by Cursor, Claude Code, Antigravity, etc.)
  $ go-boost mcp

  # Run security audit on your codebase
  $ go-boost security

  # Generate mock struct for an interface
  $ go-boost mock UserRepository

  # Generate OpenAPI 3.0 JSON specification
  $ go-boost openapi
`)
}

func runMCPServer() int {
	cwd, code := workingDir()
	if code != exitOK {
		return code
	}

	srv := mcp.NewServer("go-boost", Version,
		mcp.WithInstructions("go-boost provides native MCP tools, prompts, and dynamic resources to accelerate Go development, static AST inspection, database schema exploration, and runtime diagnostics."),
		mcp.WithCompletionSource(mcp.NewCompletionSource(cwd)),
		mcp.WithUpdateNotice(updateNoticeFor(cwd)),
	)

	mcp.RegisterAllTools(srv, cwd)
	mcp.RegisterAllPrompts(srv)
	mcp.RegisterAllResources(srv, cwd)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	refreshUpdateStatus(ctx)

	if err := srv.Serve(ctx); err != nil {
		srv.Log("Server terminated: %v", err)
	}
	return exitOK
}

func runInit() int {
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	_ = fs.Parse(os.Args[2:])

	cwd, code := workingDir()
	if code != exitOK {
		return code
	}
	if _, err := os.Stat(filepath.Join(cwd, "go.mod")); err != nil {
		return fail("No go.mod in %s. Run go-boost init inside your Go module, for example the folder that holds go.mod in a monorepo.", cwd)
	}

	fmt.Print(Banner)

	d := detector.NewDetector(cwd)
	stack, err := d.Detect()
	if err != nil {
		return fail("Error detecting stack: %v", err)
	}

	fmt.Printf("🔍 Detected Go Module : %s\n", stack.ModuleName)
	fmt.Printf("📦 Go Version         : %s\n", stack.GoVersion)
	fmt.Printf("🚀 Web Framework      : %s (%s)\n", stack.Framework, stack.FrameworkVersion)
	fmt.Printf("🗄️  ORM / DB Layer     : %s\n", stack.ORM)
	fmt.Printf("💾 Database Engine    : %s\n", stack.DatabaseEngine)
	fmt.Printf("📝 Logger             : %s\n", stack.Logger)
	fmt.Printf("🏛️  Architecture       : %s\n", stack.Architecture)
	fmt.Println()

	binaryName, err := os.Executable()
	if err != nil {
		binaryName = "go-boost"
	}

	res, err := generator.GenerateProjectArtifacts(cwd, binaryName)
	if err != nil {
		return fail("Error generating artifacts: %v", err)
	}

	if len(res.GeneratedFiles) > 0 {
		fmt.Println("✨ Created:")
		for _, f := range res.GeneratedFiles {
			fmt.Printf("   ✅ %s\n", f)
		}
	}
	if len(res.UpdatedFiles) > 0 {
		fmt.Println("♻️  Updated (your own content was kept):")
		for _, f := range res.UpdatedFiles {
			fmt.Printf("   ✅ %s\n", f)
		}
	}
	if len(res.SkippedFiles) > 0 {
		fmt.Println("⏭️  Left untouched:")
		for _, f := range res.SkippedFiles {
			fmt.Printf("   •  %s\n", f)
		}
	}
	if len(res.InstalledSkill) > 0 {
		fmt.Printf("🧠 Skills installed into .claude/skills: %s\n", strings.Join(res.InstalledSkill, ", "))
	}
	if res.RepositoryRootConfigured {
		fmt.Printf("🧭 Repository root %s also starts the server inside this module.\n", res.RepositoryRoot)
	} else if res.RepositoryRootInUse {
		fmt.Printf("🧭 Repository root %s already serves another Go module, so its configs were left as they are.\n", res.RepositoryRoot)
	} else if res.RepositoryRoot != "" {
		fmt.Printf("\n⚠️  This module sits inside the repository at %s.\n", res.RepositoryRoot)
		fmt.Println("   Assistants opened at that root will not find go-boost. To configure the root as well,")
		fmt.Println("   install go-boost as a module tool and run init again:")
		fmt.Println("   go get -tool github.com/wahyunoerr/go-boost/v2/cmd/go-boost")
	}

	fmt.Println("\n🤖 Next Steps for AI Coding Assistants:")
	fmt.Println("  - Cursor         : Automatic! .cursor/mcp.json and .cursorrules are configured.")
	fmt.Println("  - Claude Code    : Automatic! CLAUDE.md, .mcp.json and .claude/skills are configured.")
	fmt.Println("  - Codex & others : AGENTS.md carries the same guidelines.")
	fmt.Println("  - Antigravity    : In chat, run MCP tool 'app_info' to connect.")
	fmt.Println("  - VS Code Copilot: Reload window; .vscode/mcp.json is configured.")
	fmt.Println("\n🚀 Run 'go-boost status' anytime to inspect project health.")
	fmt.Println("\n⭐ If go-boost accelerates your Go AI workflow, please star on GitHub:")
	fmt.Println("   https://github.com/wahyunoerr/go-boost")
	fmt.Println("\n☕ Want to buy the maintainer a coffee? Sponsor go-boost:")
	fmt.Println("   https://github.com/sponsors/wahyunoerr")
	return exitOK
}

func runStatus() int {
	cwd, code := workingDir()
	if code != exitOK {
		return code
	}

	fs := flag.NewFlagSet("status", flag.ExitOnError)
	formatFlag := fs.String("format", "text", "Output format: text, json")
	_ = fs.Parse(os.Args[2:])

	d := detector.NewDetector(cwd)
	stack, err := d.Detect()
	if err != nil {
		return fail("Error detecting stack: %v", err)
	}

	conns, _ := database.DiscoverConnections(cwd)
	routes, _ := astparser.ScanRoutes(cwd)

	if *formatFlag == "json" {
		out := map[string]any{
			"stack":       stack,
			"connections": conns,
			"routes":      routes,
		}
		data, _ := json.MarshalIndent(out, "", "  ")
		fmt.Println(string(data))
		return exitOK
	}

	fmt.Println("================================================================")
	fmt.Printf("  go-boost Project Health & Stack Analysis\n")
	fmt.Println("================================================================")
	fmt.Printf("  Module Name     : %s\n", stack.ModuleName)
	fmt.Printf("  Go Version      : %s\n", stack.GoVersion)
	fmt.Printf("  Web Framework   : %s\n", stack.Framework)
	fmt.Printf("  ORM Layer       : %s\n", stack.ORM)
	fmt.Printf("  Database Engine : %s\n", stack.DatabaseEngine)
	fmt.Printf("  Logger          : %s\n", stack.Logger)
	fmt.Printf("  Architecture    : %s\n", stack.Architecture)
	fmt.Printf("  Total Packages  : %d dependencies\n", len(stack.Packages))
	fmt.Printf("  HTTP Routes     : %d endpoints detected\n", len(routes))
	if conns != nil {
		fmt.Printf("  DB Connections  : %d connection(s) found\n", len(conns.Connections))
	}
	fmt.Println("================================================================")
	return exitOK
}

func runRoutes() int {
	cwd, code := workingDir()
	if code != exitOK {
		return code
	}

	fs := flag.NewFlagSet("routes", flag.ExitOnError)
	formatFlag := fs.String("format", "text", "Output format: text, json")
	_ = fs.Parse(os.Args[2:])

	routes, err := astparser.ScanRoutes(cwd)
	if err != nil {
		return fail("Error scanning routes: %v", err)
	}

	if *formatFlag == "json" {
		data, _ := json.MarshalIndent(routes, "", "  ")
		fmt.Println(string(data))
		return exitOK
	}

	if len(routes) == 0 {
		fmt.Println("No HTTP routes detected in current directory.")
		return exitOK
	}

	fmt.Printf("Found %d HTTP route(s):\n\n", len(routes))
	fmt.Printf("%-8s %-30s %-30s %s\n", "METHOD", "PATH", "HANDLER", "LOCATION")
	fmt.Println("-----------------------------------------------------------------------------------------")
	for _, r := range routes {
		loc := fmt.Sprintf("%s:%d", r.File, r.Line)
		fmt.Printf("%-8s %-30s %-30s %s\n", r.Method, r.Path, r.Handler, loc)
	}
	return exitOK
}

func runSchema() int {
	cwd, code := workingDir()
	if code != exitOK {
		return code
	}

	fs := flag.NewFlagSet("schema", flag.ExitOnError)
	summaryFlag := fs.Bool("summary", true, "Show summary only")
	filterFlag := fs.String("filter", "", "Filter tables by name")
	_ = fs.Parse(os.Args[2:])

	conns, err := database.DiscoverConnections(cwd)
	if err != nil || len(conns.Connections) == 0 {
		fmt.Println("No database configuration detected. Add a .env or SQLite file.")
		return exitOK
	}

	res, err := database.Introspect(context.Background(), &conns.Connections[0], database.SchemaOptions{
		Summary: *summaryFlag,
		Filter:  *filterFlag,
	})
	if err != nil {
		return fail("Schema error: %v", err)
	}

	data, _ := json.MarshalIndent(res, "", "  ")
	fmt.Println(string(data))
	return exitOK
}

func runInspect() int {
	if len(os.Args) < 3 {
		fmt.Println("Usage: go-boost inspect <symbol_name>")
		return exitOK
	}
	symbolName := os.Args[2]

	cwd, code := workingDir()
	if code != exitOK {
		return code
	}

	symbols, err := astparser.ParsePath(cwd)
	if err != nil {
		return fail("Error parsing AST: %v", err)
	}

	found := false
	for _, s := range symbols.Structs {
		if strings.EqualFold(s.Name, symbolName) {
			found = true
			fmt.Printf("📦 Struct: %s\n", s.Name)
			if s.Doc != "" {
				fmt.Printf("   Doc: %s\n", s.Doc)
			}
			fmt.Printf("   Location: %s:%d\n", s.File, s.Line)
			fmt.Println("   Fields:")
			for _, f := range s.Fields {
				tagStr := ""
				if f.Tag != "" {
					tagStr = fmt.Sprintf(" `%s`", f.Tag)
				}
				fmt.Printf("     - %s: %s%s\n", f.Name, f.Type, tagStr)
			}
			fmt.Println()
		}
	}

	for _, iface := range symbols.Interfaces {
		if strings.EqualFold(iface.Name, symbolName) {
			found = true
			fmt.Printf("🔌 Interface: %s\n", iface.Name)
			if iface.Doc != "" {
				fmt.Printf("   Doc: %s\n", iface.Doc)
			}
			fmt.Printf("   Location: %s:%d\n", iface.File, iface.Line)
			fmt.Println("   Methods:")
			for _, m := range iface.Methods {
				fmt.Printf("     - %s(%s) (%s)\n", m.Name, strings.Join(m.Params, ", "), strings.Join(m.Returns, ", "))
			}
			fmt.Println()
		}
	}

	if !found {
		fmt.Printf("Symbol '%s' not found in AST.\n", symbolName)
	}
	return exitOK
}

func runCheck() int {
	cwd, code := workingDir()
	if code != exitOK {
		return code
	}

	fs := flag.NewFlagSet("check", flag.ExitOnError)
	formatFlag := fs.String("format", "text", "Output format: text, json")
	_ = fs.Parse(os.Args[2:])

	issues, err := astparser.CheckConcurrency(cwd)
	diag, _ := runner.CodeCheck(context.Background(), cwd, "./...")

	vetFailed := strings.HasPrefix(diag, "Diagnostics")

	if *formatFlag == "json" {
		out := map[string]any{
			"concurrency_issues": issues,
			"code_check":         diag,
		}
		data, _ := json.MarshalIndent(out, "", "  ")
		fmt.Println(string(data))
		return findingsExit(len(issues) > 0 || vetFailed)
	}

	fmt.Println("🔍 Running static concurrency hazard analysis...")
	if err != nil {
		return fail("Concurrency check error: %v", err)
	}
	if len(issues) == 0 {
		fmt.Println("✅ Concurrency audit passed: No goroutine leaks or mutex issues detected.")
	} else {
		fmt.Printf("⚠️ Found %d concurrency issue(s):\n", len(issues))
		for _, iss := range issues {
			fmt.Printf("   [%s] %s:%d - %s\n", iss.Severity, iss.File, iss.Line, iss.Message)
			fmt.Printf("        Fix: %s\n", iss.Remediation)
		}
	}

	fmt.Println("\n🔍 Running `go vet` and compilation checks...")
	fmt.Println(diag)
	return findingsExit(len(issues) > 0 || vetFailed)
}

func relativeToRoot(root, path string) string {
	if rel, err := filepath.Rel(root, path); err == nil {
		return rel
	}
	return path
}

func resolveScanTarget(cwd string, args []string) (string, int) {
	if len(args) == 0 {
		return cwd, exitOK
	}

	target := args[0]
	if !filepath.IsAbs(target) {
		target = filepath.Join(cwd, target)
	}
	info, err := os.Stat(target)
	if err != nil || !info.IsDir() {
		return "", fail("path %q is not a directory in this project", args[0])
	}
	return target, exitOK
}

func findingsExit(hasFindings bool) int {
	if hasFindings {
		return exitFindings
	}
	return exitOK
}

func runBench() int {
	cwd, code := workingDir()
	if code != exitOK {
		return code
	}

	pkg := "./..."
	if len(os.Args) >= 3 {
		pkg = os.Args[2]
	}

	fmt.Printf("⏱️ Running benchmarks on package '%s' with memory profiling (-benchmem)...\n", pkg)
	report, err := runner.RunBenchmark(context.Background(), cwd, pkg, ".")
	if err != nil {
		return fail("Benchmark error: %v", err)
	}

	if len(report.Items) == 0 {
		fmt.Println("No benchmark functions found. (Create functions starting with 'Benchmark' in *_test.go files)")
		return exitOK
	}

	fmt.Printf("\n%-35s %-12s %-15s %-12s %-12s\n", "BENCHMARK", "ITERATIONS", "SPEED", "MEMORY", "ALLOCS")
	fmt.Println("---------------------------------------------------------------------------------------------")
	for _, it := range report.Items {
		speed := fmt.Sprintf("%.2f ns/op", it.NsPerOp)
		mem := fmt.Sprintf("%d B/op", it.BytesPerOp)
		allocs := fmt.Sprintf("%d allocs/op", it.AllocsPerOp)
		fmt.Printf("%-35s %-12d %-15s %-12s %-12s\n", it.Name, it.Iterations, speed, mem, allocs)
	}
	fmt.Printf("\n%s\n", report.Summary)
	return exitOK
}

func runSecurity() int {
	cwd, code := workingDir()
	if code != exitOK {
		return code
	}

	fs := flag.NewFlagSet("security", flag.ExitOnError)
	formatFlag := fs.String("format", "text", "Output format: text, json, sarif")
	writeBaseline := fs.Bool("write-baseline", false, "Record the current findings as accepted and exit")
	noBaseline := fs.Bool("no-baseline", false, "Report every finding, ignoring the baseline file")
	_ = fs.Parse(os.Args[2:])

	target, code := resolveScanTarget(cwd, fs.Args())
	if code != exitOK {
		return code
	}

	vulns, err := security.ScanCodebase(target)
	if err != nil {
		return fail("Security scan error: %v", err)
	}

	if *writeBaseline {
		path, err := security.WriteBaseline(target, vulns)
		if err != nil {
			return fail("Failed to write baseline: %v", err)
		}
		fmt.Printf("Recorded %d finding(s) as accepted in %s\n", len(vulns), relativeToRoot(target, path))
		fmt.Println("Future runs report only findings that are not in this file.")
		return exitOK
	}

	accepted := 0
	if !*noBaseline {
		baseline, err := security.LoadBaseline(target)
		if err != nil {
			return fail("Security scan error: %v", err)
		}
		vulns, accepted = security.ApplyBaseline(vulns, baseline)
	}

	if *formatFlag == "json" {
		data, _ := json.MarshalIndent(vulns, "", "  ")
		fmt.Println(string(data))
		return findingsExit(len(vulns) > 0)
	}

	if *formatFlag == "sarif" {
		fmt.Println(formatSARIF(vulns))
		return findingsExit(len(vulns) > 0)
	}

	fmt.Println("🛡️  Running static security and vulnerability audit...")
	if accepted > 0 {
		fmt.Printf("ℹ️  %d finding(s) accepted by %s\n", accepted, security.BaselineFile)
	}
	if len(vulns) == 0 {
		fmt.Println("✅ Security audit passed: No new findings.")
		return exitOK
	}

	fmt.Printf("🚨 Found %d potential security vulnerability(ies):\n\n", len(vulns))
	for _, v := range vulns {
		fmt.Printf("   [%s] %s (File: %s:%d)\n", v.Severity, v.Message, v.File, v.Line)
		fmt.Printf("        Remediation: %s\n\n", v.Remediation)
	}
	return exitFindings
}

func runMock() int {
	if len(os.Args) < 3 {
		fmt.Println("Usage: go-boost mock <InterfaceName>")
		return exitOK
	}
	ifaceName := os.Args[2]

	cwd, code := workingDir()
	if code != exitOK {
		return code
	}

	mockCode, err := generator.GenerateMockCode(cwd, ifaceName)
	if err != nil {
		return fail("Error: %v", err)
	}

	fmt.Println(mockCode)
	return exitOK
}

func runOpenAPI() int {
	cwd, code := workingDir()
	if code != exitOK {
		return code
	}

	fs := flag.NewFlagSet("openapi", flag.ExitOnError)
	titleFlag := fs.String("title", "", "API document title")
	versionFlag := fs.String("version", "1.0.0", "API document version")
	_ = fs.Parse(os.Args[2:])

	title := *titleFlag
	if title == "" {
		d := detector.NewDetector(cwd)
		stack, _ := d.Detect()
		title = "API Specification"
		if stack != nil && stack.ModuleName != "" {
			title = stack.ModuleName + " API"
		}
	}

	spec, err := generator.GenerateOpenAPISpec(cwd, title, *versionFlag)
	if err != nil {
		return fail("Error generating OpenAPI spec: %v", err)
	}

	fmt.Println(spec)
	return exitOK
}

func runMigrate() int {
	fs := flag.NewFlagSet("migrate", flag.ExitOnError)
	_ = fs.Parse(os.Args[2:])

	cwd, code := workingDir()
	if code != exitOK {
		return code
	}

	conns, err := database.DiscoverConnections(cwd)
	if err != nil || len(conns.Connections) == 0 {
		fmt.Println("No database configuration detected. Add a .env or SQLite file.")
		return exitOK
	}

	name := fs.Arg(0)

	fmt.Println("🔄 Comparing database schema with Go struct models...")
	files, err := database.GenerateMigrationScaffold(context.Background(), &conns.Connections[0], cwd, name)
	if err != nil {
		return fail("Migration generation: %v", err)
	}

	fmt.Println("✨ Successfully generated migration files:")
	fmt.Printf("   Up  : %s\n", files.UpPath)
	fmt.Printf("   Down: %s\n", files.DownPath)
	return exitOK
}

func runDeadCode() int {
	cwd, code := workingDir()
	if code != exitOK {
		return code
	}

	fs := flag.NewFlagSet("deadcode", flag.ExitOnError)
	formatFlag := fs.String("format", "text", "Output format: text, json")
	_ = fs.Parse(os.Args[2:])

	target, code := resolveScanTarget(cwd, fs.Args())
	if code != exitOK {
		return code
	}

	unused, err := astparser.DetectDeadCode(target)
	if err != nil {
		return fail("Dead code check error: %v", err)
	}

	if *formatFlag == "json" {
		data, _ := json.MarshalIndent(unused, "", "  ")
		fmt.Println(string(data))
		return findingsExit(len(unused) > 0)
	}

	fmt.Println("🔍 Scanning AST for unreferenced/dead declarations...")
	if len(unused) == 0 {
		fmt.Println("✅ No dead or unreferenced symbols detected.")
		return exitOK
	}

	fmt.Printf("⚠️ Found %d unreferenced declaration(s):\n\n", len(unused))
	fmt.Printf("%-12s %-30s %s\n", "KIND", "NAME", "LOCATION")
	fmt.Println("--------------------------------------------------------------------------------")
	for _, u := range unused {
		loc := fmt.Sprintf("%s:%d", u.File, u.Line)
		fmt.Printf("%-12s %-30s %s\n", u.Kind, u.Name, loc)
	}
	return exitFindings
}

func formatSARIF(vulns []security.SecurityVulnerability) string {
	type SarifLocation struct {
		PhysicalLocation struct {
			ArtifactLocation struct {
				URI string `json:"uri"`
			} `json:"artifactLocation"`
			Region struct {
				StartLine int `json:"startLine"`
			} `json:"region"`
		} `json:"physicalLocation"`
	}

	type SarifResult struct {
		RuleID  string `json:"ruleId"`
		Level   string `json:"level"`
		Message struct {
			Text string `json:"text"`
		} `json:"message"`
		Locations []SarifLocation `json:"locations"`
	}

	type SarifReport struct {
		Schema  string `json:"$schema"`
		Version string `json:"version"`
		Runs    []struct {
			Tool struct {
				Driver struct {
					Name           string `json:"name"`
					Version        string `json:"version"`
					InformationURI string `json:"informationUri"`
				} `json:"driver"`
			} `json:"tool"`
			Results []SarifResult `json:"results"`
		} `json:"runs"`
	}

	var results []SarifResult
	for _, v := range vulns {
		ruleID := "GO-BOOST-" + strings.ToUpper(strings.ReplaceAll(v.Type, "_", "-"))
		level := "warning"
		if v.Severity == "CRITICAL" {
			level = "error"
		} else if v.Severity == "LOW" {
			level = "note"
		}

		var loc SarifLocation
		loc.PhysicalLocation.ArtifactLocation.URI = v.File
		loc.PhysicalLocation.Region.StartLine = v.Line

		var res SarifResult
		res.RuleID = ruleID
		res.Level = level
		res.Message.Text = fmt.Sprintf("%s: %s", v.Message, v.Remediation)
		res.Locations = []SarifLocation{loc}
		results = append(results, res)
	}

	var report SarifReport
	report.Schema = "https://raw.githubusercontent.com/oasis-tcs/sarif-spec/master/Schemata/sarif-schema-2.1.0.json"
	report.Version = "2.3.0"
	report.Runs = []struct {
		Tool struct {
			Driver struct {
				Name           string `json:"name"`
				Version        string `json:"version"`
				InformationURI string `json:"informationUri"`
			} `json:"driver"`
		} `json:"tool"`
		Results []SarifResult `json:"results"`
	}{
		{
			Tool: struct {
				Driver struct {
					Name           string `json:"name"`
					Version        string `json:"version"`
					InformationURI string `json:"informationUri"`
				} `json:"driver"`
			}{
				Driver: struct {
					Name           string `json:"name"`
					Version        string `json:"version"`
					InformationURI string `json:"informationUri"`
				}{
					Name:           "go-boost-security",
					Version:        Version,
					InformationURI: "https://github.com/wahyunoerr/go-boost",
				},
			},
			Results: results,
		},
	}

	data, _ := json.MarshalIndent(report, "", "  ")
	return string(data)
}

func runSupervisedApp() int {
	cwd, code := workingDir()
	if code != exitOK {
		return code
	}

	var cmdArgs []string
	if len(os.Args) > 2 {
		cmdArgs = os.Args[2:]
	} else {
		if hasMakefileRunTarget(cwd) {
			cmdArgs = []string{"make", "run"}
		} else {
			entry := detectMainEntry(cwd)
			cmdArgs = []string{"go", "run", entry}
		}
	}

	fmt.Printf("🚀 go-boost supervising: %s\n\n", strings.Join(cmdArgs, " "))

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if err := runner.RunSupervised(ctx, cwd, cmdArgs); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode()
		}
		return fail("%v", err)
	}
	return exitOK
}

func hasMakefileRunTarget(rootDir string) bool {
	content, err := os.ReadFile(filepath.Join(rootDir, "Makefile"))
	if err != nil {
		return false
	}
	for _, l := range strings.Split(string(content), "\n") {
		if strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t") {
			continue
		}
		name, _, found := strings.Cut(l, ":")
		if !found {
			continue
		}
		for _, target := range strings.Fields(name) {
			if target == "run" {
				return true
			}
		}
	}
	return false
}

func detectMainEntry(rootDir string) string {
	return mcp.DetectMainEntry(rootDir)
}
