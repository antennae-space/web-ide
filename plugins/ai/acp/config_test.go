package acp

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestLaunchEffortFirstPrompt(t *testing.T) {
	t.Setenv("WEBIDE_FAKE_ACP_EFFORT", "update")
	m, _ := newManager(t, t.TempDir(), nil)
	defer m.CloseAll()
	info, err := m.CreateWith("claude", "", Options{Model: "sonnet", Effort: "medium", Prompt: "observe config"})
	if err != nil {
		t.Fatal(err)
	}
	if info.State != Starting || info.Effort() != "" || info.RequestedEffort != "medium" {
		t.Fatalf("launch receipt: %+v", info)
	}
	s, err := m.Get(info.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Prompt("blocks"); err != nil {
		t.Fatal(err)
	}
	waitState(t, s, Ready)
	info, thread := s.Thread()
	if info.Model() != "sonnet" || info.EffectiveEffort != "medium" || len(thread) != 4 ||
		thread[0].Text != "observe config" || thread[1].Text != "Prompt configuration: sonnet/medium" || thread[2].Text != "blocks" {
		t.Fatalf("launch config or prompt order: %+v, %+v", info, thread)
	}
}

func TestLaunchEffortRejections(t *testing.T) {
	for _, tc := range []struct{ fixture, model, want string }{
		{"", "opus", `reasoning effort "medium" is not available`},
		{"absent", "sonnet", "does not offer a reasoning effort selector"},
		{"reject", "sonnet", "fixture effort refused"},
		{"unconfirmed", "sonnet", `did not confirm the reasoning effort "medium"`},
	} {
		t.Run(tc.model+"/"+tc.fixture, func(t *testing.T) {
			t.Setenv("WEBIDE_FAKE_ACP_EFFORT", tc.fixture)
			m, _ := newManager(t, t.TempDir(), nil)
			defer m.CloseAll()
			info, err := m.CreateWith("claude", "", Options{Model: tc.model, Effort: "medium", Prompt: "observe config"})
			if err != nil {
				t.Fatal(err)
			}
			s, err := m.Get(info.ID)
			if err != nil {
				t.Fatal(err)
			}
			waitState(t, s, Failed)
			info, thread := s.Thread()
			if !strings.Contains(info.Error, tc.want) || info.EffectiveEffort != "" || len(thread) != 0 {
				t.Fatalf("failed launch: %+v, %+v", info, thread)
			}
			if err := s.Prompt("blocks"); err == nil {
				t.Fatal("a failed launch accepted a prompt")
			}
			if tc.fixture == "absent" {
				info, err := m.CreateWith("claude", "", Options{Prompt: "observe config"})
				if err != nil {
					t.Fatal(err)
				}
				defaults, err := m.Get(info.ID)
				if err != nil {
					t.Fatal(err)
				}
				waitState(t, defaults, Ready)
				info, thread := defaults.Thread()
				if info.EffectiveEffort != "" || len(thread) != 2 || thread[1].Text != "Prompt configuration: opus/unavailable" {
					t.Fatalf("launch without an effort selector: %+v, %+v", info, thread)
				}
			}
		})
	}
}

func TestPendingLaunchEffortRestored(t *testing.T) {
	dir := t.TempDir()
	m, _ := newManager(t, dir, nil)
	info, err := m.CreateWith("claude", "", Options{Model: "sonnet", Effort: "medium", Prompt: "observe config"})
	if err != nil {
		t.Fatal(err)
	}
	m.Release()
	m, _ = newManager(t, dir, nil)
	defer m.CloseAll()
	s, err := m.Get(info.ID)
	if err != nil {
		t.Fatal(err)
	}
	waitState(t, s, Ready)
	info, thread := s.Thread()
	if info.RequestedEffort != "medium" || len(thread) != 2 || thread[1].Text != "Prompt configuration: sonnet/medium" {
		t.Fatalf("restored launch: %+v, %+v", info, thread)
	}
}

func TestEffortOption(t *testing.T) {
	fallback := ConfigOption{ID: "effort", Type: "select"}
	category := ConfigOption{ID: "reasoning", Type: "select", Category: "thought_level",
		Options: json.RawMessage(`[{"group":"default","options":[{"value":"medium"},{"value":"deep"}]}]`)}
	info := Info{Config: []ConfigOption{fallback, category}}
	opt, source := info.EffortOption()
	if opt.ID != "reasoning" || source != "thought_level" || !slices.Equal(opt.Values(), []string{"medium", "deep"}) {
		t.Fatalf("categorized option: %+v (%s)", opt, source)
	}
	info.Config = []ConfigOption{fallback}
	if opt, source := info.EffortOption(); opt.ID != "effort" || source != "option id" {
		t.Fatalf("fallback option: %+v (%s)", opt, source)
	}
	info.Config = append(info.Config, ConfigOption{ID: "reasoning_effort", Type: "select"})
	if opt, _ := info.EffortOption(); opt.ID != "" {
		t.Fatalf("ambiguous effort: %+v", opt)
	}
}
