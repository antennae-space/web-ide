package llm

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"antennae.space/ide/pod/store"
)

func TestHarnessSelectionAndPersistence(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := New(st)
	for _, server := range []string{"fixture", "other"} {
		if err := m.SaveServer(Server{ID: server, URL: "https://example.invalid"}, false); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.SetModelHarness("fixture", "model", "custom"); err != nil {
		t.Fatal(err)
	}
	profile := json.RawMessage(`{"version":1,"enabledTools":["native:read_file"],"prompt":"Synthetic prompt","experimental":{"toolDiscovery":true}}`)
	if err := m.SaveHarness("custom", profile); err != nil {
		t.Fatal(err)
	}
	m = New(st)
	for _, tc := range []struct{ server, model, override, want string }{
		{"fixture", "model", "", "custom"},
		{"fixture", "model", "legacy", "legacy"},
		{"fixture", "model", "local", "local"},
		{"fixture", "other", "", "legacy"},
		{"other", "model", "", "legacy"},
	} {
		id, p := m.Harness(tc.server, tc.model, tc.override)
		if id != tc.want || (id == LegacyHarness) != (p == nil) {
			t.Fatalf("%+v resolved to %q, %+v", tc, id, p)
		}
		if id == "custom" && (p.Prompt != "Synthetic prompt" || !slices.Equal(p.EnabledTools, []string{"native:read_file"}) ||
			p.Experimental == nil || !p.Experimental.ToolDiscovery) {
			t.Fatalf("profile did not persist: %+v", p)
		}
	}
	if err := m.SaveHarness("custom", nil); err != nil {
		t.Fatal(err)
	}
	id, p := New(st).Harness("fixture", "model", "")
	if id != "custom" || p.Version != 1 || p.EnabledTools == nil || len(p.EnabledTools) != 0 || p.Prompt != "" {
		t.Fatalf("reset changed the selection or kept edits: %q %+v", id, p)
	}
	if err := m.SetModelHarness("fixture", "model", "legacy"); err != nil {
		t.Fatal(err)
	}
	if id, p := New(st).Harness("fixture", "model", ""); id != "legacy" || p != nil {
		t.Fatalf("restoring the model default failed: %q %+v", id, p)
	}
}

func TestHarnessImportValidation(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := New(st)
	const valid = `{"version":1,"enabledTools":["native:read_file","plugin:fixture:fixture_greet"],"overrides":{"native:read_file":{"description":"Fixture"}},"compaction":{"autoCompact":false,"compactAt":80},"experimental":{"effortTool":false}}`
	if err := m.SaveHarness("pi", json.RawMessage(valid)); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		`{"version":2,"enabledTools":[]}`,
		`{"version":1,"enabledTools":null}`,
		`{"version":1,"enabledTools":["read_file"]}`,
		`{"version":1,"enabledTools":["native:read_file","native:read_file"]}`,
		`{"version":1,"enabledTools":[],"maxOutputTokens":-1}`,
		`{"version":1,"enabledTools":[],"compaction":{"compactAt":50}}`,
		`{"version":1,"enabledTools":[],"experimental":{"grant":true}}`,
		`{"version":1,"enabledTools":[],"overrides":{"native:read_file":{"description":"Fixture","parameters":{}}}}`,
		`{"version":1,"enabledTools":[]} {}`,
		valid + strings.Repeat(" ", 128*1024),
	} {
		if err := m.SaveHarness("pi", json.RawMessage(raw)); err == nil {
			t.Fatalf("accepted invalid profile: %.240s", raw)
		}
	}
	if err := m.SaveHarness(LegacyHarness, json.RawMessage(valid)); err == nil {
		t.Fatal("Legacy was editable")
	}
	before, _ := json.Marshal(m.HarnessProfiles()["pi"])
	after, _ := json.Marshal(New(st).HarnessProfiles()["pi"])
	if string(before) != valid || string(after) != valid {
		t.Fatalf("invalid import changed the last valid profile: %s %s", before, after)
	}
}

func TestHarnessPresets(t *testing.T) {
	for _, id := range HarnessIDs()[1:] {
		p := defaultHarness(id)
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := decodeHarness(raw); err != nil {
			t.Fatalf("invalid %s preset: %v", id, err)
		}
		for _, name := range p.EnabledTools {
			switch name {
			case "native:bash", "native:run_command", "native:console_input", "native:run_saved_command", "native:share_preview", "native:spawn_agent":
				if id != "shell-only" {
					t.Fatalf("%s preset offers %s", id, name)
				}
			}
		}
	}
}
