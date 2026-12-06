package ai

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"antennae.space/ide/plugins/ai/engine"
	"antennae.space/ide/plugins/ai/llm"
	"antennae.space/ide/pod/assistant"
	"antennae.space/ide/pod/plugins"
	"antennae.space/ide/pod/runtime"
)

type catalogPod struct {
	*fakePod
	disabled string
}

func (p catalogPod) CapabilityOn(_ *runtime.Runtime, name string) bool { return name != p.disabled }

func (p catalogPod) AssistantTools(*runtime.Runtime) []plugins.AssistantToolDescriptor {
	d, _ := p.AssistantTool("fixture_greet")
	d.Def = assistant.Func("fixture_greet", "Greets the caller.", map[string]any{"name": map[string]any{"type": "string"}})
	return []plugins.AssistantToolDescriptor{d}
}

func TestLegacyToolCatalog(t *testing.T) {
	dir := t.TempDir()
	s, _ := newTestA(t, dir)
	rt := testRuntime(t, dir)
	pod := &catalogPod{fakePod: s.pod.(*fakePod)}
	s.pod = pod
	pod.tools = map[string]bool{"fixture_greet": true}
	linked := &engine.TicketLink{ID: 1, Role: "development"}
	mcp := &engine.Delegation{}
	supervisor := &engine.Delegation{SupervisorExecution: true}
	cases := []struct {
		name   string
		chat   engine.Chat
		effort bool
	}{
		{name: "build", chat: engine.Chat{Mode: engine.Build}},
		{name: "plan", chat: engine.Chat{Mode: engine.Plan}, effort: true},
		{name: "ticket-plan", chat: engine.Chat{Mode: engine.Plan, Ticket: &engine.TicketLink{ID: 1, Role: "plan"}}},
		{name: "briefing", chat: engine.Chat{Mode: engine.Briefing}},
		{name: "orchestrator", chat: engine.Chat{Mode: engine.Orchestrator}},
		{name: "development", chat: engine.Chat{Mode: engine.Build, Ticket: linked}},
		{name: "child", chat: engine.Chat{Mode: engine.Build, Parent: "parent"}},
		{name: "child-spawn", chat: engine.Chat{Mode: engine.Build, Parent: "parent", Agent: &engine.SubAgent{Orchestrated: true, Depth: 1}}},
		{name: "adopted", chat: engine.Chat{Mode: engine.Build, Agent: &engine.SubAgent{Adopted: true}}},
		{name: "analysis", chat: engine.Chat{Mode: engine.Build, MCPProject: "p", Delegation: mcp}, effort: true},
		{name: "mcp-development", chat: engine.Chat{Mode: engine.Build, Ticket: linked, MCPProject: "p", MCPDevelopment: true, Delegation: mcp}},
		{name: "mcp-dialog", chat: engine.Chat{Mode: engine.Build, MCPProject: "p"}},
		{name: "supervisor-plan", chat: engine.Chat{Mode: engine.Plan, MCPProject: "p", Delegation: supervisor}},
		{name: "supervisor-build", chat: engine.Chat{Mode: engine.Build, MCPProject: "p", Delegation: supervisor}},
		{name: "supervisor-orchestrator", chat: engine.Chat{Mode: engine.Orchestrator, MCPProject: "p", Delegation: supervisor}},
		{name: "text-only", chat: engine.Chat{Mode: engine.Build, MCPProject: "p", MCPTextOnly: true}},
	}
	// Hash the complete wire catalogs from before the registry, including order.
	data, err := os.ReadFile("testdata/legacy-tool-catalog.sha256")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		key, hash, _ := strings.Cut(line, " ")
		want[key] = hash
	}
	for _, configured := range []bool{false, true} {
		if configured {
			pod.disabled = "language"
			if err := s.LLM.SetWeb("searxng", "https://example.invalid/", ""); err != nil {
				t.Fatal(err)
			}
			if err := s.LLM.SaveServer(llm.Server{ID: "img", Kind: "openai", URL: "https://example.invalid/"}, false); err != nil {
				t.Fatal(err)
			}
			if err := s.LLM.SetImageDefault("img", "image"); err != nil {
				t.Fatal(err)
			}
		}
		for _, tc := range cases {
			t.Run(fmt.Sprintf("%s/%t", tc.name, configured), func(t *testing.T) {
				defs := s.legacyToolCatalog(rt, &tc.chat, tc.effort, false)
				wire, err := json.Marshal(defs)
				if err != nil {
					t.Fatal(err)
				}
				hash := fmt.Sprintf("%x", sha256.Sum256(wire))
				if got := strings.TrimPrefix(t.Name(), "TestLegacyToolCatalog/"); hash != want[got] {
					t.Fatalf("catalog fixture %s: got %s, want %s\n%s", got, hash, want[got], wire)
				}
			})
		}
	}
}
