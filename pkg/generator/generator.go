package generator

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/wahyunoerr/go-boost/v2/pkg/detector"
)

type InitResult struct {
	GeneratedFiles           []string `json:"generated_files"`
	UpdatedFiles             []string `json:"updated_files"`
	SkippedFiles             []string `json:"skipped_files"`
	InstalledSkill           []string `json:"installed_skills"`
	PortableConfig           bool     `json:"portable_config"`
	RepositoryRoot           string   `json:"repository_root,omitempty"`
	RepositoryRootConfigured bool     `json:"repository_root_configured"`
	RepositoryRootInUse      bool     `json:"repository_root_in_use"`
}

const serverKey = "go-boost"

func GenerateProjectArtifacts(rootDir string, binaryPath string) (*InitResult, error) {
	d := detector.NewDetector(rootDir)
	stack, err := d.Detect()
	if err != nil {
		return nil, fmt.Errorf("failed to detect project stack: %w", err)
	}

	result := &InitResult{
		GeneratedFiles: make([]string, 0),
		UpdatedFiles:   make([]string, 0),
		SkippedFiles:   make([]string, 0),
		InstalledSkill: make([]string, 0),
	}

	invocation := ResolveMCPInvocation(rootDir, binaryPath)
	result.PortableConfig = invocation.Portable

	if err := writeMCPConfigs(rootDir, invocation, result); err != nil {
		return nil, err
	}

	if repositoryRoot, moduleRel := enclosingRepository(rootDir); repositoryRoot != "" {
		result.RepositoryRoot = repositoryRoot
		if rootInvocation, ok := invocation.fromRepositoryRoot(moduleRel); ok {
			if repositoryRootServesAnotherModule(repositoryRoot, rootInvocation) {
				result.RepositoryRootInUse = true
			} else {
				if err := writeMCPConfigs(repositoryRoot, rootInvocation, result); err != nil {
					return nil, err
				}
				result.RepositoryRootConfigured = true
			}
		}
	}

	if err := writeManagedBlock(filepath.Join(rootDir, "AGENTS.md"), GenerateAgentsMD(stack), guidelineBeginMarker, guidelineEndMarker, result); err != nil {
		return nil, err
	}
	if err := writeManagedBlock(filepath.Join(rootDir, "CLAUDE.md"), GenerateClaudeMD(stack), guidelineBeginMarker, guidelineEndMarker, result); err != nil {
		return nil, err
	}
	if err := writeManagedBlock(filepath.Join(rootDir, ".cursorrules"), GenerateCursorRules(stack), rulesBeginMarker, rulesEndMarker, result); err != nil {
		return nil, err
	}

	if err := installSkills(rootDir, stack, result); err != nil {
		return nil, err
	}

	if err := ensureGitignored(rootDir, ".go-boost/", result); err != nil {
		return nil, err
	}

	makefilePath := filepath.Join(rootDir, "Makefile")
	if _, err := os.Stat(makefilePath); os.IsNotExist(err) {
		if err := writeFileIfChanged(makefilePath, generateMakefile(detectMainPackage(rootDir), invocation.makefileCommand()), result); err != nil {
			return nil, err
		}
	} else {
		result.SkippedFiles = append(result.SkippedFiles, relative(rootDir, makefilePath))
	}

	return result, nil
}

func detectMainPackage(rootDir string) string {
	cmdDir := filepath.Join(rootDir, "cmd")
	if entries, err := os.ReadDir(cmdDir); err == nil {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			if e.IsDir() {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		if len(names) > 0 {
			return "./cmd/" + names[0]
		}
	}
	return "."
}

func writeManagedBlock(path, content, beginMarker, endMarker string, result *InitResult) error {
	existing, err := os.ReadFile(path)
	if err != nil {
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			return err
		}
		record(result, path, false)
		return nil
	}

	current := string(existing)

	var merged string
	if start, end, found := managedBlockBounds(current, beginMarker, endMarker); found {
		merged = current[:start] + strings.TrimSuffix(content, "\n") + current[end:]
	} else {
		merged = strings.TrimRight(current, "\n") + "\n\n" + content
	}

	if merged == current {
		return nil
	}
	if err := os.WriteFile(path, []byte(merged), 0644); err != nil {
		return err
	}
	record(result, path, true)
	return nil
}

func managedBlockBounds(current, beginMarker, endMarker string) (int, int, bool) {
	start := strings.LastIndex(current, beginMarker)
	for start >= 0 {
		if offset := strings.Index(current[start:], endMarker); offset >= 0 {
			return start, start + offset + len(endMarker), true
		}
		start = strings.LastIndex(current[:start], beginMarker)
	}
	return 0, 0, false
}

func relative(rootDir, path string) string {
	if rel, err := filepath.Rel(rootDir, path); err == nil {
		return rel
	}
	return path
}

type mcpConfigTarget struct {
	path string
	key  string
}

func mcpConfigTargets(dir string) []mcpConfigTarget {
	return []mcpConfigTarget{
		{filepath.Join(dir, ".mcp.json"), "mcpServers"},
		{filepath.Join(dir, ".cursor", "mcp.json"), "mcpServers"},
		{filepath.Join(dir, ".vscode", "mcp.json"), "servers"},
		{filepath.Join(dir, ".gemini", "settings.json"), "mcpServers"},
	}
}

func writeMCPConfigs(dir string, invocation MCPInvocation, result *InitResult) error {
	for _, target := range mcpConfigTargets(dir) {
		if err := mergeMCPConfig(target.path, target.key, invocation, result); err != nil {
			return err
		}
	}
	return nil
}

func repositoryRootServesAnotherModule(root string, invocation MCPInvocation) bool {
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
		return true
	}
	want, err := json.Marshal(invocation.entry())
	if err != nil {
		return true
	}
	for _, target := range mcpConfigTargets(root) {
		data, err := os.ReadFile(target.path)
		if err != nil {
			continue
		}
		config := map[string]any{}
		if err := json.Unmarshal(data, &config); err != nil {
			continue
		}
		servers, _ := config[target.key].(map[string]any)
		existing, found := servers[serverKey]
		if !found {
			continue
		}
		got, err := json.Marshal(existing)
		if err != nil || string(got) != string(want) {
			return true
		}
	}
	return false
}

func enclosingRepository(moduleDir string) (root string, moduleRel string) {
	start, err := filepath.Abs(moduleDir)
	if err != nil {
		return "", ""
	}
	home, _ := os.UserHomeDir()

	dir := start
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			if dir == start || (home != "" && dir == filepath.Clean(home)) {
				return "", ""
			}
			rel, err := filepath.Rel(dir, start)
			if err != nil {
				return "", ""
			}
			return dir, filepath.ToSlash(rel)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", ""
		}
		dir = parent
	}
}

func mergeMCPConfig(path, key string, invocation MCPInvocation, result *InitResult) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}

	config := map[string]any{}
	existing, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(existing, &config); err != nil {
			result.SkippedFiles = append(result.SkippedFiles, path+" (not valid JSON; left untouched)")
			return nil
		}
	}

	servers, _ := config[key].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
	}
	servers[serverKey] = invocation.entry()
	config[key] = servers

	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	if string(existing) == string(data) {
		return nil
	}

	if err := os.WriteFile(path, data, 0644); err != nil {
		return err
	}
	record(result, path, len(existing) > 0)
	return nil
}

func installSkills(rootDir string, stack *detector.ProjectStack, result *InitResult) error {
	skills := map[string]string{}
	references := map[string]map[string]string{}
	order := []string{}

	for _, skill := range SkillsFor(stack) {
		skills[skill.Name] = skill.Render()
		references[skill.Name] = skill.References
		order = append(order, skill.Name)
	}

	custom, err := loadCustomSkills(rootDir)
	if err != nil {
		return err
	}
	for name, body := range custom {
		if _, exists := skills[name]; !exists {
			order = append(order, name)
		}
		skills[name] = body
		delete(references, name)
	}
	sort.Strings(order)

	for _, name := range order {
		skillDir := filepath.Join(rootDir, ".claude", "skills", name)
		if err := writeFileIfChanged(filepath.Join(skillDir, "SKILL.md"), skills[name], result); err != nil {
			return err
		}

		files := make([]string, 0, len(references[name]))
		for file := range references[name] {
			files = append(files, file)
		}
		sort.Strings(files)
		for _, file := range files {
			if err := writeFileIfChanged(filepath.Join(skillDir, "reference", file), references[name][file], result); err != nil {
				return err
			}
		}

		result.InstalledSkill = append(result.InstalledSkill, name)
	}

	return nil
}

func loadCustomSkills(rootDir string) (map[string]string, error) {
	skillsDir := filepath.Join(rootDir, ".ai", "skills")
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return nil, nil
	}

	custom := map[string]string{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		body, err := os.ReadFile(filepath.Join(skillsDir, entry.Name(), "SKILL.md"))
		if err != nil {
			continue
		}
		custom[entry.Name()] = string(body)
	}

	return custom, nil
}

func writeFileIfChanged(filePath string, content string, result *InitResult) error {
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	existing, err := os.ReadFile(filePath)
	if err == nil && string(existing) == content {
		return nil
	}

	if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
		return err
	}

	record(result, filePath, err == nil)
	return nil
}

func record(result *InitResult, path string, updated bool) {
	if updated {
		result.UpdatedFiles = append(result.UpdatedFiles, path)
		return
	}
	result.GeneratedFiles = append(result.GeneratedFiles, path)
}

func ensureGitignored(rootDir, pattern string, result *InitResult) error {
	gitignorePath := filepath.Join(rootDir, ".gitignore")

	existing, err := os.ReadFile(gitignorePath)
	if err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		return nil
	}

	for _, line := range strings.Split(string(existing), "\n") {
		if strings.TrimSpace(line) == strings.TrimSuffix(pattern, "/") || strings.TrimSpace(line) == pattern {
			return nil
		}
	}

	content := strings.TrimRight(string(existing), "\n") + "\n\n" + pattern + "\n"
	if err := os.WriteFile(gitignorePath, []byte(content), 0644); err != nil {
		return err
	}

	result.UpdatedFiles = append(result.UpdatedFiles, gitignorePath)
	return nil
}
