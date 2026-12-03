package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"antennae.space/ide/plugins/ai/engine"
	"antennae.space/ide/plugins/ai/llm"
	"antennae.space/ide/pod/assistant"
)

func TestMCPDelegationResumeAfterRestart(t *testing.T) {
	dir, data, sock := t.TempDir(), t.TempDir(), keeperFor(t)
	marker := filepath.Join(dir, "deploy.log")
	var deployRequests, holdRequests atomic.Int32
	holdStarted := make(chan struct{})
	modelDone := make(chan struct{})
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			writeJSON(w, map[string]any{"data": []map[string]string{{"id": "fixture"}}})
			return
		}
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		var req map[string]any
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		dropNotes(req)
		msgs := req["messages"].([]any)
		var chunks []string
		switch msgs[1].(map[string]any)["content"] {
		case "Deploy fixture":
			deployRequests.Add(1)
			if lastMessage(req)["role"] == "user" {
				chunks = toolCalls([3]string{"deploy", "bash", `{"command":"echo deployed >> deploy.log; sleep 60"}`})
			} else {
				m := lastMessage(req)
				if m["tool_call_id"] != "deploy" || !strings.Contains(fmt.Sprint(m["content"]), "Interrupted") {
					t.Errorf("missing interrupted tool result: %v", m)
				}
				chunks = text("Deployment reviewed")
			}
		case "Hold the MCP slot":
			if holdRequests.Add(1) == 1 {
				close(holdStarted)
				select {
				case <-r.Context().Done():
				case <-modelDone:
				}
				return
			}
			chunks = text("Follow-up finished")
		case "Use the peer slot":
			chunks = text("Peer turn finished")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, chunk := range chunks {
			fmt.Fprintf(w, "data: %s\n\n", chunk)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer func() {
		close(modelDone)
		model.Close()
	}()

	const ownerToken = "delegation-resume-fixture-owner-0123456789"
	const peerToken = "delegation-resume-fixture-peer-0123456789"
	readTurn := func(raw string) mcpTurn {
		t.Helper()
		var turn mcpTurn
		if err := json.Unmarshal([]byte(raw), &turn); err != nil || turn.Chat == "" || turn.Turn == "" {
			t.Fatalf("invalid delegation: %s (%v)", raw, err)
		}
		return turn
	}
	args := func(t mcpTurn) map[string]any {
		return map[string]any{"cwd": dir, "chat": t.Chat, "turn": t.Turn, "timeout_ms": 3000}
	}
	s1, ts1 := podAt(t, data, sock)
	stopped := false
	t.Cleanup(func() {
		if !stopped {
			stopPod(s1, ts1)
		}
	})
	ui, err := dial(t, ts1, s1.Token)
	if err != nil {
		t.Fatal(err)
	}
	defer ui.c.CloseNow()
	project := ui.call("projects.create", map[string]any{"type": "local", "path": dir})["result"].(map[string]any)["id"].(string)
	ui.call("project.open", map[string]any{"id": project})
	if err := llmOf(s1).SaveServer(llm.Server{ID: "fixture", Kind: "llamacpp", URL: model.URL, Parallel: 2}, false); err != nil {
		t.Fatal(err)
	}
	ui.call("llm.select", map[string]any{"server": "fixture", "model": "fixture"})
	grants := map[string]mcpGrant{
		"owner": {TokenSHA256: mcpDigest(ownerToken), Profile: mcpSupervisor, Projects: map[string]bool{project: false}, Assistant: true},
		"peer":  {TokenSHA256: mcpDigest(peerToken), Profile: mcpSupervisor, Projects: map[string]bool{project: false}, Assistant: true},
	}
	if err := s1.Store.WriteJSON(mcpClients, grants); err != nil {
		t.Fatal(err)
	}

	owner := &mcpClient{t: t, url: ts1.URL, token: ownerToken}
	start := func(message string) mcpTurn {
		return readTurn(owner.ok("assistant_start", map[string]any{"cwd": dir, "message": message, "mode": "build"}))
	}
	deploy := start("Deploy fixture")
	update := ui.waitUpdate(deploy.Chat, func(u map[string]any) bool { return u["approval"] != nil })
	ui.call("assistant.approve", map[string]any{"id": deploy.Chat, "approval": update["approval"].(map[string]any)["id"], "allow": true})
	waitFor(t, "deployment command started", func() bool {
		_, err := os.Stat(marker)
		loc, _, _ := aiOf(s1).ChatLoc(project)
		raw, _ := llmOf(s1).GetChat(loc, deploy.Chat)
		var saved engine.Chat
		return err == nil && json.Unmarshal(raw, &saved) == nil && saved.Running != nil && saved.Running.Proc != ""
	})
	stopPod(s1, ts1)
	stopped = true

	s2, ts2 := podAt(t, data, sock)
	defer stopPod(s2, ts2)
	owner.url = ts2.URL
	peer := &mcpClient{t: t, url: ts2.URL, token: peerToken}
	assertDenied := func(client *mcpClient, turn mcpTurn, want string) {
		t.Helper()
		if got, failed := client.tool("assistant_resume", args(turn)); !failed || !strings.Contains(got, want) {
			t.Fatalf("assistant_resume: got %q, want error %q", got, want)
		}
	}
	saved := chatOf(t, s2, project, deploy.Chat)
	if len(saved) != 4 || saved[3]["error"] != "Interrupted: the pod stopped." || deployRequests.Load() != 1 {
		t.Fatalf("startup replayed or lost the interrupted deployment: %v, %d model requests", saved, deployRequests.Load())
	}
	if got := readTurn(owner.ok("assistant_wait", args(deploy))); got.State != "failed" {
		t.Fatal(got)
	}
	assertDenied(peer, deploy, "conversation is unavailable")
	hold := start("Hold the MCP slot")
	waitFor(t, "other delegation started", func() bool {
		select {
		case <-holdStarted:
			return true
		default:
			return false
		}
	})
	assertDenied(owner, deploy, hold.Chat+", turn "+hold.Turn)
	assertDenied(owner, hold, "only a failed or cancelled")
	peerTurn := readTurn(peer.ok("assistant_start", map[string]any{"cwd": dir, "message": "Use the peer slot", "mode": "build"}))
	if got := readTurn(peer.ok("assistant_wait", args(peerTurn))); got.State != "completed" {
		t.Fatal(got)
	}

	ui2, err := dial(t, ts2, s2.Token)
	if err != nil {
		t.Fatal(err)
	}
	defer ui2.c.CloseNow()
	ui2.call("project.open", map[string]any{"id": project})
	ui2.call("assistant.resume", map[string]any{"id": deploy.Chat, "turn": deploy.Turn})
	done := ui2.waitUpdate(deploy.Chat, idle)
	resumed := deploy
	resumed.Turn = done["delegationTurn"].(string)
	if got := readTurn(owner.ok("assistant_wait", args(resumed))); got.State != "completed" || got.Answer != "Deployment reviewed" || got.Turn == deploy.Turn {
		t.Fatal(got)
	}
	if content, err := os.ReadFile(marker); err != nil || string(content) != "deployed\n" || deployRequests.Load() != 2 {
		t.Fatalf("deployment was replayed: %q, %v, %d model requests", content, err, deployRequests.Load())
	}
	assertDenied(owner, deploy, "conversation is unavailable")
	if got := ui2.callRawIn("", "assistant.resume", map[string]any{"id": deploy.Chat, "turn": deploy.Turn}); got["error"] == nil {
		t.Fatalf("the IDE accepted a stale resume: %v", got)
	}
	owner.ok("assistant_stop", args(hold))
	if got := readTurn(owner.ok("assistant_wait", args(hold))); got.State != "cancelled" {
		t.Fatal(got)
	}
	retried := readTurn(owner.ok("assistant_resume", args(hold)))
	if got := readTurn(owner.ok("assistant_wait", args(retried))); got.State != "completed" || got.Chat != hold.Chat || got.Turn == hold.Turn {
		t.Fatal(got)
	}

	// A crash can leave a saved turn without a journal entry. The first authorized
	// wait persists the recovery and concurrent resumes can consume that turn once.
	loc, _, err := aiOf(s2).ChatLoc(project)
	if err != nil {
		t.Fatal(err)
	}
	stale := mcpTurn{Chat: "orphan-delegation", Turn: "old-turn"}
	c := &engine.Chat{ID: stale.Chat, Server: "fixture", Model: "fixture", Mode: engine.Build,
		MCPOwner: "client:owner", MCPProject: project,
		Delegation: &engine.Delegation{SupervisorExecution: true, Turn: stale.Turn, State: "running"},
		Messages:   []*engine.Message{{Role: "user", Content: assistant.String("Hold the MCP slot")}}}
	if err := saveTestChat(s2, loc, c); err != nil {
		t.Fatal(err)
	}
	assertDenied(peer, stale, "conversation is unavailable")
	if got := chatOf(t, s2, project, stale.Chat); len(got) != 1 {
		t.Fatalf("a peer changed the interrupted chat: %v", got)
	}
	if got := readTurn(owner.ok("assistant_wait", args(stale))); got.State != "failed" {
		t.Fatal(got)
	}
	if got := chatOf(t, s2, project, stale.Chat); len(got) != 2 || got[1]["error"] != "Interrupted: the pod stopped." {
		t.Fatalf("the interrupted turn was not saved: %v", got)
	}
	begin, results := make(chan struct{}), make(chan string, 2)
	for range 2 {
		go func() {
			<-begin
			client := &mcpClient{t: t, url: ts2.URL, token: ownerToken}
			got, failed := client.tool("assistant_resume", args(stale))
			if failed {
				results <- ""
				return
			}
			results <- got
		}()
	}
	close(begin)
	first, second := <-results, <-results
	if (first == "") == (second == "") {
		t.Fatalf("expected exactly one accepted resume: %q and %q", first, second)
	}
	if got := readTurn(owner.ok("assistant_wait", args(readTurn(first+second)))); got.State != "completed" || holdRequests.Load() != 3 {
		t.Fatalf("duplicate or lost resume: %+v, %d requests", got, holdRequests.Load())
	}
}

func TestDelegationRestartWithoutKeeper(t *testing.T) {
	dir, data := t.TempDir(), t.TempDir()
	s1, ts1 := podAt(t, data, "")
	defer func() {
		if s1 != nil {
			stopPod(s1, ts1)
		}
	}()
	ws, err := dial(t, ts1, s1.Token)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.c.CloseNow()
	project := ws.call("projects.create", map[string]any{"type": "local", "path": dir})["result"].(map[string]any)["id"].(string)
	loc, root, err := aiOf(s1).ChatLoc(project)
	if err != nil {
		t.Fatal(err)
	}
	rows := []struct {
		id, state, want, err string
		running              *engine.Running
		approval             *engine.Approval
	}{
		{id: "approval", state: "waiting_user", want: "failed", err: "Interrupted: the pod stopped.", approval: &engine.Approval{}},
		{id: "stopping", state: "stopping", want: "cancelled", err: "Stopped."},
		{id: "completed", state: "completed", want: "completed", running: &engine.Running{}},
		{id: "question", state: "waiting_user", want: "waiting_user"},
	}
	var entries []map[string]any
	for _, row := range rows {
		c := &engine.Chat{ID: row.id, Running: row.running, Approval: row.approval,
			Delegation: &engine.Delegation{Turn: "saved-turn", State: row.state}}
		if err := saveTestChat(s1, loc, c); err != nil {
			t.Fatal(err)
		}
		entry := map[string]any{"id": row.id, "loc": loc, "root": root, "project": project}
		entries = append(entries, entry, entry)
	}
	stopPod(s1, ts1)
	s1 = nil
	journal, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "running.json"), journal, 0o600); err != nil {
		t.Fatal(err)
	}
	s2, ts2 := podAt(t, data, "")
	defer stopPod(s2, ts2)
	for _, row := range rows {
		var saved engine.Chat
		raw, err := llmOf(s2).GetChat(loc, row.id)
		if err != nil || json.Unmarshal(raw, &saved) != nil {
			t.Fatalf("%s: missing saved delegation: %v", row.id, err)
		}
		if saved.Delegation == nil || saved.Delegation.State != row.want || saved.Running != nil || saved.Approval != nil {
			t.Fatalf("%s: wrong state after restart: %s", row.id, raw)
		}
		if row.err == "" && len(saved.Messages) != 0 ||
			row.err != "" && (len(saved.Messages) != 1 || saved.Messages[0].Error != row.err) {
			t.Fatalf("%s: wrong messages after restart: %s", row.id, raw)
		}
	}
}
