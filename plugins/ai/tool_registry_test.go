package ai

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"antennae.space/ide/plugins/ai/engine"
	"antennae.space/ide/plugins/ai/llm"
	"antennae.space/ide/pod/assistant"
	"antennae.space/ide/pod/plugins"
	"antennae.space/ide/pod/projects"
	"antennae.space/ide/pod/runtime"
	"antennae.space/ide/pod/sshx"
)

func TestToolRegistryResolution(t *testing.T) {
	read := assistantTools.native["read_file"]
	read.aliases = []string{"fixture_read"}
	kanban := assistantTools.native["kanban_get"]
	ask := assistantTools.native["ask_user"]
	reg, err := newToolRegistry([]toolEntry{read, kanban, ask})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		alias string
		entry toolEntry
	}{
		{name: "native name", alias: "kanban_get", entry: read},
		{name: "invalid name", alias: "invalid name", entry: read},
		{name: "turn transition", alias: "fixture_ask", entry: ask},
		{name: "existing alias", alias: "fixture_read", entry: kanban},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entry := tc.entry
			entry.aliases = append(entry.aliases, tc.alias)
			entries := []toolEntry{read, kanban, ask}
			for i := range entries {
				if entries[i].id == entry.id {
					entries[i] = entry
				}
			}
			if _, err := newToolRegistry(entries); err == nil {
				t.Fatal("accepted ambiguous or invalid alias")
			}
		})
	}
	if _, err := newToolRegistry([]toolEntry{read, read}); err == nil {
		t.Fatal("accepted duplicate native identity")
	}
	invalid := assistant.Func("fixture_invalid", "Invalid schema.", nil, "missing")
	if err := validateToolDef(invalid); err == nil {
		t.Fatal("accepted a schema with an undeclared required argument")
	}
	invalid = assistant.Func("fixture_invalid", "Invalid property.", map[string]any{"path": "string"})
	if err := validateToolDef(invalid); err == nil {
		t.Fatal("accepted a property without a schema")
	}
	pod := &fakePod{tools: map[string]bool{"read_file": false, "kanban_get": false, "ask_user": false}}
	for name, want := range map[string]toolID{
		"read_file":  {owner: "fixture", name: "read_file"},
		"kanban_get": kanban.id,
		"ask_user":   ask.id,
	} {
		entry, err := reg.resolve(name, pod.AssistantTool)
		if err != nil || entry.id != want {
			t.Fatalf("%s resolved to %v, %v, want %v", name, entry.id, err, want)
		}
	}
	if entry, err := reg.resolve("fixture_read", nil); err != nil || entry.id != read.id {
		t.Fatalf("alias resolved to %v, %v", entry.id, err)
	}
	if _, err := reg.resolve("fixture_read", pod.AssistantTool); err == nil {
		t.Fatal("alias selected the native implementation under a plugin collision")
	}
}

func TestToolSourceIdentity(t *testing.T) {
	native := toolID{name: "read_file"}.stable()
	plugin := toolID{owner: "fixture", name: "fixture_greet"}.stable()
	if native != "native:read_file" || plugin != "plugin:fixture:fixture_greet" {
		t.Fatalf("native and plugin ids changed: %q, %q", native, plugin)
	}
	if got := (toolID{owner: "mcp:playwright", name: "browser_navigate"}).stable(); got != "mcp:playwright:browser_navigate" {
		t.Fatalf("source id: %q", got)
	}
	for _, id := range []string{"native:read_file", "plugin:fixture:fixture_greet", "mcp:playwright:browser_navigate"} {
		if !llm.ValidHarnessToolID(id) {
			t.Fatalf("harness tool ID %q refused", id)
		}
	}
	for _, id := range []string{"mcp::browser_navigate", "mcp:Playwright:browser_navigate", "mcp:playwright:Browser_Navigate", "mcp:playwright:"} {
		if llm.ValidHarnessToolID(id) {
			t.Fatalf("harness tool ID %q accepted", id)
		}
	}
}

func TestDispatchCanonicalArguments(t *testing.T) {
	dir := t.TempDir()
	s, project := newTestA(t, dir)
	cc, err := s.chatLocOf(project)
	if err != nil {
		t.Fatal(err)
	}
	rt, err := runtime.Open(projects.Project{Type: "local", Path: dir}, sshx.Creds{}, runtime.Deps{}, func(string, any, string) {})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	ref := &runtimeRef{rt: rt}
	r := &assistantRun{id: "canonical", loc: cc.loc, root: project, project: project, ctx: context.Background(),
		state: "running", chat: &engine.Chat{ID: "canonical", Mode: engine.Build, MCPDevelopment: true}}

	read := assistantTools.native["read_file"]
	read.adapt = func(a assistant.Args) (assistant.Args, error) {
		return assistant.Args{"path": a["file"]}, nil
	}
	call := engine.ToolCall{ID: "original-id"}
	call.Function.Name, call.Function.Arguments = "fixture_read", `{"file":"../outside.txt"}`
	canonical, args, err := read.prepareToolCall(call)
	if err != nil || canonical.ID != call.ID || canonical.Function.Name != "read_file" ||
		canonical.Function.Arguments != `{"path":"../outside.txt"}` || args.Str("path") != "../outside.txt" {
		t.Fatalf("canonical call: %+v, %v, %v", canonical, args, err)
	}
	if res := s.dispatchTool(r, ref, read, call, engine.Build); res.Status != "error" || !strings.Contains(res.Content, "outside the ticket worktree") {
		t.Fatalf("workspace check did not use the adapted path: %+v", res)
	}

	if err := os.WriteFile(filepath.Join(dir, "inside.txt"), []byte("fixture content\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	call.Function.Arguments = `{"file":"inside.txt"}`
	if res := s.dispatchTool(r, ref, read, call, engine.Build); res.Status != "ok" || !strings.Contains(res.Content, "fixture content") {
		t.Fatalf("read did not use the adapted path: %+v", res)
	}

	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("protected fixture\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	seen, stop := answerApprovals(r, false)
	defer stop()
	call.Function.Arguments = `{"file":".env"}`
	res := s.dispatchTool(r, ref, read, call, engine.Build)
	if res.Status != "denied" || len(*seen) != 1 || (*seen)[0].Kind != "tool" ||
		(*seen)[0].Tool != "read_file" || (*seen)[0].Path != ".env" ||
		(*seen)[0].Call.ID != call.ID || (*seen)[0].Call.Function.Arguments != `{"path":".env"}` {
		t.Fatalf("secret check did not use the canonical call: %+v, %+v", res, *seen)
	}

	r.chat.MCPDevelopment = false
	d := plugins.AssistantToolDescriptor{
		Owner: "fixture", Def: assistant.Func("fixture_tool", "A fixture tool.", nil),
		Run: func(_ context.Context, _ *runtime.Runtime, args json.RawMessage, _ string, _ assistant.Options) (assistant.ToolResult, error) {
			return assistant.OKPlain(string(args), "ran"), nil
		},
	}
	entry, err := pluginToolEntry(d.Def.Name, d)
	if err != nil {
		t.Fatal(err)
	}
	call.Function.Name = d.Def.Name
	for input, want := range map[string]string{
		"":                             "{}",
		"null":                         "null",
		`{ "extra": 1, "line": "42" }`: `{ "extra": 1, "line": "42" }`,
	} {
		call.Function.Arguments = input
		res := s.dispatchTool(r, ref, entry, call, engine.Build)
		if res.Status != "ok" || res.Content != want {
			t.Fatalf("payload %q became %+v", input, res)
		}
	}
	call.Function.Arguments = `["not","an","object"]`
	if res := s.dispatchTool(r, ref, entry, call, engine.Build); res.Failure != "usage" {
		t.Fatalf("invalid arguments: %+v", res)
	}
}
