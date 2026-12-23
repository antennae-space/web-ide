package ai

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"antennae.space/ide/plugins/ai/engine"
	"antennae.space/ide/pod/assistant"
	"antennae.space/ide/pod/fsx"
)

// The Permission mode says what the assistant may do without asking: Manual asks for every
// action with an effect, Safe keeps the free zone (the default), Yolo accepts automatically
// apart from the secret class.

func TestPermissionAsks(t *testing.T) {
	cases := []struct {
		mode, kind string
		free       bool
		secret     bool
		asks       bool
	}{
		// Manual asks for every action with an effect, even inside the free zone.
		{engine.PermissionManual, "edit", true, false, true},
		{engine.PermissionManual, "command", true, false, true},
		{engine.PermissionManual, "tool", true, false, true},
		// Reads never reach the helper; when they do, they stay free.
		{engine.PermissionManual, "read", true, false, false},
		{engine.PermissionSafe, "read", true, false, false},
		{engine.PermissionYolo, "read", true, false, false},
		// Safe keeps today's rules: the free zone, already narrowed by the taint.
		{engine.PermissionSafe, "edit", true, false, false},
		{engine.PermissionSafe, "edit", false, false, true},
		{engine.PermissionSafe, "command", true, false, false},
		{engine.PermissionSafe, "command", false, false, true},
		{engine.PermissionSafe, "tool", true, false, false},
		{engine.PermissionSafe, "tool", false, false, true},
		// Yolo accepts automatically, apart from the secret class.
		{engine.PermissionYolo, "edit", true, false, false},
		{engine.PermissionYolo, "command", false, false, false},
		{engine.PermissionYolo, "tool", false, false, false},
		{engine.PermissionYolo, "edit", true, true, true},
		{engine.PermissionYolo, "command", true, true, true},
		{engine.PermissionYolo, "tool", true, true, true},
		// An empty mode is Safe.
		{"", "edit", true, false, false},
		{"", "command", false, false, true},
	}
	for _, c := range cases {
		if got := permissionAsks(c.mode, c.kind, c.free, c.secret); got != c.asks {
			t.Errorf("%s %s free=%v secret=%v: asks %v, want %v", c.mode, c.kind, c.free, c.secret, got, c.asks)
		}
	}
}

func TestPermissionModeOfSavedAndInherited(t *testing.T) {
	if permissionModeOf(&engine.Chat{}) != engine.PermissionSafe {
		t.Fatal("an empty conversation defaults to Safe")
	}
	parent := &engine.Chat{ID: "p", PermissionMode: engine.PermissionYolo}
	data, err := json.Marshal(parent)
	if err != nil {
		t.Fatal(err)
	}
	var c engine.Chat
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatal(err)
	}
	if c.PermissionMode != engine.PermissionYolo {
		t.Fatalf("the saved mode comes back on reload: %q", c.PermissionMode)
	}
	child := &engine.Chat{ID: "c", Parent: "p", PermissionMode: parent.PermissionMode}
	if permissionModeOf(child) != engine.PermissionYolo {
		t.Fatalf("the child inherits the parent's mode: %q", permissionModeOf(child))
	}
	u := updateOf(&engine.Chat{ID: "p", PermissionMode: engine.PermissionManual}, "idle", 0, -1)
	if u.PermissionMode != engine.PermissionManual {
		t.Fatalf("the update carries the mode to every window: %q", u.PermissionMode)
	}
}

func TestConfirmUnderPermissionModes(t *testing.T) {
	dir := t.TempDir()
	s, project := newTestA(t, dir)
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o644)
	rt := testRuntime(t, dir)
	rt.FS = fsx.Local{}
	s.host.Pod().(*fakePod).setRuntime(project, rt)
	cc, err := s.chatLocOf(project)
	if err != nil {
		t.Fatal(err)
	}
	r := &assistantRun{id: "c", loc: cc.loc, root: project, project: project, ctx: context.Background(), state: "running",
		chat: &engine.Chat{ID: "c"}}
	seen, stop := answerApprovals(r, false)
	defer stop()

	// Safe (the default): the free zone stays free, and the thread shows the decision as auto.
	if ok, decision := s.confirm(r, project, engine.Approval{Kind: "edit", Path: assistant.Scratch + "/x.txt"}); !ok || decision != engine.DecisionAuto || len(*seen) != 0 {
		t.Fatalf("Safe: a scratch edit stays free with auto: ok=%v decision=%q seen=%+v", ok, decision, *seen)
	}

	// Manual: every action with an effect asks, even inside the free zone.
	r.mu.Lock()
	r.chat.PermissionMode = engine.PermissionManual
	r.mu.Unlock()
	n := len(*seen)
	if ok, decision := s.confirm(r, project, engine.Approval{Kind: "edit", Path: assistant.Scratch + "/x.txt"}); ok || decision != "" || len(*seen) != n+1 || (*seen)[n].Kind != "edit" {
		t.Fatalf("Manual: a scratch edit asks: ok=%v decision=%q seen=%+v", ok, decision, *seen)
	}
	n = len(*seen)
	if ok, decision := s.confirm(r, project, engine.Approval{Kind: "command", Command: "cat a.txt", Free: true}); ok || decision != "" || len(*seen) != n+1 || (*seen)[n].Kind != "command" {
		t.Fatalf("Manual: a free command asks: ok=%v decision=%q seen=%+v", ok, decision, *seen)
	}

	// Yolo: no card, the call runs, the decision is auto.
	r.mu.Lock()
	r.chat.PermissionMode = engine.PermissionYolo
	r.mu.Unlock()
	n = len(*seen)
	if ok, decision := s.confirm(r, project, engine.Approval{Kind: "edit", Path: filepath.Join(project, "a.txt")}); !ok || decision != engine.DecisionAuto || len(*seen) != n {
		t.Fatalf("Yolo: a project edit runs without a card: ok=%v decision=%q seen=%+v", ok, decision, *seen)
	}
	if ok, decision := s.confirm(r, project, engine.Approval{Kind: "command", Command: "git push", Free: false, Tainted: true}); !ok || decision != engine.DecisionAuto || len(*seen) != n {
		t.Fatalf("Yolo ignores the taint: ok=%v decision=%q seen=%+v", ok, decision, *seen)
	}

	// Yolo still asks for the secret class.
	n = len(*seen)
	if ok, decision := s.confirm(r, project, engine.Approval{Kind: "tool", Tool: "read_file", Path: assistant.SecretPaths()[0] + "/id", Secret: true, Free: true}); ok || decision != "" || len(*seen) != n+1 {
		t.Fatalf("Yolo asks for a secret path: ok=%v decision=%q seen=%+v", ok, decision, *seen)
	}
}

func TestConfirmCardStaysHuman(t *testing.T) {
	dir := t.TempDir()
	s, project := newTestA(t, dir)
	rt := testRuntime(t, dir)
	rt.FS = fsx.Local{}
	s.host.Pod().(*fakePod).setRuntime(project, rt)
	cc, err := s.chatLocOf(project)
	if err != nil {
		t.Fatal(err)
	}
	r := &assistantRun{id: "c", loc: cc.loc, root: project, project: project, ctx: context.Background(), state: "running",
		chat: &engine.Chat{ID: "c", PermissionMode: engine.PermissionYolo}}
	seen, stop := answerApprovals(r, true)
	defer stop()

	// The mode is read before the card is published: a card already waiting on r.approve is
	// answered by the human, not by the policy.
	if ok, decision := s.confirm(r, project, engine.Approval{Kind: "tool", Tool: "read_file", Path: assistant.SecretPaths()[0], Secret: true}); !ok || decision != "" || len(*seen) != 1 {
		t.Fatalf("an open card stays human: ok=%v decision=%q seen=%+v", ok, decision, *seen)
	}
}
