package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/url"
	"strings"

	"antennae.space/ide/lib/i18n"
	"antennae.space/ide/lib/identity"
	"antennae.space/ide/pod/plugins"
	"antennae.space/ide/pod/push"
)

func (s *Server) initFeed() {
	var err error
	s.Notify, err = push.OpenFeed(s.Store.Dir())
	if err != nil {
		log.Printf("notification feed: %v", err)
	}
}

// feedScope binds retained history to this pod and its current account.
func (s *Server) feedScope() string {
	if s.FeedIdentity == nil {
		return ""
	}
	account, _, _ := s.FeedIdentity.State()
	sum := sha256.Sum256([]byte(s.FeedIdentity.ID() + ":" + account))
	return hex.EncodeToString(sum[:])
}

// feedViewer uses the existing transport authorization. Token and loopback windows
// share the pod owner's state because they have no distinct authenticated identities.
func (s *Server) feedViewer(c *Client) string {
	if peer := identity.PeerOf(c.ctx); peer != nil {
		if peer.Kind != identity.KindBrowser || (s.FeedIdentity != nil && s.FeedIdentity.PeerError(peer) != nil) {
			return ""
		}
		return "member:" + peer.Key
	}
	return "owner"
}

// feedVisibility captures the window scope. The main project can read the notes of
// each registered worktree. A worktree window also sees notes of its main project.
func (s *Server) feedVisibility(c *Client) func(*push.Entry) bool {
	scope := s.feedScope()
	s.mu.Lock()
	home := c.home
	attached := make(map[string]bool, len(c.attached))
	for id := range c.attached {
		attached[id] = true
	}
	s.mu.Unlock()
	family := s.family(home)
	return func(e *push.Entry) bool {
		if e.Scope != scope {
			return false
		}
		if e.Project == "" {
			return true
		}
		if home == "" || family != e.Project {
			return false
		}
		owner := e.Project
		if e.Worktree != "" {
			owner = e.Worktree
		}
		p, ok := s.Projects.Get(owner)
		return ok && (e.Worktree == "" || p.Parent == e.Project) &&
			(e.Worktree == "" || home == family || home == owner || attached[owner])
	}
}

func (s *Server) registerFeed() {
	s.handle("notify.list", func(ctx context.Context, c *Client, p json.RawMessage) (any, error) {
		a, err := bind[struct {
			Cursor string `json:"cursor"`
			Limit  int    `json:"limit"`
		}](p)
		if err != nil {
			return nil, err
		}
		viewer := s.feedViewer(c)
		if viewer == "" || s.Notify == nil {
			return nil, i18n.New("this pod has no notification feed")
		}
		items, next, reset, unread := s.Notify.Page(viewer, a.Cursor, a.Limit, s.feedVisibility(c))
		out := make([]map[string]any, 0, len(items))
		for _, e := range items {
			t := e.Text(c.language())
			out = append(out, map[string]any{
				"id": e.ID, "kind": e.Kind, "project": e.Project, "worktree": e.Worktree,
				"link": e.Link, "created": e.Created, "title": t.Title, "body": t.Body, "read": e.Read[viewer],
			})
		}
		return map[string]any{"items": out, "cursor": next, "reset": reset, "unread": unread}, nil
	})
	s.handle("notify.read", func(ctx context.Context, c *Client, p json.RawMessage) (any, error) {
		a, err := bind[struct{ ID string }](p)
		if err != nil {
			return nil, err
		}
		viewer := s.feedViewer(c)
		if viewer == "" || s.Notify == nil {
			return nil, i18n.New("this pod has no notification feed")
		}
		e, changed, err := s.Notify.MarkRead(viewer, a.ID, s.feedVisibility(c))
		if err != nil {
			log.Printf("notification read state: %v", err)
			return nil, i18n.New("could not save notification read state")
		}
		if e == nil {
			return nil, i18n.New("notification not found")
		}
		if changed {
			s.deliverFeed(e, viewer)
		}
		return map[string]any{"id": e.ID, "read": true}, nil
	})
	s.handle("notify.open", func(ctx context.Context, c *Client, p json.RawMessage) (any, error) {
		a, err := bind[struct{ Link string }](p)
		if err != nil {
			return nil, err
		}
		if s.feedViewer(c) == "" || s.Notify == nil {
			return nil, i18n.New("this pod has no notification feed")
		}
		e := s.Notify.EntryByLink(a.Link)
		if e == nil || !s.feedVisibility(c)(e) {
			return nil, i18n.New("notification not found")
		}
		return map[string]string{"path": e.Path}, nil
	})
}

// feedLink brings the window to the owner project before it resolves the opaque link.
func feedLink(e *push.Entry) string {
	id := e.Worktree
	if id == "" {
		id = e.Project
	}
	if id == "" {
		return "/?notification=" + e.Link
	}
	return "/project/" + url.PathEscape(id) + "?notification=" + e.Link
}

func (s *Server) commitNote(n plugins.Note) (*push.Entry, bool, error) {
	if s.Notify == nil {
		return nil, false, errors.New("store unavailable")
	}
	project, owner := n.Project, n.Project
	if owner != "" {
		p, ok := s.Projects.Get(owner)
		if !ok {
			return nil, false, errors.New("notification owner unavailable")
		}
		if p.Parent != "" {
			project = p.Parent
		} else {
			owner = ""
		}
	}
	// The path must stay in the owner project. It can name a query or a detached console.
	path, err := url.ParseRequestURI(n.Path)
	base := "/"
	if n.Project != "" {
		base = "/project/" + url.PathEscape(n.Project)
	}
	if err != nil || path.IsAbs() || path.Host != "" ||
		(path.EscapedPath() != base && (n.Project == "" || !strings.HasPrefix(path.EscapedPath(), base+"/console/"))) {
		return nil, false, errors.New("invalid notification destination")
	}
	texts := make(map[string]push.FeedText, len(i18n.Languages))
	for _, lang := range i18n.Languages {
		title, body := n.Text(lang)
		texts[lang] = push.FeedText{Title: title, Body: body}
	}
	return s.Notify.Commit(push.NewNote{Scope: s.feedScope(), Kind: n.Kind, Source: n.Source, Event: n.Event,
		Project: project, Worktree: owner, Ref: n.Ref, Path: path.String(), Texts: texts})
}

// deliverFeed sends an invalidation to the same windows that may list the entry.
// Read changes affect only windows of the viewer that made the change.
func (s *Server) deliverFeed(e *push.Entry, viewer string) {
	s.mu.Lock()
	targets := make([]*Client, 0, len(s.clients))
	for c := range s.clients {
		targets = append(targets, c)
	}
	s.mu.Unlock()
	for _, c := range targets {
		if v := s.feedViewer(c); v != "" && (viewer == "" || v == viewer) && s.feedVisibility(c)(e) {
			c.push("notify.changed", nil)
		}
	}
}
