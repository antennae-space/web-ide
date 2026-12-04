package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"antennae.space/ide/lib/i18n"
	"antennae.space/ide/pod/plugins"
	"antennae.space/ide/pod/push"
	"antennae.space/ide/pod/runtime"
)

// pluginNotify runs notify {kind, query?, tag?, urgency?, texts: {lang: {title, body}}} for a
// backend (grant notify, #156): a push notification of the pod of one of the kinds the devices
// choose from (push.Kinds), opening its project (query: the parameters of its address, a link
// of the plugin), its tag kept to the plugin.
func (s *Server) pluginNotify(rt *runtime.Runtime, e plugins.External, params json.RawMessage) (any, error) {
	if !slices.Contains(e.Grants, "notify") {
		return nil, i18n.Errorf("%s is not granted to %s", "notify", e.Manifest.Name)
	}
	var a struct {
		Kind    string `json:"kind"`
		Query   string `json:"query"`
		Tag     string `json:"tag"`
		Event   string `json:"event"`
		Urgency string `json:"urgency"`
		Texts   map[string]struct {
			Title string `json:"title"`
			Body  string `json:"body"`
		} `json:"texts"`
	}
	if err := json.Unmarshal(params, &a); err != nil {
		return nil, err
	}
	if !slices.Contains(push.Kinds, a.Kind) {
		return nil, i18n.Errorf("unknown kind of notification: %s", a.Kind)
	}
	en, ok := a.Texts["en"]
	if !ok || en.Title == "" {
		return nil, i18n.New("a notification needs its English title")
	}
	if a.Urgency != "high" && a.Urgency != "low" {
		a.Urgency = "normal"
	}
	path := "/project/" + url.PathEscape(rt.P.ID)
	if q := strings.TrimPrefix(a.Query, "?"); q != "" {
		v, err := url.ParseQuery(q)
		if err != nil {
			return nil, i18n.New("invalid notification link")
		}
		for key, values := range v {
			i := slices.IndexFunc(e.Manifest.Contributes.Links, func(l plugins.Link) bool { return l.Param == key })
			if i < 0 || len(values) != 1 || !notificationRef(values[0]) {
				return nil, i18n.New("invalid notification link")
			}
			if e.Manifest.Contributes.Links[i].Type == "number" {
				if n, err := strconv.ParseUint(values[0], 10, 53); err != nil || n == 0 {
					return nil, i18n.New("invalid notification link")
				}
			}
		}
		path += "?" + v.Encode()
	}
	if a.Event != "" && !notificationRef(a.Event) {
		return nil, i18n.New("invalid notification event")
	}
	var event, tag string
	if a.Event != "" {
		event = "note:" + a.Event
	}
	if a.Tag != "" {
		sum := sha256.Sum256([]byte(e.Manifest.ID + ":" + rt.P.ID + ":" + a.Tag))
		tag = hex.EncodeToString(sum[:16])
	}
	name := rt.P.Name()
	go s.notify(plugins.Note{Kind: a.Kind, Path: path, Tag: tag, Urgency: a.Urgency,
		Source: "plugin:" + e.Manifest.ID, Event: event, Project: rt.P.ID,
		Text: func(lang string) (string, string) { return i18n.T(lang, "Project notification"), name }})
	return map[string]any{}, nil
}

// notificationRef accepts short identifiers for the link targets and events declared by a plugin.
func notificationRef(value string) bool {
	return value != "" && len(value) <= push.FeedRef && strings.IndexFunc(value, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_')
	}) < 0
}
