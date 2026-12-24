package llm

import (
	"bytes"
	"encoding/json"
	"io"
	"maps"
	"regexp"
	"slices"
	"unicode/utf8"

	"antennae.space/ide/lib/i18n"
)

const LegacyHarness = "legacy"

// HarnessProfile is the portable configuration of one profile. Model and conversation
// selections live separately, so importing a profile never changes an assignment.
type HarnessProfile struct {
	Version         int                     `json:"version"`
	EnabledTools    []string                `json:"enabledTools"`
	Overrides       map[string]ToolOverride `json:"overrides,omitempty"`
	Prompt          string                  `json:"prompt,omitempty"`
	MaxOutputTokens int                     `json:"maxOutputTokens,omitempty"`
	ToolOutputChars int                     `json:"toolOutputChars,omitempty"`
	Compaction      *HarnessCompaction      `json:"compaction,omitempty"`
	Experimental    *HarnessExperimental    `json:"experimental,omitempty"`
}

type ToolOverride struct {
	Description string `json:"description"`
}

type HarnessCompaction struct {
	AutoCompact *bool  `json:"autoCompact,omitempty"`
	CompactAt   int    `json:"compactAt,omitempty"`
	Server      string `json:"server,omitempty"`
	Model       string `json:"model,omitempty"`
}

type HarnessExperimental struct {
	EffortTool    *bool `json:"effortTool,omitempty"`
	ToolDiscovery bool  `json:"toolDiscovery,omitempty"`
	// BrowserMCP offers the scoped Playwright MCP source (mcp:playwright:*) to Build
	// conversations of this profile. Off by default: Legacy keeps its catalog.
	BrowserMCP bool `json:"browserMCP,omitempty"`
}

var harnessIDs = []string{LegacyHarness, "pi", "opencode", "hermes", "deepseek", "shell-only", "local", "custom"}

func HarnessIDs() []string { return slices.Clone(harnessIDs) }

func ValidHarness(id string) bool { return slices.Contains(harnessIDs, id) }

func defaultHarness(id string) HarnessProfile {
	p := HarnessProfile{Version: 1, EnabledTools: []string{}}
	add := func(names ...string) {
		for _, name := range names {
			p.EnabledTools = append(p.EnabledTools, "native:"+name)
		}
	}
	switch id {
	case "pi":
		add("list_dir", "read_file", "edit_file", "write_file")
	case "opencode":
		add("list_dir", "find_files", "search_text", "read_file", "edit_file", "write_file", "exit_plan_mode")
	case "hermes":
		add("list_dir", "read_file", "ask_user")
	case "deepseek":
		add("find_files", "read_file", "ask_user")
	case "shell-only":
		add("bash")
	case "local":
		add("list_dir", "read_file")
		p.MaxOutputTokens, p.ToolOutputChars = 4096, 8000
	}
	return p
}

var harnessToolID = regexp.MustCompile(`^(native|plugin:[a-z][a-z0-9-]*|mcp:[a-z][a-z0-9-]*):[a-z][a-z_0-9]*$`)

// ValidHarnessToolID tells whether a harness profile may name this stable tool ID
// (native:, plugin:<owner>: or mcp:<source>:).
func ValidHarnessToolID(id string) bool { return harnessToolID.MatchString(id) }

func decodeHarness(raw json.RawMessage) (HarnessProfile, error) {
	var p HarnessProfile
	if len(raw) > 128*1024 || !utf8.Valid(raw) {
		return p, i18n.New("Harness profile must be UTF-8 JSON under 128 KiB")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&p) != nil || d.Decode(new(any)) != io.EOF {
		return p, i18n.New("Invalid harness profile JSON or unsupported field")
	}
	if p.Version != 1 {
		return p, i18n.New("Unsupported harness profile version")
	}
	if p.EnabledTools == nil || len(p.EnabledTools) > 512 || len(p.Overrides) > 512 {
		return p, i18n.New("Specify an enabledTools array with at most 512 tool IDs")
	}
	seen := map[string]bool{}
	for _, id := range p.EnabledTools {
		if !harnessToolID.MatchString(id) || len(id) > 160 || seen[id] {
			return p, i18n.Errorf("Invalid or repeated harness tool ID %q", id)
		}
		seen[id] = true
	}
	for id, override := range p.Overrides {
		if !harnessToolID.MatchString(id) || len(id) > 160 || len(override.Description) == 0 || len(override.Description) > 4096 {
			return p, i18n.Errorf("Invalid harness tool description for %q", id)
		}
	}
	if len(p.Prompt) > 16000 || p.MaxOutputTokens < 0 || p.MaxOutputTokens > 128000 || p.ToolOutputChars < 0 || p.ToolOutputChars > 120000 {
		return p, i18n.New("Harness prompt or output limit is out of range")
	}
	if c := p.Compaction; c != nil && (c.CompactAt != 0 && (c.CompactAt < 75 || c.CompactAt > 100) || (c.Server == "") != (c.Model == "") || len(c.Server) > 256 || len(c.Model) > 1024) {
		return p, i18n.New("Use a compaction threshold from 75 to 100 and supply both compaction server and model")
	}
	return p, nil
}

// Harness returns the effective ID and a read-only profile value. Legacy has no profile.
func (m *Manager) Harness(server, model, override string) (string, *HarnessProfile) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := override
	if id == "" {
		id = m.cfg.ModelHarness[server][model]
	}
	if !ValidHarness(id) || id == LegacyHarness {
		return LegacyHarness, nil
	}
	p, ok := m.cfg.HarnessProfiles[id]
	if !ok {
		p = defaultHarness(id)
	}
	return id, &p
}

func (m *Manager) HarnessProfiles() map[string]HarnessProfile {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]HarnessProfile, len(harnessIDs)-1)
	for _, id := range harnessIDs[1:] {
		p, ok := m.cfg.HarnessProfiles[id]
		if !ok {
			p = defaultHarness(id)
		}
		out[id] = p
	}
	return out
}

// SaveHarness validates the whole document before replacing the saved profile. A nil
// document restores its preset. Existing readers keep their read-only snapshot.
func (m *Manager) SaveHarness(id string, raw json.RawMessage) error {
	if !ValidHarness(id) || id == LegacyHarness {
		return i18n.New("Choose an editable harness profile")
	}
	var profile HarnessProfile
	if raw != nil {
		var err error
		profile, err = decodeHarness(raw)
		if err != nil {
			return err
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	next := m.cfg
	next.HarnessProfiles = make(map[string]HarnessProfile, len(m.cfg.HarnessProfiles)+1)
	maps.Copy(next.HarnessProfiles, m.cfg.HarnessProfiles)
	if raw == nil {
		delete(next.HarnessProfiles, id)
	} else {
		next.HarnessProfiles[id] = profile
	}
	if err := m.st.WriteJSON(configFile, next); err != nil {
		return err
	}
	m.cfg = next
	return nil
}

func (m *Manager) SetModelHarness(server, model, id string) error {
	if server == "" || model == "" || len(model) > 1024 || !ValidHarness(id) {
		return i18n.New("Choose a model and a harness profile")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !slices.ContainsFunc(m.cfg.Servers, func(s Server) bool { return s.ID == server }) {
		return i18n.New("unknown model server")
	}
	next := m.cfg
	next.ModelHarness = make(map[string]map[string]string, len(m.cfg.ModelHarness)+1)
	maps.Copy(next.ModelHarness, m.cfg.ModelHarness)
	models := make(map[string]string, len(next.ModelHarness[server])+1)
	maps.Copy(models, next.ModelHarness[server])
	if id == LegacyHarness {
		delete(models, model)
	} else {
		models[model] = id
	}
	if len(models) == 0 {
		delete(next.ModelHarness, server)
	} else {
		next.ModelHarness[server] = models
	}
	if err := m.st.WriteJSON(configFile, next); err != nil {
		return err
	}
	m.cfg = next
	return nil
}
