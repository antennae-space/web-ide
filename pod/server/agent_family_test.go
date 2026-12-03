package server

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antennae.space/ide/pod/projects"
)

func fakeACPOnPath(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is needed by the fake agent")
	}
	bin, err := filepath.Abs("../../e2e/bin")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func agentWindow(t *testing.T, s *Server, ts *httptest.Server, project string) *wsClient {
	t.Helper()
	w, err := dial(t, ts, s.Token)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.c.CloseNow() })
	w.call("project.open", map[string]string{"id": project})
	return w
}

func waitAgentPush(t *testing.T, w *wsClient, project, name string, match func(map[string]any) bool) {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case e := <-w.events:
			if e["event"] == name && match(e["data"].(map[string]any)) {
				if e["project"] != project {
					t.Fatalf("%s has the wrong owner: %v", name, e)
				}
				return
			}
		case <-timeout:
			t.Fatalf("no %s from %s", name, project)
		}
	}
}

func TestAgentFamilyGrantsAndEvents(t *testing.T) {
	fakeACPOnPath(t)
	s, ts := newServer(t)
	root, err := s.Projects.Create(projects.Project{Type: "local", Path: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	child, err := s.Projects.PutChild(root.Project, 42, "fixture", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := s.Projects.Create(projects.Project{Type: "local", Path: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	rootWS := agentWindow(t, s, ts, root.ID)
	childWS := agentWindow(t, s, ts, child.ID)
	foreignWS := agentWindow(t, s, ts, foreign.ID)
	create := func(w *wsClient) string {
		return w.call("agents.create", map[string]string{"agent": "claude"})["result"].(map[string]any)["id"].(string)
	}
	rootID, childID, foreignID := create(rootWS), create(childWS), create(foreignWS)
	waitAgentPush(t, rootWS, child.ID, "agents.changed", func(e map[string]any) bool { return e["id"] == childID && e["state"] == "ready" })
	list := rootWS.call("agents.family", nil)["result"].([]any)
	if len(list) != 2 {
		t.Fatalf("main window sessions: %v", list)
	}
	scoped := map[string]string{"id": childID, "project": child.ID}
	rootWS.call("agents.get", scoped)
	if rootWS.callRawIn(child.ID, "agents.get", scoped)["error"] == nil {
		t.Fatal("reading an agent implicitly attached its worktree")
	}
	if rootWS.callRaw("agents.get", map[string]string{"id": foreignID, "project": foreign.ID})["error"] == nil {
		t.Fatal("main window read a session outside its project")
	}

	grants := map[string]mcpGrant{}
	client := func(name, profile string, projects map[string]bool) *mcpClient {
		token := "fixture-agent-family-" + name + "-0123456789abcdef"
		grants[name] = mcpGrant{TokenSHA256: mcpDigest(token), Profile: profile, Projects: projects}
		return &mcpClient{t: t, url: ts.URL, token: token}
	}
	family := client("family", mcpSupervisor, map[string]bool{root.ID: true, foreign.ID: false})
	exactRoot := client("root", mcpSupervisor, map[string]bool{root.ID: false})
	exactChild := client("child", mcpSupervisor, map[string]bool{child.ID: false})
	developer := client("developer", mcpDeveloper, map[string]bool{root.ID: true})
	if err := s.Store.WriteJSON(mcpClients, grants); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		m       *mcpClient
		cwd     string
		visible []string
	}{
		{family, root.Path, []string{rootID, childID}},
		{family, child.Path, []string{rootID, childID}},
		{exactRoot, root.Path, []string{rootID}},
		{exactChild, child.Path, []string{childID}},
	} {
		text, failed := tc.m.tool("agent_list", map[string]any{"cwd": tc.cwd})
		if failed || strings.Count(text, "- id ") != len(tc.visible) || strings.Contains(text, foreignID) {
			t.Fatalf("list from %s: %s", tc.cwd, text)
		}
		for _, id := range tc.visible {
			if strings.Count(text, "- id "+id+" |") != 1 {
				t.Fatalf("want exactly one %s in %q", id, text)
			}
		}
	}
	for _, tool := range []string{"agent_read", "agent_send", "agent_stop"} {
		for _, tc := range []struct {
			m       *mcpClient
			cwd, id string
		}{
			{exactRoot, root.Path, childID},
			{exactChild, child.Path, rootID},
			{family, root.Path, foreignID},
			{developer, root.Path, childID},
		} {
			if text, failed := tc.m.tool(tool, map[string]any{"cwd": tc.cwd, "session": tc.id, "message": "denied"}); !failed {
				t.Fatalf("%s accepted an out-of-scope call: %s", tool, text)
			}
		}
	}
	if text, failed := family.tool("agent_send", map[string]any{"cwd": root.Path, "session": childID, "message": "slow fixture"}); failed {
		t.Fatal(text)
	}
	waitAgentPush(t, rootWS, child.ID, "agents.entry", func(e map[string]any) bool { return e["id"] == childID })
	waitAgentPush(t, rootWS, child.ID, "agents.append", func(e map[string]any) bool { return e["id"] == childID })
	if text, failed := family.tool("agent_read", map[string]any{"cwd": child.Path, "session": childID}); failed || !strings.Contains(text, "tick 1") {
		t.Fatal(text)
	}
	if text, failed := family.tool("agent_send", map[string]any{"cwd": root.Path, "session": childID, "message": "queued fixture"}); failed || !strings.Contains(text, "queued") {
		t.Fatal(text)
	}
	if text, failed := family.tool("agent_stop", map[string]any{"cwd": root.Path, "session": childID}); failed {
		t.Fatal(text)
	}
	waitAgentPush(t, rootWS, child.ID, "agents.changed", func(e map[string]any) bool { return e["id"] == childID && e["state"] == "ready" })
	if text, failed := family.tool("agent_read", map[string]any{"cwd": root.Path, "session": childID}); failed ||
		!strings.Contains(text, "slow fixture") || strings.Contains(text, "queued fixture") {
		t.Fatal(text)
	}

	// The ACP event exception leaves other worktree events and unrelated windows alone.
	s.emitter(child.ID)("fs.changed", nil, "")
	rootWS.call("agents.close", scoped)
	deadline := time.After(5 * time.Second)
rootEvents:
	for {
		select {
		case e := <-rootWS.events:
			if e["project"] == child.ID && e["event"] == "fs.changed" {
				t.Fatal("main window received an unattached worktree's file event")
			}
			if e["project"] == child.ID && e["event"] == "agents.closed" {
				break rootEvents
			}
		case <-deadline:
			t.Fatal("main window missed the worktree session closure")
		}
	}
	s.emitter(foreign.ID)("fixture.barrier", nil, "")
	deadline = time.After(5 * time.Second)
	for {
		select {
		case e := <-foreignWS.events:
			if e["project"] == child.ID {
				t.Fatalf("unrelated window received an event: %v", e)
			}
			if e["event"] == "fixture.barrier" {
				return
			}
		case <-deadline:
			t.Fatal("unrelated window missed its own event")
		}
	}
}

func TestAgentFamilyKeepsWorktreeProcess(t *testing.T) {
	fakeACPOnPath(t)
	dir, sock := t.TempDir(), keeperFor(t)
	s, ts := podAt(t, dir, sock)
	stopped := false
	t.Cleanup(func() {
		if !stopped {
			stopPod(s, ts)
		}
	})
	root, err := s.Projects.Create(projects.Project{Type: "local", Path: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	child, err := s.Projects.PutChild(root.Project, 42, "fixture", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	worktree := agentWindow(t, s, ts, child.ID)
	id := worktree.call("agents.create", map[string]string{"agent": "claude"})["result"].(map[string]any)["id"].(string)
	waitAgentPush(t, worktree, child.ID, "agents.changed", func(e map[string]any) bool { return e["id"] == id && e["state"] == "ready" })
	worktree.call("agents.prompt", map[string]string{"id": id, "text": "slow fixture"})
	waitAgentPush(t, worktree, child.ID, "agents.append", func(e map[string]any) bool { return e["id"] == id })
	before, err := s.Keeper.List(child.ID)
	if err != nil || len(before) != 1 {
		t.Fatalf("initial keeper process: %v, %v", before, err)
	}
	_ = worktree.c.CloseNow()
	stopPod(s, ts)
	stopped = true

	next, restarted := podAt(t, dir, sock)
	t.Cleanup(func() { stopPod(next, restarted) })
	main := agentWindow(t, next, restarted, root.ID)
	list := main.call("agents.family", nil)["result"].([]any)
	if len(list) != 1 {
		t.Fatalf("restored sessions: %v", list)
	}
	info := list[0].(map[string]any)
	if info["id"] != id || info["state"] != "busy" || info["project"] != child.ID {
		t.Fatalf("restored worktree session: %v", info)
	}
	after, err := next.Keeper.List(child.ID)
	if err != nil || len(after) != 1 || after[0].ID != before[0].ID {
		t.Fatalf("keeper process changed: %v, %v", after, err)
	}
	waitAgentPush(t, main, child.ID, "agents.append", func(e map[string]any) bool {
		return e["id"] == id && strings.Contains(e["text"].(string), "tick 4 ")
	})
	main.call("agents.close", map[string]string{"id": id, "project": child.ID})
}
