package server

import (
	"strings"
	"testing"

	"antennae.space/ide/pod/plugins"
	"antennae.space/ide/pod/projects"
)

func TestMCPPrepareWorktreeGrants(t *testing.T) {
	const tool = "kanban_prepare_worktree"
	s, ts := newServer(t)
	parent, err := s.Projects.Create(projects.Project{Type: "local", Path: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	child, err := s.Projects.PutChild(parent.Project, 42, "fixture", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.Projects.Create(projects.Project{Type: "local", Path: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	grants := make(map[string]mcpGrant)
	client := func(name, profile string, scope map[string]bool) *mcpClient {
		token := "fixture-worktree-" + name + "-0123456789abcdef"
		grants[name] = mcpGrant{TokenSHA256: mcpDigest(token), Profile: profile, Projects: scope}
		return &mcpClient{t: t, url: ts.URL, token: token}
	}
	family := client("family", mcpSupervisor, map[string]bool{parent.ID: true})
	exact := client("exact", mcpSupervisor, map[string]bool{child.ID: false})
	mixed := client("mixed", mcpSupervisor, map[string]bool{other.ID: true, parent.ID: false})
	developer := client("developer", mcpDeveloper, map[string]bool{parent.ID: true})
	if err := s.Store.WriteJSON(mcpClients, grants); err != nil {
		t.Fatal(err)
	}
	listed := func(m *mcpClient) bool {
		for _, t := range m.rpc("tools/list", nil)["tools"].([]any) {
			if t.(map[string]any)["name"] == tool {
				return true
			}
		}
		return false
	}
	denied := func(m *mcpClient, cwd, reason string) {
		t.Helper()
		if got, failed := m.tool(tool, map[string]any{"cwd": cwd, "id": 42}); !failed || !strings.Contains(got, reason) {
			t.Fatalf("want %q, got %q", reason, got)
		}
	}
	external := plugins.External{
		Manifest: plugins.Manifest{ID: "kanban", Name: "Kanban", Backend: "bin/kanban"},
		URL:      "https://github.com/antennae-space/plugin-kanban",
	}
	for _, official := range []bool{false, true} {
		external.Official = official
		if err := s.Plugins.SetExternal(external); err != nil {
			t.Fatal(err)
		}
		if listed(family) {
			t.Fatal("a version without the tool must not advertise it")
		}
		external.Manifest.Contributes.MCPTools = []string{tool}
		if err := s.Plugins.SetExternal(external); err != nil {
			t.Fatal(err)
		}
		if listed(family) != official || listed(exact) || listed(developer) {
			t.Fatal("worktree preparation must be exposed by the official Kanban to Supervisors with worktree grants")
		}
		if !official {
			denied(family, parent.Path, "unavailable")
		}
		external.Manifest.Contributes.MCPTools = nil
	}
	denied(exact, child.Path, "unavailable")
	denied(mixed, parent.Path, "requires a grant on the main project and its worktrees")
	denied(developer, parent.Path, "unavailable")
	denied(family, other.Path, "not granted")
	denied(family, ".", "must be an absolute path")
}
