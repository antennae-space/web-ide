package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"antennae.space/ide/plugins/ai/engine"
	"antennae.space/ide/plugins/ai/llm"
	"antennae.space/ide/pod/assistant"
	"antennae.space/ide/pod/projects"
	"antennae.space/ide/pod/runtime"
	"antennae.space/ide/pod/sshx"
)

// playwrightFakeServer is the deterministic stand-in of npx @playwright/mcp for the unit
// tests: it answers initialize, tools/list and tools/call on stdin/stdout, with the same
// JSON-RPC line protocol as the official server.
func playwrightFakeServer(origins []string, outputDir string) []string {
	script := `
while IFS= read -r line; do
  id=$(printf '%s' "$line" | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')
  case "$line" in
    *'"method":"initialize"'*)
      printf '{"jsonrpc":"2.0","id":"%s","result":{"protocolVersion":"2024-11-05","capabilities":{},"serverInfo":{"name":"Playwright","version":"0.0.79"}}}\n' "$id" ;;
    *'"method":"tools/list"'*)
      printf '{"jsonrpc":"2.0","id":"%s","result":{"tools":[{"name":"browser_snapshot","description":"Snapshot the accessibility tree.","inputSchema":{"type":"object","properties":{"target":{"type":"string"}},"required":[]},"annotations":{"readOnlyHint":true}},{"name":"browser_navigate","description":"Navigate to a URL.","inputSchema":{"type":"object","properties":{"url":{"type":"string"}},"required":["url"]},"annotations":{"readOnlyHint":false}},{"name":"browser_verify_text_visible","description":"Verify that a text is visible.","inputSchema":{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]},"annotations":{"readOnlyHint":true}},{"name":"browser_run_code_unsafe","description":"Run arbitrary code.","inputSchema":{"type":"object","properties":{},"required":[]}}]}}\n' "$id" ;;
    *'"method":"tools/call"'*)
      case "$line" in
        *browser_navigate*)
          printf '{"jsonrpc":"2.0","id":"%s","result":{"content":[{"type":"text","text":"### Ran Playwright code\\n- Page URL: http://127.0.0.1/\\n- Page snapshot:\\n- heading \\"Fixture\\" [ref=e1]"}]}}\n' "$id" ;;
        *browser_snapshot*)
          printf '{"jsonrpc":"2.0","id":"%s","result":{"content":[{"type":"text","text":"- Page snapshot:\\n- button \\"Greet\\" [ref=e12]"}]}}\n' "$id" ;;
        *)
          printf '{"jsonrpc":"2.0","id":"%s","result":{"content":[{"type":"text","text":"### Error\\nnot found"}],"isError":true}}\n' "$id" ;;
      esac ;;
  esac
done
`
	return []string{"sh", "-c", script}
}

func withPlaywrightFake(t *testing.T) {
	t.Helper()
	playwrightTestArgs = playwrightFakeServer
	t.Cleanup(func() { playwrightTestArgs = nil })
}

func playwrightTestChat(mode string) *engine.Chat {
	return &engine.Chat{ID: "pw", Mode: mode, Server: "s", Model: "m", Harness: "custom"}
}

func enableBrowserMCP(t *testing.T, s *A) {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{
		"version": 1, "enabledTools": []string{},
		"experimental": map[string]any{"browserMCP": true},
	})
	if err := s.LLM.SaveHarness("custom", raw); err != nil {
		t.Fatal(err)
	}
}

func TestPlaywrightArgs(t *testing.T) {
	got := playwrightArgs([]string{"http://localhost", "http://127.0.0.1:8091"}, "/tmp/playwright-mcp")
	want := []string{"npx", "-y", "@playwright/mcp@0.0.87",
		"--isolated", "--headless", "--browser", "chromium", "--caps", "testing",
		"--test-id-attribute", "data-testid", "--output-dir", "/tmp/playwright-mcp",
		"--allowed-origins", "http://localhost;http://127.0.0.1:8091"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("fixed argument set: %v", got)
	}
	for _, banned := range []string{"--user-data-dir", "--extension", "--cdp-endpoint", "--save-session", "--shared-browser-context", "--grant-permissions", "--proxy-server"} {
		for _, a := range got {
			if a == banned {
				t.Fatalf("refused argument %s in the launch set", banned)
			}
		}
	}
}

func TestPlaywrightToolAllowed(t *testing.T) {
	for name, ok := range map[string]bool{
		"browser_navigate": true, "browser_snapshot": true, "browser_verify_text_visible": true,
		"browser_run_code_unsafe": false, "read_file": false, "browser_": false,
	} {
		if got := playwrightToolAllowed(name); got != ok {
			t.Fatalf("playwrightToolAllowed(%q) = %v, want %v", name, got, ok)
		}
	}
}

func TestPlaywrightNormalize(t *testing.T) {
	def, err := playwrightNormalize(playwrightToolDef{
		Name: "browser_navigate", Description: "Navigate to a URL.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"url":{"type":"string"}},"required":["url"]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Type     string `json:"type"`
		Function struct {
			Name       string `json:"name"`
			Parameters struct {
				Type     string         `json:"type"`
				Required []string       `json:"required"`
				Props    map[string]any `json:"properties"`
			} `json:"parameters"`
		} `json:"function"`
	}
	if err := json.Unmarshal(def.JSON, &wire); err != nil {
		t.Fatal(err)
	}
	if wire.Type != "function" || wire.Function.Name != "browser_navigate" ||
		wire.Function.Parameters.Type != "object" || len(wire.Function.Parameters.Required) != 1 ||
		wire.Function.Parameters.Required[0] != "url" || wire.Function.Parameters.Props["url"] == nil {
		t.Fatalf("normalized envelope: %s", def.JSON)
	}
	for _, bad := range []string{`{"type":"string"}`, `{}`, `{"type":"object"}`} {
		if _, err := playwrightNormalize(playwrightToolDef{Name: "browser_x", InputSchema: json.RawMessage(bad)}); err == nil {
			t.Fatalf("accepted inputSchema %s", bad)
		}
	}
}

func TestPlaywrightOriginAllowlist(t *testing.T) {
	allow := []string{"http://127.0.0.1:8091", "http://localhost"}
	if !playwrightOriginAllowed("http://127.0.0.1:8091/app", allow) {
		t.Fatal("allowed origin refused")
	}
	if !playwrightOriginAllowed("http://localhost/", allow) {
		t.Fatal("built-in origin without a port refused")
	}
	if playwrightOriginAllowed("http://127.0.0.1:9999/app", allow) {
		t.Fatal("origin with an unlisted port accepted")
	}
	if playwrightOriginAllowed("http://example.com/", allow) {
		t.Fatal("out-of-scope origin accepted")
	}
	if playwrightOriginAllowed("https://localhost:8091/", allow) {
		t.Fatal("origin with an unlisted scheme accepted")
	}
	if playwrightOriginAllowed("http://localhost.evil.example/", allow) {
		t.Fatal("suffix host accepted")
	}
	if !playwrightLocalOrigin("http://[::1]:3000") {
		t.Fatal("loopback IPv6 refused")
	}
	if !playwrightLocalOrigin("http://[::1]") {
		t.Fatal("built-in IPv6 origin without a port refused")
	}
}

func TestPlaywrightNavigateAndPathCheck(t *testing.T) {
	root := "/home/john/project"
	if err := playwrightNavigateCheck("browser_navigate", assistant.Args{"url": json.RawMessage(`"http://localhost:8091"`)}, []string{"http://localhost:8091"}, root); err != nil {
		t.Fatalf("allowed navigation: %v", err)
	}
	err := playwrightNavigateCheck("browser_navigate", assistant.Args{"url": json.RawMessage(`"http://evil.example"`)}, []string{"http://localhost"}, root)
	if err == nil || !strings.Contains(err.Error(), "allowlist") {
		t.Fatalf("blocked navigation: %v", err)
	}
	if err := playwrightNavigateCheck("browser_navigate", assistant.Args{"url": json.RawMessage(`"file:/home/john/project/page.html"`)}, nil, root); err != nil {
		t.Fatalf("file: path in the project: %v", err)
	}
	if err := playwrightNavigateCheck("browser_navigate", assistant.Args{"url": json.RawMessage(`"file:/etc/passwd"`)}, nil, root); err == nil {
		t.Fatal("file: path outside the project and the scratch folder accepted")
	}
	if err := playwrightNavigateCheck("browser_tabs", assistant.Args{"action": json.RawMessage(`"new"`), "url": json.RawMessage(`"http://evil.example"`)}, []string{"http://localhost"}, root); err == nil {
		t.Fatal("browser_tabs new with an out-of-scope url accepted")
	}
	if err := playwrightPathCheck(root, assistant.Args{"filename": json.RawMessage(`"/etc/x.png"`)}); err == nil {
		t.Fatal("absolute path outside the project accepted")
	}
	if err := playwrightPathCheck(root, assistant.Args{"filename": json.RawMessage(`"out.png"`)}); err != nil {
		t.Fatalf("relative filename: %v", err)
	}
}

func TestPlaywrightCheckRedirect(t *testing.T) {
	allow := []string{"http://127.0.0.1:8091"}
	if err := playwrightCheckRedirect("browser_navigate", "### Ran Playwright code\n- Page URL: http://127.0.0.1:8091/", allow); err != nil {
		t.Fatalf("allowed final URL: %v", err)
	}
	err := playwrightCheckRedirect("browser_navigate", "### Ran Playwright code\n- Page URL: http://evil.example/final", allow)
	if err == nil || !strings.Contains(err.Error(), "redirected") {
		t.Fatalf("cross-origin redirect: %v", err)
	}
	if err := playwrightCheckRedirect("browser_snapshot", "- Page URL: http://evil.example/", allow); err != nil {
		t.Fatalf("redirect check applied outside browser_navigate: %v", err)
	}
}

func TestPlaywrightDefaultsAndFinalURL(t *testing.T) {
	a := playwrightDefaults("browser_console_messages", assistant.Args{})
	if a.Str("level") != "info" {
		t.Fatalf("level default: %s", a.Str("level"))
	}
	a = playwrightDefaults("browser_network_requests", assistant.Args{})
	if !a.Has("static") || string(a["static"]) != "false" {
		t.Fatalf("static default: %v", a)
	}
	if got := playwrightFinalURL("- Page snapshot:\n- Page URL: http://127.0.0.1:8091/\n- heading"); got != "http://127.0.0.1:8091/" {
		t.Fatalf("final URL: %q", got)
	}
}

func playwrightRuntime(t *testing.T, dir string) *runtime.Runtime {
	t.Helper()
	rt, err := runtime.Open(projects.Project{Type: "local", Path: dir}, sshx.Creds{}, runtime.Deps{}, func(string, any, string) {})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	return rt
}

func TestPlaywrightOfferGate(t *testing.T) {
	dir := t.TempDir()
	s, project := newTestA(t, dir)
	rt := playwrightRuntime(t, dir)
	withPlaywrightFake(t)
	enableBrowserMCP(t, s)
	pod := s.pod.(*fakePod)
	pod.setRuntime(project, rt)

	build := playwrightTestChat(engine.Build)
	if !s.playwrightSourceOn(rt, build) {
		t.Fatal("Build conversation with the experiment off seen as on")
	}
	// Capability off: the source is not offered, with the missingFor message.
	cap := &catalogPod{fakePod: pod, disabled: "browser"}
	s.pod = cap
	if s.playwrightSourceOn(rt, build) {
		t.Fatal("source offered without the browser capability")
	}
	if err := s.missingFor(rt, "browser_navigate"); err == nil || !strings.Contains(err.Error(), "browser capability") {
		t.Fatalf("capability message: %v", err)
	}
	s.pod = pod

	// Plan mode: not offered.
	if s.playwrightSourceOn(rt, playwrightTestChat(engine.Plan)) {
		t.Fatal("source offered in Plan mode")
	}
	// Legacy (no profile): not offered, the catalog stays as it was.
	legacy := &engine.Chat{ID: "pw", Mode: engine.Build}
	if s.playwrightSourceOn(rt, legacy) {
		t.Fatal("source offered to a Legacy conversation")
	}

	entries := s.playwrightOffered(rt, build)
	var names []string
	for _, e := range entries {
		names = append(names, e.def.Name)
		if e.id.stable() != "mcp:playwright:"+e.def.Name {
			t.Fatalf("stable id: %s", e.id.stable())
		}
	}
	want := []string{"browser_navigate", "browser_snapshot", "browser_verify_text_visible"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("offered tools (sorted, run_code_unsafe refused): %v", names)
	}
	// MCP grants never see the source.
	for _, c := range []*engine.Chat{
		{Mode: engine.Build, MCPProject: "p", MCPDevelopment: true},
		{Mode: engine.Build, MCPProject: "p", Delegation: &engine.Delegation{SupervisorExecution: true}},
		{Mode: engine.Build, MCPProject: "p", Delegation: &engine.Delegation{}},
		{Mode: engine.Build, MCPProject: "p"},
	} {
		for _, entry := range s.availableTools(rt, c, false, false) {
			if strings.HasPrefix(entry.def.Name, "browser_") {
				t.Fatalf("MCP grant conversation offered %s", entry.def.Name)
			}
		}
	}
}

func TestPlaywrightEntryUnavailable(t *testing.T) {
	dir := t.TempDir()
	s, project := newTestA(t, dir)
	rt := playwrightRuntime(t, dir)
	withPlaywrightFake(t)
	pod := s.pod.(*fakePod)
	pod.setRuntime(project, rt)
	enableBrowserMCP(t, s)

	// Plan mode: the direct call answers with the mode message.
	entry, ok := s.playwrightEntry(rt, playwrightTestChat(engine.Plan), "browser_navigate")
	if !ok || entry.id.stable() != "mcp:playwright:browser_navigate" {
		t.Fatalf("entry identity: %v, %v", entry.id, ok)
	}
	_, err := entry.plugin.Run(context.Background(), rt, nil, "en", assistant.Options{})
	if err == nil || !strings.Contains(err.Error(), "Build mode only") {
		t.Fatalf("Plan denial: %v", err)
	}
	// An unknown browser_ name (not listed by the server) still resolves with the reason.
	if entry, ok := s.playwrightEntry(rt, playwrightTestChat(engine.Build), "browser_unknown"); !ok {
		t.Fatal("browser_unknown not resolved as a source name")
	} else if _, err := entry.plugin.Run(context.Background(), rt, nil, "en", assistant.Options{}); err == nil ||
		!strings.Contains(err.Error(), "does not list") {
		t.Fatalf("unknown tool call: %v", err)
	}
	// Out of the operation set: not a source name.
	if _, ok := s.playwrightEntry(rt, playwrightTestChat(engine.Build), "browser_run_code_unsafe"); ok {
		t.Fatal("browser_run_code_unsafe resolved as a source tool")
	}
	// npx missing: a fresh part answers with the Node.js message.
	t.Setenv("PATH", "")
	fake := playwrightTestArgs
	playwrightTestArgs = nil
	dir2 := t.TempDir()
	_, _ = newTestA(t, dir2)
	rt2 := playwrightRuntime(t, dir2)
	entry, ok = s.playwrightEntry(rt2, playwrightTestChat(engine.Build), "browser_navigate")
	if !ok {
		t.Fatal("entry refused when the server is unavailable")
	}
	if _, err := entry.plugin.Run(context.Background(), rt2, nil, "en", assistant.Options{}); err == nil ||
		!strings.Contains(err.Error(), "Node.js 20+") {
		t.Fatalf("unavailable message: %v", err)
	}
	playwrightTestArgs = fake
}

func TestPlaywrightCallAndStop(t *testing.T) {
	dir := t.TempDir()
	s, project := newTestA(t, dir)
	rt := playwrightRuntime(t, dir)
	withPlaywrightFake(t)
	enableBrowserMCP(t, s)
	s.pod.(*fakePod).setRuntime(project, rt)
	p := s.playwrightPartOf(rt)
	entry, ok := s.playwrightEntry(rt, playwrightTestChat(engine.Build), "browser_snapshot")
	if !ok || !entry.plugin.ReadOnly {
		t.Fatalf("snapshot ReadOnly: %v", ok)
	}
	res, err := entry.plugin.Run(context.Background(), rt, json.RawMessage(`{}`), "en", assistant.Options{})
	if err != nil || res.Status != "ok" || !strings.Contains(res.Content, "[ref=e12]") {
		t.Fatalf("snapshot result: %+v, %v", res, err)
	}
	if res.Summary == nil || !strings.Contains(string(res.Summary), "Playwright test") {
		t.Fatalf("summary: %s", res.Summary)
	}
	entry, _ = s.playwrightEntry(rt, playwrightTestChat(engine.Build), "browser_navigate")
	if entry.plugin.ReadOnly {
		t.Fatal("browser_navigate marked ReadOnly")
	}
	res, err = entry.plugin.Run(context.Background(), rt, json.RawMessage(`{"url":"http://127.0.0.1/"}`), "en", assistant.Options{})
	if err != nil || !strings.Contains(res.Content, "Page snapshot") {
		t.Fatalf("navigate result: %+v, %v", res, err)
	}
	if _, err := entry.plugin.Run(context.Background(), rt, json.RawMessage(`{"url":"http://evil.example"}`), "en", assistant.Options{}); err == nil ||
		!strings.Contains(err.Error(), "allowlist") {
		t.Fatalf("blocked origin: %v", err)
	}
	// The part is a Stopper: Stop ends the process and the tools (R3).
	var stopper runtime.Stopper = p
	stopper.Stop(false)
	p.mu.Lock()
	n := len(p.tools)
	p.mu.Unlock()
	if n != 0 {
		t.Fatal("tools kept after Stop")
	}
	if _, err := p.request(context.Background(), "tools/list", map[string]any{}); err == nil {
		t.Fatal("request answered after Stop")
	}
}

func TestPlaywrightAllowlistStore(t *testing.T) {
	dir := t.TempDir()
	s, _ := newTestA(t, dir)
	rt := playwrightRuntime(t, dir)
	path := s.Store.Path("browser", rt.P.ID)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"origins":["http://127.0.0.1:8091","https://example.com","http://localhost:3000"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got := s.browserOrigins(rt)
	if strings.Join(got, ",") != "http://127.0.0.1:8091,http://localhost:3000" {
		t.Fatalf("stored allowlist (non-local dropped): %v", got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if got := s.browserOrigins(rt); strings.Join(got, ",") != "http://localhost,http://localhost:80,http://127.0.0.1,http://127.0.0.1:80,http://[::1],http://[::1]:80" {
		t.Fatalf("built-in allowlist: %v", got)
	}
	if err := s.saveBrowserOrigins(rt, []string{"http://127.0.0.1:3000"}); err != nil {
		t.Fatal(err)
	}
	if got := s.browserOrigins(rt); strings.Join(got, ",") != "http://127.0.0.1:3000" {
		t.Fatalf("saved allowlist: %v", got)
	}
}

// TestPlaywrightPartOriginsRefresh guards the e2e ordering: an inspection may make the
// part with the built-in origins before the user saves the allowlist; the save drops the
// part, and the next one reads the stored origins.
func TestPlaywrightPartOriginsRefresh(t *testing.T) {
	dir := t.TempDir()
	s, project := newTestA(t, dir)
	rt := playwrightRuntime(t, dir)
	withPlaywrightFake(t)
	enableBrowserMCP(t, s)
	s.pod.(*fakePod).setRuntime(project, rt)
	if err := s.saveBrowserOrigins(rt, []string{"http://127.0.0.1:8091"}); err != nil {
		t.Fatal(err)
	}
	p := s.playwrightPartOf(rt)
	if err := p.ensure(); err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	origins := append([]string(nil), p.origins...)
	p.mu.Unlock()
	if strings.Join(origins, ",") != "http://127.0.0.1:8091" {
		t.Fatalf("origins read at part creation: %v", origins)
	}
}

// TestPlaywrightOfficialIntegration runs the official server end to end (Step 7):
// initialize, tools/list, tools/call against a disposable fixture app, the accessibility
// ref of the snapshot and an assertion tool. Skipped unless PLAYWRIGHT_MCP_INTEGRATION=1
// (the CI e2e job, after npm ci and the Playwright cache).
func TestPlaywrightOfficialIntegration(t *testing.T) {
	if os.Getenv("PLAYWRIGHT_MCP_INTEGRATION") == "" {
		t.Skip("set PLAYWRIGHT_MCP_INTEGRATION=1 to run the official @playwright/mcp integration test")
	}
	dir := t.TempDir()
	scratch := filepath.Join(dir, "scratch")
	if err := os.MkdirAll(scratch, 0o700); err != nil {
		t.Fatal(err)
	}
	old := assistant.Scratch
	assistant.Scratch = scratch
	t.Cleanup(func() { assistant.Scratch = old })
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<!doctype html><html><head><title>Fixture</title></head><body>`+
			`<h1>Hello fixture</h1><button data-testid="greet">Greet</button></body></html>`)
	}))
	defer fixture.Close()
	origin, _ := url.Parse(fixture.URL)
	allow := origin.Scheme + "://" + origin.Host

	s, project := newTestA(t, dir)
	rt := playwrightRuntime(t, dir)
	s.pod.(*fakePod).setRuntime(project, rt)
	enableBrowserMCP(t, s)
	if err := s.saveBrowserOrigins(rt, []string{allow}); err != nil {
		t.Fatal(err)
	}
	p := s.playwrightPartOf(rt)
	if err := p.ensure(); err != nil {
		t.Fatalf("the official server (%s@%s): %v", playwrightMCPPackage, playwrightMCPVersion, err)
	}
	c := playwrightTestChat(engine.Build)
	names := map[string]bool{}
	for _, entry := range p.toolsSnapshot() {
		names[entry.def.Name] = true
	}
	for _, want := range []string{"browser_navigate", "browser_snapshot", "browser_verify_text_visible"} {
		if !names[want] {
			t.Fatalf("tools/list of the pinned version does not list %s", want)
		}
	}
	if names["browser_run_code_unsafe"] {
		t.Fatal("browser_run_code_unsafe entered the normalized list")
	}
	entry, _ := s.playwrightEntry(rt, c, "browser_navigate")
	res, err := entry.plugin.Run(context.Background(), rt, json.RawMessage(`{"url":"`+allow+`/"}`), "en", assistant.Options{})
	if err != nil || res.Status != "ok" {
		t.Fatalf("navigate: %+v, %v", res, err)
	}
	entry, _ = s.playwrightEntry(rt, c, "browser_snapshot")
	res, err = entry.plugin.Run(context.Background(), rt, json.RawMessage(`{}`), "en", assistant.Options{})
	if err != nil || !strings.Contains(res.Content, "[ref=e") {
		t.Fatalf("snapshot ref: %+v, %v", res, err)
	}
	entry, _ = s.playwrightEntry(rt, c, "browser_verify_text_visible")
	res, err = entry.plugin.Run(context.Background(), rt, json.RawMessage(`{"text":"Hello fixture"}`), "en", assistant.Options{})
	if err != nil || res.Status != "ok" {
		t.Fatalf("assertion tool: %+v, %v", res, err)
	}
	res, err = entry.plugin.Run(context.Background(), rt, json.RawMessage(`{"text":"Absent synthetic text"}`), "en", assistant.Options{})
	if err != nil || res.Status != "error" || res.Failure != "error" {
		t.Fatalf("a failed assertion must answer as an error result: %+v, %v", res, err)
	}
	if entry, ok := s.playwrightEntry(rt, c, "browser_unknown"); !ok {
		t.Fatal("browser_unknown not resolved as a source name")
	} else if _, err := entry.plugin.Run(context.Background(), rt, nil, "en", assistant.Options{}); err == nil ||
		!strings.Contains(err.Error(), "does not list") {
		t.Fatalf("unknown tool on the pinned server: %v", err)
	}
}

func TestPlaywrightHarnessProfileID(t *testing.T) {
	var p llm.HarnessProfile
	raw := json.RawMessage(`{"version":1,"enabledTools":["mcp:playwright:browser_snapshot","native:read_file"],"experimental":{"browserMCP":true}}`)
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	if !llm.ValidHarnessToolID("mcp:playwright:browser_snapshot") {
		t.Fatal("source id refused by the harness grammar")
	}
	if p.Experimental == nil || !p.Experimental.BrowserMCP {
		t.Fatalf("browserMCP flag: %+v", p.Experimental)
	}
}
