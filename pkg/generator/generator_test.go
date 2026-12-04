package generator

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/wahyunoerr/go-boost/v2/pkg/detector"
)

func initProject(t *testing.T, files map[string]string) (string, *InitResult) {
	t.Helper()

	dir := t.TempDir()
	if _, ok := files["go.mod"]; !ok {
		files["go.mod"] = "module example.com/app\n\ngo 1.22\n"
	}
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	res, err := GenerateProjectArtifacts(dir, "/usr/local/bin/go-boost")
	if err != nil {
		t.Fatalf("GenerateProjectArtifacts failed: %v", err)
	}
	return dir, res
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func TestGenerateProjectArtifacts(t *testing.T) {
	dir, res := initProject(t, map[string]string{})

	for _, name := range []string{".mcp.json", "AGENTS.md", "CLAUDE.md", ".cursorrules", "Makefile", filepath.Join(".cursor", "mcp.json"), filepath.Join(".vscode", "mcp.json"), filepath.Join(".gemini", "settings.json")} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("expected %s to be created: %v", name, err)
		}
	}

	if len(res.GeneratedFiles) == 0 {
		t.Error("expected generated files to be reported")
	}
}

func TestInitPreservesExistingUserContent(t *testing.T) {
	handWritten := "# Team rules\n\nAlways rebase before merging.\n"
	dir, _ := initProject(t, map[string]string{
		"CLAUDE.md": handWritten,
		".mcp.json": `{"mcpServers":{"github":{"command":"gh-mcp","args":["serve"]}}}`,
	})

	claude := readFile(t, filepath.Join(dir, "CLAUDE.md"))
	if !strings.Contains(claude, "Always rebase before merging.") {
		t.Errorf("hand-written CLAUDE.md content was destroyed:\n%s", claude)
	}
	if !strings.Contains(claude, "go-boost") {
		t.Errorf("expected generated guidelines to be appended:\n%s", claude)
	}

	var config map[string]map[string]any
	if err := json.Unmarshal([]byte(readFile(t, filepath.Join(dir, ".mcp.json"))), &config); err != nil {
		t.Fatalf("generated .mcp.json is not valid JSON: %v", err)
	}
	if _, ok := config["mcpServers"]["github"]; !ok {
		t.Error("an existing MCP server entry was removed")
	}
	if _, ok := config["mcpServers"]["go-boost"]; !ok {
		t.Error("the go-boost MCP server was not added")
	}
}

func TestInitIsIdempotent(t *testing.T) {
	dir, _ := initProject(t, map[string]string{})
	before := readFile(t, filepath.Join(dir, "CLAUDE.md"))
	beforeConfig := readFile(t, filepath.Join(dir, ".mcp.json"))

	for i := 0; i < 3; i++ {
		if _, err := GenerateProjectArtifacts(dir, "/usr/local/bin/go-boost"); err != nil {
			t.Fatalf("GenerateProjectArtifacts failed: %v", err)
		}
	}

	after := readFile(t, filepath.Join(dir, "CLAUDE.md"))
	if before != after {
		t.Errorf("repeated runs changed the file:\n--- before ---\n%s\n--- after ---\n%s", before, after)
	}
	if strings.Count(after, guidelineBeginMarker) != 1 {
		t.Errorf("expected exactly one generated block, got %d", strings.Count(after, guidelineBeginMarker))
	}
	if afterConfig := readFile(t, filepath.Join(dir, ".mcp.json")); afterConfig != beforeConfig {
		t.Errorf("repeated runs changed .mcp.json:\n--- before ---\n%s\n--- after ---\n%s", beforeConfig, afterConfig)
	}
}

func TestMCPConfigIsValidJSONForWindowsPaths(t *testing.T) {
	raw := GenerateMCPConfigJSON(`C:\Users\dev\go\bin\go-boost.exe`)
	if !json.Valid([]byte(raw)) {
		t.Fatalf("generated config is not valid JSON:\n%s", raw)
	}

	var config map[string]map[string]map[string]any
	if err := json.Unmarshal([]byte(raw), &config); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if got := config["mcpServers"]["go-boost"]["command"]; got != `C:\Users\dev\go\bin\go-boost.exe` {
		t.Errorf("command = %v, want the original Windows path", got)
	}
}

func TestVSCodeConfigUsesServersKey(t *testing.T) {
	dir, _ := initProject(t, map[string]string{})

	raw := readFile(t, filepath.Join(dir, ".vscode", "mcp.json"))
	var config map[string]any
	if err := json.Unmarshal([]byte(raw), &config); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if _, ok := config["servers"]; !ok {
		t.Errorf("VS Code reads the 'servers' key, got: %s", raw)
	}
}

func TestSkillsAreInstalledInAgentSkillFormat(t *testing.T) {
	dir, res := initProject(t, map[string]string{})

	if len(res.InstalledSkill) == 0 {
		t.Fatal("expected skills to be installed")
	}

	body := readFile(t, filepath.Join(dir, ".claude", "skills", "go-error-handling", "SKILL.md"))

	if !strings.HasPrefix(body, "---\n") {
		t.Errorf("SKILL.md must start with YAML frontmatter:\n%s", body)
	}
	if !strings.Contains(body, "name: go-error-handling") {
		t.Errorf("frontmatter is missing the required name field:\n%s", body)
	}
	if !strings.Contains(body, "description: ") {
		t.Errorf("frontmatter is missing the required description field:\n%s", body)
	}
	if strings.Contains(body, `\x60`) {
		t.Errorf("skill body contains escaped backticks instead of real ones:\n%s", body)
	}
	if !strings.Contains(body, "```go") {
		t.Errorf("expected a real fenced code block in the skill body:\n%s", body)
	}
}

func TestOrchestrationSkillShipsWithItsReferences(t *testing.T) {
	dir, res := initProject(t, map[string]string{})

	installed := strings.Join(res.InstalledSkill, ",")
	if !strings.Contains(installed, "go-boost-pro") {
		t.Fatalf("expected the go-boost-pro orchestration skill to be installed, got %v", res.InstalledSkill)
	}

	skillDir := filepath.Join(dir, ".claude", "skills", "go-boost-pro")
	body := readFile(t, filepath.Join(skillDir, "SKILL.md"))
	if !strings.Contains(body, "name: go-boost-pro") {
		t.Errorf("frontmatter is missing the required name field:\n%s", body)
	}

	referenced := regexp.MustCompile("reference/[a-z0-9-]+\\.md").FindAllString(body, -1)
	if len(referenced) == 0 {
		t.Fatal("expected the skill to point at its reference playbooks")
	}
	for _, ref := range referenced {
		if _, err := os.Stat(filepath.Join(skillDir, filepath.FromSlash(ref))); err != nil {
			t.Errorf("SKILL.md points at %s but it was not installed: %v", ref, err)
		}
	}

	for _, tool := range ToolCatalog {
		if !strings.Contains(body, "`"+tool.Name+"`") {
			t.Errorf("the orchestration skill never mentions the %q tool", tool.Name)
		}
	}
}

func TestCustomSkillsAreInstalledAndOverrideBuiltins(t *testing.T) {
	custom := "---\nname: go-error-handling\ndescription: Our own take.\n---\n\n# House error rules\n"
	dir, _ := initProject(t, map[string]string{
		filepath.Join(".ai", "skills", "go-error-handling", "SKILL.md"): custom,
		filepath.Join(".ai", "skills", "billing-domain", "SKILL.md"):    "---\nname: billing-domain\ndescription: Invoicing rules.\n---\n\n# Billing\n",
	})

	overridden := readFile(t, filepath.Join(dir, ".claude", "skills", "go-error-handling", "SKILL.md"))
	if !strings.Contains(overridden, "House error rules") {
		t.Errorf("a custom skill must override the built-in one, got:\n%s", overridden)
	}

	added := readFile(t, filepath.Join(dir, ".claude", "skills", "billing-domain", "SKILL.md"))
	if !strings.Contains(added, "Billing") {
		t.Errorf("expected the project's own skill to be installed, got:\n%s", added)
	}
}

func TestSkillsAreSelectedByDetectedStack(t *testing.T) {
	flat, _ := initProject(t, map[string]string{})
	if _, err := os.Stat(filepath.Join(flat, ".claude", "skills", "go-clean-architecture", "SKILL.md")); err == nil {
		t.Error("the clean architecture skill should not be installed for a flat project")
	}

	layered, _ := initProject(t, map[string]string{
		filepath.Join("internal", "domain", "user.go"):     "package domain\n",
		filepath.Join("internal", "usecase", "user.go"):    "package usecase\n",
		filepath.Join("internal", "repository", "user.go"): "package repository\n",
	})
	if _, err := os.Stat(filepath.Join(layered, ".claude", "skills", "go-clean-architecture", "SKILL.md")); err != nil {
		t.Errorf("expected the clean architecture skill for a layered project: %v", err)
	}
}

func TestExistingMakefileIsNotOverwritten(t *testing.T) {
	original := ".PHONY: run\n\nrun:\n\t@echo custom\n"
	dir, _ := initProject(t, map[string]string{"Makefile": original})

	if got := readFile(t, filepath.Join(dir, "Makefile")); got != original {
		t.Errorf("an existing Makefile was modified:\n%s", got)
	}
}

func TestGeneratedFilesCarryNoUpsellOrForbiddenTypography(t *testing.T) {
	dir, _ := initProject(t, map[string]string{
		filepath.Join("internal", "domain", "user.go"):     "package domain\n",
		filepath.Join("internal", "usecase", "user.go"):    "package usecase\n",
		filepath.Join("internal", "repository", "user.go"): "package repository\n",
	})

	forbidden := map[rune]string{
		0x2014: "em dash", 0x2013: "en dash", 0x2018: "left single quote", 0x2019: "right single quote",
		0x201C: "left double quote", 0x201D: "right double quote", 0x2026: "ellipsis", 0x00A0: "non-breaking space",
	}
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		content := readFile(t, path)
		lower := strings.ToLower(content)
		for _, word := range []string{"agensi", "$9.99", "commercial", "purchase"} {
			if strings.Contains(lower, word) {
				t.Errorf("%s contains %q", path, word)
			}
		}
		for _, r := range content {
			if name, bad := forbidden[r]; bad {
				t.Errorf("%s contains a %s", path, name)
				break
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
}

func TestGeneratedGuidelinesListEveryTool(t *testing.T) {
	stack := &detector.ProjectStack{ModuleName: "example.com/app", GoVersion: "1.24"}
	body := GenerateAgentsMD(stack)

	for _, tool := range ToolCatalog {
		if !strings.Contains(body, "`"+tool.Name+"`") {
			t.Errorf("generated guidelines omit the %q tool", tool.Name)
		}
	}
}

func TestGenerateMakefile(t *testing.T) {
	content := GenerateMakefile("./cmd/api")
	if !strings.Contains(content, "go run ./cmd/api") {
		t.Errorf("expected Makefile to contain entrypoint, got:\n%s", content)
	}
	defaultContent := GenerateMakefile("")
	if !strings.Contains(defaultContent, "go run .") {
		t.Errorf("expected default Makefile to contain '.', got:\n%s", defaultContent)
	}
}

func TestInitKeepsCrashReportsOutOfGit(t *testing.T) {
	dir, _ := initProject(t, map[string]string{
		".gitignore": "bin/\n*.log\n",
	})

	content := readFile(t, filepath.Join(dir, ".gitignore"))
	if !strings.Contains(content, ".go-boost/") {
		t.Errorf("expected .go-boost/ to be ignored, got:\n%s", content)
	}
	if !strings.Contains(content, "bin/") || !strings.Contains(content, "*.log") {
		t.Errorf("existing ignore rules were lost:\n%s", content)
	}

	if _, err := GenerateProjectArtifacts(dir, "/usr/local/bin/go-boost"); err != nil {
		t.Fatalf("second run failed: %v", err)
	}
	if got := strings.Count(readFile(t, filepath.Join(dir, ".gitignore")), ".go-boost/"); got != 1 {
		t.Errorf("expected the rule to be added once, found %d times", got)
	}
}

func TestInitDoesNotCreateGitignoreWhereNoneExists(t *testing.T) {
	dir, _ := initProject(t, map[string]string{})

	if _, err := os.Stat(filepath.Join(dir, ".gitignore")); !os.IsNotExist(err) {
		t.Error("go-boost should not introduce a .gitignore into a project that has none")
	}
}

func TestMCPConfigIsPortableWhenInstalledAsGoTool(t *testing.T) {
	dir, res := initProject(t, map[string]string{
		"go.mod": "module example.com/app\n\ngo 1.24\n\ntool github.com/wahyunoerr/go-boost/v2/cmd/go-boost\n",
	})

	if !res.PortableConfig {
		t.Error("a project with the tool directive should get a portable config")
	}

	raw := readFile(t, filepath.Join(dir, ".mcp.json"))
	if strings.Contains(raw, "/usr/local/bin/go-boost") {
		t.Errorf("config still hardcodes a machine-specific path:\n%s", raw)
	}

	var config map[string]map[string]map[string]any
	if err := json.Unmarshal([]byte(raw), &config); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	entry := config["mcpServers"]["go-boost"]
	if entry["command"] != "go" {
		t.Errorf("command = %v, want go", entry["command"])
	}
	args, _ := json.Marshal(entry["args"])
	if string(args) != `["tool","go-boost","mcp"]` {
		t.Errorf("args = %s, want [tool go-boost mcp]", args)
	}
}

const toolDirectiveGoMod = "module example.com/app\n\ngo 1.24\n\ntool github.com/wahyunoerr/go-boost/v2/cmd/go-boost\n"

func newRepository(t *testing.T, files map[string]string) string {
	t.Helper()

	root := t.TempDir()
	files[filepath.Join(".git", "HEAD")] = "ref: refs/heads/main\n"
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return root
}

func serverEntry(t *testing.T, path, key string) (any, string) {
	t.Helper()

	var config map[string]map[string]map[string]any
	if err := json.Unmarshal([]byte(readFile(t, path)), &config); err != nil {
		t.Fatalf("invalid JSON in %s: %v", path, err)
	}
	entry := config[key]["go-boost"]
	args, _ := json.Marshal(entry["args"])
	return entry["command"], string(args)
}

func TestMonorepoRootStartsServerInsideModule(t *testing.T) {
	root := newRepository(t, map[string]string{
		filepath.Join("backend", "go.mod"): toolDirectiveGoMod,
	})

	if _, err := GenerateProjectArtifacts(filepath.Join(root, "backend"), "/usr/local/bin/go-boost"); err != nil {
		t.Fatalf("GenerateProjectArtifacts failed: %v", err)
	}

	rootConfigs := map[string]string{
		".mcp.json":                               "mcpServers",
		filepath.Join(".cursor", "mcp.json"):      "mcpServers",
		filepath.Join(".vscode", "mcp.json"):      "servers",
		filepath.Join(".gemini", "settings.json"): "mcpServers",
	}
	for name, key := range rootConfigs {
		path := filepath.Join(root, name)
		if _, err := os.Stat(path); err != nil {
			t.Errorf("expected %s at the repository root: %v", name, err)
			continue
		}
		command, args := serverEntry(t, path, key)
		if command != "go" || args != `["-C","backend","tool","go-boost","mcp"]` {
			t.Errorf("%s: got %v %s, want go [-C backend tool go-boost mcp]", name, command, args)
		}
	}

	command, args := serverEntry(t, filepath.Join(root, "backend", ".mcp.json"), "mcpServers")
	if command != "go" || args != `["tool","go-boost","mcp"]` {
		t.Errorf("module config: got %v %s, want go [tool go-boost mcp]", command, args)
	}
}

func TestMonorepoRootIsLeftAloneWithoutToolDirective(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	root := newRepository(t, map[string]string{
		filepath.Join("backend", "go.mod"): "module example.com/app\n\ngo 1.24\n",
	})

	if _, err := GenerateProjectArtifacts(filepath.Join(root, "backend"), "/usr/local/bin/go-boost"); err != nil {
		t.Fatalf("GenerateProjectArtifacts failed: %v", err)
	}

	if _, err := os.Stat(filepath.Join(root, ".mcp.json")); !os.IsNotExist(err) {
		t.Error("a root config without the tool directive would start the server outside the module")
	}
}

func TestSingleModuleRepositoryGetsOneConfig(t *testing.T) {
	root := newRepository(t, map[string]string{
		"go.mod": toolDirectiveGoMod,
	})

	if _, err := GenerateProjectArtifacts(root, "/usr/local/bin/go-boost"); err != nil {
		t.Fatalf("GenerateProjectArtifacts failed: %v", err)
	}

	command, args := serverEntry(t, filepath.Join(root, ".mcp.json"), "mcpServers")
	if command != "go" || args != `["tool","go-boost","mcp"]` {
		t.Errorf("got %v %s, want go [tool go-boost mcp]", command, args)
	}
}

func TestHomeDirectoryIsNeverTreatedAsRepositoryRoot(t *testing.T) {
	root := newRepository(t, map[string]string{
		filepath.Join("project", "go.mod"): toolDirectiveGoMod,
	})
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)

	if _, err := GenerateProjectArtifacts(filepath.Join(root, "project"), "/usr/local/bin/go-boost"); err != nil {
		t.Fatalf("GenerateProjectArtifacts failed: %v", err)
	}

	for _, name := range []string{".mcp.json", filepath.Join(".gemini", "settings.json"), filepath.Join(".cursor", "mcp.json")} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Errorf("go-boost must never write %s into the home directory", name)
		}
	}
}

func TestRepositoryRootWithItsOwnModuleIsLeftAlone(t *testing.T) {
	root := newRepository(t, map[string]string{
		"go.mod":                           toolDirectiveGoMod,
		filepath.Join("backend", "go.mod"): toolDirectiveGoMod,
	})

	if _, err := GenerateProjectArtifacts(root, "/usr/local/bin/go-boost"); err != nil {
		t.Fatalf("GenerateProjectArtifacts failed: %v", err)
	}
	res, err := GenerateProjectArtifacts(filepath.Join(root, "backend"), "/usr/local/bin/go-boost")
	if err != nil {
		t.Fatalf("GenerateProjectArtifacts failed: %v", err)
	}

	command, args := serverEntry(t, filepath.Join(root, ".mcp.json"), "mcpServers")
	if command != "go" || args != `["tool","go-boost","mcp"]` {
		t.Errorf("the root module's own config was overwritten: %v %s", command, args)
	}
	if res.RepositoryRootConfigured {
		t.Error("a repository root that is itself a Go module must not be reconfigured for a nested module")
	}
}

func TestSecondModuleDoesNotTakeOverTheRepositoryRoot(t *testing.T) {
	root := newRepository(t, map[string]string{
		filepath.Join("backend", "go.mod"): toolDirectiveGoMod,
		filepath.Join("worker", "go.mod"):  toolDirectiveGoMod,
	})

	for _, module := range []string{"backend", "worker"} {
		if _, err := GenerateProjectArtifacts(filepath.Join(root, module), "/usr/local/bin/go-boost"); err != nil {
			t.Fatalf("GenerateProjectArtifacts in %s failed: %v", module, err)
		}
	}

	command, args := serverEntry(t, filepath.Join(root, ".mcp.json"), "mcpServers")
	if command != "go" || args != `["-C","backend","tool","go-boost","mcp"]` {
		t.Errorf("a second module silently took over the root config: %v %s", command, args)
	}
}

func TestManagedBlockKeepsTextAfterAnOrphanBeginMarker(t *testing.T) {
	dir, _ := initProject(t, map[string]string{
		"AGENTS.md": "# Team rules\n\n" + guidelineBeginMarker + "\nNEVER push on Friday\n",
	})

	for i := 0; i < 2; i++ {
		if _, err := GenerateProjectArtifacts(dir, "/usr/local/bin/go-boost"); err != nil {
			t.Fatalf("GenerateProjectArtifacts failed: %v", err)
		}
	}

	if agents := readFile(t, filepath.Join(dir, "AGENTS.md")); !strings.Contains(agents, "NEVER push on Friday") {
		t.Errorf("text written by the user after an unmatched marker was deleted:\n%s", agents)
	}
}

func TestManagedBlockDoesNotMultiplyAfterAStrayEndMarker(t *testing.T) {
	dir, _ := initProject(t, map[string]string{
		"AGENTS.md": "# Notes\n\n" + guidelineEndMarker + "\n",
	})

	for i := 0; i < 2; i++ {
		if _, err := GenerateProjectArtifacts(dir, "/usr/local/bin/go-boost"); err != nil {
			t.Fatalf("GenerateProjectArtifacts failed: %v", err)
		}
	}

	if got := strings.Count(readFile(t, filepath.Join(dir, "AGENTS.md")), guidelineBeginMarker); got != 1 {
		t.Errorf("expected one generated block after repeated runs, got %d", got)
	}
}

func TestMakefileUsesGoToolWhenInstalledAsTool(t *testing.T) {
	dir, _ := initProject(t, map[string]string{"go.mod": toolDirectiveGoMod})

	makefile := readFile(t, filepath.Join(dir, "Makefile"))
	if !strings.Contains(makefile, "@go tool go-boost check") || strings.Contains(makefile, "\t@go-boost ") {
		t.Errorf("a project with the tool directive needs a Makefile that runs go tool go-boost:\n%s", makefile)
	}
}

func TestMCPConfigFallsBackToAbsolutePathWhenNotInstalled(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	dir, res := initProject(t, map[string]string{})

	if res.PortableConfig {
		t.Error("without the tool directive or a binary on PATH the config cannot be portable")
	}
	if !strings.Contains(readFile(t, filepath.Join(dir, ".mcp.json")), "/usr/local/bin/go-boost") {
		t.Error("expected the absolute path fallback")
	}
}

func TestGuidelinesDescribeTheProjectsRealLayout(t *testing.T) {
	stack := &detector.ProjectStack{
		ModuleName: "example.com/app",
		GoVersion:  "1.24",
		Layout: &detector.ProjectLayout{
			Style:        "layered",
			MainPackages: []string{"./cmd/api", "./cmd/worker"},
			Layers: map[string][]string{
				"handler":    {"app/controllers"},
				"repository": {"app/storage"},
			},
			Migrations: []string{"migrations"},
		},
	}
	body := GenerateAgentsMD(stack)

	for _, want := range []string{
		"## Project Layout",
		"`./cmd/api`",
		"`./cmd/worker`",
		"`app/controllers`",
		"`app/storage`",
		"`migrations`",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("generated guidelines omit %q:\n%s", want, body)
		}
	}
}

func TestGenerateClaudeAndCursorRules(t *testing.T) {
	stack := &detector.ProjectStack{ModuleName: "example.com/app", GoVersion: "1.24", Framework: "gin", ORM: "gorm", Architecture: "clean"}
	claude := GenerateClaudeMD(stack)
	if !strings.Contains(claude, "example.com/app") {
		t.Errorf("expected Claude MD to contain module name")
	}
	cursor := GenerateCursorRules(stack)
	if !strings.Contains(cursor, "example.com/app") || !strings.Contains(cursor, "gin") {
		t.Errorf("expected Cursor rules to contain module and framework")
	}
}

func TestGeminiConfigIsGeneratedWhereGeminiReadsIt(t *testing.T) {
	dir, _ := initProject(t, map[string]string{
		"go.mod": "module example.com/app\n\ngo 1.24\n\ntool github.com/wahyunoerr/go-boost/v2/cmd/go-boost\n",
	})

	raw := readFile(t, filepath.Join(dir, ".gemini", "settings.json"))

	var config map[string]map[string]map[string]any
	if err := json.Unmarshal([]byte(raw), &config); err != nil {
		t.Fatalf("generated Gemini config is not valid JSON: %v", err)
	}

	entry, ok := config["mcpServers"]["go-boost"]
	if !ok {
		t.Fatalf("Gemini reads the mcpServers key, got: %s", raw)
	}
	if entry["command"] != "go" {
		t.Errorf("command = %v, want go", entry["command"])
	}
}

func TestGeminiConfigKeepsOtherServers(t *testing.T) {
	dir, _ := initProject(t, map[string]string{
		filepath.Join(".gemini", "settings.json"): `{"mcpServers":{"other":{"command":"other-mcp"}},"theme":"dark"}`,
	})

	var config map[string]any
	if err := json.Unmarshal([]byte(readFile(t, filepath.Join(dir, ".gemini", "settings.json"))), &config); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	if config["theme"] != "dark" {
		t.Error("an unrelated Gemini setting was lost")
	}
	servers := config["mcpServers"].(map[string]any)
	if _, ok := servers["other"]; !ok {
		t.Error("an existing MCP server entry was removed")
	}
	if _, ok := servers["go-boost"]; !ok {
		t.Error("go-boost was not added")
	}
}
