package ai

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"antennae.space/ide/plugins/ai/engine"
	"antennae.space/ide/pod/assistant"
	"antennae.space/ide/pod/plugins"
	"antennae.space/ide/pod/runtime"
)

// toolID identifies an implementation. The empty owner denotes a native tool; an owner
// starting with "mcp:" denotes a tool source (a registry owner for definitions coming from
// one named external server, mcp:playwright).
type toolID struct {
	owner string
	name  string
}

func (id toolID) stable() string {
	if id.owner == "" {
		return "native:" + id.name
	}
	if strings.HasPrefix(id.owner, "mcp:") {
		return id.owner + ":" + id.name
	}
	return "plugin:" + id.owner + ":" + id.name
}

type toolEntry struct {
	id      toolID
	def     assistant.Def
	aliases []string
	adapt   func(assistant.Args) (assistant.Args, error)
	plugin  plugins.AssistantToolDescriptor
}

type toolRegistry struct {
	native  map[string]toolEntry
	aliases map[string]toolEntry
}

var toolName = regexp.MustCompile(`^[a-z][a-z_0-9]*$`)

var assistantTools = func() toolRegistry {
	var entries []toolEntry
	for _, d := range append(engine.NativeToolDefs(), todoDefinitions...) {
		entries = append(entries, toolEntry{id: toolID{name: d.Name}, def: d})
	}
	for _, d := range discoveryDefinitions {
		entries = append(entries, toolEntry{id: toolID{name: d.Name}, def: d})
	}
	registry, err := newToolRegistry(entries)
	if err != nil {
		panic(err)
	}
	return registry
}()

func newToolRegistry(entries []toolEntry) (toolRegistry, error) {
	registry := toolRegistry{native: map[string]toolEntry{}, aliases: map[string]toolEntry{}}
	ids := map[toolID]bool{}
	for _, entry := range entries {
		name := entry.def.Name
		if err := validateToolDef(entry.def); err != nil {
			return toolRegistry{}, err
		}
		if entry.id.owner != "" || !toolName.MatchString(entry.id.name) {
			return toolRegistry{}, fmt.Errorf("invalid native tool identity for %q", name)
		}
		if _, exists := registry.native[name]; exists || ids[entry.id] {
			return toolRegistry{}, fmt.Errorf("duplicate tool identity for %q", name)
		}
		ids[entry.id] = true
		registry.native[name] = entry
	}
	for _, entry := range entries {
		for _, alias := range entry.aliases {
			_, native := registry.native[alias]
			_, taken := registry.aliases[alias]
			if !toolName.MatchString(alias) || native || taken || turnTool(entry.id.name) || entry.id.name == "board_draw_image" {
				return toolRegistry{}, fmt.Errorf("invalid or ambiguous tool alias %q for %q", alias, entry.def.Name)
			}
			registry.aliases[alias] = entry
		}
	}
	return registry, nil
}

// Validate the function envelope shared by the definitions. Argument defaults and
// field validation belong to the implementations. Legacy models can omit optional
// fields, and several handlers also accept values such as line numbers as strings.
func validateToolDef(d assistant.Def) error {
	var wire struct {
		Type     string
		Function struct {
			Name       string
			Parameters struct {
				Type       string
				Properties map[string]json.RawMessage
				Required   []string
			}
		}
	}
	if err := json.Unmarshal(d.JSON, &wire); err != nil || !toolName.MatchString(d.Name) ||
		wire.Type != "function" || wire.Function.Name != d.Name || wire.Function.Parameters.Type != "object" {
		return fmt.Errorf("invalid tool definition for %q", d.Name)
	}
	for name, prop := range wire.Function.Parameters.Properties {
		if prop[0] != '{' && string(prop) != "true" && string(prop) != "false" {
			return fmt.Errorf("tool %q has an invalid schema for argument %q", d.Name, name)
		}
	}
	for _, name := range wire.Function.Parameters.Required {
		if _, exists := wire.Function.Parameters.Properties[name]; !exists {
			return fmt.Errorf("tool %q requires undeclared argument %q", d.Name, name)
		}
	}
	return nil
}

// turnTool marks calls that run in the turn loop. Screen capture is also handled
// there, when board_draw_image has the screen argument.
func turnTool(name string) bool {
	switch name {
	case "ask_user", "exit_plan_mode", "agent_ask", "agent_report", "set_effort", "compact_conversation":
		return true
	}
	return false
}

// resolve preserves the Legacy name lookup. Kanban and turn transitions take
// precedence. Other contributions take precedence over a native tool with the
// same name. An alias cannot select a different implementation on collision.
func (reg toolRegistry) resolve(name string, plugin func(string) (plugins.AssistantToolDescriptor, bool)) (toolEntry, error) {
	entry := reg.native[name]
	if plugin != nil && !engine.KanbanTools[name] && !turnTool(name) {
		if d, ok := plugin(name); ok {
			return pluginToolEntry(name, d)
		}
	}
	if alias, ok := reg.aliases[name]; ok {
		if plugin != nil {
			if _, taken := plugin(alias.def.Name); taken {
				return toolEntry{}, assistant.Usagef("ambiguous tool alias: %s", name)
			}
		}
		return alias, nil
	}
	return entry, nil
}

func pluginToolEntry(name string, d plugins.AssistantToolDescriptor) (toolEntry, error) {
	if err := validateToolDef(d.Def); err != nil {
		return toolEntry{}, err
	}
	if d.Owner == "" || d.Def.Name != name || d.Run == nil {
		return toolEntry{}, fmt.Errorf("invalid plugin tool descriptor for %q", name)
	}
	return toolEntry{id: toolID{owner: d.Owner, name: name}, def: d.Def, plugin: d}, nil
}

// prepareToolCall keeps the original ID. A declared adapter runs once, before
// any authorization. The resulting object is the one the dispatcher uses.
func (entry toolEntry) prepareToolCall(call engine.ToolCall) (engine.ToolCall, assistant.Args, error) {
	var args assistant.Args
	if err := json.Unmarshal([]byte(orEmpty(call.Function.Arguments)), &args); err != nil {
		return call, nil, assistant.Usagef("invalid JSON arguments: %.200s", call.Function.Arguments)
	}
	if entry.adapt != nil {
		var err error
		args, err = entry.adapt(args)
		if err != nil {
			return call, nil, err
		}
		encoded, err := json.Marshal(args)
		if err != nil {
			return call, nil, assistant.Usagef("invalid canonical arguments for %s", entry.def.Name)
		}
		call.Function.Arguments = string(encoded)
	}
	if entry.id.name != "" {
		call.Function.Name = entry.id.name
	}
	return call, args, nil
}

// legacyToolCatalog preserves the order of the native definitions, enabled
// contributions, the optional effort tool, and enabled Todo definitions.
func (s *A) legacyToolCatalog(rt *runtime.Runtime, c *engine.Chat, effort, todo bool) []json.RawMessage {
	var out []json.RawMessage
	for _, entry := range s.availableTools(rt, c, effort, todo) {
		out = append(out, entry.def.JSON)
	}
	return out
}

func (s *A) availableTools(rt *runtime.Runtime, c *engine.Chat, effort, todo bool) []toolEntry {
	adopted := c.Agent != nil && c.Agent.Adopted
	var out []toolEntry
	offer := func(entry toolEntry) {
		if mcpAssistantToolAllowed(c, entry.def.Name) {
			out = append(out, entry)
		}
	}
	native := engine.ToolsFor(c.Mode, c.Ticket, c.Parent != "" && !adopted, engine.CanSpawn(c), adopted)
	for _, def := range s.offered(rt, native) {
		offer(assistantTools.native[def.Name])
	}
	if c.MCPProject == "" {
		for _, d := range s.pod.AssistantTools(rt) {
			if entry, err := pluginToolEntry(d.Def.Name, d); err == nil && !(todo && todoTool(d.Def.Name)) {
				offer(entry)
			}
		}
	}
	for _, entry := range s.playwrightOffered(rt, c) {
		offer(entry)
	}
	if effort {
		offer(assistantTools.native[engine.SetEffortDef.Name])
	}
	if todo {
		for _, def := range todoDefinitions {
			offer(assistantTools.native[def.Name])
		}
	}
	return out
}
