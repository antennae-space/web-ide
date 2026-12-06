package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"antennae.space/ide/plugins/ai/engine"
	"antennae.space/ide/plugins/ai/llm"
	"antennae.space/ide/pod/assistant"
)

func TestHarnessCatalogAndPermissions(t *testing.T) {
	dir := t.TempDir()
	s, project := newTestA(t, dir)
	cc, err := s.chatLocOf(project)
	if err != nil {
		t.Fatal(err)
	}
	rt := testRuntime(t, dir)
	pod := &catalogPod{fakePod: s.pod.(*fakePod), disabled: "terminal"}
	pod.tools = map[string]bool{"fixture_greet": true}
	s.pod = pod
	p := &llm.HarnessProfile{
		EnabledTools: []string{"plugin:fixture:fixture_greet", "native:bash", "native:read_file", "native:list_dir", "native:run_command"},
		Overrides:    map[string]llm.ToolOverride{"native:read_file": {Description: "Read the synthetic fixture."}},
	}
	c := &engine.Chat{ID: "profile-fixture", Mode: engine.Build}
	defs, offered := s.profileCatalog(rt, c, true, false, p)
	var names []string
	for _, raw := range defs {
		var def struct {
			Function struct{ Name, Description string }
		}
		if err := json.Unmarshal(raw, &def); err != nil {
			t.Fatal(err)
		}
		names = append(names, def.Function.Name)
		if def.Function.Name == "read_file" {
			var canonical, adjusted struct {
				Function struct{ Parameters json.RawMessage }
			}
			_ = json.Unmarshal(assistantTools.native["read_file"].def.JSON, &canonical)
			_ = json.Unmarshal(raw, &adjusted)
			if def.Function.Description != "Read the synthetic fixture." || !bytes.Equal(canonical.Function.Parameters, adjusted.Function.Parameters) {
				t.Fatalf("invalid model-facing definition: %s", raw)
			}
		}
	}
	if !reflect.DeepEqual(names, []string{"list_dir", "read_file", "bash", "fixture_greet"}) {
		t.Fatalf("catalog order and permission filter: %v", names)
	}
	c.Running = &engine.Running{ProfileTools: offered}
	r := &assistantRun{id: c.ID, loc: cc.loc, root: project, project: project, lang: "en", ctx: context.Background(), state: "running", chat: c}
	call := func(name, args string) *engine.Message {
		t.Helper()
		var tc engine.ToolCall
		tc.ID = name
		tc.Function.Name, tc.Function.Arguments = name, args
		s.runCalls(r, &runtimeRef{rt: rt}, []engine.ToolCall{tc}, c.Mode)
		return c.Messages[len(c.Messages)-1]
	}
	if res := call("ask_user", `{"questions":[{"question":"Fixture?"}]}`); res.Status != "denied" || res.AskState != "" {
		t.Fatalf("an unoffered turn tool ran: %+v", res)
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("SYNTHETIC=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	seen, stop := answerApprovals(r, false)
	defer stop()
	if res := call("read_file", `{"path":".env"}`); res.Status != "denied" || strings.Contains(assistant.ContentText(res.Content), "SYNTHETIC") {
		t.Fatalf("profile bypassed secret approval: %+v", res)
	}
	if res := call("bash", `{"command":"python3 -c 'print(42)'"}`); res.Status != "denied" {
		t.Fatalf("profile bypassed command approval: %+v", res)
	}
	if len(*seen) != 2 || (*seen)[0].Kind != "tool" || (*seen)[1].Kind != "command" {
		t.Fatalf("approval kinds: %+v", *seen)
	}
	c.MCPProject, c.Delegation = project, &engine.Delegation{}
	_, scoped := s.profileCatalog(rt, c, true, false, p)
	if len(scoped) != 2 || scoped["read_file"] == "" || scoped["list_dir"] == "" {
		t.Fatalf("MCP analysis catalog: %v", scoped)
	}
	if s.profileCallAllowed(rt, c, offered, "fixture_greet") || s.profileCallAllowed(rt, c, offered, "bash") {
		t.Fatal("a previous offer widened the current MCP scope")
	}
	c.MCPTextOnly = true
	if defs, offered := s.profileCatalog(rt, c, true, false, p); len(defs) != 0 || len(offered) != 0 {
		t.Fatalf("text-only profile offered tools: %v", offered)
	}
}

func TestHarnessEmptyOfferPersists(t *testing.T) {
	var saved engine.Running
	wire, err := json.Marshal(engine.Running{ProfileTools: map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(wire, &saved); err != nil || saved.ProfileTools == nil {
		t.Fatalf("an empty offer became Legacy after reload: %s, %v", wire, err)
	}
}
