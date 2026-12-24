package ai

import (
	"context"
	"encoding/json"

	"antennae.space/ide/lib/i18n"
	"antennae.space/ide/plugins/ai/engine"
	"antennae.space/ide/plugins/ai/llm"
	"antennae.space/ide/pod/assistant"
)

func (s *A) handleHarnessSettings(_ context.Context, _ *Client, raw json.RawMessage) (any, error) {
	a, err := bind[struct {
		Action, ID, Server, Model string
		Profile                   string
	}](raw)
	if err != nil {
		return nil, err
	}
	switch a.Action {
	case "":
	case "save":
		if err := s.LLM.SaveHarness(a.ID, json.RawMessage(a.Profile)); err != nil {
			return nil, err
		}
	case "reset":
		if err := s.LLM.SaveHarness(a.ID, nil); err != nil {
			return nil, err
		}
	case "select":
		if err := s.LLM.SetModelHarness(a.Server, a.Model, a.ID); err != nil {
			return nil, err
		}
	default:
		return nil, i18n.New("Unknown harness settings action")
	}
	id, _ := s.LLM.Harness(a.Server, a.Model, "")
	return map[string]any{"ids": llm.HarnessIDs(), "profiles": s.LLM.HarnessProfiles(), "modelProfile": id}, nil
}

type inspectedTool struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Definition json.RawMessage `json:"definition"`
	Selectable bool            `json:"selectable"`
}

func (s *A) inspectHarness(ctx context.Context, c *Client, cc chatCtx, raw json.RawMessage) (any, error) {
	a, err := bind[struct {
		ID, Mode, Server, Model string
		Options                 *assistant.Options
		Ticket                  *engine.TicketLink
	}](raw)
	if err != nil {
		return nil, err
	}
	chat := &engine.Chat{Ticket: a.Ticket}
	if a.ID != "" {
		chat, err = s.readChat(cc, a.ID)
		if err != nil {
			return nil, err
		}
	}
	project := s.runProject(chat, cc.root, c.project)
	if r := s.run(chat.ID); r != nil && r.root == cc.root {
		project = r.project
	}
	if a.Server != "" && a.Model != "" {
		chat.Server, chat.Model = a.Server, a.Model
	}
	if a.Mode != "" && chat.MCPProject == "" {
		chat.Mode = a.Mode
	}
	if a.Options != nil {
		chat.Options = a.Options
	}
	ref, err := s.assistantRuntime(project)
	if err != nil {
		return nil, err
	}
	server, model := target(chat)
	info := s.modelInfo(ctx, server, model)
	o := opt(chat)
	tools := []inspectedTool{}
	if !chat.MCPTextOnly && boolOr(o.Tools, true) && (!info.found || info.caps.Tools) {
		effort := info.caps.Thinking && boolOr(o.Think, true) && o.EffortTool && dynamicEffort(o)
		todo := false
		if chat.ID != "" && todoSupported(chat) {
			state, err := s.LLM.ConversationTodo(ctx, cc.loc, chat.ID)
			if err != nil {
				return nil, err
			}
			todo = state.Revision > 0
		}
		for _, entry := range s.availableTools(ref.rt, chat, effort, todo) {
			resolved, err := s.resolveChatTool(ref.rt, chat, entry.def.Name, todo)
			tools = append(tools, inspectedTool{ID: entry.id.stable(), Name: entry.def.Name, Definition: entry.def.JSON, Selectable: err == nil && resolved.id == entry.id})
		}
	}
	return map[string]any{"server": server, "model": model, "tools": tools}, nil
}
