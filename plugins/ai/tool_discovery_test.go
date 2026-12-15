package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"antennae.space/ide/plugins/ai/engine"
	"antennae.space/ide/plugins/ai/llm"
	"antennae.space/ide/pod/assistant"
	"antennae.space/ide/pod/plugins"
	"antennae.space/ide/pod/runtime"
)

type discoveryPod struct {
	*fakePod
	tools   []plugins.AssistantToolDescriptor
	disable string
}

func (p *discoveryPod) AssistantTools(*runtime.Runtime) []plugins.AssistantToolDescriptor {
	var out []plugins.AssistantToolDescriptor
	for _, d := range p.tools {
		if d.Def.Name != p.disable {
			out = append(out, d)
		}
	}
	return out
}

func (p *discoveryPod) AssistantTool(name string) (plugins.AssistantToolDescriptor, bool) {
	for _, d := range p.tools {
		if d.Def.Name == name {
			return d, true
		}
	}
	return plugins.AssistantToolDescriptor{}, false
}

func TestToolDiscoveryVisibility(t *testing.T) {
	s, project := newTestA(t, t.TempDir())
	cc, err := s.chatLocOf(project)
	if err != nil {
		t.Fatal(err)
	}
	fixture := func(def assistant.Def) plugins.AssistantToolDescriptor {
		return plugins.AssistantToolDescriptor{Owner: "fixture", Def: def,
			Run: func(context.Context, *runtime.Runtime, json.RawMessage, string, assistant.Options) (assistant.ToolResult, error) {
				t.Errorf("discovery ran %s", def.Name)
				return assistant.ToolResult{}, nil
			}}
	}
	pod := &discoveryPod{fakePod: s.pod.(*fakePod), tools: []plugins.AssistantToolDescriptor{
		fixture(assistant.Func("fixture_zeta", "Original description", map[string]any{
			"value":  map[string]string{"type": "string"},
			"filter": map[string]any{"type": "object", "properties": map[string]any{"nested_marker": true}},
		}, "value")),
		fixture(assistant.Func("fixture_alpha", "Second visible description", nil)),
		fixture(assistant.Func("fixture_hidden", "Hidden description marker", map[string]any{"hidden_field_marker": true})),
	}}
	s.pod = pod
	c := &engine.Chat{ID: "discovery-fixture", Mode: engine.Build, Harness: "custom"}
	r := &assistantRun{id: c.ID, loc: cc.loc, root: project, project: project, lang: "en", ctx: context.Background(), state: "running", chat: c}
	ref := &runtimeRef{rt: &runtime.Runtime{}}
	p := llm.HarnessProfile{Version: 1, EnabledTools: []string{"plugin:fixture:fixture_alpha", "plugin:fixture:fixture_zeta"},
		Overrides: map[string]llm.ToolOverride{"plugin:fixture:fixture_zeta": {Description: "Updated visible description"}}}
	save := func() {
		t.Helper()
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.LLM.SaveHarness("custom", raw); err != nil {
			t.Fatal(err)
		}
	}
	baseline, off := s.profileCatalog(ref.rt, c, false, false, &p)
	if off[searchToolsName] != "" || off[describeToolName] != "" {
		t.Fatalf("discovery offered by default: %v", off)
	}
	p.Experimental = &llm.HarnessExperimental{ToolDiscovery: true}
	save()
	defs, offered := s.profileCatalog(ref.rt, c, false, false, &p)
	wire, _ := json.Marshal(defs)
	repeat, _ := s.profileCatalog(ref.rt, c, false, false, &p)
	repeatWire, _ := json.Marshal(repeat)
	if len(defs) != len(baseline)+2 || !slices.EqualFunc(baseline, defs[:len(baseline)], func(a, b json.RawMessage) bool {
		return bytes.Equal(a, b)
	}) || !bytes.Equal(wire, repeatWire) {
		t.Fatalf("discovery changed existing definitions or catalog order: %s", wire)
	}
	baseWire, _ := json.Marshal(baseline)
	t.Logf("Synthetic serialized tool definitions: %d bytes before opt-in, %d bytes after", len(baseWire), len(wire))
	// The same saved offer is available after a pod restart.
	saved, _ := json.Marshal(engine.Running{ProfileTools: offered})
	c.Running = &engine.Running{}
	if err := json.Unmarshal(saved, c.Running); err != nil {
		t.Fatal(err)
	}
	call := func(name, args, status, want string) {
		t.Helper()
		tc := engine.ToolCall{ID: fmt.Sprint(len(c.Messages))}
		tc.Function.Name, tc.Function.Arguments = name, args
		s.runCalls(r, ref, []engine.ToolCall{tc}, c.Mode)
		msg := c.Messages[len(c.Messages)-1]
		if got := assistant.ContentText(msg.Content); msg.ToolCallID != tc.ID || msg.Status != status || got != want {
			t.Fatalf("%s %s: got %s %q, want %s %q", name, args, msg.Status, got, status, want)
		}
	}
	call(searchToolsName, `{"query":" FIXTURE "}`, "ok", `["fixture_zeta","fixture_alpha"]`)
	call(searchToolsName, `{"query":"updated VISIBLE"}`, "ok", `["fixture_zeta"]`)
	call(searchToolsName, `{"query":"Original description"}`, "ok", `[]`)
	call(searchToolsName, `{"query":"hidden"}`, "ok", `[]`)
	call(describeToolName, `{"name":"fixture_zeta","command":"fixture only"}`, "ok",
		`{"name":"fixture_zeta","description":"Updated visible description","parameters":[{"name":"filter","type":"object"},{"name":"value","type":"string","required":true}]}`)
	for _, name := range []string{"fixture_hidden", "fixture_unknown", "plugin:fixture:fixture_zeta"} {
		call(describeToolName, fmt.Sprintf(`{"name":%q}`, name), "ok", `null`)
	}
	for _, args := range []string{`{"query":42}`, fmt.Sprintf(`{"query":%q}`, strings.Repeat("q", discoveryTermSize+1)), strings.Repeat(" ", discoveryCallBytes+1)} {
		call(searchToolsName, args, "error", "Invalid tool discovery arguments.")
	}
	pod.disable = "fixture_zeta"
	call(describeToolName, `{"name":"fixture_zeta"}`, "ok", `null`)
	pod.disable = ""
	p.EnabledTools = []string{"plugin:fixture:fixture_zeta", "plugin:fixture:fixture_hidden"}
	save()
	call(searchToolsName, `{"query":"fixture"}`, "ok", `["fixture_zeta"]`)
	call(describeToolName, `{"name":"fixture_alpha"}`, "ok", `null`)
	call(describeToolName, `{"name":"fixture_hidden"}`, "ok", `null`)
	pod.tools = append(pod.tools, fixture(assistant.Func(searchToolsName, "Colliding definition", nil)))
	call(searchToolsName, `{}`, "denied", harnessToolDenied().Content)
	pod.tools = pod.tools[:len(pod.tools)-1]
	c.MCPProject = project
	if _, scoped := s.profileCatalog(ref.rt, c, false, false, &p); len(scoped) != 0 {
		t.Fatalf("discovery extended the MCP allowlist: %v", scoped)
	}
	call(searchToolsName, `{}`, "denied", "Tool unavailable in this MCP conversation.")
	c.MCPProject = ""
	disabled := false
	c.Options = &assistant.Options{Tools: &disabled}
	call(searchToolsName, `{}`, "denied", harnessToolDenied().Content)
	c.Options = nil
	p.Experimental = nil
	save()
	call(searchToolsName, `{}`, "denied", harnessToolDenied().Content)
}

func TestToolDiscoveryBounds(t *testing.T) {
	var catalog []toolEntry
	var want []string
	for i := 12; i >= 0; i-- {
		name := fmt.Sprintf("fixture_%02d", i)
		catalog = append(catalog, toolEntry{def: assistant.Func(name, "Synthetic fixture", nil)})
		want = append(want, name)
	}
	if got := searchToolMetadata(catalog, &llm.HarnessProfile{}, ""); !slices.Equal(got, want[:8]) {
		t.Fatalf("bounded search order: got %v, want %v", got, want[:8])
	}
	var longCatalog []toolEntry
	var longNames []string
	for i := range 8 {
		name := fmt.Sprintf("fixture_%d_%s", i, strings.Repeat("a", discoveryTermSize-len("fixture_0_")))
		longCatalog = append(longCatalog, toolEntry{def: assistant.Func(name, "Synthetic fixture", nil)})
		longNames = append(longNames, name)
	}
	tooLong := strings.Repeat("b", discoveryTermSize+1)
	longCatalog = append([]toolEntry{{def: assistant.Func(tooLong, "Synthetic fixture", nil)}}, longCatalog...)
	last := "fixture_end_" + strings.Repeat("a", 30)
	longCatalog = append(longCatalog, toolEntry{def: assistant.Func(last, "Synthetic fixture", nil)})
	search := searchToolMetadata(longCatalog, &llm.HarnessProfile{}, "")
	searchWire, err := json.Marshal(search)
	expected := append(longNames[:6:6], last)
	if err != nil || len(searchWire) != discoverySearchBytes || !slices.Equal(search, expected) {
		t.Fatalf("search bounds: %d bytes, got %v, want %v, error %v", len(searchWire), search, expected, err)
	}
	if repeat, _ := json.Marshal(searchToolMetadata(longCatalog, &llm.HarnessProfile{}, "")); !bytes.Equal(searchWire, repeat) {
		t.Fatal("search output changed for the same catalog")
	}
	props := map[string]any{"first": map[string]string{"type": "string"}}
	for i := range 24 {
		props[fmt.Sprintf("param_%02d_%s", i, strings.Repeat("<", 300))] = map[string]string{"type": "boolean"}
	}
	def := assistant.Func("fixture_large", "<"+strings.Repeat("界", 300)+strings.Repeat("<", 4000), props, "first")
	got := describeToolMetadata(def.Name, def.JSON)
	wire, err := json.Marshal(got)
	if err != nil || len(wire) > discoveryMaxBytes || !got.Truncated || len(got.Parameters) < 2 || len(got.Parameters) >= len(props) ||
		got.Parameters[0] != (toolParameter{Name: "first", Type: "string", Required: true}) {
		t.Fatalf("signature bounds: %d bytes, %+v, %v", len(wire), got, err)
	}
	if repeat, _ := json.Marshal(describeToolMetadata(def.Name, def.JSON)); !bytes.Equal(wire, repeat) {
		t.Fatal("describe output changed for the same catalog")
	}
	t.Logf("Synthetic large definition: %d bytes before projection, %d bytes for describe", len(def.JSON), len(wire))
}
