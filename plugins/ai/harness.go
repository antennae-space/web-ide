package ai

import (
	"encoding/json"
	"slices"
	"strings"

	"antennae.space/ide/plugins/ai/engine"
	"antennae.space/ide/plugins/ai/llm"
	"antennae.space/ide/pod/assistant"
	"antennae.space/ide/pod/runtime"
)

func (s *A) harness(c *engine.Chat, server, model string) (string, *llm.HarnessProfile) {
	return s.LLM.Harness(server, model, c.Harness)
}

func harnessOptions(o assistant.Options, p *llm.HarnessProfile) assistant.Options {
	if p == nil {
		return o
	}
	if c := p.Compaction; c != nil {
		if c.AutoCompact != nil {
			o.AutoCompact = c.AutoCompact
		}
		if c.CompactAt != 0 {
			o.CompactAt = c.CompactAt
		}
		if c.Server != "" {
			o.CompactSrv, o.CompactMdl = c.Server, c.Model
		}
	}
	if e := p.Experimental; e != nil && e.EffortTool != nil {
		o.EffortTool = o.EffortTool && *e.EffortTool
	}
	return o
}

// profileTools keeps only entries that would dispatch to the same implementation.
// This also handles a plugin whose public name collides with that of a native tool.
func (s *A) profileTools(rt *runtime.Runtime, c *engine.Chat, effort, todo bool) []toolEntry {
	var out []toolEntry
	for _, entry := range s.availableTools(rt, c, effort, todo) {
		resolved, err := s.resolveChatTool(rt, c, entry.def.Name, todo)
		if err == nil && resolved.id == entry.id {
			out = append(out, entry)
		}
	}
	return out
}

func (s *A) enabledProfileTools(rt *runtime.Runtime, c *engine.Chat, effort, todo bool, p *llm.HarnessProfile) []toolEntry {
	var out []toolEntry
	for _, entry := range s.profileTools(rt, c, effort, todo) {
		if slices.Contains(p.EnabledTools, entry.id.stable()) {
			out = append(out, entry)
		}
	}
	if discoveryEnabled(p) {
		for _, d := range discoveryDefinitions {
			if s.discoveryToolAvailable(rt, c, d.Name) {
				out = append(out, assistantTools.native[d.Name])
			}
		}
	}
	return out
}

func (s *A) profileCatalog(rt *runtime.Runtime, c *engine.Chat, effort, todo bool, p *llm.HarnessProfile) ([]json.RawMessage, map[string]string) {
	var defs []json.RawMessage
	offered := map[string]string{}
	for _, entry := range s.enabledProfileTools(rt, c, effort, todo, p) {
		id := entry.id.stable()
		offered[entry.def.Name] = id
		defs = append(defs, toolDefinition(entry, p.Overrides[id]))
	}
	return defs, offered
}

func toolDefinition(entry toolEntry, override llm.ToolOverride) json.RawMessage {
	if override.Description == "" {
		return entry.def.JSON
	}
	// Change only the model-facing description. Keep the canonical envelope and arguments.
	var def map[string]json.RawMessage
	var function map[string]json.RawMessage
	if json.Unmarshal(entry.def.JSON, &def) != nil || json.Unmarshal(def["function"], &function) != nil {
		return entry.def.JSON
	}
	function["description"], _ = json.Marshal(override.Description)
	def["function"], _ = json.Marshal(function)
	wire, _ := json.Marshal(def)
	return wire
}

// A profile can only remove calls. Recheck the registry identity and current availability
// before dispatching a call from the catalog sent to the model.
func (s *A) profileCallAllowed(rt *runtime.Runtime, c *engine.Chat, offered map[string]string, name string) bool {
	id := offered[name]
	if id == "" || !boolOr(opt(c).Tools, true) {
		return false
	}
	todo := c.Running != nil && c.Running.TodoTools && todoSupported(c)
	entry, err := s.resolveChatTool(rt, c, name, todo)
	if err != nil || entry.id.stable() != id {
		return false
	}
	for _, available := range s.availableTools(rt, c, offered[engine.SetEffortDef.Name] != "", todo) {
		if available.id == entry.id {
			return true
		}
	}
	return false
}

func harnessToolDenied() assistant.ToolResult {
	return assistant.ToolResult{Content: "Tool unavailable in this harness profile.", Status: "denied", Summary: assistant.T("not allowed", nil).Raw()}
}

func limitToolOutput(messages []llm.Message, limit int) {
	if limit == 0 {
		return
	}
	for i := range messages {
		m := &messages[i]
		if m.Role != "tool" {
			continue
		}
		content := assistant.ContentText(m.Content)
		if len(content) <= limit {
			continue
		}
		chars := []rune(content)
		if len(chars) > limit {
			const suffix = "\n[Tool output truncated]"
			kept := max(0, limit-len(suffix))
			m.Content = assistant.String(string(chars[:kept]) + suffix[:min(limit, len(suffix))])
		}
	}
}

func addHarnessPrompt(system string, p *llm.HarnessProfile) string {
	if p == nil || strings.TrimSpace(p.Prompt) == "" {
		return system
	}
	return system + "\n\n" + p.Prompt
}
