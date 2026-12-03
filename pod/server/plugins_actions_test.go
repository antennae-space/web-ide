package server

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"antennae.space/ide/pod/assistant"
	"antennae.space/ide/pod/plugins"
	"antennae.space/ide/pod/sshx"
)

func TestPluginSettingsAndPolicy(t *testing.T) {
	s, _ := newServer(t)
	m := plugins.Manifest{ID: "db", Contributes: plugins.Contributions{Settings: &plugins.SettingsSchema{Properties: map[string]plugins.Setting{
		"rows": {Type: "number", Title: "Rows", Default: 100.0}, "loud": {Type: "boolean", Title: "Loud"}}}}}
	if v := s.pluginSettingValues(m); v["rows"] != 100.0 || len(v) != 1 {
		t.Fatalf("defaults: %v", v)
	}
	if _, err := s.Settings.Save(json.RawMessage(`{"pluginSettings":{"db":{"rows":5,"other":1}},"pluginAI":{"db":{"main":"ask","prod":"write","dev":"bogus"}}}`), "t"); err != nil {
		t.Fatal(err)
	}
	if v := s.pluginSettingValues(m); v["rows"] != 5.0 || v["other"] != nil {
		t.Fatalf("set, undeclared keys left out: %v", v)
	}
	for target, want := range map[string]string{"main": aiAsk, "prod": aiWrite, "dev": aiRead, "unknown": aiRead} {
		if got := s.aiPolicy("db", target); got != want {
			t.Fatalf("%s: %s, want %s", target, got, want)
		}
	}
	if got := s.aiPolicy("other", "prod"); got != aiRead {
		t.Fatalf("another plugin's policy: %s", got)
	}
	// Targets declared by the backend, kept by the pod.
	e := plugins.External{Manifest: m}
	if _, err := s.backendSettings(e, "ai.targets", json.RawMessage(`{"targets":[{"id":"main","label":"Main DB"}]}`)); err != nil {
		t.Fatal(err)
	}
	if got := s.aiTargets("db"); len(got) != 1 || got[0].Label != "Main DB" {
		t.Fatalf("targets: %v", got)
	}
	if _, err := s.backendSettings(e, "ai.targets", json.RawMessage(`{"targets":[{"id":"","label":"x"}]}`)); err == nil {
		t.Fatal("an empty target")
	}
}

func TestAssistantContributionDescriptors(t *testing.T) {
	s, ts := newServer(t)
	a, _ := dial(t, ts, s.Token)
	id := a.call("projects.create", map[string]any{"type": "local", "path": t.TempDir()})["result"].(map[string]any)["id"].(string)
	rt, err := s.openRuntime(id, sshx.Creds{})
	if err != nil {
		t.Fatal(err)
	}
	props := map[string]any{"target": map[string]any{"type": "string"}}
	m := plugins.Manifest{ID: "demo", Name: "Demo", Backend: "bin/demo", APIVersion: plugins.APIVersion,
		Contributes: plugins.Contributions{
			AssistantTools: []string{"demo_where"},
			ToolSchemas:    map[string]plugins.ToolSchema{"demo_where": {Description: "Reports the project.", Properties: props}},
			Actions: []plugins.Action{
				{ID: "read", Label: "Read", Description: "Reads.", Access: "read", Properties: props},
				{ID: "write", Label: "Write", Description: "Writes.", Access: "write", Properties: props, Target: "target"},
			},
		}}
	external := plugins.External{Manifest: m, Version: "1.0.0", Official: true}
	if err := s.Plugins.SetExternal(external); err != nil {
		t.Fatal(err)
	}
	lend := podLend{s}
	var got []string
	for _, d := range lend.AssistantTools(rt) {
		if d.Owner == "demo" {
			got = append(got, d.Def.Name)
		}
	}
	if !slices.Equal(got, []string{"demo_where", "demo_read", "demo_write"}) {
		t.Fatalf("contribution order: %v", got)
	}
	for name, readOnly := range map[string]bool{"demo_where": false, "demo_read": true, "demo_write": false} {
		d, ok := lend.AssistantTool(name)
		if !ok || d.Owner != "demo" || d.ReadOnly != readOnly || !strings.Contains(string(d.Def.JSON), `"target":{"type":"string"}`) {
			t.Fatalf("%s descriptor: %+v", name, d)
		}
	}
	payload := json.RawMessage(`{"target":"main"}`)
	write, _ := lend.AssistantTool("demo_write")
	res, err := write.Run(context.Background(), rt, payload, "en", assistant.Options{})
	if err != nil || res.Status != "error" || !strings.Contains(res.Content, "read only") {
		t.Fatalf("generated action policy: %+v, %v", res, err)
	}
	// A descriptor acquired before a change cannot use stale ReadOnly metadata.
	read, _ := lend.AssistantTool("demo_read")
	external.Manifest.Contributes.Actions = slices.Clone(m.Contributes.Actions)
	external.Manifest.Contributes.Actions[0].Access = "write"
	if err := s.Plugins.SetExternal(external); err != nil {
		t.Fatal(err)
	}
	if _, err := read.Run(context.Background(), rt, payload, "en", assistant.Options{}); err == nil {
		t.Fatal("stale descriptor accepted")
	}
}
