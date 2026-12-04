package push

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"antennae.space/ide/pod/store"
)

const (
	FeedVersion = 1
	FeedMax     = 2000
	FeedDays    = 30
	FeedTitle   = 200
	FeedBody    = 1000
	FeedLangs   = 4
	FeedRef     = 120
	FeedPage    = 50
	feedViewers = 128
)

type FeedText struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

// Entry belongs to one pod identity and account, and optionally to one project family.
// The store replaces entries on write so readers can hold a snapshot without the store lock.
type Entry struct {
	ID       string              `json:"id"`
	Seq      int64               `json:"seq"`
	Scope    string              `json:"scope"`
	Kind     string              `json:"kind"`
	Source   string              `json:"source"`
	Key      string              `json:"key,omitempty"`
	Project  string              `json:"project,omitempty"`
	Worktree string              `json:"worktree,omitempty"`
	Ref      string              `json:"ref,omitempty"`
	Link     string              `json:"link"`
	Path     string              `json:"path"`
	Created  int64               `json:"created"`
	Texts    map[string]FeedText `json:"texts"`
	Read     map[string]bool     `json:"read,omitempty"`
}

type NewNote struct {
	Scope, Kind, Source, Event   string
	Project, Worktree, Ref, Path string
	Texts                        map[string]FeedText
}

type feedFile struct {
	V       int      `json:"v"`
	Next    int64    `json:"next"`
	Trimmed int64    `json:"trimmed"`
	Items   []*Entry `json:"items"` // oldest first
}

const feedName = "notify.json"

// Feed keeps bounded notification history alongside the independent Web Push subscriptions.
type Feed struct {
	mu   sync.Mutex
	st   *store.Store
	file feedFile
}

// OpenFeed starts new history at cutover. It never reads or changes push.json.
func OpenFeed(dir string) (*Feed, error) {
	st, err := store.Open(dir)
	if err != nil {
		return nil, err
	}
	f := &Feed{st: st}
	if err := st.ReadJSON(feedName, &f.file); errors.Is(err, os.ErrNotExist) {
		f.file.V = FeedVersion
		return f, nil
	} else if err != nil {
		return nil, err
	}
	if f.file.V != FeedVersion {
		return nil, fmt.Errorf("unsupported notification feed version %d", f.file.V)
	}
	for i, e := range f.file.Items {
		if e == nil || e.Seq <= 0 || e.Seq > f.file.Next || (i > 0 && e.Seq <= f.file.Items[i-1].Seq) {
			return nil, errors.New("invalid notification feed sequence")
		}
	}
	_, err = f.retained()
	return f, err
}

func (f *Feed) save(next feedFile) error {
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := f.st.WriteFile(feedName, data); err != nil {
		return err
	}
	f.file = next
	return nil
}

// Commit returns the stored entry and whether this call added it.
func (f *Feed) Commit(n NewNote) (*Entry, bool, error) {
	if len(n.Path) > 1024 || len(n.Source) > 128 || len(n.Project) > FeedRef ||
		len(n.Worktree) > FeedRef || len(n.Scope) > 128 || !slices.Contains(Kinds, n.Kind) {
		return nil, false, errors.New("invalid notification metadata")
	}
	texts := clipTexts(n.Texts)
	if texts["en"].Title == "" {
		return nil, false, errors.New("missing English notification title")
	}
	var key string
	if n.Event != "" {
		data, _ := json.Marshal([]string{n.Scope, n.Source, n.Project, n.Worktree, n.Event})
		sum := sha256.Sum256(data)
		key = hex.EncodeToString(sum[:])
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now().Unix()
	next := f.file.trim(now, FeedMax-1)
	if key != "" {
		for _, e := range f.file.Items {
			if e.Key == key && e.Created >= now-FeedDays*86400 {
				return e, false, nil
			}
		}
	}
	var ids [32]byte
	if _, err := rand.Read(ids[:]); err != nil {
		return nil, false, err
	}
	next.Next++
	e := &Entry{ID: hex.EncodeToString(ids[:16]), Seq: next.Next, Scope: n.Scope, Kind: n.Kind,
		Source: n.Source, Key: key, Project: n.Project, Worktree: n.Worktree, Ref: clipFeed(n.Ref, FeedRef),
		Link: hex.EncodeToString(ids[16:]), Path: n.Path, Created: now, Texts: texts}
	next.Items = append(slices.Clone(next.Items), e)
	if err := f.save(next); err != nil {
		return nil, false, err
	}
	return e, true, nil
}

func (file feedFile) trim(now int64, limit int) feedFile {
	cut := now - FeedDays*86400
	start := max(0, len(file.Items)-limit)
	for i, e := range file.Items {
		if e.Created < cut {
			start = max(start, i+1)
		}
	}
	if start != 0 {
		file.Trimmed = file.Items[start-1].Seq
		file.Items = slices.Clone(file.Items[start:])
	}
	return file
}

// retained applies retention even when no new note arrives. The caller holds mu.
func (f *Feed) retained() (feedFile, error) {
	next := f.file.trim(time.Now().Unix(), FeedMax)
	if next.Trimmed != f.file.Trimmed {
		return next, f.save(next)
	}
	return next, nil
}

// Page returns entries from one snapshot, newest first. An expired or invalid cursor starts a
// fresh snapshot. The unread count covers all retained entries visible to the viewer.
func (f *Feed) Page(viewer, cursor string, limit int, visible func(*Entry) bool) (items []*Entry, next string, reset bool, unread int) {
	f.mu.Lock()
	file, _ := f.retained()
	f.mu.Unlock()
	if limit <= 0 || limit > FeedPage {
		limit = FeedPage
	}
	edge := file.Next + 1
	if cursor != "" {
		var at int64
		if len(cursor) <= 26 {
			decoded, _ := base64.RawURLEncoding.DecodeString(cursor)
			at, _ = strconv.ParseInt(string(decoded), 10, 64)
		}
		if at <= file.Trimmed+1 || at >= edge {
			reset = true
		} else {
			edge = at
		}
	}
	for i := len(file.Items) - 1; i >= 0; i-- {
		e := file.Items[i]
		if visible != nil && !visible(e) {
			continue
		}
		if !e.Read[viewer] {
			unread++
		}
		if e.Seq < edge {
			if len(items) < limit {
				items = append(items, e)
			} else if next == "" {
				next = base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(items[len(items)-1].Seq, 10)))
			}
		}
	}
	return
}

func (f *Feed) EntryByLink(link string) *Entry {
	f.mu.Lock()
	defer f.mu.Unlock()
	file, _ := f.retained()
	for _, e := range file.Items {
		if e.Link == link {
			return e
		}
	}
	return nil
}

func (e *Entry) Text(lang string) FeedText {
	if text := e.Texts[lang]; text.Title != "" {
		return text
	}
	return e.Texts["en"]
}

// MarkRead changes only the feed. Authorization is checked against the entry under the lock.
func (f *Feed) MarkRead(viewer, id string, visible func(*Entry) bool) (*Entry, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	next, _ := f.retained()
	for i, e := range next.Items {
		if e.ID != id || !visible(e) {
			continue
		}
		if e.Read[viewer] {
			return e, false, nil
		}
		if len(e.Read) >= feedViewers {
			return nil, false, errors.New("notification viewer limit reached")
		}
		updated := *e
		updated.Read = make(map[string]bool, len(e.Read)+1)
		for k, read := range e.Read {
			updated.Read[k] = read
		}
		updated.Read[viewer] = true
		next.Items = slices.Clone(next.Items)
		next.Items[i] = &updated
		if err := f.save(next); err != nil {
			return nil, false, err
		}
		return &updated, true, nil
	}
	return nil, false, nil
}

func clipFeed(s string, n int) string {
	s = strings.ToValidUTF8(s, "�")
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func clipTexts(in map[string]FeedText) map[string]FeedText {
	keys := []string{"en"}
	for k := range in {
		if k != "en" && len(k) <= 16 {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys[1:])
	out := make(map[string]FeedText)
	for _, k := range keys[:min(len(keys), FeedLangs)] {
		t := in[k]
		out[k] = FeedText{Title: clipFeed(t.Title, FeedTitle), Body: clipFeed(t.Body, FeedBody)}
	}
	return out
}
