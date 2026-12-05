package llm

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestConversationTodo(t *testing.T) {
	m, _ := newManager(t, "http://127.0.0.1:1", "llamacpp")
	ctx := t.Context()
	project, other := ChatLocation{Project: "root"}, ChatLocation{Project: "other"}
	parent := json.RawMessage(`{"id":"parent","messages":[{"role":"user","content":"start"}]}`)
	save := func(loc ChatLocation, raw json.RawMessage) {
		t.Helper()
		if err := m.SaveChat(loc, raw); err != nil {
			t.Fatal(err)
		}
	}
	save(project, parent)
	save(other, parent)
	save(project, json.RawMessage(`{"id":"child","parent":"parent","messages":[]}`))
	read := func(loc ChatLocation, id string) Todo {
		t.Helper()
		out, err := m.ConversationTodo(ctx, loc, id)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	change := func(action string, args TodoChange, call string) TodoReceipt {
		t.Helper()
		_, receipt, err := m.ChangeTodo(ctx, project, "parent", action, args, call)
		if err != nil {
			t.Fatal(err)
		}
		return receipt
	}
	empty := TodoChange{}
	if read(project, "parent").Revision != 0 {
		t.Fatal("an existing conversation should start with Todo disabled")
	}
	if _, _, err := m.ChangeTodo(ctx, project, "missing", "enable", empty, ""); err == nil {
		t.Fatal("enabled Todo for a missing conversation")
	}
	change("enable", empty, "")
	title, status, blocker, goal := "First task", "in_progress", "Wait for the fixture", int64(10)
	fields := TodoChange{TodoPatch: TodoPatch{Title: &title, Status: &status, Blocker: &blocker, Goal: &goal}}
	first := change("add", fields, "step/first")

	// Multiple increments and a stale transcript save share the same database.
	const writers = 12
	var wg sync.WaitGroup
	for i := range writers {
		wg.Go(func() {
			title := fmt.Sprintf("Concurrent task %d", i)
			_, _, err := m.ChangeTodo(ctx, project, "parent", "add", TodoChange{TodoPatch: TodoPatch{Title: &title}}, "")
			if err != nil {
				t.Error(err)
			}
		})
	}
	save(project, json.RawMessage(`{"id":"parent","messages":[{"role":"user","kind":"summary","content":"summary"}]}`))
	wg.Wait()
	after := read(project, "parent")
	if after.Revision != first.Revision+writers || len(after.Tasks) != writers+1 {
		t.Fatalf("concurrent increments lost: %+v", after)
	}
	for i, task := range after.Tasks {
		if task.ID != int64(i+1) {
			t.Fatalf("IDs must be stable and unique: %+v", after.Tasks)
		}
	}
	if read(project, "child").Revision != 0 || read(other, "parent").Revision != 0 {
		t.Fatal("Todo leaked to a sub-agent or the same id in another project")
	}

	// A stale replace, and a reorder with a repeated id, both leave the whole list unchanged.
	replace := []TodoPatch{{TaskID: first.TaskID}, {TaskID: int64(writers + 1)}}
	for _, tc := range []struct {
		revision int64
		tasks    []TodoPatch
	}{
		{first.Revision, replace},
		{after.Revision, []TodoPatch{{TaskID: first.TaskID}, {TaskID: first.TaskID}}},
	} {
		if _, _, err := m.ChangeTodo(ctx, project, "parent", "replace", TodoChange{Revision: &tc.revision, Tasks: &tc.tasks}, ""); err == nil {
			t.Fatal("invalid replace succeeded")
		}
	}
	if got := read(project, "parent"); got.Revision != after.Revision || len(got.Tasks) != writers+1 {
		t.Fatalf("a rejected replace changed the list: %+v", got)
	}
	replace[0], replace[1] = replace[1], replace[0]
	change("replace", TodoChange{Revision: &after.Revision, Tasks: &replace}, "")
	change("focus", TodoChange{TodoPatch: TodoPatch{TaskID: first.TaskID}}, "")
	m.Close()
	m = New(m.st)
	defer m.Close()

	// Keeper can replay the last native write after a restart. External updates preserved it.
	if duplicate := change("add", fields, "step/first"); duplicate != first {
		t.Fatalf("replayed call receipt: %+v, want %+v", duplicate, first)
	}
	got := read(project, "parent")
	if got.Active != first.TaskID || len(got.Tasks) != 2 || got.Tasks[0].ID != writers+1 ||
		got.Tasks[1] != (TodoTask{ID: first.TaskID, Title: title, Status: status, Blocker: blocker, Goal: goal}) {
		t.Fatalf("reloaded state: %+v", got)
	}
	raw, err := m.GetChat(project, "parent")
	if err != nil || !strings.Contains(string(raw), "summary") || strings.Contains(string(raw), title) {
		t.Fatalf("Todo must stay outside the transcript: %s (%v)", raw, err)
	}
	completed := "completed"
	change("update", TodoChange{TodoPatch: TodoPatch{TaskID: first.TaskID, Status: &completed}}, "")
	if state := read(project, "parent"); state.Active != 0 || state.Tasks[1].Goal != goal {
		t.Fatalf("completion should clear focus and keep the goal reference: %+v", state)
	}
	change("remove", TodoChange{TodoPatch: TodoPatch{TaskID: first.TaskID}}, "")
	if fresh := change("add", fields, "step/next"); fresh.TaskID != writers+2 {
		t.Fatalf("removed IDs must not be reused: %+v", fresh)
	}
	if err := m.DeleteChat(project, "parent"); err != nil {
		t.Fatal(err)
	}
	save(project, parent)
	if read(project, "parent").Revision != 0 {
		t.Fatal("deleting a conversation should delete its Todo")
	}
}
