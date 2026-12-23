package ai

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"antennae.space/ide/plugins/ai/engine"
	"antennae.space/ide/plugins/ai/llm"
	"antennae.space/ide/pod/assistant"
	"antennae.space/ide/pod/runtime"
)

const (
	searchToolsName      = "search_tools"
	describeToolName     = "describe_tool"
	discoveryMatches     = 8
	discoveryTermSize    = 160
	discoverySearchBytes = 1024
	discoveryMaxBytes    = 4096
	// This accommodates a 160-byte term even with JSON escaping.
	discoveryCallBytes = 1024
)

var discoveryDefinitions = []assistant.Def{
	assistant.Func(searchToolsName, "Find offered tool names by a case-insensitive substring in their names or descriptions. An empty query lists the first names. Returns up to eight names in catalog order.",
		map[string]any{"query": map[string]any{"type": "string", "description": "Search text, up to 160 UTF-8 bytes."}}),
	assistant.Func(describeToolName, "Show an offered tool's description and compact argument signature by exact name. Returns null when unavailable.",
		map[string]any{"name": map[string]any{"type": "string", "description": "Exact tool name from the current catalog."}}, "name"),
}

func discoveryTool(name string) bool { return name == searchToolsName || name == describeToolName }

func discoveryEnabled(p *llm.HarnessProfile) bool {
	return p != nil && p.Experimental != nil && p.Experimental.ToolDiscovery
}

func (s *A) discoveryToolAvailable(rt *runtime.Runtime, c *engine.Chat, name string) bool {
	if !mcpAssistantToolAllowed(c, name) {
		return false
	}
	entry, err := s.resolveChatTool(rt, c, name, false)
	return err == nil && entry.id == (toolID{name: name})
}

// discoverTools runs under the conversation lock. Intersect the offer saved for
// this request with the current profile and project before reading definitions.
func (s *A) discoverTools(rt *runtime.Runtime, c *engine.Chat, call engine.ToolCall) assistant.ToolResult {
	server, model := target(c)
	_, profile := s.harness(c, server, model)
	o := harnessOptions(opt(c), profile)
	if !discoveryEnabled(profile) || !boolOr(o.Tools, true) || !s.discoveryToolAvailable(rt, c, call.Function.Name) {
		return harnessToolDenied()
	}
	var args map[string]string
	if raw := call.Function.Arguments; len(raw) > discoveryCallBytes || json.Unmarshal([]byte(orEmpty(raw)), &args) != nil ||
		len(args["query"]) > discoveryTermSize || len(args["name"]) > discoveryTermSize {
		return assistant.ToolResult{Content: "Invalid tool discovery arguments.", Status: "error", Failure: "usage",
			Summary: assistant.T("invalid tool discovery arguments", nil).Raw()}
	}
	var visible []toolEntry
	run := c.Running
	effort := o.EffortTool && run.ProfileTools[engine.SetEffortDef.Name] != ""
	for _, entry := range s.enabledProfileTools(rt, c, effort, run.TodoTools && todoSupported(c), profile) {
		if id := entry.id.stable(); run.ProfileTools[entry.def.Name] == id {
			visible = append(visible, entry)
		}
	}
	var content any
	if call.Function.Name == searchToolsName {
		content = searchToolMetadata(visible, profile, args["query"])
	} else {
		for _, entry := range visible {
			if entry.def.Name == args["name"] {
				content = describeToolMetadata(entry.def.Name, toolDefinition(entry, profile.Overrides[entry.id.stable()]))
				break
			}
		}
	}
	wire, _ := json.Marshal(content)
	return assistant.ToolResult{Content: string(wire), Status: "ok", Summary: assistant.T("tool metadata", nil).Raw()}
}

func searchToolMetadata(visible []toolEntry, profile *llm.HarnessProfile, query string) []string {
	query = strings.ToLower(strings.TrimSpace(query))
	names := make([]string, 0, discoveryMatches)
	size := 2 // JSON array brackets.
	for _, entry := range visible {
		name := entry.def.Name
		if len(name) > discoveryTermSize {
			continue
		}
		if !strings.Contains(name, query) {
			var def struct{ Function struct{ Description string } }
			_ = json.Unmarshal(toolDefinition(entry, profile.Overrides[entry.id.stable()]), &def)
			if !strings.Contains(strings.ToLower(def.Function.Description), query) {
				continue
			}
		}
		encoded, _ := json.Marshal(name)
		added := len(encoded)
		if len(names) > 0 {
			added++ // JSON comma.
		}
		if size+added > discoverySearchBytes {
			continue
		}
		names = append(names, name)
		size += added
		if len(names) == discoveryMatches {
			break
		}
	}
	return names
}

type toolSignature struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  []toolParameter `json:"parameters"`
	Truncated   bool            `json:"truncated,omitempty"`
}

type toolParameter struct {
	Name     string `json:"name"`
	Type     string `json:"type,omitempty"`
	Required bool   `json:"required,omitempty"`
}

func describeToolMetadata(name string, wire json.RawMessage) toolSignature {
	var def struct {
		Function struct {
			Description string
			Parameters  struct {
				Properties map[string]json.RawMessage
				Required   []string
			}
		}
	}
	_ = json.Unmarshal(wire, &def)
	description := def.Function.Description
	const descriptionBytes = 256
	truncated := len(description) > descriptionBytes
	if truncated {
		end := descriptionBytes
		for !utf8.RuneStart(description[end]) {
			end--
		}
		description = description[:end]
	}
	signature := toolSignature{Name: name, Description: description, Parameters: []toolParameter{}}
	base, _ := json.Marshal(signature)
	size := len(base) + len(`,"truncated":true`)
	params := def.Function.Parameters
	for _, key := range slices.Sorted(maps.Keys(params.Properties)) {
		if len(signature.Parameters) == 16 {
			truncated = true
			break
		}
		if len(key) > discoveryMaxBytes-size {
			truncated = true
			continue
		}
		var schema struct{ Type string }
		_ = json.Unmarshal(params.Properties[key], &schema)
		param := toolParameter{Name: key, Required: slices.Contains(params.Required, key)}
		switch schema.Type {
		case "array", "boolean", "integer", "null", "number", "object", "string":
			param.Type = schema.Type
		}
		encoded, _ := json.Marshal(param)
		if size+len(encoded)+1 > discoveryMaxBytes {
			truncated = true
			continue
		}
		size += len(encoded) + 1
		signature.Parameters = append(signature.Parameters, param)
	}
	signature.Truncated = truncated
	return signature
}
