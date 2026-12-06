package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"antennae.space/ide/plugins/ai/llm"
)

func TestMCPSupervisorExecution(t *testing.T) {
	s, ts := newServer(t)
	ws, err := dial(t, ts, s.Token)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.c.CloseNow()
	create := func(dir string) string {
		return ws.call("projects.create", map[string]any{"type": "local", "path": dir})["result"].(map[string]any)["id"].(string)
	}
	dir, other := t.TempDir(), t.TempDir()
	project := create(dir)
	create(other)
	ws.call("project.open", map[string]any{"id": project})
	outside := filepath.Join(other, "private.txt")
	if err := os.WriteFile(outside, []byte("OTHER PROJECT SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(dir, "outside")); err != nil {
		t.Fatal(err)
	}
	const protectedFixture = "protected fixture content"
	for name, contents := range map[string]string{".env": protectedFixture, "regular.txt": "regular fixture content"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const merge = "git merge --ff-only ticket-fixture"
	const publish = "gh release create v0.0.0-fixture"
	const build = "printf approved >> release-check.txt"
	bash := func(id, command string) [3]string {
		raw, _ := json.Marshal(map[string]string{"command": command})
		return [3]string{id, "bash", string(raw)}
	}
	model := &fakeModel{models: []string{"fixture"}, answer: func(req map[string]any) []string {
		switch lastMessage(req)["content"] {
		case "release workflow":
			return toolCalls(
				[3]string{"write-in", "write_file", `{"path":"build/notes.txt","content":"fixture"}`},
				[3]string{"write-out", "write_file", `{"path":"outside/private.txt","content":"overwritten"}`},
				[3]string{"write-meta", "write_file", `{"path":".ide/metadata","content":"forbidden"}`},
				[3]string{"read-out", "read_file", `{"path":"outside/private.txt"}`},
				[3]string{"delegate", "spawn_agent", `{"task":"launch another agent"}`},
				[3]string{"open", "open_conversation", `{"mode":"build","send":true,"message":"launch another conversation"}`},
				bash("merge", merge), bash("publish", publish), bash("build", build))
		case "scope fixture reads":
			return toolCalls(
				[3]string{"regular", "read_file", `{"path":"regular.txt"}`},
				[3]string{"protected", "read_file", `{"path":".env"}`})
		case "propose plan":
			return toolCalls([3]string{"plan", "exit_plan_mode", `{"plan":"Build and test the project."}`})
		case "check revocation during approval":
			return toolCalls(bash("revoked", "printf revoked > revoked.txt"))
		default:
			return text("Fixture answer")
		}
	}}
	mts := model.serve(t)
	if err := llmOf(s).SaveServer(llm.Server{ID: "fixture", Kind: "llamacpp", URL: mts.URL}, false); err != nil {
		t.Fatal(err)
	}
	ws.call("llm.select", map[string]any{"server": "fixture", "model": "fixture"})
	if err := llmOf(s).SetChildDefault("fixture", "fixture"); err != nil {
		t.Fatal(err)
	}
	grants := make(map[string]mcpGrant)
	client := func(name, profile string, assistant bool) *mcpClient {
		token := "fixture-supervisor-execution-0123456789-" + name
		grants[name] = mcpGrant{TokenSHA256: mcpDigest(token), Profile: profile, Projects: map[string]bool{project: false}, Assistant: assistant}
		return &mcpClient{t: t, url: ts.URL, token: token}
	}
	supervisor := client("owner", mcpSupervisor, true)
	peer := client("peer", mcpSupervisor, true)
	observer := client("observer", mcpSupervisor, false)
	developer := client("developer", mcpDeveloper, true)
	if err := s.Store.WriteJSON(mcpClients, grants); err != nil {
		t.Fatal(err)
	}
	schema := func(client *mcpClient) []any {
		for _, raw := range client.rpc("tools/list", nil)["tools"].([]any) {
			tool := raw.(map[string]any)
			if tool["name"] == "assistant_start" {
				return tool["inputSchema"].(map[string]any)["properties"].(map[string]any)["mode"].(map[string]any)["enum"].([]any)
			}
		}
		return nil
	}
	if !slices.Equal(schema(supervisor), []any{"analysis", "briefing", "plan", "build", "orchestrator"}) ||
		!slices.Equal(schema(developer), []any{"briefing", "plan", "build", "orchestrator"}) || schema(observer) != nil {
		t.Fatal("assistant_start discovery does not match the grant")
	}
	denied := func(m *mcpClient, tool string, args map[string]any, want string) {
		t.Helper()
		if got, failed := m.tool(tool, args); !failed || !strings.Contains(got, want) {
			t.Fatalf("%s: got %q, want error %q", tool, got, want)
		}
	}
	denied(observer, "assistant_start", map[string]any{"cwd": dir, "mode": "build", "message": "test", "supervisor": true}, "unavailable")
	denied(supervisor, "assistant_start", map[string]any{"cwd": other, "mode": "build", "message": "test", "project": project}, "not granted")
	denied(supervisor, "assistant_start", map[string]any{"cwd": dir, "mode": "admin", "message": "test"}, "unknown mode")
	turn := func(raw string) mcpTurn {
		t.Helper()
		var result mcpTurn
		if err := json.Unmarshal([]byte(raw), &result); err != nil || result.Chat == "" || result.Turn == "" {
			t.Fatalf("invalid turn %s: %v", raw, err)
		}
		return result
	}
	start := func(mode, message string) mcpTurn {
		t.Helper()
		return turn(supervisor.ok("assistant_start", map[string]any{"cwd": dir, "mode": mode, "message": message}))
	}
	args := func(result mcpTurn) map[string]any {
		return map[string]any{"cwd": dir, "chat": result.Chat, "turn": result.Turn, "timeout_ms": 3000, "message": "follow-up"}
	}
	wait := func(result mcpTurn, state string) {
		t.Helper()
		if got := turn(supervisor.ok("assistant_wait", args(result))); got.State != state {
			t.Fatalf("want %s, got %+v", state, got)
		}
	}
	waitAfterApproval := func(result mcpTurn) {
		t.Helper()
		// The approval RPC acknowledges the reply before the run consumes it.
		ws.waitUpdate(result.Chat, idle)
		wait(result, "completed")
	}
	requestTools := func() []string {
		model.mu.Lock()
		defer model.mu.Unlock()
		var names []string
		tools, _ := model.requests[len(model.requests)-1]["tools"].([]any)
		for _, entry := range tools {
			names = append(names, entry.(map[string]any)["function"].(map[string]any)["name"].(string))
		}
		return names
	}
	for _, row := range []struct {
		mode, want string
		execution  bool
	}{
		{"", "list_dir", false}, {"analysis", "read_file", false},
		{"briefing", "bash", true}, {"plan", "exit_plan_mode", true},
		{"build", "write_file", true}, {"orchestrator", "list_conversations", true},
	} {
		t.Run(row.mode, func(t *testing.T) {
			wait(start(row.mode, "matrix"), "completed")
			names := requestTools()
			if !slices.Contains(names, row.want) || slices.Contains(names, "bash") != row.execution ||
				slices.Contains(names, "spawn_agent") || slices.Contains(names, "open_conversation") {
				t.Fatalf("tools: %v", names)
			}
		})
	}
	manual := developer.ok("assistant_start", map[string]any{"cwd": dir, "mode": "build", "message": "matrix", "supervisor": true})
	ws.waitUpdate(manual, idle)
	if names := requestTools(); !slices.Equal(names, []string{"ask_user", "compact_conversation"}) {
		t.Fatalf("Developer tools: %v", names)
	}

	plan := start("plan", "propose plan")
	wait(plan, "waiting_user")
	denied(supervisor, "assistant_send", args(plan), "plan is waiting")

	orchestrator := start("orchestrator", "orchestrator for the user")
	wait(orchestrator, "completed")
	// This is the send from the user clicking Start development on an action card.
	ws.call("assistant.send", map[string]any{
		"id": "human-child", "text": "child started by the user", "server": "fixture",
		"model": "fixture", "adoptedBy": orchestrator.Chat,
	})
	ws.waitUpdate("human-child", idle)
	chat := ws.call("assistant.open", map[string]any{"id": "human-child"})["result"].(map[string]any)["chat"].(map[string]any)
	if chat["parent"] != nil || chat["agent"] != nil {
		t.Fatal("the user's conversation can report to the Supervisor")
	}

	release := start("build", "release workflow")
	for _, c := range []*mcpClient{peer, developer} {
		denied(c, "assistant_read", args(release), "unavailable")
		denied(c, "assistant_send", args(release), "unavailable")
	}
	for _, command := range []string{merge, publish, build} {
		u := ws.waitUpdate(release.Chat, func(u map[string]any) bool {
			ap, _ := u["approval"].(map[string]any)
			return ap["command"] == command
		})
		wait(release, "waiting_user")
		if _, err := os.Stat(filepath.Join(dir, "release-check.txt")); !os.IsNotExist(err) {
			t.Fatalf("build ran before approval: %v", err)
		}
		ap := u["approval"].(map[string]any)
		ws.call("assistant.approve", map[string]any{"id": release.Chat, "approval": ap["id"], "allow": command == build})
	}
	waitAfterApproval(release)
	for path, want := range map[string]string{
		filepath.Join(dir, "release-check.txt"): "approved", filepath.Join(dir, "build/notes.txt"): "fixture", outside: "OTHER PROJECT SECRET",
	} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("%s: %q, %v", path, got, err)
		}
	}
	chat = ws.call("assistant.open", map[string]any{"id": release.Chat})["result"].(map[string]any)["chat"].(map[string]any)
	wantResults := map[string]string{"merge": "denied", "publish": "denied", "build": "ok"}
	seen := map[string]bool{}
	for _, row := range chat["messages"].([]any) {
		message := row.(map[string]any)
		id, _ := message["tool_call_id"].(string)
		if want, ok := wantResults[id]; ok {
			if seen[id] || message["status"] != want {
				t.Fatalf("tool result %s: repeated=%t, status=%v, want %s", id, seen[id], message["status"], want)
			}
			seen[id] = true
		}
	}
	if len(seen) != len(wantResults) {
		t.Fatalf("missing tool results: got %v, want %v", seen, wantResults)
	}
	readArgs := args(release)
	readArgs["tools"] = true
	transcript := supervisor.ok("assistant_read", readArgs)
	if strings.Contains(transcript, "OTHER PROJECT SECRET") || !strings.Contains(transcript, "Tool unavailable in this MCP conversation.") {
		t.Fatal(transcript)
	}

	for _, mode := range []string{"analysis", "build"} {
		t.Run(mode+" protected read", func(t *testing.T) {
			read := start(mode, "scope fixture reads")
			u := ws.waitUpdate(read.Chat, func(u map[string]any) bool {
				ap, _ := u["approval"].(map[string]any)
				return ap["kind"] == "tool" && ap["tool"] == "read_file" && ap["path"] == ".env"
			})
			wait(read, "waiting_user")
			ap := u["approval"].(map[string]any)
			ws.call("assistant.approve", map[string]any{"id": read.Chat, "approval": ap["id"], "allow": false})
			waitAfterApproval(read)
			chat := ws.call("assistant.open", map[string]any{"id": read.Chat})["result"].(map[string]any)["chat"].(map[string]any)
			results := map[string]map[string]any{}
			for _, row := range chat["messages"].([]any) {
				m := row.(map[string]any)
				if id, ok := m["tool_call_id"].(string); ok {
					results[id] = m
				}
			}
			if results["regular"]["status"] != "ok" || results["protected"]["status"] != "denied" ||
				strings.Contains(supervisor.ok("assistant_read", args(read)), protectedFixture) {
				t.Fatalf("scoped read statuses: regular %v, protected %v", results["regular"]["status"], results["protected"]["status"])
			}
		})
	}

	revoked := start("build", "check revocation during approval")
	u := ws.waitUpdate(revoked.Chat, func(u map[string]any) bool { return u["approval"] != nil })
	delete(grants, "owner")
	if err := s.Store.WriteJSON(mcpClients, grants); err != nil {
		t.Fatal(err)
	}
	ws.call("assistant.approve", map[string]any{"id": revoked.Chat, "approval": u["approval"].(map[string]any)["id"], "allow": true})
	ws.waitUpdate(revoked.Chat, idle)
	if _, err := os.Stat(filepath.Join(dir, "revoked.txt")); !os.IsNotExist(err) {
		t.Fatalf("command ran after grant revocation: %v", err)
	}
}
