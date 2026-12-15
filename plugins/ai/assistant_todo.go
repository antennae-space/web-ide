package ai

import (
	"context"
	"encoding/json"
	"strings"

	"antennae.space/ide/lib/i18n"
	"antennae.space/ide/plugins/ai/engine"
	"antennae.space/ide/plugins/ai/llm"
	"antennae.space/ide/pod/assistant"
	"antennae.space/ide/pod/plugins"
)

var todoDefinitions = func() []assistant.Def {
	taskID := map[string]any{"type": "integer", "description": "Stable task id"}
	revision := map[string]any{"type": "integer", "description": "Revision from todo_list. Use it to protect a change made from a prior snapshot."}
	taskFields := func() map[string]any {
		return map[string]any{
			"title":   plugins.Str("Short task title"),
			"status":  plugins.Enum("Task status", "pending", "in_progress", "completed"),
			"blocker": plugins.Str("What blocks the task. An empty string clears the blocker."),
			"goal":    map[string]any{"type": "integer", "description": "Optional linked Kanban goal id. Zero clears the link. This never updates Kanban."},
		}
	}
	add := taskFields()
	add["revision"] = revision
	update := taskFields()
	update["task_id"], update["revision"] = taskID, revision
	task := taskFields()
	task["task_id"] = taskID
	return []assistant.Def{
		assistant.Func("todo_list", "Read the current Todo of this conversation.", nil),
		assistant.Func("todo_add", "Append a task to this conversation's Todo. Returns its id and the new revision. Prefer incremental changes.", add, "title"),
		assistant.Func("todo_update", "Change supplied fields of one task in this conversation's Todo.", update, "task_id"),
		assistant.Func("todo_remove", "Remove one task from this conversation's Todo.", map[string]any{"task_id": taskID, "revision": revision}, "task_id"),
		assistant.Func("todo_replace", "Replace or reorder this conversation's Todo. Keep task_id for existing tasks. Omit it for new tasks.", map[string]any{
			"revision": revision,
			"tasks":    map[string]any{"type": "array", "items": map[string]any{"type": "object", "properties": task}},
		}, "revision", "tasks"),
		assistant.Func("todo_focus", "Set the active task of this conversation. Use zero to clear it.", map[string]any{"task_id": taskID, "revision": revision}, "task_id"),
	}
}()

func todoTool(name string) bool {
	switch name {
	case "todo_list", "todo_add", "todo_update", "todo_remove", "todo_replace", "todo_focus":
		return true
	}
	return false
}

// Todo changes conversation metadata. Analysis delegations and text-only conversations
// keep their existing tool boundary.
func todoSupported(c *engine.Chat) bool {
	return !c.MCPTextOnly && (c.MCPProject == "" && c.Delegation == nil || c.MCPDevelopment || c.SupervisorExecution())
}

func canEnableTodo(c *engine.Chat) bool {
	return todoSupported(c) && (c.Mode == engine.Build || c.Agent != nil)
}

// conversationTodo creates only the empty state, never deriving tasks from messages.
func (s *A) conversationTodo(ctx context.Context, cc chatCtx, c *engine.Chat) (llm.Todo, error) {
	state, err := s.LLM.ConversationTodo(ctx, cc.loc, c.ID)
	if err != nil || state.Revision != 0 || !canEnableTodo(c) {
		return state, err
	}
	state, _, err = s.LLM.ChangeTodo(ctx, cc.loc, c.ID, "enable", llm.TodoChange{}, "")
	if err == nil {
		s.emitAssistant(cc.root, "assistant.todo", map[string]string{"id": c.ID})
	}
	return state, err
}

func (s *A) changeTodo(ctx context.Context, cc chatCtx, id, action string, change llm.TodoChange, call string) (llm.TodoReceipt, error) {
	_, receipt, err := s.LLM.ChangeTodo(ctx, cc.loc, id, action, change, call)
	if err == nil {
		s.emitAssistant(cc.root, "assistant.todo", map[string]string{"id": id})
	}
	return receipt, err
}

// requestTodo appends the current task state to the last user or tool message at dispatch.
// It preserves the mission, system prompt, earlier message prefix and chat template roles.
func requestTodo(req *llm.ChatRequest, todo llm.Todo) (tokens int) {
	if todo.Revision == 0 {
		return 0
	}
	for _, raw := range req.Tools {
		var def struct {
			Function struct{ Name string }
		}
		if json.Unmarshal(raw, &def) == nil && todoTool(def.Function.Name) {
			tokens += (len(raw)*2 + 6) / 7
		}
	}
	data, _ := json.Marshal(todo)
	note := "Current conversation Todo (task data, independent of Kanban goals and earlier transcript):\n" + string(data)
	for i := len(req.Messages) - 1; i > 0; i-- {
		m := &req.Messages[i]
		if m.Role == "user" || m.Role == "tool" {
			m.Content = appendText(m.Content, note)
			tokens += (len(note)*2 + 6) / 7
			break
		}
	}
	return tokens
}

// The last Assistant message owns the call batch and survives a Keeper resume.
func todoBatch(c *engine.Chat) string {
	for i := len(c.Messages) - 1; i >= 0; i-- {
		if m := c.Messages[i]; m.Role == "assistant" {
			return m.TodoBatch
		}
	}
	return ""
}

func (s *A) assistantTodoTool(r *assistantRun, call engine.ToolCall, batch string) assistant.ToolResult {
	cc := chatCtx{r.loc, r.root}
	action := strings.TrimPrefix(call.Function.Name, "todo_")
	var result any
	var err error
	if action == "list" {
		result, err = s.LLM.ConversationTodo(r.ctx, cc.loc, r.id)
	} else {
		var change llm.TodoChange
		change, err = decodeTodoChange(json.RawMessage(orEmpty(call.Function.Arguments)))
		if err == nil {
			result, err = s.changeTodo(r.ctx, cc, r.id, action, change, batch+"/"+call.ID)
		}
	}
	if err != nil {
		return fail(r, err)
	}
	out, _ := json.Marshal(result)
	return assistant.ToolResult{Content: string(out), Status: "ok", Summary: assistant.T("Todo", nil).Raw()}
}

func decodeTodoChange(raw json.RawMessage) (llm.TodoChange, error) {
	var change llm.TodoChange
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&change); err != nil {
		return change, i18n.New("Invalid Todo arguments")
	}
	return change, nil
}

func (s *A) todoMCPTool() plugins.MCPTool {
	return plugins.MCPTool{
		Name:        "assistant_todo",
		Description: "Read or change a conversation's local Todo. Use list before replace. Updates have no effect on Kanban or Assistant execution.",
		Props: map[string]any{
			"chat":   plugins.Str("Assistant conversation id"),
			"action": plugins.Enum("Todo action", "list", "enable", "add", "update", "remove", "replace", "focus"),
			"change": map[string]any{"type": "object", "description": "Fields for the action: task_id, title, status (pending/in_progress/completed), blocker, goal, revision, or tasks (ordered task objects for replace)."},
		},
		Required: []string{"chat", "action"},
		Run: func(ctx context.Context, sc plugins.MCPScope, raw json.RawMessage) (string, error) {
			a, err := bind[struct {
				Chat, Action string
				Change       json.RawMessage
			}](raw)
			if err != nil {
				return "", err
			}
			if !sc.Supervisor || sc.ACPParent != "" || sc.RefreshDelegationGrant == nil || !sc.RefreshDelegationGrant() {
				return "", errMCPConversation
			}
			cc := chatCtx{chatLocOf(sc.Root), sc.Root.ID}
			c, err := s.readChat(cc, a.Chat)
			if err != nil {
				return "", errMCPConversation
			}
			if a.Action == "list" {
				if !s.mcpChatInspectable(sc, c) {
					return "", errMCPConversation
				}
				state, err := s.LLM.ConversationTodo(ctx, cc.loc, c.ID)
				if err != nil || !sc.RefreshDelegationGrant() {
					return "", errMCPConversation
				}
				data, err := json.Marshal(state)
				return string(data), err
			}
			if !s.mcpChatAllowed(sc, c) || c.Parent != "" || c.Agent != nil || !todoSupported(c) ||
				a.Action == "enable" && !canEnableTodo(c) || !sc.RefreshDelegationGrant() {
				return "", errMCPConversation
			}
			var change llm.TodoChange
			if len(a.Change) > 0 {
				change, err = decodeTodoChange(a.Change)
				if err != nil {
					return "", err
				}
			}
			receipt, err := s.changeTodo(ctx, cc, c.ID, a.Action, change, "")
			if err != nil {
				return "", err
			}
			data, err := json.Marshal(receipt)
			return string(data), err
		},
	}
}
