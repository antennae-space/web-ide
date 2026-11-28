package acp

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"antennae.space/ide/lib/i18n"
)

func configResult(res json.RawMessage) []ConfigOption {
	var r struct {
		ConfigOptions []ConfigOption `json:"configOptions"`
	}
	if json.Unmarshal(res, &r) != nil {
		return nil
	}
	return r.ConfigOptions
}

// Values are the provider's value IDs, including those in select groups.
func (c ConfigOption) Values() []string {
	type value struct {
		Value string `json:"value"`
	}
	var opts []struct {
		value
		Options []value `json:"options"`
	}
	if json.Unmarshal(c.Options, &opts) != nil {
		return nil
	}
	var vals []string
	for _, o := range opts {
		if o.Value != "" {
			vals = append(vals, o.Value)
		}
		for _, v := range o.Options {
			if v.Value != "" {
				vals = append(vals, v.Value)
			}
		}
	}
	return vals
}

// EffortOption prefers the ACP category. Older adapters that omit it must
// announce exactly one selector with a known reasoning effort ID.
func (i Info) EffortOption() (ConfigOption, string) {
	var fallback ConfigOption
	count := 0
	for _, c := range i.Config {
		if c.Type != "select" || c.ID == "" {
			continue
		}
		if c.Category == "thought_level" {
			return c, "thought_level"
		}
		if c.Category == "" {
			switch c.ID {
			case "effort", "thought_level", "reasoning_effort", "reasoningEffort":
				fallback = c
				count++
			}
		}
	}
	if count == 1 {
		return fallback, "option id"
	}
	return ConfigOption{}, ""
}

// Effort is the current value reported by the provider after launch.
func (i Info) Effort() string {
	if i.State == Starting || i.State == Failed {
		return ""
	}
	opt, _ := i.EffortOption()
	return opt.CurrentValue
}

func (s *Session) applyModel(gen int, model string) error {
	info := s.Info()
	for _, c := range info.Config {
		if c.Category != "model" || c.ID == "" {
			continue
		}
		vals := c.Values()
		if !slices.Contains(vals, model) {
			return i18n.Errorf("model %q is not available for %s: %s", model, info.Name, strings.Join(vals, " | "))
		}
		if _, err := s.setConfig(gen, c.ID, model); err != nil {
			return i18n.Errorf("the model %q was not applied: %v", model, err)
		}
		if s.Info().Model() != model {
			return i18n.Errorf("%s did not confirm the model %q", info.Name, model)
		}
		return nil
	}
	return i18n.Errorf("%s does not select a model: none is offered", info.Name)
}

func (s *Session) applyEffort(gen int, effort string) error {
	info := s.Info()
	opt, _ := info.EffortOption()
	if opt.ID == "" {
		return i18n.Errorf("%s does not offer a reasoning effort selector for this model", info.Name)
	}
	vals := opt.Values()
	if !slices.Contains(vals, effort) {
		return i18n.Errorf("reasoning effort %q is not available for %s: %s", effort, info.Name, strings.Join(vals, " | "))
	}
	if opt.CurrentValue == effort {
		return nil
	}
	if _, err := s.setConfig(gen, opt.ID, effort); err != nil {
		return i18n.Errorf("the reasoning effort %q was not applied: %v", effort, err)
	}
	confirmed, _ := s.Info().EffortOption()
	if confirmed.ID != opt.ID || confirmed.CurrentValue != effort {
		return i18n.Errorf("%s did not confirm the reasoning effort %q", info.Name, effort)
	}
	return nil
}

func (s *Session) setConfig(gen int, id, value string) (json.RawMessage, error) {
	s.mu.Lock()
	acpID := s.acp
	s.mu.Unlock()
	return s.call(gen, "session/set_config_option", map[string]string{"sessionId": acpID, "configId": id, "value": value}, 30*time.Second)
}

func (s *Session) SetConfig(id, value string) error {
	s.mu.Lock()
	if s.info.State == Starting || s.configuring {
		s.mu.Unlock()
		return i18n.New("the agent configuration is busy")
	}
	s.configuring = true
	gen := s.gen
	s.mu.Unlock()
	res, err := s.setConfig(gen, id, value)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.configuring = false
	if err != nil {
		return err
	}
	if !s.active(gen) {
		return i18n.New("the agent stopped")
	}
	effort, _ := s.info.EffortOption()
	for i, c := range s.info.Config {
		if c.ID != id {
			continue
		}
		if c.ID == effort.ID || c.Category == "model" {
			if c.CurrentValue != value {
				return i18n.Errorf("%s did not confirm %q for %s", s.info.Name, value, c.Name)
			}
		} else if configResult(res) == nil {
			s.info.Config = slices.Clone(s.info.Config)
			s.info.Config[i].CurrentValue = value
			s.changed()
		}
		break
	}
	return nil
}
