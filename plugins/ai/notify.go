package ai

import (
	"net/url"

	"antennae.space/ide/lib/i18n"
	"antennae.space/ide/pod/plugins"
	"antennae.space/ide/pod/push"
)

// notifyChat records a turn or approval using the conversation as its destination.
func (s *A) notifyChat(asks bool, r *assistantRun, event string) {
	kind, head, urgency := push.Finished, "The assistant finished", "normal"
	if asks {
		kind, head, urgency = push.Asks, "The assistant needs you", "high"
	}
	name := r.root
	if p, ok := s.Projects.Get(r.root); ok {
		name = p.Name()
	}
	project := r.project
	if project == "" {
		project = r.root
	}
	s.pod.Notify(plugins.Note{Kind: kind, Path: "/project/" + url.PathEscape(project) + "?chat=" + url.QueryEscape(r.id), Tag: r.id, Urgency: urgency,
		Source: "assistant", Event: r.id + ":" + event, Project: project, Ref: r.id,
		Text: func(lang string) (string, string) { return i18n.T(lang, head), name }})
}
