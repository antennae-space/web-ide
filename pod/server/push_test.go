package server

import (
	"context"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"antennae.space/ide/lib/identity"
	"antennae.space/ide/lib/tunnel"
	"antennae.space/ide/pod/config"
	"antennae.space/ide/pod/desks"
	"antennae.space/ide/pod/hfcache"
	"antennae.space/ide/pod/plugins"
	"antennae.space/ide/pod/plugins/builtin"
	"antennae.space/ide/pod/projects"
	"antennae.space/ide/pod/push"
	"antennae.space/ide/pod/settings"
	"antennae.space/ide/pod/sshx"
	"antennae.space/ide/pod/store"
)

type sentPush struct {
	sub, topic string
	body       []byte
}

// TestPushNotifications: a subscribed device gets the failure of a test command, encrypted for
// its keys, with the link that opens the project; not while it shows a window, nor once the
// kind is off; feedback by the assistant is sent, the user's own is not.
func TestPushNotifications(t *testing.T) {
	s, ts := newServer(t)
	subs, err := push.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sent := make(chan sentPush, 8)
	s.Push = subs
	s.PushSend = func(sub string, body []byte, ttl int, urgency, topic string) error {
		sent <- sentPush{sub, topic, body}
		return nil
	}
	s.RelayStatus = func() RelayInfo { return RelayInfo{PodID: "pod1"} }
	a, err := dial(t, ts, s.Token)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	id := a.call("projects.create", map[string]any{"type": "local", "path": dir})["result"].(map[string]any)["id"].(string)
	a.call("project.open", map[string]any{"id": id})

	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	a.call("push.subscribe", map[string]any{"device": "dev1", "sub": "sub1", "p256dh": identity.B64u(ua.PublicKey().Bytes()), "auth": identity.B64u(auth)})
	st := a.call("push.status", map[string]any{"device": "dev1"})["result"].(map[string]any)
	if st["available"] != true || st["subscribed"] != true || st["choices"].(map[string]any)["tests"] != true {
		t.Fatalf("status: %+v", st)
	}

	read := func(why string) map[string]string {
		t.Helper()
		select {
		case p := <-sent:
			plain, err := push.Decrypt(ua, auth, p.body)
			if err != nil || p.sub != "sub1" {
				t.Fatalf("%s: %q %v", why, p.sub, err)
			}
			var m map[string]string
			_ = json.Unmarshal(plain, &m)
			return m
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: nothing sent", why)
		}
		return nil
	}
	none := func(why string) {
		t.Helper()
		select {
		case <-sent:
			t.Fatalf("%s: a notification was sent", why)
		case <-time.After(700 * time.Millisecond):
		}
	}

	saved := a.call("commands.save", map[string]any{"commands": []map[string]any{
		{"name": "Unit tests", "command": "exit 3", "flag": "test"},
		{"name": "Build", "command": "exit 2", "flag": "build"},
	}})["result"].([]any)
	tests, build := saved[0].(map[string]any)["id"].(string), saved[1].(map[string]any)["id"].(string)

	a.call("commands.run", map[string]any{"id": tests})
	m := read("tests failed")
	if m["title"] != "Tests failed" || strings.Contains(m["body"], "exit 3") ||
		!strings.HasPrefix(m["url"], "/#pod=pod1&open=%2Fproject%2F"+id+"%3Fnotification%3D") || m["tag"] != "tests-"+tests {
		t.Fatalf("tests failed: %+v", m)
	}
	// Another flag is no test.
	a.call("commands.run", map[string]any{"id": build})
	none("a build command")

	// A visible window of the device: nothing.
	a.call("window.visible", map[string]any{"device": "dev1", "visible": true})
	a.call("commands.run", map[string]any{"id": tests})
	none("a visible window")
	a.call("window.visible", map[string]any{"device": "dev1", "visible": false})

	// The kind turned off.
	a.call("push.settings", map[string]any{"device": "dev1", "kind": "tests", "on": false})
	a.call("commands.run", map[string]any{"id": tests})
	none("the kind is off")

	// A device subscribed in French (the feedback of the Kanban notifies through notify, #156).
	a.call("client.lang", map[string]any{"lang": "fr"})
	a.call("push.subscribe", map[string]any{"device": "dev1", "sub": "sub1", "p256dh": identity.B64u(ua.PublicKey().Bytes()), "auth": identity.B64u(auth)})
	mc := newMCPClient(t, s, ts.URL, id)

	// A question of an agent through MCP (Questions tool): the agent asks.
	done := make(chan string, 1)
	go func() {
		text, _ := mc.tool("ask_user", map[string]any{"cwd": dir, "questions": []map[string]any{{"question": "Go on?", "options": []string{"Yes", "No"}}}})
		done <- text
	}()
	m = read("a question")
	if m["title"] != "L'agent a besoin de vous" || !strings.Contains(m["url"], "notification") || m["tag"] != "questions-"+id {
		t.Fatalf("question: %+v", m)
	}
	q := a.call("questions.list", nil)["result"].([]any)[0].(map[string]any)
	a.call("questions.answer", map[string]any{"id": q["id"], "answers": [][]string{{"Yes"}}})
	<-done

	// The test notification, and a subscription the relay dropped.
	a.call("push.test", map[string]any{"device": "dev1"})
	if m = read("test"); m["title"] != "Les notifications fonctionnent" {
		t.Fatalf("test: %+v", m)
	}
	subs.Gone("sub1")
	if r := a.callRaw("push.test", map[string]any{"device": "dev1"}); r["error"] == nil {
		t.Fatal("a device whose subscription is gone has no notification")
	}
}

func TestPushTopic(t *testing.T) {
	if got := pushTopic("tests-ab.c/d"); got != "tests-abcd" {
		t.Fatal(got)
	}
	if got := pushTopic(strings.Repeat("x", 40)); len(got) != 32 {
		t.Fatal(got)
	}
}

// feedServer builds a server on a data folder the test keeps, so a second server started on the
// same folder reads the same feed back (a restart of the pod).
func feedServer(t *testing.T, st *store.Store, set func(*Server)) (*Server, *httptest.Server) {
	cfg, _ := config.Load(st)
	reg, _ := projects.Load(st)
	sets, _ := settings.Load(st)
	s := &Server{Cfg: cfg, Store: st, Token: "secret-token-0123456789abcdef0123", Projects: reg, Settings: sets,
		Desks: desks.New(st), Models: hfcache.New(st.Path("models", "hf")), Pool: sshx.NewPool(sshx.NewHostKeys(st.Path("known_hosts"))),
		Static: fstest.MapFS{"index.html": {Data: []byte(`<html><script src="./assets/app.js"></script>app</html>`)}}}
	s.Plugins = builtin.Registry(false)
	if set != nil {
		set(s)
	}
	s.Init()
	ts := httptest.NewServer(s)
	t.Cleanup(func() {
		ts.Close()
		s.Shutdown()
	})
	return s, ts
}

// feedEvent waits for one event of a name and answers its data.
func feedEvent(t *testing.T, w *wsClient, name string) map[string]any {
	t.Helper()
	for {
		select {
		case m := <-w.events:
			if m["event"] == name {
				d, _ := m["data"].(map[string]any)
				return d
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: no event", name)
		}
	}
}

// feedWaits pages the feed of a window until it answers n entries, newest first.
func feedWaits(t *testing.T, w *wsClient, n int) []any {
	t.Helper()
	var items []any
	for i := 0; i < 60; i++ {
		r := w.call("notify.list", map[string]any{"limit": 50})["result"].(map[string]any)
		items = r["items"].([]any)
		if len(items) == n {
			return items
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("feed: %d entries, want %d", len(items), n)
	return nil
}

// TestNotificationFeed: a note is committed to the feed of the pod before any push, and read back
// after a reconnection and a restart. A visible window, a kind turned off and a push that fails all
// keep one entry, and a retried emission keeps one entry. A window reads the entries of its project
// and of the pod, never those of another project, and cannot mark them read. Read state is kept per
// device, and answers no question.
func TestNotificationFeed(t *testing.T) {
	st, _ := store.Open(t.TempDir())
	sent := make(chan sentPush, 8)
	failed := make(chan bool, 1)
	var failPush atomic.Bool
	s, ts := feedServer(t, st, func(s *Server) {
		s.Push, _ = push.Open(st.Dir())
		s.PushSend = func(sub string, body []byte, ttl int, urgency, topic string) error {
			if failPush.Load() {
				failed <- true
				return errors.New("the push service refused")
			}
			sent <- sentPush{sub, topic, body}
			return nil
		}
	})
	a, err := dial(t, ts, s.Token)
	if err != nil {
		t.Fatal(err)
	}
	dirA, dirB := t.TempDir(), t.TempDir()
	idA := a.call("projects.create", map[string]any{"type": "local", "path": dirA})["result"].(map[string]any)["id"].(string)
	idB := a.call("projects.create", map[string]any{"type": "local", "path": dirB})["result"].(map[string]any)["id"].(string)
	a.call("project.open", map[string]any{"id": idA})
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	a.call("push.subscribe", map[string]any{"device": "dev1", "sub": "sub1", "p256dh": identity.B64u(ua.PublicKey().Bytes()), "auth": identity.B64u(auth)})

	// A visible window gets no push, and the note is in the feed.
	a.call("window.visible", map[string]any{"device": "dev1", "visible": true})
	saved := a.call("commands.save", map[string]any{"commands": []map[string]any{{"name": "Unit tests", "command": "exit 3", "flag": "test"}}})["result"].([]any)
	tests := saved[0].(map[string]any)["id"].(string)
	a.call("commands.run", map[string]any{"id": tests})
	feedEvent(t, a, "notify.changed")
	items := feedWaits(t, a, 1)
	first := items[0].(map[string]any)
	if first["read"] != false || first["project"] != idA || first["title"] != "Tests failed" {
		t.Fatalf("the feed: %+v", first)
	}
	select {
	case p := <-sent:
		t.Fatalf("a visible device was pushed: %s", p.sub)
	case <-time.After(700 * time.Millisecond):
	}

	// A window of another project never sees the entry, cannot mark it read, and cannot open its
	// link.
	b, _ := dial(t, ts, s.Token)
	b.call("project.open", map[string]any{"id": idB})
	if l := b.call("notify.list", map[string]any{"device": "dev1", "limit": 50})["result"].(map[string]any); len(l["items"].([]any)) != 0 {
		t.Fatalf("project isolation: %+v", l)
	}
	if r := b.callRaw("notify.read", map[string]any{"device": "dev1", "id": first["id"]}); r["error"] == nil {
		t.Fatal("a window of another project marks the entry read")
	}
	if r := b.callRaw("notify.open", map[string]any{"link": first["link"]}); r["error"] == nil {
		t.Fatal("a window of another project opens the link of the entry")
	}
	// The window of the project opens the opaque link, and gets the path of the app back.
	if r := a.call("notify.open", map[string]any{"link": first["link"]})["result"].(map[string]any); !strings.HasPrefix(r["path"].(string), "/project/"+idA+"/console/") {
		t.Fatalf("the link of the entry: %+v", r)
	}

	// The same emission twice (a retried delivery) keeps one entry and one id.
	n := plugins.Note{Kind: push.Tests, Path: "/project/" + idA, Tag: "retry", Urgency: "normal", Source: "tests", Event: "retry-1", Project: idA,
		Text: func(lang string) (string, string) { return "Tests failed", "again" }}
	s.notify(n)
	s.notify(n)
	if l := a.call("notify.list", map[string]any{"device": "dev1", "limit": 50})["result"].(map[string]any); len(l["items"].([]any)) != 2 {
		t.Fatalf("a duplicate emission: %+v", l)
	}

	// The RPC device parameter cannot select the viewer. A proven browser has its own state.
	if r := a.call("notify.read", map[string]any{"device": "dev1", "id": first["id"]})["result"].(map[string]any); r["read"] != true {
		t.Fatalf("mark read: %+v", r)
	}
	peer := &identity.Cert{Kind: identity.KindBrowser, Key: "synthetic-browser"}
	p := newMsgPipe()
	ctx, cancel := context.WithCancel(identity.WithPeer(context.Background(), peer))
	defer cancel()
	go s.ServeTunnel(ctx, p.server, make(chan tunnel.LabeledConn))
	p.call(t, 1, "project.open", map[string]any{"id": idA})
	if l := p.call(t, 2, "notify.list", map[string]any{"device": "dev1"})["result"].(map[string]any); l["unread"].(float64) != 2 {
		t.Fatalf("read state per viewer: %+v", l)
	}

	// The kind is off: no push, and the entry is committed all the same.
	a.call("window.visible", map[string]any{"device": "dev1", "visible": false})
	a.call("push.settings", map[string]any{"device": "dev1", "kind": "tests", "on": false})
	a.call("commands.run", map[string]any{"id": tests})
	feedWaits(t, a, 3)
	select {
	case p := <-sent:
		t.Fatalf("the kind is off and a push was sent: %s", p.sub)
	case <-time.After(700 * time.Millisecond):
	}

	// A push that fails: the entry stays, with one id.
	failPush.Store(true)
	a.call("push.settings", map[string]any{"device": "dev1", "kind": "tests", "on": true})
	a.call("commands.run", map[string]any{"id": tests})
	select {
	case <-failed:
	case <-time.After(5 * time.Second):
		t.Fatal("push was not attempted")
	}
	a.call("push.settings", map[string]any{"device": "dev1", "kind": "tests", "on": false})
	items = feedWaits(t, a, 4)
	if items[0].(map[string]any)["title"] != "Tests failed" {
		t.Fatalf("a failed push: %+v", items[0])
	}

	// Read state never decides a request: a question read in the feed stays open.
	mc := newMCPClient(t, s, ts.URL, idA)
	done := make(chan string, 1)
	go func() {
		text, _ := mc.tool("ask_user", map[string]any{"cwd": dirA, "questions": []map[string]any{{"question": "Go on?", "options": []string{"Yes", "No"}}}})
		done <- text
	}()
	var ask map[string]any
	for i := 0; i < 60 && ask == nil; i++ {
		for _, it := range a.call("notify.list", map[string]any{"device": "dev1", "limit": 50})["result"].(map[string]any)["items"].([]any) {
			if m := it.(map[string]any); m["kind"] == "asks" {
				ask = m
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if ask == nil {
		t.Fatal("no feed entry for the question")
	}
	a.call("notify.read", map[string]any{"device": "dev1", "id": ask["id"]})
	qs := a.call("questions.list", nil)["result"].([]any)
	if len(qs) == 0 {
		t.Fatal("reading the notification answered the question")
	}
	a.call("questions.answer", map[string]any{"id": qs[0].(map[string]any)["id"], "answers": [][]string{{"Yes"}}})
	<-done

	// A restart of the pod: the same entries with the same ids, paged from a new snapshot, with the
	// read state of each device.
	s2, ts2 := feedServer(t, st, nil)
	c, _ := dial(t, ts2, s2.Token)
	c.call("project.open", map[string]any{"id": idA})
	l3 := c.call("notify.list", map[string]any{"device": "dev1", "limit": 3})["result"].(map[string]any)
	page := l3["items"].([]any)
	if len(page) != 3 {
		t.Fatalf("after a restart: %+v", l3)
	}
	ids := []string{}
	for _, it := range page {
		ids = append(ids, it.(map[string]any)["id"].(string))
	}
	if ids[0] != ask["id"] || ids[1] != items[0].(map[string]any)["id"] || ids[2] != items[1].(map[string]any)["id"] {
		t.Fatalf("the ids are not stable across a restart: %v", ids)
	}
	if page[0].(map[string]any)["read"] != true {
		t.Fatal("the read state of the newest entry is not kept")
	}
	l4 := c.call("notify.list", map[string]any{"device": "dev1", "limit": 3, "cursor": l3["cursor"].(string)})["result"].(map[string]any)
	if l4["reset"] != false || len(l4["items"].([]any)) != 2 {
		t.Fatalf("the second page: %+v", l4)
	}
	last := l4["items"].([]any)[1].(map[string]any)
	if last["id"] != first["id"] || last["read"] != true {
		t.Fatalf("the oldest entry: %+v", last)
	}
	if l5 := c.call("notify.list", map[string]any{"device": "dev2", "limit": 50})["result"].(map[string]any); l5["unread"].(float64) != 3 {
		t.Fatalf("local owner after a restart: %+v", l5)
	}
	data, err := os.ReadFile(st.Path("notify.json"))
	if err != nil || strings.Contains(string(data), "Go on?") || strings.Contains(string(data), "exit 3") {
		t.Fatalf("feed contains free-form producer data: %v", err)
	}
}

func TestFeedWorktreeVisibility(t *testing.T) {
	s, ts := newServer(t)
	a, _ := dial(t, ts, s.Token)
	id := a.call("projects.create", map[string]any{"type": "local", "path": t.TempDir()})["result"].(map[string]any)["id"].(string)
	root, _ := s.Projects.Get(id)
	w, err := s.Projects.PutWorktree(root, "fixture", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	n := plugins.Note{Kind: push.Asks, Source: "questions", Project: w.ID, Event: "ask-1",
		Path: "/project/" + url.PathEscape(w.ID) + "?questions=ask-1",
		Text: func(string) (string, string) { return "The agent needs you", "" }}
	a.call("project.open", map[string]any{"id": id})
	feedEvent(t, a, "notify.changed")
	s.notify(n)
	feedEvent(t, a, "notify.changed")
	e := feedWaits(t, a, 1)[0].(map[string]any)
	if e["project"] != id || e["worktree"] != w.ID {
		t.Fatalf("worktree owner: %+v", e)
	}
	b, _ := dial(t, ts, s.Token)
	b.call("project.open", map[string]any{"id": w.ID})
	reply := b.call("notify.open", map[string]any{"link": e["link"]})["result"].(map[string]any)
	if reply["path"] != n.Path {
		t.Fatalf("worktree notification target: %+v", reply)
	}
}

// Account and pod scope come from the pod identity. The viewer comes from the
// transport's certificate or from the pod owner's token or loopback access.
func TestFeedAccountScope(t *testing.T) {
	st, _ := store.Open(t.TempDir())
	pod, err := identity.Open(st.Dir())
	if err != nil {
		t.Fatal(err)
	}
	account := func() *identity.Account {
		_, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return &identity.Account{Priv: key, ID: identity.KeyID(key)}
	}
	a, b := account(), account()
	if err := pod.Pin(a.ID); err != nil {
		t.Fatal(err)
	}
	s, _ := feedServer(t, st, func(s *Server) { s.FeedIdentity = pod })
	_, browser, _ := ed25519.GenerateKey(rand.Reader)
	cert := identity.NewCert(a, browser, "Fixture", identity.KindBrowser)
	c := newClient(s, identity.WithPeer(context.Background(), cert))
	if s.feedViewer(c) != "member:"+cert.Key {
		t.Fatal("the current member could not read")
	}
	entry, _, err := s.commitNote(plugins.Note{Kind: push.Finished, Source: "fixture", Path: "/",
		Text: func(string) (string, string) { return "Done", "" }})
	if err != nil || !s.feedVisibility(c)(entry) {
		t.Fatalf("the member could not see its account entry: %v", err)
	}
	if err := pod.Pin(b.ID); err != nil {
		t.Fatal(err)
	}
	if s.feedViewer(c) != "" || s.feedVisibility(c)(entry) {
		t.Fatal("the previous account retained access to the feed")
	}
	if err := pod.Pin(a.ID); err != nil {
		t.Fatal(err)
	}
	other, err := identity.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Pin(a.ID); err != nil {
		t.Fatal(err)
	}
	s2, _ := feedServer(t, st, func(s *Server) { s.FeedIdentity = other })
	if s2.feedVisibility(newClient(s2, c.ctx))(entry) {
		t.Fatal("an entry from another pod is visible")
	}
}
