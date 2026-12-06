package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"antennae.space/ide/plugins/ai/engine"
	"antennae.space/ide/plugins/ai/llm"
	"antennae.space/ide/pod/assistant"
)

const (
	familyToken   = "mcp-test-family-supervisor-0123456789"
	wtToken       = "mcp-test-worktree-supervisor-0123456789"
	rootToken     = "mcp-test-rootonly-supervisor-0123456789"
	noAssistToken = "mcp-test-noassistant-supervisor-0123456789"
	foreignToken  = "mcp-test-foreign-supervisor-0123456789"
)

// A Supervisor with an Assistant grant lists, reads and steers the conversations a ticket
// links in its granted project, including a conversation that survived a pod restart. It
// stays out of the conversations of another credential, of a sub-agent, of a chat with no
// ticket, of an ungranted project, and of a worktree outside its grant.
func TestMCPSupervisorTicketConversations(t *testing.T) {
	sock := keeperFor(t)
	data, dir, otherDir := t.TempDir(), t.TempDir(), t.TempDir()
	var mu sync.Mutex
	var asked []map[string]any
	release := make(chan struct{})
	var releaseOnce sync.Once
	finish := func() { releaseOnce.Do(func() { close(release) }) }
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			writeJSON(w, map[string]any{"data": []map[string]any{
				{"id": "m", "capabilities": map[string]bool{"function_calling": true}}}})
		case "/v1/chat/completions":
			var req map[string]any
			_ = json.NewDecoder(r.Body).Decode(&req)
			dropNotes(req)
			mu.Lock()
			asked = append(asked, req)
			hold := strings.Contains(fmt.Sprint(req["messages"]), "Steer after restart")
			mu.Unlock()
			if hold {
				select {
				case <-release:
				case <-r.Context().Done():
					return
				}
			}
			w.Header().Set("Content-Type", "text/event-stream")
			for _, chunk := range text("Steered answer") {
				fmt.Fprintf(w, "data: %s\n\n", chunk)
			}
			fmt.Fprint(w, "data: [DONE]\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(model.Close)
	t.Cleanup(finish)
	// offeredTools is the tool set of the last model request.
	offeredTools := func() []string {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		last := asked[len(asked)-1]
		var names []string
		for _, raw := range last["tools"].([]any) {
			names = append(names, raw.(map[string]any)["function"].(map[string]any)["name"].(string))
		}
		return names
	}

	s, ts := podAt(t, data, sock)
	a, _ := dial(t, ts, "secret-token-0123456789abcdef0123")
	create := func(path string) string {
		t.Helper()
		return a.call("projects.create", map[string]any{"type": "local", "path": path})["result"].(map[string]any)["id"].(string)
	}
	rootID, otherID := create(dir), create(otherDir)
	a.call("project.open", map[string]any{"id": rootID})
	root, _ := s.Projects.Get(rootID)
	wt42, wt43 := filepath.Join(dir, ".ide", "worktrees", "42-ticket"), filepath.Join(dir, ".ide", "worktrees", "43-ticket")
	for _, d := range []string{wt42, wt43} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	child42, err := s.Projects.PutChild(root, 42, "Ticket 42 worktree", wt42)
	if err != nil {
		t.Fatal(err)
	}
	child43, err := s.Projects.PutChild(root, 43, "Ticket 43 worktree", wt43)
	if err != nil {
		t.Fatal(err)
	}
	if err := llmOf(s).SaveServer(llm.Server{ID: "fixture", Name: "Fixture", URL: model.URL, Kind: "llamacpp"}, false); err != nil {
		t.Fatal(err)
	}

	// Exercise the AI plugin against the Kanban's current chat list, separately
	// from the transcript metadata saved below.
	links := map[int64]map[string]string{
		42: {"dev42": "dev", "bydev": "correction", "plan42": "briefing", "subagent": "dev"},
		43: {"dev43": "dev", "wrongticket": "dev"},
	}
	goalChecked := false
	installKanban := func(s *Server) {
		s.handle("kanban.assistantTool", func(_ context.Context, _ *Client, _ json.RawMessage) (any, error) {
			mu.Lock()
			defer mu.Unlock()
			goalChecked = true
			return nil, fmt.Errorf("unexpected Kanban mutation")
		})
		s.handle("kanban.get", func(_ context.Context, c *Client, raw json.RawMessage) (any, error) {
			var a struct{ ID int64 }
			if err := json.Unmarshal(raw, &a); err != nil {
				return nil, err
			}
			mu.Lock()
			defer mu.Unlock()
			if c.project != rootID || links[a.ID] == nil {
				return nil, fmt.Errorf("ticket not found")
			}
			var chats []map[string]string
			for chat, role := range links[a.ID] {
				chats = append(chats, map[string]string{"chatId": chat, "role": role})
			}
			return map[string]any{"id": a.ID, "chatList": chats}, nil
		})
	}
	installKanban(s)

	loc, _, _ := aiOf(s).ChatLoc(rootID)
	link := func(id int64, role, project string) *engine.TicketLink {
		return &engine.TicketLink{ID: id, Role: role, Project: project}
	}
	save := func(c *engine.Chat) {
		t.Helper()
		if err := saveTestChat(s, loc, c); err != nil {
			t.Fatal(err)
		}
	}
	// Six steps, so that a bounded read shows a window of four messages each time.
	dev := &engine.Chat{ID: "dev42", Title: "#42 Development · Ticket fixture", Server: "fixture", Model: "m",
		Mode: engine.Build, Ticket: link(42, "dev", child42.ID)}
	for i := 1; i <= 6; i++ {
		step := fmt.Sprintf("Step %d", i)
		dev.Messages = append(dev.Messages, &engine.Message{Role: "user", Content: assistant.String(step), Display: step})
		dev.Messages = append(dev.Messages, &engine.Message{Role: "assistant", Content: assistant.String(fmt.Sprintf("Answer %d", i))})
	}
	save(dev)
	save(&engine.Chat{ID: "dev43", Title: "#43 Development · Other ticket", Server: "fixture", Model: "m",
		Mode: engine.Build, Ticket: link(43, "dev", child43.ID)})
	save(&engine.Chat{ID: "plan42", Title: "#42 Briefing", Server: "fixture", Model: "m",
		Mode: engine.Briefing, Ticket: link(42, "briefing", rootID)})
	save(&engine.Chat{ID: "plain1", Title: "Plain", Server: "fixture", Model: "m", Mode: engine.Build})
	save(&engine.Chat{ID: "bydev", Title: "Developer development", Server: "fixture", Model: "m",
		Mode: engine.Build, MCPOwner: "managed:" + child42.ID, MCPProject: child42.ID,
		MCPDevelopment: true, Ticket: link(42, "correction", child42.ID)})
	for id, ticket := range map[string]int64{"unlinked": 42, "wrongticket": 42, "missingticket": 44} {
		save(&engine.Chat{ID: id, Title: id, Server: "fixture", Model: "m",
			Mode: engine.Build, Ticket: link(ticket, "dev", child42.ID)})
	}

	save(&engine.Chat{ID: "subagent", Title: "Sub-agent", Server: "fixture", Model: "m",
		Mode: engine.Build, Parent: "dev42", Agent: &engine.SubAgent{Task: "check", Status: engine.AgentRunning},
		Ticket: link(42, "dev", child42.ID)})
	save(&engine.Chat{ID: "deleg", Title: "ACP delegation", Server: "fixture", Model: "m",
		Mode: engine.Plan, MCPOwner: "acp:" + child42.ID + ":a1b2c3d4e5f6", MCPProject: child42.ID,
		Delegation: &engine.Delegation{Parent: "a1b2c3d4e5f6", Turn: "t1", State: "completed"},
		Messages:   []*engine.Message{{Role: "user", Content: assistant.String("Delegated prompt"), Display: "Delegated prompt"}}})

	grants := map[string]mcpGrant{
		"family":   {TokenSHA256: mcpDigest(familyToken), Profile: mcpSupervisor, Projects: map[string]bool{rootID: true}, Assistant: true},
		"worktree": {TokenSHA256: mcpDigest(wtToken), Profile: mcpSupervisor, Projects: map[string]bool{child42.ID: false}, Assistant: true},
		"rootonly": {TokenSHA256: mcpDigest(rootToken), Profile: mcpSupervisor, Projects: map[string]bool{rootID: false}, Assistant: true},
		"noassist": {TokenSHA256: mcpDigest(noAssistToken), Profile: mcpSupervisor, Projects: map[string]bool{rootID: true}},
		"foreign":  {TokenSHA256: mcpDigest(foreignToken), Profile: mcpSupervisor, Projects: map[string]bool{otherID: true}, Assistant: true},
	}
	if err := s.Store.WriteJSON(mcpClients, grants); err != nil {
		t.Fatal(err)
	}

	client := func(token, url string) *mcpClient { return &mcpClient{t: t, url: url, token: token} }
	family, worktree, rootonly, noassist, foreign :=
		client(familyToken, ts.URL), client(wtToken, ts.URL), client(rootToken, ts.URL),
		client(noAssistToken, ts.URL), client(foreignToken, ts.URL)
	list := func(m *mcpClient, cwd string) string {
		t.Helper()
		return m.ok("assistant_list", map[string]any{"cwd": cwd})
	}
	read := func(m *mcpClient, cwd, chat string, last, offset int) string {
		t.Helper()
		return m.ok("assistant_read", map[string]any{"cwd": cwd, "chat": chat, "last": last, "offset": offset})
	}
	wants := func(got string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Fatalf("missing %q in %q", w, got)
			}
		}
	}
	absent := func(got string, want ...string) {
		t.Helper()
		for _, w := range want {
			if strings.Contains(got, w) {
				t.Fatalf("shows %q in %q", w, got)
			}
		}
	}
	denied := func(m *mcpClient, name string, args map[string]any, want string) {
		t.Helper()
		got, failed := m.tool(name, args)
		if !failed || !strings.Contains(got, want) {
			t.Fatalf("%s: %q", name, got)
		}
	}

	// F1. The family grant sees the conversations a ticket links, whoever started them, in its
	// worktrees and in the main project.
	got := list(family, wt42)
	wants(got, "dev42", "dev43", "plan42", "deleg", "bydev", "ticket #42")
	absent(got, "plain1", "subagent", "unlinked", "wrongticket", "missingticket")

	// F2. A bounded read shows a window and gives the offset of the older part.
	first := read(family, wt42, "dev42", 4, 0)
	wants(first, "## User\nStep 5", "## Assistant\nAnswer 6",
		"(showing messages 9-12 of 12 · read the older part with offset=4)")
	absent(first, "Answer 3", "Step 2")
	second := read(family, wt42, "dev42", 4, 4)
	wants(second, "## Assistant\nAnswer 3", "## User\nStep 4", "read the older part with offset=8")
	absent(second, "Answer 6", "Step 1")
	third := read(family, wt42, "dev42", 4, 8)
	wants(third, "## User\nStep 1", "## Assistant\nAnswer 2", "(showing messages 1-4 of 12)")
	absent(third, "Answer 5")

	// F3. Out of scope: a chat with no ticket, and a sub-agent of a conversation.
	for _, chat := range []string{"plain1", "subagent", "unlinked", "wrongticket", "missingticket"} {
		for _, tool := range []string{"assistant_read", "assistant_send"} {
			denied(family, tool, map[string]any{"cwd": wt42, "chat": chat, "message": "should be refused"}, "conversation is unavailable")
		}
	}
	wants(read(family, wt42, "bydev", 2, 0), "Developer development")

	// F4. The Supervisor steers the ticket conversation in its worktree, and the conversation
	// keeps its own project and tool set.
	sent := family.ok("assistant_send", map[string]any{"cwd": wt42, "chat": "dev42", "message": "Supervisor steer"})
	wants(sent, "Message sent")
	waitFor(t, "the steered turn ends", func() bool { return !aiOf(s).Running("dev42") })
	saved, err := llmOf(s).GetChat(loc, "dev42")
	if err != nil {
		t.Fatal(err)
	}
	var savedChat engine.Chat
	if json.Unmarshal(saved, &savedChat) != nil {
		t.Fatal("the steered transcript is not saved")
	}
	if savedChat.MCPProject != "" {
		t.Fatalf("the conversation of the user took the MCP project: %+v", savedChat)
	}
	if !slices.Contains(offeredTools(), "bash") {
		t.Fatalf("the conversation lost its tools: %v", offeredTools())
	}
	wants(read(family, wt42, "dev42", 4, 0), "Supervisor steer", "Steered answer", "MCP client")

	// F5. A Supervisor granted one worktree reads its ticket conversations, not the others.
	got = list(worktree, wt42)
	wants(got, "dev42", "deleg", "bydev")
	absent(got, "plan42", "dev43", "plain1", "subagent")
	denied(worktree, "assistant_read", map[string]any{"cwd": wt42, "chat": "plan42"}, "conversation is unavailable")
	denied(worktree, "assistant_read", map[string]any{"cwd": wt42, "chat": "dev43"}, "conversation is unavailable")
	wants(read(worktree, wt42, "dev42", 2, 0), "Steered answer")

	// F6. A grant on the main project only sees its conversations, not those of a worktree,
	// and one without the Assistant has no conversation tool.
	got = list(rootonly, dir)
	wants(got, "plan42")
	absent(got, "dev42", "plain1", "bydev", "deleg")
	wants(read(rootonly, dir, "plan42", 2, 0), "#42 Briefing")
	denied(rootonly, "assistant_read", map[string]any{"cwd": dir, "chat": "dev42"}, "conversation is unavailable")
	denied(rootonly, "assistant_list", map[string]any{"cwd": wt42}, "not granted")
	for _, name := range []string{"assistant_list", "assistant_read", "assistant_send"} {
		denied(noassist, name, map[string]any{"cwd": wt42, "chat": "dev42", "message": "hi"}, "unavailable to this MCP profile")
	}
	denied(foreign, "assistant_read", map[string]any{"cwd": wt42, "chat": "dev42"}, "not granted")

	// F7. A Developer keeps its scoped access, and no inspection of a delegation it does not
	// own. The Supervisor is not given a shell command tool.
	rootDev, childDev := newMCPClient(t, s, ts.URL, rootID), newMCPClient(t, s, ts.URL, child42.ID)
	wants(read(rootDev, dir, "plan42", 2, 0), "#42 Briefing")
	wants(read(childDev, wt42, "dev42", 2, 0), "Steered answer")
	denied(childDev, "assistant_read", map[string]any{"cwd": wt42, "chat": "plan42"}, "conversation is unavailable")
	if got := list(childDev, wt42); strings.Contains(got, "deleg") {
		t.Fatalf("a Developer credential reads a delegation it does not own: %q", got)
	}
	if tools := worktree.rpc("tools/list", nil)["tools"].([]any); slices.ContainsFunc(tools,
		func(t any) bool { return t.(map[string]any)["name"] == "run_saved_command" }) {
		t.Fatal("the Supervisor is given a shell command tool")
	}

	// Todo uses the existing Assistant read and steer grants, and has no Kanban side effect.
	todoArgs := func(cwd, chat, action string, change map[string]any) map[string]any {
		args := map[string]any{"cwd": cwd, "chat": chat, "action": action}
		if change != nil {
			args["change"] = change
		}
		return args
	}
	todo := func(m *mcpClient, chat, action string, change map[string]any) string {
		t.Helper()
		return m.ok("assistant_todo", todoArgs(wt42, chat, action, change))
	}
	denied(noassist, "assistant_todo", todoArgs(wt42, "dev42", "list", nil), "unavailable to this MCP profile")
	denied(childDev, "assistant_todo", todoArgs(wt42, "dev42", "enable", nil), "unavailable to this MCP profile")
	denied(rootonly, "assistant_todo", todoArgs(dir, "dev42", "list", nil), "conversation is unavailable")
	denied(worktree, "assistant_todo", todoArgs(wt42, "dev43", "enable", nil), "conversation is unavailable")
	denied(family, "assistant_todo", todoArgs(wt42, "subagent", "enable", nil), "conversation is unavailable")
	denied(family, "assistant_todo", todoArgs(wt42, "deleg", "enable", nil), "conversation is unavailable")
	wants(todo(family, "deleg", "list", nil), `"revision":0`)
	wants(todo(family, "dev42", "enable", nil), `"revision":1`)
	wants(todo(worktree, "dev42", "add", map[string]any{"title": "Supervisor fixture", "goal": 42}), `"task_id":1`)
	wants(todo(family, "dev42", "update", map[string]any{"task_id": 1, "status": "completed"}), `"revision":3`)
	wants(todo(family, "dev42", "list", nil), `"title":"Supervisor fixture"`, `"status":"completed"`, `"goal":42`)
	wants(todo(family, "bydev", "list", nil), `"revision":0`)
	mu.Lock()
	mutated := goalChecked
	mu.Unlock()
	if mutated || aiOf(s).Running("dev42") {
		t.Fatal("Todo must leave Kanban and Assistant execution unchanged")
	}

	// F8. The same access after a pod restart: the grant and the ticket link come from the
	// persisted project and the current Kanban link.
	stopPod(s, ts)
	s2, ts2 := podAt(t, data, sock)
	installKanban(s2)
	family2, foreign2 := client(familyToken, ts2.URL), client(foreignToken, ts2.URL)
	got = list(family2, wt42)
	wants(got, "dev42", "plan42", "bydev")
	absent(got, "plain1", "subagent", "unlinked", "wrongticket", "missingticket")
	wants(read(family2, wt42, "dev42", 4, 0), "Supervisor steer", "Steered answer")
	wants(todo(family2, "dev42", "list", nil), `"title":"Supervisor fixture"`, `"status":"completed"`)
	sent = family2.ok("assistant_send", map[string]any{"cwd": wt42, "chat": "dev42", "message": "Steer after restart"})
	wants(sent, "Message sent")
	denied(foreign2, "assistant_list", map[string]any{"cwd": wt42}, "not granted")
	// Removing a link takes effect even though the chat still carries its Ticket metadata.
	mu.Lock()
	delete(links[42], "dev42")
	mu.Unlock()
	absent(list(family2, wt42), "dev42")
	denied(family2, "assistant_todo", todoArgs(wt42, "dev42", "list", nil), "conversation is unavailable")
	denied(family2, "assistant_todo", todoArgs(wt42, "dev42", "remove", map[string]any{"task_id": 1}), "conversation is unavailable")
	for _, tool := range []string{"assistant_read", "assistant_send"} {
		denied(family2, tool, map[string]any{"cwd": wt42, "chat": "dev42", "message": "should be refused"}, "conversation is unavailable")
	}

	finish()
	waitFor(t, "the turn after the restart ends", func() bool { return !aiOf(s2).Running("dev42") })
	denied(family2, "assistant_send", map[string]any{"cwd": wt42, "chat": "dev42", "message": "stale idle link"}, "conversation is unavailable")

}
