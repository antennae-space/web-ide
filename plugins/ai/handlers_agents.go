package ai

import (
	"context"
	"encoding/base64"
	"encoding/json"

	"antennae.space/ide/lib/i18n"
	"antennae.space/ide/plugins/ai/acp"
	"antennae.space/ide/pod/runtime"
)

// Agents tool: sessions of CLI agents through ACP (package acp), one per tab.
func (s *A) registerAgents() {
	s.registerAgentStats()
	catalog := func() acp.Catalog { return acp.Catalog{Dir: s.Store.Path("acp")} }
	withAgents := func(f func(ctx context.Context, c *Client, rt *runtime.Runtime, m *acp.Manager, p json.RawMessage) (any, error)) handler {
		return func(ctx context.Context, c *Client, p json.RawMessage) (any, error) {
			rt, err := c.runtime()
			if err != nil {
				return nil, err
			}
			m := s.agentsOf(rt)
			if m == nil {
				return nil, i18n.New("agents run on local projects only")
			}
			return f(ctx, c, rt, m, p)
		}
	}
	withOwner := func(f func(m *acp.Manager, id string, p json.RawMessage) (any, error)) handler {
		return func(ctx context.Context, c *Client, p json.RawMessage) (any, error) {
			a, err := bind[struct{ ID, Project string }](p)
			if err != nil {
				return nil, err
			}
			rt, err := c.runtime()
			if err != nil {
				return nil, err
			}
			if a.Project != "" && a.Project != rt.P.ID {
				owner, ok := s.Projects.Get(a.Project)
				if !ok || owner.Parent != rt.P.ID || owner.Type != "local" ||
					rt.P.Parent != "" || c.call.Window == nil || c.call.Window.Home() != rt.P.ID {
					return nil, i18n.New("agent session not found")
				}
				rt, err = s.pod.Runtime(owner.ID)
				if err != nil {
					return nil, err
				}
			}
			m := s.agentsOf(rt)
			if m == nil {
				return nil, i18n.New("agents run on local projects only")
			}
			return f(m, a.ID, p)
		}
	}
	withSession := func(f func(s *acp.Session, p json.RawMessage) (any, error)) handler {
		return withOwner(func(m *acp.Manager, id string, p json.RawMessage) (any, error) {
			sess, err := m.Get(id)
			if err != nil {
				return nil, err
			}
			return f(sess, p)
		})
	}

	// The agents of the + menu; local: false on an SSH project (no agent there yet).
	s.handle("agents.catalog", func(ctx context.Context, c *Client, p json.RawMessage) (any, error) {
		local := true
		if rt, err := c.runtime(); err == nil {
			local = s.agentsOf(rt) != nil
		}
		return map[string]any{"agents": catalog().List(), "local": local}, nil
	})
	s.handle("agents.install", func(ctx context.Context, c *Client, p json.RawMessage) (any, error) {
		a, err := bind[struct{ Agent string }](p)
		if err != nil {
			return nil, err
		}
		if err := catalog().Install(ctx, a.Agent); err != nil {
			return nil, err
		}
		return catalog().List(), nil
	})
	s.handle("agents.list", withAgents(func(ctx context.Context, c *Client, rt *runtime.Runtime, m *acp.Manager, p json.RawMessage) (any, error) {
		list := []agentInfo{}
		for _, info := range m.List() {
			list = append(list, ownedAgent(&rt.P, info))
		}
		return list, nil
	}))
	s.handle("agents.family", withAgents(func(ctx context.Context, c *Client, rt *runtime.Runtime, m *acp.Manager, p json.RawMessage) (any, error) {
		if rt.P.Parent != "" || c.call.Window == nil || c.call.Window.Home() != rt.P.ID {
			return nil, i18n.New("agent session not found")
		}
		return s.agentList(s.agentProjects(rt.P.ID, func(string) bool { return true }), true), nil
	}))
	s.handle("agents.create", withAgents(func(ctx context.Context, c *Client, rt *runtime.Runtime, m *acp.Manager, p json.RawMessage) (any, error) {
		a, err := bind[struct{ Agent string }](p)
		if err != nil {
			return nil, err
		}
		info, err := m.Create(a.Agent, "")
		owned := ownedAgent(&rt.P, info)
		if err == nil {
			c.call.EmitOthers("agents.created", owned)
		}
		return owned, err
	}))
	s.handle("agents.get", withSession(func(sess *acp.Session, p json.RawMessage) (any, error) {
		info, entries := sess.Thread()
		return map[string]any{"info": info, "entries": entries}, nil
	}))
	s.handle("agents.prompt", withSession(func(sess *acp.Session, p json.RawMessage) (any, error) {
		a, err := bind[struct {
			Text  string
			Parts []acp.Part
		}](p)
		if err != nil {
			return nil, err
		}
		return nil, sess.Prompt(a.Text, a.Parts...)
	}))
	// A queued prompt taken back: its text goes back to the message box.
	s.handle("agents.unqueue", withSession(func(sess *acp.Session, p json.RawMessage) (any, error) {
		a, err := bind[struct{ Index int }](p)
		if err != nil {
			return nil, err
		}
		text, err := sess.Unqueue(a.Index)
		return map[string]string{"text": text}, err
	}))
	// An image of a prompt, as a data URL.
	s.handle("agents.image", withSession(func(sess *acp.Session, p json.RawMessage) (any, error) {
		a, err := bind[struct{ File string }](p)
		if err != nil {
			return nil, err
		}
		data, mime, err := sess.Image(a.File)
		if err != nil {
			return nil, err
		}
		return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), nil
	}))
	s.handle("agents.cancel", withSession(func(sess *acp.Session, p json.RawMessage) (any, error) {
		return nil, sess.Cancel()
	}))
	s.handle("agents.answer", withSession(func(sess *acp.Session, p json.RawMessage) (any, error) {
		a, err := bind[struct {
			Index  int
			Option string
		}](p)
		if err != nil {
			return nil, err
		}
		return nil, sess.Answer(a.Index, a.Option)
	}))
	s.handle("agents.config", withSession(func(sess *acp.Session, p json.RawMessage) (any, error) {
		a, err := bind[struct{ Config, Value string }](p)
		if err != nil {
			return nil, err
		}
		return nil, sess.SetConfig(a.Config, a.Value)
	}))
	// agents.follow: the page opens the file of each edit of the session.
	s.handle("agents.follow", withSession(func(sess *acp.Session, p json.RawMessage) (any, error) {
		a, err := bind[struct{ Value bool }](p)
		if err != nil {
			return nil, err
		}
		sess.SetFollow(a.Value)
		return nil, nil
	}))
	// agents.autoOpen sets, for one session, whether its questions open by themselves (null:
	// the setting of the page).
	s.handle("agents.autoOpen", withSession(func(sess *acp.Session, p json.RawMessage) (any, error) {
		a, err := bind[struct {
			Value *bool `json:"value"`
		}](p)
		if err != nil {
			return nil, err
		}
		sess.SetAutoOpen(a.Value)
		return nil, nil
	}))
	s.handle("agents.restart", withSession(func(sess *acp.Session, p json.RawMessage) (any, error) {
		return nil, sess.Restart()
	}))
	s.handle("agents.close", withOwner(func(m *acp.Manager, id string, p json.RawMessage) (any, error) {
		return nil, m.Close(id)
	}))
}
