package ai

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"antennae.space/ide/lib/i18n"
	"antennae.space/ide/plugins/ai/engine"
	"antennae.space/ide/pod/assistant"
	"antennae.space/ide/pod/fsx"
	"antennae.space/ide/pod/plugins"
	"antennae.space/ide/pod/runtime"
)

// The scoped Playwright MCP tool source (mcp:playwright): one known server (the official
// @playwright/mcp), one pinned version, one fixed argument set, and the server's tool
// definitions normalized into assistant.Def. It is not a generic MCP import. The browser
// runs --isolated --headless with no user data dir: a fresh disposable context, never a
// personal profile. The server lives as a part of the runtime of the project (one per
// project, stopped with the project or the pod) and is offered only in Build mode, with
// the browser capability of the project and the BrowserMCP experiment of the harness
// profile (off by default, so Legacy keeps its catalog).
//
// The pinned version and the e2e pin (e2e/package.json) must move together (risk R1): the
// integration test runs the same version, and tools/list of an unknown build fails when a
// known browser_* name disappears.

const (
	// playwrightMCPOwner is the tool source identity: stable ids are mcp:playwright:<name>.
	playwrightMCPOwner = "mcp:playwright"
	// playwrightMCPVersion is the verified pin (risk R6): @playwright/mcp@0.0.87 bundles
	// playwright 1.66.0-alpha, whose chromium revision (1259) is already in the
	// Playwright cache of this machine and of the CI runner. e2e/package.json records
	// the same exact version.
	playwrightMCPVersion = "0.0.87"
	// playwrightMCPPackage is the npm package of the official server.
	playwrightMCPPackage = "@playwright/mcp"
	// playwrightMCPProtocol is the MCP protocol version the client speaks.
	playwrightMCPProtocol = "2024-11-05"
	// playwrightMaxChars bounds the text a tool result sends back to the model.
	playwrightMaxChars = 48000
)

// playwrightTestArgs replaces the launch command in the unit tests only (a deterministic
// fake server): nil in production.
var playwrightTestArgs func(origins []string, outputDir string) []string

// playwrightArgs is the fixed launch argument set (Step 3): the client builds the argv
// itself, never from user input. Out of the set by construction: --user-data-dir,
// --extension, --cdp-endpoint, --save-session, --shared-browser-context,
// --grant-permissions and --proxy-server (personal profiles, saved sessions, shared
// contexts, CDP endpoints, extensions, host permissions and proxied targets are out of
// scope for a disposable test browser). --browser chromium keeps the Playwright-managed
// download (the cache revision), never the personal chrome channel. The server enforces
// the same exact origins the client checks (defense in depth).
func playwrightArgs(origins []string, outputDir string) []string {
	return []string{
		"npx", "-y", playwrightMCPPackage + "@" + playwrightMCPVersion,
		"--isolated", "--headless", "--browser", "chromium",
		"--caps", "testing",
		"--test-id-attribute", "data-testid",
		"--output-dir", outputDir,
		"--allowed-origins", strings.Join(origins, ";"),
	}
}

// playwrightToolAllowed is the operation allowlist of the source: the server's browser_*
// tools, minus browser_run_code_unsafe (running arbitrary JavaScript is out of scope for
// a test browser). A name outside the set never enters the catalog, and a direct call
// answers with the reason before the request reaches the server.
func playwrightToolAllowed(name string) bool {
	return len(name) > len("browser_") && strings.HasPrefix(name, "browser_") && name != "browser_run_code_unsafe"
}

// playwrightLocalOrigin tells whether u names a local test origin: http(s) on localhost
// or a loopback address (any port).
func playwrightLocalOrigin(u string) bool {
	p, err := url.Parse(u)
	if err != nil || (p.Scheme != "http" && p.Scheme != "https") {
		return false
	}
	host := strings.ToLower(p.Hostname())
	return host == "localhost" || host == "127.0.0.1" || host == "::1" || host == "0.0.0.0" || strings.HasSuffix(host, ".localhost")
}

// playwrightOriginAllowed is the per-project allowlist check of one URL: the exact
// origin (scheme://host:port) must be listed, as the server's --allowed-origins matches
// the full origin including the port.
func playwrightOriginAllowed(raw string, allow []string) bool {
	u, err := url.Parse(raw)
	if err != nil || !playwrightLocalOrigin(raw) {
		return false
	}
	origin := strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
	for _, o := range allow {
		if strings.EqualFold(strings.TrimSpace(o), origin) {
			return true
		}
	}
	return false
}

// playwrightURLCheck bounds one navigation argument: an allowlisted local origin, or a
// file: path inside the project or the scratch folder.
func playwrightURLCheck(name, raw string, allow []string, root string) error {
	if raw == "" {
		return assistant.Usagef("the url argument of %s is required", name)
	}
	if strings.HasPrefix(strings.ToLower(raw), "file:") {
		u, err := url.Parse(raw)
		if err != nil {
			return assistant.Usagef("invalid file URL: %.100s", raw)
		}
		abs := assistant.AbsPath(root, u.Path)
		if !fsx.Within(root, abs) && !fsx.Within(assistant.Scratch, abs) {
			return i18n.Errorf("the file path %s is outside the project and the scratch folder", abs)
		}
		return nil
	}
	if !playwrightOriginAllowed(raw, allow) {
		return i18n.Errorf("the origin of %s is not in the browser test allowlist (Settings > AI > Browser testing)", raw)
	}
	return nil
}

// playwrightNavigateCheck bounds the navigation arguments of a call before it reaches the
// server: the url of browser_navigate and of a new browser_tabs tab.
func playwrightNavigateCheck(name string, a assistant.Args, allow []string, root string) error {
	if name == "browser_navigate" {
		return playwrightURLCheck(name, a.Str("url"), allow, root)
	}
	if name == "browser_tabs" && a.Str("action") == "new" && a.Has("url") {
		return playwrightURLCheck(name, a.Str("url"), allow, root)
	}
	return nil
}

// playwrightPathCheck bounds the file arguments a tool may read or write: a relative name
// lands in the server's output dir (the scratch folder); an absolute path must stay in
// the project or the scratch folder.
func playwrightPathCheck(root string, a assistant.Args) error {
	for _, k := range []string{"filename", "path"} {
		v := a.Str(k)
		if v == "" || !strings.HasPrefix(v, "/") {
			continue
		}
		if !fsx.Within(root, v) && !fsx.Within(assistant.Scratch, v) {
			return i18n.Errorf("the path %s is outside the project and the scratch folder", v)
		}
	}
	return nil
}

// playwrightFinalURL extracts the Page URL line of a text result.
func playwrightFinalURL(text string) string {
	for _, line := range strings.Split(text, "\n") {
		rest := strings.TrimSpace(line)
		if r, ok := strings.CutPrefix(rest, "- Page URL:"); ok {
			return strings.TrimSpace(r)
		}
		if r, ok := strings.CutPrefix(rest, "Page URL:"); ok {
			return strings.TrimSpace(r)
		}
	}
	return ""
}

// playwrightCheckRedirect denies a navigation whose final origin left the allowlist: the
// server's --allowed-origins does not bound redirects, so the client rechecks the origin
// the page ended on, after the call.
func playwrightCheckRedirect(name, text string, allow []string) error {
	if name != "browser_navigate" {
		return nil
	}
	final := playwrightFinalURL(text)
	if final != "" && !playwrightOriginAllowed(final, allow) {
		return i18n.Errorf("the page redirected to %s, outside the browser test allowlist", final)
	}
	return nil
}

// playwrightDefaults fills the required arguments a strict inputSchema declares with a
// default when the model omitted them.
func playwrightDefaults(name string, a assistant.Args) assistant.Args {
	switch name {
	case "browser_console_messages":
		if !a.Has("level") {
			a["level"] = json.RawMessage(`"info"`)
		}
	case "browser_network_requests":
		if !a.Has("static") {
			a["static"] = json.RawMessage(`false`)
		}
	case "browser_take_screenshot":
		if !a.Has("scale") {
			a["scale"] = json.RawMessage(`"css"`)
		}
	}
	return a
}

// playwrightReply is one JSON-RPC response line of the server.
type playwrightReply struct {
	ID     json.RawMessage `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// playwrightToolDef is one entry of tools/list.
type playwrightToolDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
	Annotations struct {
		ReadOnlyHint *bool `json:"readOnlyHint"`
	} `json:"annotations"`
}

// playwrightPart is the scoped client of one project: the server process, its JSON-RPC
// pump and the normalized definitions, as a part of the runtime (Stopper: stopped with
// the project, and on pod stop, so the child never survives — risk R3).
type playwrightPart struct {
	rt        *runtime.Runtime
	outputDir string

	initOnce sync.Once
	initErr  error // the unavailable state: what is missing and what to do (risk R4)

	mu       sync.Mutex
	cmd      *exec.Cmd
	stdout   io.Reader
	stdin    io.WriteCloser
	waitOnce sync.Once
	waitErr  error
	replies  map[string]chan playwrightReply
	tools    []toolEntry
	origins  []string
	stopped  bool
	nextID   int
}

// playwrightPartOf returns the part of the project, made on first use with the stored
// allowlist (a settings save drops the part, so the next one reads the new origins).
func (s *A) playwrightPartOf(rt *runtime.Runtime) *playwrightPart {
	p, _ := rt.Part("playwright", func() any {
		return &playwrightPart{rt: rt, origins: s.browserOrigins(rt), outputDir: playwrightOutputDir(), replies: map[string]chan playwrightReply{}}
	}).(*playwrightPart)
	return p
}

// playwrightOutputDir is the server's output dir under the scratch folder.
func playwrightOutputDir() string { return filepath.Join(assistant.Scratch, "playwright-mcp") }

// ensure starts the server once and reads tools/list; the failure keeps the actionable
// message (the tools are not offered, and a direct call answers with the same error).
func (p *playwrightPart) ensure() error {
	p.initOnce.Do(p.start)
	return p.initErr
}

func (p *playwrightPart) start() {
	p.initErr = p.launch()
}

// launch runs the fixed argument set and the two startup requests. Distinguishing
// "package missing" from "server failed to start" (risk R4): a missing npx answers with
// the Node.js message, a launched server that dies answers with its exit.
func (p *playwrightPart) launch() error {
	if _, err := exec.LookPath("npx"); err != nil {
		return i18n.New("the Playwright MCP needs Node.js 20+ (npx); install it, or turn the browser capability off (Settings > Plugins)")
	}
	argv := playwrightArgs(p.origins, p.outputDir)
	if playwrightTestArgs != nil {
		argv = playwrightTestArgs(p.origins, p.outputDir)
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = p.rt.Root
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return i18n.Errorf("cannot start the Playwright MCP server: %v", err)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return i18n.Errorf("cannot start the Playwright MCP server: %v", err)
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return i18n.Errorf("cannot start the Playwright MCP server (is the pinned package %s@%s installable?): %v", playwrightMCPPackage, playwrightMCPVersion, err)
	}
	p.mu.Lock()
	p.cmd, p.stdout, p.stdin = cmd, stdout, stdin
	p.mu.Unlock()
	go p.readLoop()

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if _, err := p.request(ctx, "initialize", map[string]any{
		"protocolVersion": playwrightMCPProtocol,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "web-ide-assistant", "version": "1"},
	}); err != nil {
		p.stopProcess()
		return i18n.Errorf("the Playwright MCP server did not answer initialize: %v", err)
	}
	_ = p.notify("notifications/initialized", map[string]any{})
	raw, err := p.request(ctx, "tools/list", map[string]any{})
	if err != nil {
		p.stopProcess()
		return i18n.Errorf("the Playwright MCP server did not answer tools/list: %v", err)
	}
	var list struct {
		Tools []playwrightToolDef `json:"tools"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		p.stopProcess()
		return i18n.New("invalid tools/list answer from the Playwright MCP server")
	}
	sort.Slice(list.Tools, func(i, j int) bool { return list.Tools[i].Name < list.Tools[j].Name })
	var out []toolEntry
	for _, d := range list.Tools {
		if !playwrightToolAllowed(d.Name) {
			continue
		}
		def, err := playwrightNormalize(d)
		if err != nil {
			p.stopProcess()
			return err
		}
		name := d.Name
		readOnly := d.Annotations.ReadOnlyHint == nil || *d.Annotations.ReadOnlyHint
		out = append(out, toolEntry{
			id:  toolID{owner: playwrightMCPOwner, name: name},
			def: def,
			plugin: plugins.AssistantToolDescriptor{
				Owner: playwrightMCPOwner, Def: def, ReadOnly: readOnly,
				Run: func(ctx context.Context, _ *runtime.Runtime, args json.RawMessage, _ string, _ assistant.Options) (assistant.ToolResult, error) {
					return p.call(ctx, name, args)
				},
			},
		})
	}
	if len(out) == 0 {
		p.stopProcess()
		return i18n.Errorf("the Playwright MCP server (%s@%s) listed no known browser_* tool: the pinned version is no longer supported", playwrightMCPPackage, playwrightMCPVersion)
	}
	p.mu.Lock()
	p.tools = out
	p.mu.Unlock()
	return nil
}

// waitProcess reaps the server process once (the readLoop, stopProcess and Stop may all
// reach it; the Once keeps a single Wait, closing stdin first so the StdinPipe goroutine
// ends).
func (p *playwrightPart) waitProcess() error {
	p.mu.Lock()
	if p.stdin != nil {
		_ = p.stdin.Close()
		p.stdin = nil
	}
	p.mu.Unlock()
	p.waitOnce.Do(func() {
		if p.cmd == nil {
			return
		}
		if p.cmd.Process != nil {
			_ = p.cmd.Process.Kill()
		}
		p.waitErr = p.cmd.Wait()
	})
	return p.waitErr
}

// stopProcess reaps a half-started server.
func (p *playwrightPart) stopProcess() {
	_ = p.waitProcess()
}

// readLoop pumps the newline-delimited JSON-RPC answers into the pending requests; the
// process exit fails them all and records the reason.
func (p *playwrightPart) readLoop() {
	sc := bufio.NewScanner(p.stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for sc.Scan() {
		var msg playwrightReply
		line := sc.Bytes()
		if len(line) == 0 || json.Unmarshal(line, &msg) != nil || msg.ID == nil {
			continue
		}
		var id string
		_ = json.Unmarshal(msg.ID, &id)
		p.mu.Lock()
		ch := p.replies[id]
		p.mu.Unlock()
		if ch != nil {
			ch <- msg
		}
	}
	err := sc.Err() // a long tools/list line beyond the 8 MB buffer fails here, not at EOF
	if err == nil {
		if werr := p.waitProcess(); werr != nil {
			err = werr
		}
	}
	p.mu.Lock()
	if err != nil && !p.stopped && p.initErr == nil {
		p.initErr = i18n.Errorf("the Playwright MCP server stopped: %v", err)
	}
	for _, ch := range p.replies {
		close(ch)
	}
	p.replies = map[string]chan playwrightReply{}
	p.stdin = nil
	p.mu.Unlock()
}

// request sends one JSON-RPC call and waits for its answer (short lock: the readLoop
// delivers while the call waits). The caller has already run ensure (launch calls it
// itself, once, without re-entering the Once).
func (p *playwrightPart) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	p.mu.Lock()
	if p.stopped || p.stdin == nil {
		p.mu.Unlock()
		return nil, p.currentErr()
	}
	p.nextID++
	id := fmt.Sprintf("pw-%d", p.nextID)
	ch := make(chan playwrightReply, 1)
	p.replies[id] = ch
	raw, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	_, werr := p.stdin.Write(append(raw, '\n'))
	p.mu.Unlock()
	if werr != nil {
		p.mu.Lock()
		delete(p.replies, id)
		p.mu.Unlock()
		return nil, i18n.Errorf("cannot write to the Playwright MCP server: %v", werr)
	}
	select {
	case <-ctx.Done():
		p.mu.Lock()
		delete(p.replies, id)
		p.mu.Unlock()
		return nil, i18n.New("the Playwright MCP server timed out")
	case reply, ok := <-ch:
		p.mu.Lock()
		delete(p.replies, id)
		p.mu.Unlock()
		if !ok {
			return nil, p.currentErr()
		}
		if reply.Error != nil {
			return nil, i18n.Errorf("the Playwright MCP server answered %s: %s", method, reply.Error.Message)
		}
		return reply.Result, nil
	}
}

func (p *playwrightPart) notify(method string, params any) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stopped || p.stdin == nil {
		return nil
	}
	if params == nil {
		params = map[string]any{}
	}
	raw, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
	_, err := p.stdin.Write(append(raw, '\n'))
	return err
}

// currentErr is the unavailable state to answer with.
func (p *playwrightPart) currentErr() error {
	if p.initErr != nil {
		return p.initErr
	}
	return i18n.New("the Playwright MCP server is not running")
}

// call runs one tool: the scope checks answer before the request reaches the server
// (Step 5), the content items map to ToolResult (text joined, images saved under the
// output dir), and the text is bounded.
func (p *playwrightPart) call(ctx context.Context, name string, rawArgs json.RawMessage) (assistant.ToolResult, error) {
	if err := p.ensure(); err != nil {
		return assistant.ToolResult{}, err
	}
	if !playwrightToolAllowed(name) {
		return assistant.ToolResult{}, i18n.Errorf("the Playwright MCP tool %s is out of the fixed operation set", name)
	}
	var a assistant.Args
	if len(rawArgs) == 0 || string(rawArgs) == "null" {
		a = assistant.Args{}
	} else if err := json.Unmarshal(rawArgs, &a); err != nil {
		return assistant.ToolResult{}, assistant.Usagef("invalid JSON arguments: %.200s", string(rawArgs))
	}
	p.mu.Lock()
	origins := append([]string(nil), p.origins...)
	root := p.rt.Root
	p.mu.Unlock()
	if err := playwrightNavigateCheck(name, a, origins, root); err != nil {
		return assistant.ToolResult{}, err
	}
	if err := playwrightPathCheck(root, a); err != nil {
		return assistant.ToolResult{}, err
	}
	a = playwrightDefaults(name, a)
	result, err := p.request(ctx, "tools/call", map[string]any{"name": name, "arguments": a})
	if err != nil {
		return assistant.ToolResult{}, err
	}
	var call struct {
		Content []struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Data     string `json:"data"`
			MimeType string `json:"mimeType"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(result, &call); err != nil {
		return assistant.ToolResult{}, i18n.New("invalid tools/call answer from the Playwright MCP server")
	}
	var texts []string
	var opened string
	for _, c := range call.Content {
		switch c.Type {
		case "text":
			texts = append(texts, c.Text)
		case "image":
			path, err := p.saveImage(name, c.Data, c.MimeType)
			if err != nil {
				return assistant.ToolResult{}, err
			}
			if opened == "" {
				opened = path
			}
		default:
			return assistant.ToolResult{}, i18n.Errorf("the Playwright MCP server returned an unsupported content type %q", c.Type)
		}
	}
	content := strings.Join(texts, "\n")
	if err := playwrightCheckRedirect(name, content, origins); err != nil {
		return assistant.ToolResult{}, err
	}
	content = assistant.Cut(content, playwrightMaxChars)
	if call.IsError && content == "" {
		// Some pinned builds answer isError with a null content: keep a failure line.
		content = "The Playwright MCP tool " + name + " failed."
	}
	res := assistant.ToolResult{Content: content, Status: "ok", Opened: opened,
		Summary: assistant.T("Playwright test", map[string]any{"tool": name}).Raw()}
	if call.IsError {
		res.Status = "error"
		res.Failure = "error"
		res.Summary = assistant.T("Playwright test failed", map[string]any{"tool": name}).Raw()
	}
	return res, nil
}

// saveImage writes one base64 image content item under the output dir (the scratch
// folder) and returns its path, so the page can open it.
func (p *playwrightPart) saveImage(name, data, mimeType string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return "", i18n.New("the Playwright MCP server sent an invalid base64 image")
	}
	ext := ".png"
	switch {
	case strings.Contains(mimeType, "jpeg"):
		ext = ".jpg"
	case strings.Contains(mimeType, "webp"):
		ext = ".webp"
	}
	if err := os.MkdirAll(p.outputDir, 0o700); err != nil {
		return "", i18n.Errorf("cannot create the output dir %s: %v", p.outputDir, err)
	}
	path := filepath.Join(p.outputDir, fmt.Sprintf("%s-%d%s", name, time.Now().UnixMilli(), ext))
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return "", i18n.Errorf("cannot save the image under %s: %v", p.outputDir, err)
	}
	return path, nil
}

// playwrightNormalize builds the function envelope of one MCP definition (risk R2): the
// inputSchema must be an object schema with a properties object; any other shape is
// refused with a usage error.
func playwrightNormalize(d playwrightToolDef) (assistant.Def, error) {
	var schema struct {
		Type       string                     `json:"type"`
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if err := json.Unmarshal(d.InputSchema, &schema); err != nil || schema.Type != "object" || schema.Properties == nil {
		return assistant.Def{}, assistant.Usagef("the Playwright MCP tool %q has an unsupported inputSchema", d.Name)
	}
	props := map[string]any{}
	for k, raw := range schema.Properties {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			return assistant.Def{}, assistant.Usagef("the Playwright MCP tool %q has an invalid schema for argument %q", d.Name, k)
		}
		props[k] = v
	}
	def := assistant.Func(d.Name, d.Description, props, schema.Required...)
	if err := validateToolDef(def); err != nil {
		return assistant.Def{}, err
	}
	return def, nil
}

// browserOrigins reads the stored per-project allowlist of local test origins
// (s.Store.Path("browser", rt.P.ID)); an absent or invalid file keeps the built-in
// local origins.
func (s *A) browserOrigins(rt *runtime.Runtime) []string {
	out := []string{"http://localhost", "http://localhost:80", "http://127.0.0.1", "http://127.0.0.1:80", "http://[::1]", "http://[::1]:80"}
	raw, err := os.ReadFile(s.Store.Path("browser", rt.P.ID))
	if err != nil {
		return out
	}
	var doc struct {
		Origins []string `json:"origins"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return out
	}
	var keep []string
	for _, o := range doc.Origins {
		o = strings.ToLower(strings.TrimSpace(o))
		if playwrightLocalOrigin(o) && !slices.Contains(keep, o) {
			keep = append(keep, o)
		}
	}
	if len(keep) > 0 {
		return keep
	}
	return out
}

// saveBrowserOrigins writes the allowlist (validated local origins only).
func (s *A) saveBrowserOrigins(rt *runtime.Runtime, origins []string) error {
	path := s.Store.Path("browser", rt.P.ID)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return i18n.Errorf("cannot create %s: %v", filepath.Dir(path), err)
	}
	raw, _ := json.Marshal(map[string]any{"origins": origins})
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return i18n.Errorf("cannot save the browser test allowlist: %v", err)
	}
	return nil
}

// browserUnavailable is the reason the source is not offered to this conversation (nil:
// it may be): the Build mode, the browser capability (as missingFor does for terminal)
// or the harness experiment.
func (s *A) browserUnavailable(rt *runtime.Runtime, c *engine.Chat, name string) error {
	if c.Mode != engine.Build {
		return i18n.New("the Playwright MCP tools are offered in Build mode only")
	}
	if err := s.missingFor(rt, name); err != nil {
		return err
	}
	_, p := s.harness(c, c.Server, c.Model)
	if p == nil || p.Experimental == nil || !p.Experimental.BrowserMCP {
		return i18n.New("the Playwright MCP source is off for this conversation (turn browserMCP on in its harness profile)")
	}
	return nil
}

// playwrightSourceOn gates the offer (Step 4).
func (s *A) playwrightSourceOn(rt *runtime.Runtime, c *engine.Chat) bool {
	return s.browserUnavailable(rt, c, "browser_snapshot") == nil
}

// playwrightEntry resolves one source name for the conversation. Outside the gate, or
// when the part could not start, it answers with the actionable unavailable state (Step
// 6); a saved stub definition keeps the identity stable so the harness denial and the
// profile check see the same id.
func (s *A) playwrightEntry(rt *runtime.Runtime, c *engine.Chat, name string) (toolEntry, bool) {
	if !playwrightToolAllowed(name) {
		return toolEntry{}, false
	}
	def := assistant.Func(name, "Playwright MCP tool (unavailable in this conversation).", nil)
	run := func(ctx context.Context, _ *runtime.Runtime, _ json.RawMessage, _ string, _ assistant.Options) (assistant.ToolResult, error) {
		return assistant.ToolResult{}, s.browserUnavailable(rt, c, name)
	}
	if err := s.browserUnavailable(rt, c, name); err == nil {
		p := s.playwrightPartOf(rt)
		if initErr := p.ensure(); initErr == nil {
			p.mu.Lock()
			for _, entry := range p.tools {
				if entry.def.Name == name {
					p.mu.Unlock()
					return entry, true
				}
			}
			p.mu.Unlock()
			// A name the pinned server does not list: a usage error (risk R1).
			def = assistant.Func(name, "Playwright MCP tool (not listed by the server).", nil)
			unknown := name
			run = func(ctx context.Context, _ *runtime.Runtime, _ json.RawMessage, _ string, _ assistant.Options) (assistant.ToolResult, error) {
				return assistant.ToolResult{}, assistant.Usagef("the Playwright MCP server (%s@%s) does not list %s", playwrightMCPPackage, playwrightMCPVersion, unknown)
			}
			return toolEntry{
				id:     toolID{owner: playwrightMCPOwner, name: name},
				def:    def,
				plugin: plugins.AssistantToolDescriptor{Owner: playwrightMCPOwner, Def: def, ReadOnly: true, Run: run},
			}, true
		}
		def = assistant.Func(name, "Playwright MCP tool (the server is unavailable).", nil)
		run = func(ctx context.Context, _ *runtime.Runtime, _ json.RawMessage, _ string, _ assistant.Options) (assistant.ToolResult, error) {
			p.mu.Lock()
			err := p.currentErr()
			p.mu.Unlock()
			return assistant.ToolResult{}, err
		}
	}
	return toolEntry{
		id:     toolID{owner: playwrightMCPOwner, name: name},
		def:    def,
		plugin: plugins.AssistantToolDescriptor{Owner: playwrightMCPOwner, Def: def, ReadOnly: true, Run: run},
	}, true
}

// playwrightOffered returns the source entries for the catalog, in the part's sorted
// order; an empty list when the conversation may not see them or the server is
// unavailable.
func (s *A) playwrightOffered(rt *runtime.Runtime, c *engine.Chat) []toolEntry {
	if !s.playwrightSourceOn(rt, c) {
		return nil
	}
	p := s.playwrightPartOf(rt)
	if err := p.ensure(); err != nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]toolEntry, len(p.tools))
	copy(out, p.tools)
	return out
}

// toolsSnapshot returns a copy of the normalized definitions, in the sorted order.
func (p *playwrightPart) toolsSnapshot() []toolEntry {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]toolEntry, len(p.tools))
	copy(out, p.tools)
	return out
}

// Stop ends the server process with the project (Stop(false)) or the pod (Stop(true)):
// the child never survives (risk R3).
func (p *playwrightPart) Stop(release bool) {
	p.mu.Lock()
	p.stopped = true
	if p.stdin != nil {
		_ = p.stdin.Close()
		p.stdin = nil
	}
	for _, ch := range p.replies {
		close(ch)
	}
	p.replies = map[string]chan playwrightReply{}
	p.tools = nil
	if p.initErr == nil {
		p.initErr = i18n.New("the project closed: the Playwright MCP server stopped")
	}
	cmd := p.cmd
	p.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	_ = p.waitProcess()
}
