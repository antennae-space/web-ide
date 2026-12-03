package ai

import (
	"cmp"
	"slices"

	"antennae.space/ide/lib/i18n"
	"antennae.space/ide/plugins/ai/acp"
	"antennae.space/ide/pod/plugins"
	"antennae.space/ide/pod/projects"
)

type agentInfo struct {
	acp.Info
	Project  string         `json:"project"`
	Worktree *agentWorktree `json:"worktree,omitempty"`
}

type agentWorktree struct {
	Title  string `json:"title"`
	Ticket int64  `json:"ticket,omitempty"`
}

func ownedAgent(p *projects.Project, info acp.Info) agentInfo {
	out := agentInfo{Info: info, Project: p.ID}
	if p.Parent != "" {
		out.Worktree = &agentWorktree{Title: p.Name(), Ticket: p.Ticket}
	}
	return out
}

func (s *A) agentProjects(root string, allows func(string) bool) []*projects.Project {
	var out []*projects.Project
	for _, id := range append([]string{root}, s.Projects.Children(root)...) {
		if !allows(id) {
			continue
		}
		if p, ok := s.Projects.Get(id); ok && p.Type == "local" && (p.ID == root || p.Parent == root) {
			out = append(out, p)
		}
	}
	return out
}

func (s *A) agentList(projects []*projects.Project, restore bool) []agentInfo {
	out := []agentInfo{}
	for _, p := range projects {
		m := s.agentParts.manager(p.ID)
		var infos []acp.Info
		if m == nil {
			infos = acp.SavedSessions(s.Store.Path("agents", p.ID))
			// A window of the main project takes back saved worktree sessions through
			// their own runtime, just as a window of the worktree does.
			if restore && len(infos) > 0 {
				if rt, err := s.pod.Runtime(p.ID); err == nil {
					m = s.agentsOf(rt)
				}
			}
			if m == nil {
				m = s.agentParts.manager(p.ID)
			}
		}
		if m != nil {
			infos = m.List()
		}
		for _, info := range infos {
			out = append(out, ownedAgent(p, info))
		}
	}
	slices.SortFunc(out, func(a, b agentInfo) int {
		return cmp.Or(cmp.Compare(a.Started, b.Started), cmp.Compare(a.ID, b.ID), cmp.Compare(a.Project, b.Project))
	})
	return out
}

func (s *A) mcpAgentProjects(sc plugins.MCPScope) ([]*projects.Project, error) {
	if sc.Here.Type != "local" || s.Store == nil {
		return nil, i18n.New("agents run on local projects only")
	}
	return s.agentProjects(sc.Root.ID, func(id string) bool {
		if sc.AllowsProject == nil {
			return id == sc.Here.ID
		}
		return sc.AllowsProject(id, sc.Root.ID)
	}), nil
}

type agentSessionRef struct {
	project string
	live    *acp.Session
	info    acp.Info
	entries []acp.Entry
}

func (s *A) mcpAgentSession(sc plugins.MCPScope, id string) (agentSessionRef, error) {
	projects, err := s.mcpAgentProjects(sc)
	if err != nil {
		return agentSessionRef{}, err
	}
	var found agentSessionRef
	for _, p := range projects {
		ref := agentSessionRef{project: p.ID}
		m := s.agentParts.manager(p.ID)
		if m == nil {
			ref.info, ref.entries, _ = acp.SavedThread(s.Store.Path("agents", p.ID), id)
			m = s.agentParts.manager(p.ID)
		}
		if m != nil {
			live, err := m.Get(id)
			if err != nil {
				continue
			}
			ref.live = live
		} else if ref.info.ID == "" {
			continue
		}
		if found.project != "" {
			return agentSessionRef{}, i18n.New("agent session id is ambiguous in the MCP grant")
		}
		found = ref
	}
	if found.project == "" {
		return agentSessionRef{}, i18n.New("agent session not found")
	}
	return found, nil
}

func (s *A) mcpLiveAgent(sc plugins.MCPScope, id string) (*acp.Session, error) {
	ref, err := s.mcpAgentSession(sc, id)
	if err != nil {
		return nil, err
	}
	if ref.live != nil {
		return ref.live, nil
	}
	rt, err := s.pod.Runtime(ref.project)
	if err != nil {
		return nil, err
	}
	if m := s.agentsOf(rt); m != nil {
		return m.Get(id)
	}
	return nil, i18n.New("agent session not found")
}
