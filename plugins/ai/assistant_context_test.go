package ai

import (
	"encoding/json"
	"strings"
	"testing"

	"antennae.space/ide/plugins/ai/engine"
	"antennae.space/ide/plugins/ai/llm"
	"antennae.space/ide/pod/assistant"
)

// The date and the active file a message carries end its content as the model reads it.
func TestWithContext(t *testing.T) {
	m := &engine.Message{Role: "user", Content: assistant.String("hi\n"), ActiveFile: "a.go"}
	if got := assistant.ContentText(withContext(m)); got != "hi\n\n(Active file in the editor: a.go.)" {
		t.Fatalf("%q", got)
	}
	m.Content = userContent("look", json.RawMessage(`[{"type":"image_url","image_url":{"url":"data:x"}}]`))
	var parts []map[string]any
	if json.Unmarshal(withContext(m), &parts) != nil || len(parts) != 3 || parts[2]["text"] != "(Active file in the editor: a.go.)" {
		t.Fatalf("%v", parts)
	}
	if m.ActiveFile = ""; string(withContext(m)) != string(m.Content) {
		t.Fatal("no note: the content as stored")
	}
}

func TestDefaultTodoScope(t *testing.T) {
	for _, tc := range []struct {
		name string
		chat engine.Chat
		want bool
	}{
		{"build", engine.Chat{Mode: engine.Build}, true},
		{"unspecified mode", engine.Chat{}, false},
		{"plan", engine.Chat{Mode: engine.Plan}, false},
		{"briefing", engine.Chat{Mode: engine.Briefing}, false},
		{"text only", engine.Chat{Mode: engine.Build, MCPTextOnly: true}, false},
		{"analysis delegation", engine.Chat{Mode: engine.Build, MCPProject: "project"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := canEnableTodo(&tc.chat); got != tc.want {
				t.Fatalf("canEnableTodo = %v, want %v", got, tc.want)
			}
		})
	}
}

// A disabled Todo leaves the model payload intact. An active Todo updates the tail
// without changing the model's system prompt or the earlier cached message prefix.
func TestTodoRequestPrefix(t *testing.T) {
	history := []*engine.Message{
		{Role: "user", Content: assistant.String("Prior mission")},
		{Role: "assistant", Content: assistant.String("Prior answer")},
		{Role: "user", Content: assistant.String("New instruction"), EffortNote: &engine.EffortNote{System: true, Text: "Effort note"}},
	}
	base := apiMessages("system", history, false)
	req := llm.ChatRequest{Messages: apiMessages("system", history, false)}
	payload, _ := json.Marshal(req)
	if requestTodo(&req, llm.Todo{}) != 0 {
		t.Fatal("disabled Todo contributed tokens")
	}
	inactive, _ := json.Marshal(req)
	if string(inactive) != string(payload) {
		t.Fatalf("inactive request changed: %s", inactive)
	}
	state := llm.Todo{Revision: 7, Active: 3, Tasks: []llm.TodoTask{{ID: 3, Title: "Current task", Status: "pending"}}}
	for _, def := range todoDefinitions {
		req.Tools = append(req.Tools, def.JSON)
	}
	tokens := requestTodo(&req, state)
	if tokens == 0 || len(req.Tools) != 6 || len(req.Messages) != len(base) {
		t.Fatalf("active Todo: %d tokens, %d tools, %d messages", tokens, len(req.Tools), len(req.Messages))
	}
	for i, msg := range base {
		if req.Messages[i].Role != msg.Role || i != 3 && string(req.Messages[i].Content) != string(msg.Content) {
			t.Fatalf("unrelated message changed at %d: %+v", i, req.Messages[i])
		}
	}
	if !strings.HasPrefix(assistant.ContentText(req.Messages[3].Content), "New instruction\n\nCurrent conversation Todo") ||
		!strings.Contains(assistant.ContentText(req.Messages[3].Content), "Current task") {
		t.Fatalf("the tail did not contain the live task state: %s", req.Messages[3].Content)
	}
	withoutTools := llm.ChatRequest{Messages: apiMessages("system", history, false)}
	snapshotTokens := requestTodo(&withoutTools, state)
	if snapshotTokens == 0 || snapshotTokens >= tokens || len(withoutTools.Tools) != 0 {
		t.Fatalf("tools off: %d snapshot tokens, %d total tokens, %d tools", snapshotTokens, tokens, len(withoutTools.Tools))
	}
	t.Logf("estimated incremental context: %d tokens (%d task state, %d tool definitions); 3 of 5 message payloads form an unchanged prefix", tokens, snapshotTokens, tokens-snapshotTokens)
}
