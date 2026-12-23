package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"antennae.space/ide/lib/i18n"
	"antennae.space/ide/plugins/ai/engine"
	"antennae.space/ide/plugins/ai/llm"
	"antennae.space/ide/pod/assistant"
)

// The turn loop of the assistant: send the conversation, stream the answer, run the tool calls
// it asks for and send their results back, until the model answers without tools, the user
// stops it, or it waits for the user (questions, a plan). Long conversations are compacted.

var errRunActive = i18n.New("the conversation is running")

// startRun saves a conversation and runs it in the background, announcing messages from from.
func (s *A) startRun(loc llm.ChatLocation, root, project, lang string, c *engine.Chat, from int) error {
	_, err := s.startRunGranted(loc, root, project, lang, c, from, nil)
	return err
}

func (s *A) startRunGranted(loc llm.ChatLocation, root, project, lang string, c *engine.Chat, from int, grant func() bool) (string, error) {
	r := &assistantRun{id: c.ID, loc: loc, root: root, project: project, lang: lang, chat: c, state: "running"}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := s.registerRun(r, grant); err != nil {
		return "", err
	}
	c.Running = &engine.Running{}
	c.Dismissed = false
	if err := s.publish(r, from); err != nil {
		s.unregisterRun(r, false)
		r.cancel()
		return "", err
	}
	s.saveRunning()
	go s.loop(r)
	return r.turn, nil
}

func (s *A) registerRun(r *assistantRun, grant func() bool) error {
	if r.chat.MCPDevelopment || r.chat.Delegation != nil {
		r.project = r.chat.MCPProject
	}
	s.assistants.mu.Lock()
	defer s.assistants.mu.Unlock()
	if s.assistants.runs[r.id] != nil {
		return errRunActive
	}
	d := r.chat.Delegation
	if d != nil {
		if grant != nil && !grant() {
			return errMCPConversation
		}
		if !r.chat.SupervisorExecution() && !s.delegationModelConfigured(r.chat.Server, r.chat.Model) {
			return i18n.New("this model is not configured for Assistant delegation")
		}
		if grant != nil {
			for _, active := range s.assistants.runs {
				if active.turn != "" && active.delegationOwner == r.chat.MCPOwner && active.project == r.project {
					return i18n.Errorf("this MCP caller already has an active Assistant delegation (%s, turn %s)", active.id, active.turn)
				}
			}
		}
		if d.Turn != "" {
			saved, err := s.loadChat(r.loc, r.id)
			if err != nil || saved.Delegation == nil || saved.Delegation.Turn != d.Turn ||
				saved.Delegation.State != d.State {
				return errMCPConversation
			}
		}
		r.acpParent, r.delegationOwner, r.delegationGrant = d.Parent, r.chat.MCPOwner, grant
	}
	if t := r.chat.Ticket; t != nil && r.chat.Parent == "" && (r.chat.MCPDevelopment || t.Role == "dev" || t.Role == "correction") {
		if err := s.reserveDevelopment(r.project, t.ID, r.id); err != nil {
			return err
		}
		r.devKey = r.project
	}
	r.ctx, r.cancel = contextWithCancel()
	if d != nil {
		d.Turn, d.State, d.Error = assistant.NewID(), "running", ""
		r.turn = d.Turn
		d.From = len(r.chat.Messages)
		r.publishDelegation(nil)
	}
	s.assistants.runs[r.id] = r
	return nil
}

func (s *A) unregisterRun(r *assistantRun, again bool) {
	s.assistants.mu.Lock()
	defer s.assistants.mu.Unlock()
	delete(s.assistants.runs, r.id)
	if !again && r.devKey != "" {
		s.devReserve.release(r.devKey, r.id)
	}
}

// modelInfo tells what a model can do and its context size (cached a little: listing the
// models asks the server).
type modelInfo struct {
	caps    llm.Caps
	context int
	found   bool
}

type cachedModels struct {
	at   time.Time
	list *llm.ModelList
}

// modelsOf is the model list of a server, kept 30 s as modelInfo does (listing the models asks
// the server). nil when it does not answer.
func (s *A) modelsOf(ctx context.Context, server string) *llm.ModelList {
	if v, ok := s.modelCache.Load(server); ok && time.Since(v.(cachedModels).at) < 30*time.Second {
		return v.(cachedModels).list
	}
	c, cancel := context.WithTimeout(ctx, 10*time.Second)
	l, err := s.LLM.Models(c, server)
	cancel()
	if err != nil {
		return nil
	}
	s.modelCache.Store(server, cachedModels{time.Now(), l})
	return l
}

func (s *A) modelInfo(ctx context.Context, server, model string) modelInfo {
	list := s.modelsOf(ctx, server)
	if list == nil {
		return modelInfo{}
	}
	for _, m := range list.Models {
		if m.ID == model {
			info := modelInfo{caps: m.Caps, context: m.Context, found: true}
			if list.Kind == "ollama" {
				if n := s.LLM.ServerContext(server); n > 0 {
					info.context = n
				}
			}
			return info
		}
	}
	return modelInfo{}
}

const summaryPrefix = "Summary of the earlier conversation (automatic compaction, the summarized messages are not visible anymore):\n\n"

// apiMessages are the messages as the API expects them (fields of the page and compacted
// messages removed).
//
// A page drawn by the model reaches a model reading images as an image: in a user message
// right after the tool results of its step, since servers often take only text in a tool
// result.
//
// The history only grows: the request of a step starts with the messages of the request
// before it, so that the server reads only the new ones (its prompt cache stays valid);
// only a compaction rewrites it. So the reasoning of every answer goes back as it was
// received (a chat template that does not want the older ones drops them on the server),
// and the nudge after a stuck answer stays where it was sent, in place of that answer. The
// effort notes of a local model stay after the message they were written on (#217).
func apiMessages(system string, msgs []*engine.Message, vision bool) []llm.Message {
	out := []llm.Message{{Role: "system", Content: assistant.String(system)}}
	var images []*engine.Message
	flush := func() {
		if len(images) == 0 {
			return
		}
		var parts []map[string]any
		for _, m := range images {
			parts = append(parts, map[string]any{"type": "text", "text": "Image of the page \"" + m.Page.Name + "\" drawn by board_draw:"},
				map[string]any{"type": "image_url", "image_url": map[string]string{"url": m.Page.PNG}})
		}
		data, _ := json.Marshal(parts)
		out = append(out, llm.Message{Role: "user", Content: data})
		images = nil
	}
	for _, m := range msgs {
		if m.Role != "tool" {
			flush()
		}
		if vision && m.Role == "tool" && !m.Compacted && m.Page != nil && m.Page.PNG != "" {
			images = append(images, m)
		}
		if !m.Compacted && m.Stuck && m.Resumed {
			out = append(out, withEffortNote(llm.Message{Role: "user", Content: assistant.String(stuckNudge)}, m.EffortNote)...)
			continue
		}
		if m.Compacted || unsent(m) {
			continue
		}
		msg := llm.Message{Role: m.Role, ToolCallID: m.ToolCallID, Name: m.Name}
		if m.Role == "assistant" {
			msg.Reasoning = m.Reasoning
		}
		switch {
		case m.Kind == "summary":
			msg.Content = assistant.String(summaryPrefix + assistant.ContentText(m.Content))
		case m.Role == "tool" && m.Name == "todo_list" && m.TodoBatch != "" && m.Status == "ok":
			msg.Content = assistant.String(engine.TodoListContext)
		case len(m.Content) > 0:
			msg.Content = withContext(m)
		case m.Role != "assistant":
			msg.Content = assistant.String("")
		}
		for _, c := range m.ToolCalls {
			var tc llm.ToolCall
			tc.ID, tc.Type = c.ID, c.Type
			tc.Function.Name, tc.Function.Arguments = c.Function.Name, c.Function.Arguments
			msg.ToolCalls = append(msg.ToolCalls, tc)
		}
		out = append(out, withEffortNote(msg, m.EffortNote)...)
	}
	flush()
	return out
}

// estimateTokens is a rough count of a message (images count for a fixed amount).
func estimateTokens(m *engine.Message) int {
	chars, media := 0, 0
	var s string
	if json.Unmarshal(m.Content, &s) == nil {
		chars += len(s)
	} else {
		var parts []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		_ = json.Unmarshal(m.Content, &parts)
		for _, p := range parts {
			if p.Type == "text" {
				chars += len(p.Text)
			} else {
				media++
			}
		}
	}
	for _, c := range m.ToolCalls {
		chars += len(c.Function.Name) + len(c.Function.Arguments)
	}
	// The reasoning goes back with its answer (apiMessages): counted.
	chars += len(m.Reasoning)
	if m.EffortNote != nil {
		chars += len(m.EffortNote.Text)
	}
	return (chars*2+6)/7 + media*800 + 8
}

// contextUsed is the size the next request will use: the last reported usage plus what
// came after it.
func contextUsed(c *engine.Chat) int {
	extra := 0
	for i := len(c.Messages) - 1; i >= 0; i-- {
		m := c.Messages[i]
		if m.Compacted {
			break
		}
		if unsent(m) {
			continue
		}
		if m.Role == "assistant" && len(m.Usage) > 0 && i >= c.ResetAt {
			var u llm.Usage
			if json.Unmarshal(m.Usage, &u) == nil {
				return u.Prompt + u.Completion + extra
			}
		}
		extra += estimateTokens(m)
	}
	return extra + 1500 // system prompt and tool definitions
}

var contextError = regexp.MustCompile(`(?i)context|exceed|too long|too many tokens|n_ctx|num_ctx|longueur`)

// target is the server and the model of the next request: the Plan model in Plan mode when
// one is chosen.
func target(c *engine.Chat) (string, string) {
	if c.Delegation == nil && c.Mode == engine.Plan && c.Options != nil && c.Options.PlanServer != "" && c.Options.PlanModel != "" {
		return c.Options.PlanServer, c.Options.PlanModel
	}
	return c.Server, c.Model
}

func opt(c *engine.Chat) assistant.Options {
	var o assistant.Options
	if c.Options != nil {
		o = *c.Options
	}
	if c.RequestedEffort != "" {
		o.Effort = c.RequestedEffort
	}
	return o
}

func boolOr(b *bool, def bool) bool {
	if b == nil {
		return def
	}
	return *b
}

// drainQueue moves the messages written during an answer into the conversation.
func drainQueue(c *engine.Chat) bool {
	if len(c.Queue) == 0 {
		return false
	}
	for _, q := range c.Queue {
		if q.Event != nil {
			c.AddUser(&engine.Message{Role: "user", Kind: "agent_event", Content: assistant.String(q.Text), Event: q.Event})
			continue
		}
		c.AddUser(&engine.Message{Role: "user", Content: userContent(q.Text, q.Parts), Display: displayOf(q.Text, q.Display, q.Parts), Attachments: q.Attachments, Author: q.Author})
	}
	c.Queue = nil
	return true
}

// userContent is the content of a message of the user: its text, or the text then the parts
// (attachments).
func userContent(text string, parts json.RawMessage) json.RawMessage {
	var list []json.RawMessage
	if json.Unmarshal(parts, &list) != nil || len(list) == 0 {
		return assistant.String(text)
	}
	if text != "" {
		t, _ := json.Marshal(map[string]string{"type": "text", "text": text})
		list = append([]json.RawMessage{t}, list...)
	}
	data, _ := json.Marshal(list)
	return data
}

// withContext is the content of a message as the model reads it: with the date and the active
// file it carries at its end (engine.Context), a last line of a text, a last text part (an
// effort note comes after it, withEffortNote).
func withContext(m *engine.Message) json.RawMessage {
	if note := engine.Context(m); note != "" {
		return appendText(m.Content, note)
	}
	return m.Content
}

func displayOf(text, display string, parts json.RawMessage) string {
	if display != "" {
		return display
	}
	var list []json.RawMessage
	if json.Unmarshal(parts, &list) == nil && len(list) > 0 {
		return text
	}
	return ""
}

// closeToolCalls gives a result to the tool calls left without one (interrupted run): the
// API expects it.
func closeToolCalls(c *engine.Chat, reason string) {
	done := map[string]bool{}
	for _, m := range c.Messages {
		if m.Role == "tool" {
			done[m.ToolCallID] = true
			if m.Status == "" {
				m.Status, m.Content, m.Summary = "error", assistant.String(reason), assistant.T("interrupted", nil).Raw()
			}
		}
	}
	for i := len(c.Messages) - 1; i >= 0; i-- {
		if m := c.Messages[i]; m.Role == "assistant" {
			for _, call := range m.ToolCalls {
				if !done[call.ID] {
					c.Messages = append(c.Messages, &engine.Message{Role: "tool", ToolCallID: call.ID, Name: call.Function.Name, Content: assistant.String(reason), Status: "error", Summary: assistant.T("interrupted", nil).Raw()})
				}
			}
			break
		}
	}
}

// answer is what a completion wrote, with its timing.
type answer struct {
	mu         sync.Mutex
	content    string
	reasoning  string
	started    time.Time
	thinkStart time.Time
	thinkEnd   time.Time
	// The lines of the reasoning seen, to tell a loop; onLoop is called once when one is.
	line   string
	lines  map[string]int
	looped bool
	onLoop func()
}

// loopRepeats: a line of the reasoning (60 characters or more) seen this many times is a
// loop. A sound reasoning repeats one at most 7 times (lines of code), a looping one dozens.
const loopRepeats = 10

func (a *answer) add(d llm.Delta) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	if d.Reasoning != "" {
		if a.thinkStart.IsZero() {
			a.thinkStart = now
		}
		a.reasoning += d.Reasoning
		a.watch(d.Reasoning)
	}
	if d.Content != "" || d.Tool != "" {
		if !a.thinkStart.IsZero() && a.thinkEnd.IsZero() {
			a.thinkEnd = now
		}
		a.content += d.Content
	}
}

// watch counts the lines of the reasoning as they end.
func (a *answer) watch(text string) {
	a.line += text
	for {
		i := strings.IndexByte(a.line, '\n')
		if i < 0 {
			return
		}
		l := strings.TrimSpace(a.line[:i])
		a.line = a.line[i+1:]
		if len(l) < 60 || a.looped {
			continue
		}
		if a.lines == nil {
			a.lines = map[string]int{}
		}
		if a.lines[l]++; a.lines[l] >= loopRepeats {
			a.looped = true
			if a.onLoop != nil {
				a.onLoop()
			}
		}
	}
}

func (a *answer) isLooped() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.looped
}

// timing sets the time spent thinking and the time of the answer on its message.
func (a *answer) timing(m *engine.Message) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	if !a.thinkStart.IsZero() {
		end := a.thinkEnd
		if end.IsZero() {
			end = now
		}
		m.ThinkMs = end.Sub(a.thinkStart).Milliseconds()
	}
	m.ElapsedMs = now.Sub(a.started).Milliseconds()
}

// complete runs one completion as a job of the pod (the pages follow it with llm.attach); a
// resumed one reads again what the relay received for it, then goes on.
func (s *A) complete(r *assistantRun, req llm.ChatRequest, stream string, resumed bool, started time.Time) (*llm.ChatResult, *answer, error) {
	a := &answer{started: started}
	// A reasoning that goes round in circles is stopped: the turn asks again (stuckNudge).
	a.onLoop = func() { s.LLM.CancelChat(stream) }
	start := s.LLM.StartChat
	if resumed {
		start = func(stream string, req llm.ChatRequest) error { return s.LLM.ResumeChat(stream, req, started) }
	}
	if err := start(stream, req); err != nil {
		return nil, a, err
	}
	res, err := s.LLM.WaitChat(r.ctx, stream, nil, a.add)
	if err != nil && r.ctx.Err() != nil && !s.stopping() {
		s.LLM.CancelChat(stream)
	}
	return res, a, err
}

// systemPrompt builds the system prompt of a run: the template of its mode, the
// instructions and skills of the project, the ticket linked to the conversation.
func (s *A) systemPrompt(r *assistantRun, ref *runtimeRef, c *engine.Chat, tools bool) string {
	if c.MCPTextOnly {
		return "Answer the request using the conversation. You have no tools or access to project files."
	}
	execution := c.SupervisorExecution()
	if c.Delegation != nil && !c.MCPDevelopment && !execution {
		return "Analyze the request using the conversation and the read-only file tools of this project. Return a concise answer. Use ask_user if you need input from the user."
	}
	if c.MCPProject != "" && !c.MCPDevelopment && !execution {
		return "Answer the request using the conversation. Use ask_user if you need input from the user."
	}
	var ctx *llm.Context
	if !c.MCPDevelopment && !execution {
		ctx = s.LLM.LoadContext(llm.Project{Root: ref.rt.Root, FS: ref.rt.FS, IdeDir: ref.rt.IdeDir})
	}
	// A compaction dropped the tool results that carried the instructions of the subfolders:
	// they come back with the others.
	for _, n := range c.Nested {
		if ctx != nil && n.At <= c.ResetAt {
			if f, ok := llm.ReadNested(ref.rt.FS, ref.rt.Root, n.Path); ok {
				f.Path = path.Join(ref.rt.Root, n.Path)
				ctx.Files = append(ctx.Files, f)
			}
		}
	}
	vars := engine.PromptVars{Root: ref.rt.Root}
	if ref.project != nil {
		vars.Project = ref.project.Name()
		if ref.project.SSH != nil {
			vars.Host = ref.project.SSH.Host
		}
	}
	ticket := ""
	if c.Ticket != nil {
		ticket = s.ticketPrompt(r, c.Ticket, tools)
	}
	mode := c.Mode
	if mode == "" {
		mode = engine.Build
	}
	text := engine.SystemPrompt(ctx, vars, tools, mode, ticket)
	if c.MCPDevelopment {
		return text + "\n\nRead AGENTS.md in the worktree if it exists. Use the tools offered for this worktree and ticket. Shell commands require the user's approval."
	}
	if execution {
		return text + "\n\nRead AGENTS.md in the selected project or worktree if it exists. Use the tools offered for this conversation. Shell commands require the user's approval."
	}
	if tools && c.Agent != nil && c.Agent.Adopted {
		text += "\n\n" + engine.AdoptedText
	} else if tools && c.Parent != "" {
		text += "\n\n" + engine.SubAgentText
	}
	if tools && engine.CanSpawn(c) {
		text += "\n\n" + engine.ParentText
		if servers := s.childServers(r.ctx); servers != "" {
			text += "\n" + servers
		}
	}
	return text
}

// loop runs the turns of a conversation until it stops.
func (s *A) loop(r *assistantRun) {
	for {
		s.runTurn(r)
		if s.stopping() {
			return // the pod stops: the run stays as saved
		}
		r.mu.Lock()
		if r.turn != "" && r.ctx.Err() == nil && len(r.chat.Queue) > 0 && !waitsForUser(r.chat) {
			r.mu.Unlock()
			continue // keep the turn ID and reservation across queued messages
		}
		r.chat.Running, r.chat.Approval = nil, nil
		r.state = "idle"
		ended := childEnded(r)
		parent := r.chat.Parent
		// Messages queued as the run ended start it again (unless stopped, or waiting for
		// the user).
		again := r.turn == "" && r.ctx.Err() == nil && len(r.chat.Queue) > 0 && !waitsForUser(r.chat)
		if !again {
			go s.quotaTurn()
		}
		from := -1
		if r.turn != "" {
			from = finishDelegation(r)
		}
		if again && r.chat.Agent != nil {
			from = skipParentWait(r.chat)
			r.chat.Agent.Status, r.chat.Agent.Question = engine.AgentRunning, ""
		}
		r.done = true
		saveErr := s.publish(r, from)
		if saveErr == nil && parent == "" && !again && r.ctx.Err() == nil {
			event := r.turn
			if event == "" {
				// The last message and its saved time identify the completed UI turn.
				at := int64(0)
				if n := len(r.chat.Messages); n != 0 {
					at = r.chat.Messages[n-1].At
				}
				event = fmt.Sprintf("%d:%d", len(r.chat.Messages), at)
			}
			s.notifyChat(waitsForUser(r.chat), r, "turn:"+event)
		}
		s.unregisterRun(r, again)
		if r.turn != "" {
			r.publishDelegation(saveErr)
		}
		if !s.stopping() {
			s.saveRunning()
		}
		r.mu.Unlock()
		r.cancel()
		if again {
			s.startRun(r.loc, r.root, r.project, r.lang, r.chat, len(r.chat.Messages))
		}
		if ended != nil {
			s.toParent(r, parent, *ended, true)
		}
		return
	}
}

func (s *A) runTurn(r *assistantRun) {
	ref, err := s.assistantRuntime(r.project)
	if err != nil {
		r.mu.Lock()
		r.chat.Messages = append(r.chat.Messages, &engine.Message{Role: "assistant", Error: i18n.Translate(r.lang, err)})
		r.mu.Unlock()
		return
	}
	// The run keeps the runtime in use (its language servers stay up without a window).
	ref.rt.Attach()
	defer ref.rt.Detach()
	compactedForError := false
	// A run taken back after a restart of the pod first ends what it was doing.
	if calls := r.resumeCalls; calls != nil {
		r.resumeCalls = nil
		r.mu.Lock()
		mode := r.chat.Mode
		r.mu.Unlock()
		if mode == "" {
			mode = engine.Build
		}
		if stop := s.runCalls(r, ref, calls, mode); stop || r.ctx.Err() != nil {
			return
		}
	}
	for {
		if r.ctx.Err() != nil {
			return
		}
		var req llm.ChatRequest
		var tools, effortTool, todoTools bool
		var profile *llm.HarnessProfile
		var todoTokens int
		var server, model, mode, effort, requestEffort, stream string
		var profileTools map[string]string
		started := time.Now()
		resumed := r.resumeStream != nil
		if rs := r.resumeStream; rs != nil {
			// The completion the relay still runs: no new step, the same answer goes on.
			r.resumeStream = nil
			r.mu.Lock()
			server, model = target(r.chat)
			mode, effort, requestEffort, stream = r.chat.Mode, rs.Effort, rs.RequestEffort, rs.Stream
			profileTools = rs.ProfileTools
			todoTokens, todoTools = rs.TodoTokens, rs.TodoTools
			if rs.StartedAt > 0 {
				started = time.UnixMilli(rs.StartedAt)
			}
			req = llm.ChatRequest{Server: server, Model: model}
			r.state = "running"
			r.mu.Unlock()
		} else {
			r.mu.Lock()
			from := len(r.chat.Messages)
			drainQueue(r.chat)
			server, model = target(r.chat)
			r.mu.Unlock()
			info := s.modelInfo(r.ctx, server, model)
			r.mu.Lock()
			_, profile = s.harness(r.chat, server, model)
			o := harnessOptions(opt(r.chat), profile)
			if want := r.chat.RequestedEffort; want != "" {
				if err := validateLaunchEffort(want, model, o, info); err != nil {
					r.chat.Messages = append(r.chat.Messages, &engine.Message{Role: "assistant", Error: i18n.Translate(r.lang, err)})
					s.publish(r, from)
					r.mu.Unlock()
					return
				}
			}
			needs := boolOr(o.AutoCompact, true) && info.context > 0 && contextUsed(r.chat) > info.context*max(o.CompactAt, 75)/100
			r.mu.Unlock()
			if needs {
				if err := s.compact(r, false, ""); err == nil {
					from = 0
				}
			}
			if r.ctx.Err() != nil {
				return
			}
			r.mu.Lock()
			tools = !r.chat.MCPTextOnly && boolOr(o.Tools, true) && (!info.found || info.caps.Tools)
			mode = r.chat.Mode
			system := addHarnessPrompt(s.systemPrompt(r, ref, r.chat, tools), profile)
			req = llm.ChatRequest{Server: server, Model: model}
			if info.caps.Thinking {
				think := boolOr(o.Think, true)
				req.Think = &think
				if think {
					effort = effortFor(r.chat, o)
					req.Effort = effort
					if info.caps.Local {
						// One effort per conversation, its changes in the history (#217).
						input, applied := localEffort(r.chat, model, effort, info.caps.SystemTurns)
						req.Effort = input
						supported := slices.Contains(info.caps.ReasoningEfforts, input)
						if applied && supported && slices.Contains(info.caps.ReasoningEfforts, effort) {
							requestEffort = input
						} else if !supported && r.chat.RequestedEffort != "" {
							err := i18n.Errorf("model %q does not support the conversation's original reasoning effort %q", model, req.Effort)
							r.chat.Messages = append(r.chat.Messages, &engine.Message{Role: "assistant", Error: i18n.Translate(r.lang, err)})
							s.publish(r, from)
							r.mu.Unlock()
							return
						}
					}
					effortTool = o.EffortTool && dynamicEffort(o)
				}
			}
			// After the effort: its note may be the last thing sent.
			req.Messages = apiMessages(system, r.chat.Messages, !info.found || info.caps.Vision)
			if profile != nil {
				req.MaxTokens = profile.MaxOutputTokens
				limitToolOutput(req.Messages, profile.ToolOutputChars)
			}
			stream = assistant.NewID()
			r.chat.Running = &engine.Running{Stream: ""}
			r.state = "running"
			s.publish(r, from)
			r.mu.Unlock()
		}
		if mode == "" {
			mode = engine.Build
		}

		release, err := s.slot(r, server)
		if err != nil {
			return
		}
		if !r.checkDelegationGrant() {
			release()
			return
		}
		if !resumed {
			started = time.Now()
		}
		r.mu.Lock()
		if !resumed {
			var state llm.Todo
			if todoSupported(r.chat) {
				state, err = s.conversationTodo(r.ctx, chatCtx{r.loc, r.root}, r.chat)
				if err != nil {
					release()
					if r.ctx.Err() == nil {
						r.chat.Messages = append(r.chat.Messages, &engine.Message{Role: "assistant", Error: i18n.Translate(r.lang, err)})
						s.publish(r, len(r.chat.Messages)-1)
					}
					r.mu.Unlock()
					return
				}
			}
			todoTools = tools && state.Revision > 0
			if profile != nil {
				profileTools = map[string]string{}
				if tools {
					req.Tools, profileTools = s.profileCatalog(ref.rt, r.chat, effortTool, todoTools, profile)
				}
			} else if tools {
				req.Tools = s.legacyToolCatalog(ref.rt, r.chat, effortTool, todoTools)
			}
			todoTokens = requestTodo(&req, state)
		}
		// Saved: a pod that restarts takes the completion back from the relay.
		r.chat.Running = &engine.Running{Stream: stream, StartedAt: started.UnixMilli(), Effort: effort, RequestEffort: requestEffort, ProfileTools: profileTools, TodoTokens: todoTokens, TodoTools: todoTools}
		s.publish(r, -1)
		r.mu.Unlock()
		res, ans, err := s.complete(r, req, stream, resumed, started)
		release()

		looped := err != nil && r.ctx.Err() == nil && ans.isLooped()
		r.mu.Lock()
		r.chat.Running = &engine.Running{ProfileTools: profileTools, TodoTools: todoTools}
		if err != nil && !looped {
			canceled := r.ctx.Err() != nil
			r.mu.Unlock()
			if !canceled && !compactedForError && ans.content == "" && contextError.MatchString(err.Error()) {
				compactedForError = true
				if s.compact(r, false, "") == nil {
					continue
				}
			}
			r.mu.Lock()
			if ans.content != "" || ans.reasoning != "" || !canceled {
				msg := &engine.Message{Role: "assistant", Content: assistant.String(ans.content), Reasoning: ans.reasoning, Model: model, Mode: mode}
				ans.timing(msg)
				if canceled {
					msg.Error = "Stopped."
				} else {
					msg.Error = i18n.Translate(r.lang, err)
				}
				r.chat.Messages = append(r.chat.Messages, msg)
				s.publish(r, len(r.chat.Messages)-1)
			}
			r.mu.Unlock()
			return
		}
		if looped {
			requestEffort = ""
			res = &llm.ChatResult{Message: llm.Message{Content: assistant.String(ans.content), Reasoning: ans.reasoning}, Finish: "loop"}
		}
		msg := &engine.Message{Role: "assistant", Content: assistant.String(assistant.ContentText(res.Message.Content)), Reasoning: res.Message.Reasoning, Model: model, Mode: mode, Effort: effort, RequestEffort: requestEffort, TodoTokens: todoTokens}
		for _, c := range res.Message.ToolCalls {
			var tc engine.ToolCall
			tc.ID, tc.Type = c.ID, c.Type
			if tc.Type == "" {
				tc.Type = "function"
			}
			tc.Function.Name, tc.Function.Arguments = c.Function.Name, c.Function.Arguments
			msg.ToolCalls = append(msg.ToolCalls, tc)
			name := tc.Function.Name
			if todoTools && todoTool(name) && msg.TodoBatch == "" &&
				(profileTools == nil || profileTools[name] == (toolID{name: name}).stable()) {
				msg.TodoBatch = assistant.NewID()
			}
		}
		if res.Usage != nil {
			msg.Usage, _ = json.Marshal(res.Usage)
			if sa := r.chat.Agent; sa != nil {
				sa.Tokens += res.Usage.Prompt + res.Usage.Completion
				sa.Cost += res.Usage.Cost
			}
		}
		msg.Finish = res.Finish
		if looped {
			msg.Error = "Reasoning loop: the answer was stopped."
		} else if res.Finish == "length" {
			msg.Error = "Answer cut: length limit reached."
		} else if emptyAnswer(msg) {
			// Said, not taken for the end of the turn.
			if msg.Reasoning != "" {
				msg.Error = "Answer ended in its reasoning, without text or action."
			} else {
				msg.Error = "Empty answer from the model."
			}
		}
		// Stuck (a loop, or a reasoning without text nor action): set aside and asked once
		// more to act; stuck again, the turn ends.
		msg.Stuck = looped || emptyAnswer(msg) && msg.Reasoning != ""
		retry := msg.Stuck && !lastStuck(r.chat)
		msg.Resumed = retry
		if msg.Stuck && !retry {
			msg.Suspect = engine.LoopSuspect() // stuck again: the turn ends on a stuck alert
		}
		ans.timing(msg)
		r.chat.Messages = append(r.chat.Messages, msg)
		s.publish(r, len(r.chat.Messages)-1)
		calls := msg.ToolCalls
		more := len(r.chat.Queue) > 0 || retry
		var report *engine.AgentEvent
		if len(calls) == 0 && !more && msg.Error == "" {
			// A sub-agent ends with a report.
			var again bool
			if again, report = childAnswered(r, msg); again {
				s.publish(r, len(r.chat.Messages)-1)
				more = true
			}
		}
		parent := r.chat.Parent
		r.mu.Unlock()
		if report != nil {
			s.toParent(r, parent, *report, true)
		}
		if len(calls) == 0 {
			// Messages queued during the answer: the assistant goes on with them.
			if more {
				continue
			}
			return
		}
		ref, err = s.assistantRuntime(r.project)
		if err != nil {
			return
		}
		stop := s.runCalls(r, ref, calls, mode)
		if r.ctx.Err() == nil {
			s.watchStuck(r)
		}
		if stop || r.ctx.Err() != nil {
			return
		}
	}
}

// watchStuck sets a stuck alert on the last message of the step when the rules find the
// conversation suspect (engine.FindSuspect); the turn goes on, the card suggests.
func (s *A) watchStuck(r *assistantRun) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := len(r.chat.Messages)
	if n == 0 {
		return
	}
	if sp := engine.FindSuspect(r.chat.Messages); sp != nil {
		r.chat.Messages[n-1].Suspect = sp
		s.publish(r, n-1)
	}
}

// emptyAnswer: an answer without text nor tool call.
func emptyAnswer(m *engine.Message) bool {
	return strings.TrimSpace(assistant.ContentText(m.Content)) == "" && len(m.ToolCalls) == 0
}

// stuckNudge takes the place of a stuck answer set aside, in the history sent: the request
// asking again ends with it, the next ones keep it.
const stuckNudge = "Your previous answer was stopped: its reasoning went round in circles, or ended without text nor action. Do not start the analysis over: take the next concrete step now (call a tool, or answer), with a short reasoning."

// lastStuck: the last message is an answer that got stuck.
func lastStuck(c *engine.Chat) bool {
	n := len(c.Messages)
	return n > 0 && c.Messages[n-1].Stuck
}

// unsent: a failed answer the model does not read again (empty, or set aside by a resume).
func unsent(m *engine.Message) bool {
	return m.Role == "assistant" && m.Error != "" && (m.Resumed || emptyAnswer(m))
}

// runCalls runs the tool calls of an answer; true when the turn ends (questions, a plan).
func (s *A) runCalls(r *assistantRun, ref *runtimeRef, calls []engine.ToolCall, mode string) bool {
	stop := false
	for _, call := range calls {
		if s.stopping() {
			return true // the next pod runs it
		}
		if r.ctx.Err() == nil {
			r.checkDelegationGrant()
		}
		r.mu.Lock()
		if r.ctx.Err() != nil {
			r.chat.Messages = append(r.chat.Messages, &engine.Message{Role: "tool", ToolCallID: call.ID, Name: call.Function.Name, Content: assistant.String("Canceled by the user."), Status: "denied", Summary: assistant.T("canceled", nil).Raw()})
			s.publish(r, len(r.chat.Messages)-1)
			r.mu.Unlock()
			continue
		}
		name := call.Function.Name
		if !mcpAssistantToolAllowed(r.chat, name) {
			r.chat.Messages = append(r.chat.Messages, &engine.Message{Role: "tool", ToolCallID: call.ID, Name: name,
				Content: assistant.String("Tool unavailable in this MCP conversation."), Status: "denied", Summary: assistant.T("not allowed", nil).Raw()})
			s.publish(r, len(r.chat.Messages)-1)
			r.mu.Unlock()
			continue
		}
		if run := r.chat.Running; run != nil && discoveryTool(name) && run.ProfileTools[name] == (toolID{name: name}).stable() {
			res := s.discoverTools(ref.rt, r.chat, call)
			r.chat.Messages = append(r.chat.Messages, &engine.Message{Role: "tool", ToolCallID: call.ID, Name: name,
				Content: assistant.String(res.Content), Status: res.Status, Summary: res.Summary, Failure: res.Failure})
			s.publish(r, len(r.chat.Messages)-1)
			r.mu.Unlock()
			continue
		}
		if run := r.chat.Running; run != nil && run.ProfileTools != nil && !s.profileCallAllowed(ref.rt, r.chat, run.ProfileTools, name) {
			res := harnessToolDenied()
			r.chat.Messages = append(r.chat.Messages, &engine.Message{Role: "tool", ToolCallID: call.ID, Name: name,
				Content: assistant.String(res.Content), Status: res.Status, Summary: res.Summary})
			s.publish(r, len(r.chat.Messages)-1)
			r.mu.Unlock()
			continue
		}
		var args map[string]json.RawMessage
		if turnTool(name) || name == "board_draw_image" {
			_ = json.Unmarshal([]byte(orEmpty(call.Function.Arguments)), &args)
		}
		switch name {
		case "exit_plan_mode":
			// The plan goes to the user; the turn ends until they decide.
			var plan string
			_ = json.Unmarshal(args["plan"], &plan)
			plan = strings.TrimSpace(plan)
			m := &engine.Message{Role: "tool", ToolCallID: call.ID, Name: name}
			if plan != "" {
				m.Content, m.Status, m.Summary, m.Plan, m.PlanState = assistant.String("Plan presented to the user, who will accept it or ask for changes. Wait for their answer."), "ok", assistant.T("plan proposed", nil).Raw(), plan, "pending"
				stop = true
			} else {
				m.Content, m.Status, m.Summary, m.Failure = assistant.String("Error: empty plan."), "error", assistant.T("empty plan", nil).Raw(), "usage"
			}
			r.chat.Messages = append(r.chat.Messages, m)
			s.publish(r, len(r.chat.Messages)-1)
			r.mu.Unlock()
			continue
		case "board_draw_image":
			// A capture of the screen of the user needs their click: the turn ends until they
			// share it or refuse (assistant.capture), like questions.
			var image string
			if json.Unmarshal(args["image"], &image) != nil || strings.TrimSpace(image) != "screen" {
				break
			}
			m := &engine.Message{Role: "tool", ToolCallID: call.ID, Name: name, Status: "ok", Capture: "pending",
				Content: assistant.String("Waiting for the user to share their screen."), Summary: assistant.T("waiting for a capture of the screen", nil).Raw()}
			r.chat.Messages = append(r.chat.Messages, m)
			s.publish(r, len(r.chat.Messages)-1)
			r.mu.Unlock()
			stop = true
			continue
		case "agent_ask", "agent_report":
			// A sub-agent asks its parent (its turn ends until the answer) or reports (it ends).
			var m *engine.Message
			var ev *engine.AgentEvent
			if name == "agent_ask" {
				var q string
				_ = json.Unmarshal(args["question"], &q)
				m, ev = childAsk(r, call, strings.TrimSpace(q))
			} else {
				m, ev = childReport(r, call, args)
			}
			r.chat.Messages = append(r.chat.Messages, m)
			s.publish(r, len(r.chat.Messages)-1)
			parent := r.chat.Parent
			r.mu.Unlock()
			if ev != nil {
				stop = true
				s.toParent(r, parent, *ev, true)
			}
			continue
		case "ask_user":
			// The questions go to the user; the turn ends until they answer.
			qs, err := assistant.NormalizeQuestions(args["questions"])
			m := &engine.Message{Role: "tool", ToolCallID: call.ID, Name: name}
			if err == nil {
				m.Content, m.Status, m.Summary, m.Questions, m.AskState = assistant.String("Questions asked to the user: waiting for their answers."), "ok", assistant.Tn(len(qs), "{n} question", "{n} questions", nil).Raw(), qs, "pending"
				stop = true
			} else {
				m.Content, m.Status, m.Summary, m.Failure = assistant.String("Error: "+err.Error()+". Fix the questions and ask again."), "error", assistant.T("invalid questions", nil).Raw(), "usage"
			}
			r.chat.Messages = append(r.chat.Messages, m)
			s.publish(r, len(r.chat.Messages)-1)
			r.mu.Unlock()
			continue
		}
		running := assistant.T("running…", nil)
		if engine.WriteTools[name] {
			running = assistant.T("waiting…", nil)
		}
		start := time.Now()
		m := &engine.Message{Role: "tool", ToolCallID: call.ID, Name: name, Content: assistant.String(""), Summary: running.Raw(), StartedAt: start.UnixMilli()}
		if todoTool(name) {
			m.TodoBatch = todoBatch(r.chat)
		}
		r.chat.Messages = append(r.chat.Messages, m)
		idx := len(r.chat.Messages) - 1
		s.publish(r, idx)
		r.mu.Unlock()
		var res assistant.ToolResult
		if name == "set_effort" {
			var level string
			res, level = setEffort(args)
			r.mu.Lock()
			m.Effort = level
			r.mu.Unlock()
		} else if name == "compact_conversation" {
			// Asked by the model: everything but the last steps is summarized.
			var instructions string
			_ = json.Unmarshal(args["instructions"], &instructions)
			if err := s.compact(r, true, instructions); err != nil {
				res = assistant.ToolResult{Content: "Error: " + i18n.Translate("en", err), Summary: assistant.Plain(i18n.Translate(r.lang, err)), Status: "error"}
			} else {
				res = assistant.ToolResult{Content: "Conversation compacted: the older messages are replaced by a summary.", Summary: assistant.T("conversation compacted", nil).Raw(), Status: "ok"}
			}
		} else {
			res = s.assistantTool(r, ref, call, mode)
		}
		r.mu.Lock()
		if res.Status == "error" && res.Failure == "" {
			res.Failure = "error"
		}
		// The compaction may have moved the message: it is the last tool result of this call.
		for i := len(r.chat.Messages) - 1; i >= 0; i-- {
			if mm := r.chat.Messages[i]; mm.Role == "tool" && mm.ToolCallID == call.ID {
				mm.Content, mm.Summary, mm.Status, mm.Diff, mm.Page, mm.Preview, mm.Child = assistant.String(res.Content), res.Summary, res.Status, res.Diff, res.Page, res.Preview, res.Child
				mm.Card, mm.Opened, mm.Term, mm.Exit, mm.Decision = res.Card, res.Opened, res.Term, res.Exit, res.Decision
				mm.ElapsedMs = time.Since(start).Milliseconds()
				mm.Failure, mm.WaitMs = res.Failure, r.waited.Milliseconds()
				r.waited = 0
				if run := r.chat.Running; run != nil {
					run.Proc, run.Console, run.Until = "", "", 0
				}
				idx = i
				break
			}
		}
		s.publish(r, idx)
		r.mu.Unlock()
	}
	return stop
}

func orEmpty(s string) string {
	if strings.TrimSpace(s) == "" {
		return "{}"
	}
	return s
}

// ---------- compaction ----------

const summarySystem = `You summarize a conversation between a user and a programming assistant acting on a project with tools, so that another assistant can carry on without having read it.
Write a structured summary in Markdown, in the language of the conversation, with:
- the request of the user and their instructions (including the current request if it is not finished);
- the decisions taken and the important information found (files, functions, commands, errors);
- the files read or changed and what changed;
- the current state and the next planned steps.
Be precise (paths, names, values) and concise. Do not answer the conversation: summarize it.`

func transcriptOf(m *engine.Message, budget int) string {
	if m.Role == "tool" && m.TodoBatch != "" {
		return ""
	}
	text := assistant.ContentText(m.Content)
	switch m.Role {
	case "user":
		if m.Kind == "summary" {
			return "## Earlier summary\n" + text
		}
		out := "## User\n" + assistant.Cut(text, budget)
		var atts []struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(m.Attachments, &atts) == nil && len(atts) > 0 {
			names := make([]string, len(atts))
			for i, a := range atts {
				names[i] = a.Name
			}
			out += "\n(attachments: " + strings.Join(names, ", ") + ")"
		}
		return out
	case "assistant":
		var calls []string
		for _, c := range m.ToolCalls {
			if m.TodoBatch != "" && todoTool(c.Function.Name) {
				continue
			}
			calls = append(calls, "→ "+c.Function.Name+"("+assistant.Cut(c.Function.Arguments, 400)+")")
		}
		out := "## Assistant\n" + assistant.Cut(text, budget)
		if len(calls) > 0 {
			out += "\n" + strings.Join(calls, "\n")
		}
		return out
	}
	name := m.Name
	if name == "" {
		name = "tool"
	}
	st := ""
	if m.Status != "" && m.Status != "ok" {
		st = " (" + m.Status + ")"
	}
	return "### Result of " + name + st + "\n" + assistant.Cut(text, min(budget, 1500))
}

var errNothingToCompact = i18n.New("Nothing to compact")

// keepSteps: the steps (an answer, its reasoning and tool calls) a compaction keeps.
const keepSteps = 10

// compactCut is the first message a compaction keeps: the last keepSteps steps, start when
// there are no more (nothing to compact).
func compactCut(msgs []*engine.Message, start int) int {
	from, steps := len(msgs), 0
	for i := len(msgs) - 1; i > start && steps < keepSteps; i-- {
		if msgs[i].Role == "assistant" {
			from, steps = i, steps+1
		}
	}
	if steps < keepSteps {
		return start
	}
	return from
}

// compact replaces the oldest messages by a summary, keeping the last steps. manual (asked
// by the user or the model): a conversation too short says so.
func (s *A) compact(r *assistantRun, manual bool, instructions string) error {
	r.mu.Lock()
	msgs := r.chat.Messages
	start := 0
	for start < len(msgs) && msgs[start].Compacted {
		start++
	}
	server, model := target(r.chat)
	_, profile := s.harness(r.chat, server, model)
	o := harnessOptions(opt(r.chat), profile)
	r.mu.Unlock()
	ctxSize := s.modelInfo(r.ctx, server, model).context
	if ctxSize == 0 {
		ctxSize = 16384
	}
	keepFrom := compactCut(msgs, start)
	if keepFrom-start < 2 {
		if manual {
			return errNothingToCompact
		}
		return nil
	}
	head := msgs[start:keepFrom]
	maxChars := max(8000, ctxSize*21/10)
	per := 6000
	transcript := ""
	for {
		parts := make([]string, 0, len(head))
		for _, m := range head {
			if part := transcriptOf(m, per); part != "" {
				parts = append(parts, part)
			}
		}
		transcript = strings.Join(parts, "\n\n")
		if len(transcript) <= maxChars || per <= 300 {
			break
		}
		per /= 2
	}
	if len(transcript) > maxChars {
		transcript = transcript[len(transcript)-maxChars:]
	}
	if o.CompactSrv != "" && (r.turn == "" || s.delegationModelConfigured(o.CompactSrv, o.CompactMdl)) {
		server, model = o.CompactSrv, o.CompactMdl
	}
	if server == "" || model == "" {
		return i18n.New("No model for the compaction")
	}
	sys := summarySystem
	if instructions != "" {
		sys += "\n\nInstructions of the user for this summary: " + instructions
	}
	r.mu.Lock()
	prev := r.state
	r.state = "compacting"
	s.emitAssistant(r.root, "assistant.update", updateOf(r.chat, r.state, 0, -1))
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		r.state = prev
		r.mu.Unlock()
	}()
	release, err := s.slot(r, server)
	if err != nil {
		return err
	}
	if !r.checkDelegationGrant() {
		release()
		return errMCPConversation
	}
	no := false
	res, err := s.LLM.Chat(r.ctx, llm.ChatRequest{Server: server, Model: model, Think: &no, Messages: []llm.Message{
		{Role: "system", Content: assistant.String(sys)},
		{Role: "user", Content: assistant.String("Conversation to summarize:\n\n" + transcript)},
	}}, nil)
	release()
	if err != nil {
		return err
	}
	summary := strings.TrimSpace(thinkBlock.ReplaceAllString(assistant.ContentText(res.Message.Content), ""))
	if summary == "" {
		return errors.New(i18n.Translate(r.lang, i18n.New("the model returned an empty summary")))
	}
	if res.Finish == "length" {
		summary += "\n\n(summary cut)"
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := start; i < keepFrom && i < len(r.chat.Messages); i++ {
		r.chat.Messages[i].Compacted = true
	}
	sm := &engine.Message{Role: "user", Kind: "summary", Content: assistant.String(summary), Summarized: keepFrom - start, Model: model}
	r.chat.Messages = append(r.chat.Messages[:keepFrom], append([]*engine.Message{sm}, r.chat.Messages[keepFrom:]...)...)
	if d := r.chat.Delegation; d != nil && keepFrom <= d.From {
		d.From++
	}
	r.chat.ResetAt = len(r.chat.Messages)
	s.publish(r, 0)
	return nil
}

var thinkBlock = regexp.MustCompile(`(?s)<think>.*?</think>`)
