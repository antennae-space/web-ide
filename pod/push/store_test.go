package push

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestStore(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Subscribe("dev1", Device{Sub: "s1", P256dh: "k", Auth: "a"}); err != nil {
		t.Fatal(err)
	}
	if len(s.For(Finished)) != 1 || len(s.For(Feedback)) != 1 {
		t.Fatal("a new device gets every kind")
	}
	_ = s.SetKind("dev1", Tests, false)
	// Subscribing again (a new endpoint) keeps the choices.
	_ = s.Subscribe("dev1", Device{Sub: "s2", P256dh: "k", Auth: "a"})
	again, _ := Open(dir)
	if d, ok := again.Get("dev1"); !ok || d.Sub != "s2" || d.Kinds[Tests] || !d.Kinds[Asks] {
		t.Fatalf("read back: %+v", d)
	}
	again.Gone("s2")
	if _, ok := again.Get("dev1"); ok {
		t.Fatal("a subscription gone at the relay is forgotten")
	}
}

func TestFeedStore(t *testing.T) {
	dir := t.TempDir()
	f, err := OpenFeed(dir)
	if err != nil {
		t.Fatal(err)
	}
	n := NewNote{Kind: Tests, Source: "tests", Event: "c1", Project: "p1", Worktree: "w1", Ref: "c1",
		Path: "/project/w1/console/c1", Texts: map[string]FeedText{"en": {Title: "Tests failed"}, "fr": {Title: "Échec"}}}
	e, added, err := f.Commit(n)
	if err != nil || !added || e.Link == "" {
		t.Fatalf("commit: %+v %v %v", e, added, err)
	}
	if _, added, err := f.MarkRead("dev1", e.ID, func(*Entry) bool { return true }); err != nil || !added {
		t.Fatalf("mark read: %v %v", added, err)
	}
	g, err := OpenFeed(dir)
	if err != nil {
		t.Fatal(err)
	}
	again, added, err := g.Commit(n)
	if err != nil || added || again.ID != e.ID || again.Link != e.Link || !again.Read["dev1"] || again.Read["dev2"] {
		t.Fatalf("retry after restart: %+v %v %v", again, added, err)
	}
	if got := g.EntryByLink(e.Link); got == nil || got.Text("fr").Title != "Échec" || got.Worktree != "w1" {
		t.Fatalf("entry by link: %+v", got)
	}
	n.Project = "p2"
	if e, added, err := g.Commit(n); err != nil || !added || e.Project != "p2" {
		t.Fatalf("same producer event in another project: %+v %v %v", e, added, err)
	}
}

func TestFeedPages(t *testing.T) {
	f, _ := OpenFeed(t.TempDir())
	note := NewNote{Kind: Tests, Source: "tests", Texts: map[string]FeedText{"en": {Title: "T"}}}
	for range 5 {
		if _, _, err := f.Commit(note); err != nil {
			t.Fatal(err)
		}
	}
	p, c, reset, unread := f.Page("dev", "", 2, nil)
	if len(p) != 2 || p[0].Seq != 5 || p[1].Seq != 4 || reset || unread != 5 {
		t.Fatalf("first page: %+v %v %d", p, reset, unread)
	}
	_, _, _ = f.Commit(note)
	p, c, reset, _ = f.Page("dev", c, 2, nil)
	if len(p) != 2 || p[0].Seq != 3 || p[1].Seq != 2 || reset {
		t.Fatalf("second page: %+v %v", p, reset)
	}
	p, c, reset, _ = f.Page("dev", c, 2, nil)
	if len(p) != 1 || p[0].Seq != 1 || c != "" || reset {
		t.Fatalf("last page: %+v %q %v", p, c, reset)
	}
	if p, _, reset, _ := f.Page("dev", "bad", 1, nil); !reset || p[0].Seq != 6 {
		t.Fatalf("invalid cursor: %+v %v", p, reset)
	}
	long := strings.Repeat("é", 1200)
	note.Texts = map[string]FeedText{
		"en": {Title: long, Body: long}, "fr": {Title: long}, "es": {Title: long}, "de": {Title: long}, "it": {Title: long},
	}
	e, _, err := f.Commit(note)
	if err != nil || len(e.Texts) != FeedLangs || utf8.RuneCountInString(e.Text("en").Title) != FeedTitle ||
		utf8.RuneCountInString(e.Text("en").Body) != FeedBody {
		t.Fatalf("content bounds: %v", err)
	}
}

func TestFeedRetention(t *testing.T) {
	dir := t.TempDir()
	f, _ := OpenFeed(dir)
	note := NewNote{Kind: Tests, Source: "tests", Texts: map[string]FeedText{"en": {Title: "T"}}}
	old, _, _ := f.Commit(note)
	_, _, _ = f.Commit(note)
	_, cursor, _, _ := f.Page("dev", "", 1, nil)
	old.Created = time.Now().Unix() - (FeedDays+1)*86400
	if err := f.save(f.file); err != nil {
		t.Fatal(err)
	}
	g, err := OpenFeed(dir)
	if err != nil {
		t.Fatal(err)
	}
	p, _, reset, _ := g.Page("dev", cursor, 2, nil)
	if len(p) != 1 || !reset || g.EntryByLink(old.Link) != nil {
		t.Fatalf("expired cursor and link: %+v %v", p, reset)
	}
	for i := range FeedMax + 10 {
		g.file.Items = append(g.file.Items, &Entry{Seq: int64(i + 3), Created: time.Now().Unix()})
	}
	g.file.Next = FeedMax + 12
	file, err := g.retained()
	if err != nil || len(file.Items) != FeedMax || file.Trimmed != 12 {
		t.Fatalf("count retention: %d %d %v", len(file.Items), file.Trimmed, err)
	}
}

func TestFeedCommitFailure(t *testing.T) {
	dir := t.TempDir()
	f, _ := OpenFeed(dir)
	note := NewNote{Kind: Tests, Source: "tests", Event: "same", Texts: map[string]FeedText{"en": {Title: "T"}}}
	tmp := filepath.Join(dir, feedName+".tmp")
	if err := os.Mkdir(tmp, 0700); err != nil {
		t.Fatal(err)
	}
	if e, added, err := f.Commit(note); e != nil || added || err == nil {
		t.Fatalf("failed write: %+v %v %v", e, added, err)
	}
	if err := os.Remove(tmp); err != nil {
		t.Fatal(err)
	}
	e, added, err := f.Commit(note)
	if err != nil || !added || e.Seq != 1 {
		t.Fatalf("retry after failed write: %+v %v %v", e, added, err)
	}
}
