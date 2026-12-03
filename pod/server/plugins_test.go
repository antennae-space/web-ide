package server

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"antennae.space/ide/plugins/ai/llm"
	"antennae.space/ide/pod/assistant"
	"antennae.space/ide/pod/plugins"
	"antennae.space/ide/pod/plugins/builtin"
	"antennae.space/ide/pod/runtime"
	"antennae.space/ide/pod/sshx"
)

// The test plugin hello: its RPC method, its assistant tool (assistant and MCP) and its
// enabling per project in .ide/plugins.json.
func TestPlugins(t *testing.T) {
	s, ts := newServerWith(t, func(s *Server) { s.Plugins = builtin.Registry(true) })
	a, _ := dial(t, ts, s.Token)
	dir := t.TempDir()
	id := a.call("projects.create", map[string]any{"type": "local", "path": dir})["result"].(map[string]any)["id"].(string)
	opened := a.call("project.open", map[string]any{"id": id})["result"].(map[string]any)
	if list := opened["plugins"].([]any); len(list) != 11 || list[10].(map[string]any)["enabled"] != true {
		t.Fatalf("plugins of project.open: %v", opened["plugins"])
	}
	name := filepath.Base(dir)
	if r := a.call("hello.greet", map[string]any{"name": "x"})["result"].(map[string]any); r["text"] != "Hello x from "+name {
		t.Fatalf("hello.greet: %v", r)
	}
	rt, _ := s.openRuntime(id, sshx.Creds{})
	if defs := (podLend{s}).AssistantTools(rt); len(defs) != 1 || defs[0].Def.Name != "hello_greet" || defs[0].Owner != "hello" {
		t.Fatalf("assistant tools: %+v", defs)
	}
	lend := podLend{s}
	greet, found := lend.AssistantTool("hello_greet")
	if !found || !greet.ReadOnly || greet.Owner != "hello" {
		t.Fatalf("greet descriptor: %+v", greet)
	}
	model := &fakeModel{answer: func(req map[string]any) []string {
		if lastMessage(req)["role"] == "user" {
			return toolCalls([3]string{"hello-call", "hello_greet", `{"name":"Sam"}`})
		}
		return text("Done.")
	}}
	mts := model.serve(t)
	if err := llmOf(s).SaveServer(llm.Server{ID: "fixture", Kind: "llamacpp", URL: mts.URL}, false); err != nil {
		t.Fatal(err)
	}
	callGreet := func(chat, want, status string) {
		t.Helper()
		a.call("assistant.send", map[string]any{"id": chat, "text": "Greet", "server": "fixture", "model": "m"})
		a.waitUpdate(chat, idle)
		c := a.call("assistant.open", map[string]any{"id": chat})["result"].(map[string]any)["chat"].(map[string]any)
		msgs := c["messages"].([]any)
		result := msgs[2].(map[string]any)
		if result["tool_call_id"] != "hello-call" || result["name"] != "hello_greet" || result["status"] != status ||
			!strings.Contains(result["content"].(string), want) {
			t.Fatalf("Assistant tool result: %+v", result)
		}
	}
	callGreet("greet-enabled", "Hello Sam from "+name, "ok")
	token := "test-developer-plugin-credential-0123456789"
	if err := s.Store.WriteJSON(mcpClients, map[string]mcpGrant{"test": {
		TokenSHA256: mcpDigest(token), Profile: mcpDeveloper, Projects: map[string]bool{id: true}, Assistant: true,
		PluginTools: map[string][]string{"hello": {"hello_greet"}},
	}}); err != nil {
		t.Fatal(err)
	}
	m := &mcpClient{t: t, url: ts.URL, token: token}
	if tools := m.rpc("tools/list", nil)["tools"].([]any); len(tools) != len(mcpTools)+len(s.plugins.mcp)+1-supervisorOnly-acpAssistantOnly {
		t.Fatalf("tools/list: %d tools", len(tools))
	}
	if text := m.ok("hello_greet", map[string]any{"cwd": dir, "name": "y"}); text != "Hello y from "+name {
		t.Fatalf("hello_greet: %s", text)
	}

	// Disabled: saved, told to the windows, refused everywhere.
	a.call("plugins.set", map[string]any{"id": "hello", "enabled": false})
	a.waitEvent("plugins.changed", nil)
	data, _ := os.ReadFile(filepath.Join(dir, ".ide", "plugins.json"))
	var f struct{ Disabled []string }
	if json.Unmarshal(data, &f); len(f.Disabled) != 1 || f.Disabled[0] != "hello" {
		t.Fatalf("plugins.json: %s", data)
	}
	if e := a.callRawIn("", "hello.greet", nil)["error"]; e == nil || !strings.Contains(e.(map[string]any)["message"].(string), "disabled") {
		t.Fatalf("hello.greet disabled: %v", e)
	}
	if defs := (podLend{s}).AssistantTools(rt); len(defs) != 0 {
		t.Fatalf("assistant tools of a disabled plugin: %+v", defs)
	}
	if _, err := greet.Run(context.Background(), rt, json.RawMessage(`{"name":"Sam"}`), "en", assistant.Options{}); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("a descriptor obtained while enabled must recheck enablement: %v", err)
	}
	callGreet("greet-disabled", "disabled", "error")
	if text, failed := m.tool("hello_greet", map[string]any{"cwd": dir}); !failed || !strings.Contains(text, "disabled") {
		t.Fatalf("MCP of a disabled plugin: %s", text)
	}
	if e := a.callRawIn("", "plugins.set", map[string]any{"id": "nope", "enabled": false})["error"]; e == nil {
		t.Fatal("unknown plugin accepted")
	}
	// Exec, Files and Code are locked: the consoles are core, their tools are always there.
	for _, id := range []string{"exec", "files", "code"} {
		if e := a.callRawIn("", "plugins.set", map[string]any{"id": id, "enabled": false})["error"]; e == nil || !strings.Contains(e.(map[string]any)["message"].(string), "always on") {
			t.Fatalf("%s disabled: %v", id, e)
		}
	}
	if r := a.call("console.list", nil); r["error"] != nil {
		t.Fatalf("console.list: %v", r)
	}
	if text, failed := m.tool("list_consoles", map[string]any{"cwd": dir}); failed {
		t.Fatalf("list_consoles with Exec locked: %s", text)
	}

	// Git off: Kanban requires its worktrees, so it is off too.
	states := a.call("plugins.set", map[string]any{"id": "git", "enabled": false})["result"].(map[string]any)["plugins"].([]any)
	for _, st := range states {
		m := st.(map[string]any)
		if id := m["manifest"].(map[string]any)["id"]; id == "kanban" && (m["enabled"] != false || m["missing"].([]any)[0] != "worktrees") {
			t.Fatalf("kanban without worktrees: %v", m)
		}
	}

	// Previews off: its tools go with it.
	a.call("plugins.set", map[string]any{"id": "previews", "enabled": false})
	if text, failed := m.tool("list_previews", map[string]any{"cwd": dir}); !failed || !strings.Contains(text, "previews") {
		t.Fatalf("list_previews with Previews off: %s", text)
	}
	if defs := s.offered(rt, []json.RawMessage{json.RawMessage(`{"type":"function","function":{"name":"share_preview"}}`), json.RawMessage(`{"type":"function","function":{"name":"bash"}}`)}); len(defs) != 1 {
		t.Fatalf("offered with Previews off: %s", defs)
	}
}

// A coded error of a plugin reaches the page with its code and data (db_password asks the password).
func TestPluginCodedError(t *testing.T) {
	e := toRPCError(&plugins.CodedError{Code: "db_password", Data: map[string]string{"kind": "dbpassword"}, Err: errors.New("password needed")}, "en")
	if e.Code != "db_password" || e.Message != "password needed" || e.Data.(map[string]string)["kind"] != "dbpassword" {
		t.Fatalf("%+v", e)
	}
}

// hooks is a test plugin counting its lifecycle hooks.
type hooks struct {
	opened  atomic.Int32
	windows []int
	mu      sync.Mutex
}

func (h *hooks) Manifest() plugins.Manifest {
	return plugins.Manifest{ID: "hooks", Name: "Hooks", APIVersion: plugins.APIVersion}
}

func (h *hooks) Register(host plugins.Host) {
	host.OnProjectOpen(func(rt *runtime.Runtime) { h.opened.Add(1) })
	host.OnWindows(func(n int) {
		h.mu.Lock()
		h.windows = append(h.windows, n)
		h.mu.Unlock()
	})
}

// The lifecycle hooks: a project opened where the plugin is enabled, the windows counted.
func TestPluginHooks(t *testing.T) {
	h := &hooks{}
	reg := plugins.NewRegistry()
	if err := reg.Add(h); err != nil {
		t.Fatal(err)
	}
	s, ts := newServerWith(t, func(s *Server) { s.Plugins = reg })
	a, _ := dial(t, ts, s.Token)
	dir := t.TempDir()
	id := a.call("projects.create", map[string]any{"type": "local", "path": dir})["result"].(map[string]any)["id"].(string)
	a.call("project.open", map[string]any{"id": id})
	if h.opened.Load() != 1 {
		t.Fatalf("opened %d times", h.opened.Load())
	}
	a.call("plugins.set", map[string]any{"id": "hooks", "enabled": false})
	a.call("project.open", map[string]any{"id": id})
	if h.opened.Load() != 1 {
		t.Fatal("hook of a disabled plugin called")
	}
	b, _ := dial(t, ts, s.Token)
	b.c.Close(websocket.StatusNormalClosure, "")
	deadline := time.Now().Add(2 * time.Second)
	for {
		h.mu.Lock()
		w := append([]int{}, h.windows...)
		h.mu.Unlock()
		if len(w) >= 3 && w[0] == 1 && w[1] == 2 && w[2] == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("windows counted: %v", w)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
