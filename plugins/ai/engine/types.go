// Package engine is the engine of the assistant of the AI plugin apart from its loop: the
// conversation as stored, the system prompt, the tools offered in each mode, the Orchestrator,
// the sub-agents and the pages of the board. The loop runs in the plugin (plugins/ai), which
// owns the runtimes it works on; the tool kit it shares with the MCP is pod/assistant.
package engine

import (
	"encoding/json"

	"antennae.space/ide/pod/assistant"
)

// Mode of a conversation: Build (default) acts, Plan explores and proposes, Briefing
// questions the user and writes tickets.
const (
	Build    = "build"
	Plan     = "plan"
	Briefing = "briefing"
)

// Permission mode of a conversation: what the assistant may do without asking.
// Manual asks for every action with an effect; Safe keeps the free zone and the taint
// (the default); Yolo accepts automatically, apart from the secret class.
const (
	PermissionManual = "manual"
	PermissionSafe   = "safe"
	PermissionYolo   = "yolo"
)

// Decision of a tool call: "auto" when the permission mode accepted it without a card.
const DecisionAuto = "auto"

// Chat is a conversation as the page and the base store it (web/src/llm/state.ts).
type Chat struct {
	ID       string     `json:"id"`
	Title    string     `json:"title"`
	Created  int64      `json:"created"`
	Updated  int64      `json:"updated"`
	Server   string     `json:"server"`
	Model    string     `json:"model"`
	Messages []*Message `json:"messages"`
	ResetAt  int        `json:"resetAt,omitempty"`
	// Nested: the instruction files of subfolders added to the context (nested.go).
	Nested  []NestedFile    `json:"nested,omitempty"`
	Running *Running        `json:"running,omitempty"`
	Queue   []QueuedMessage `json:"queue,omitempty"`
	// MCP conversations keep their origin on resume and through the UI.
	MCPOwner    string `json:"mcpOwner,omitempty"`
	MCPProject  string `json:"mcpProject,omitempty"`
	MCPTextOnly bool   `json:"mcpTextOnly,omitempty"`
	// MCPDevelopment limits a development started with a Developer grant to worktree tools.
	MCPDevelopment bool        `json:"mcpDevelopment,omitempty"`
	Delegation     *Delegation `json:"delegation,omitempty"`
	Mode           string      `json:"mode,omitempty"`
	// PermissionMode: what the assistant may do without asking (Manual, Safe, Yolo);
	// saved with the conversation, restored on reload and on a keeper resume.
	PermissionMode string      `json:"permissionMode,omitempty"`
	Ticket         *TicketLink `json:"ticket,omitempty"`
	// Options of the user for this conversation, sent with each message.
	Options *assistant.Options `json:"options,omitempty"`
	// Harness overrides the model's profile when set.
	Harness string `json:"harness,omitempty"`
	// RequestedEffort is the explicit MCP launch policy for this conversation.
	RequestedEffort string `json:"requestedEffort,omitempty"`
	// Approval waiting for the user (a file change, a command).
	Approval *Approval `json:"approval,omitempty"`
	// Parent: the conversation that started this one as a sub-agent (subagents.go), and its
	// task; Children: the sub-agents this one started.
	Parent   string    `json:"parent,omitempty"`
	Agent    *SubAgent `json:"agent,omitempty"`
	Children []string  `json:"children,omitempty"`
	// Consoles: the ids of the consoles this conversation started (run_command,
	// run_saved_command); the ones that ended are dropped (assistant_shells.go).
	Consoles []string `json:"consoles,omitempty"`
	// Files: the absolute paths its write tools changed, in the order of the first change
	// (assistant_files.go); the Explorer shows them under the conversation.
	Files []string `json:"files,omitempty"`
	// GenMs: time spent generating its own answers (the sum of their elapsedMs), summed by
	// the pod at each save (the top bar of the page adds the one of its children).
	GenMs int64 `json:"genMs,omitempty"`
	// Cost: what its own answers cost, in dollars (chatCost, assistant_cost.go), summed at each
	// save like GenMs; 0 for a local model.
	Cost float64 `json:"cost,omitempty"`
	// Draft: a first message prepared for the user (open_conversation), put in the message
	// box of the window that opens the conversation.
	Draft string `json:"draft,omitempty"`
	// Dismissed: the user abandoned it after an error; it is no longer shown as failed (until
	// it runs again).
	Dismissed bool `json:"dismissed,omitempty"`
	// Effort: the reasoning effort of the requests to a local model, its first value, kept
	// for the whole conversation: a change is an EffortNote
	// in the history, so that each request starts with the one before (#217).
	Effort string `json:"effort,omitempty"`
	// Tainted: the sources of the web content that entered it (web_search, web_fetch; the
	// first ones), with its sub-agents' (plugins/ai/assistant_web.go). Never cleared, a
	// compaction neither: its commands, file changes, plugin tools and kanban writes ask.
	Tainted []string `json:"tainted,omitempty"`
	// WebURLs: the URLs web_fetch may take besides the ones of the user (search results,
	// links of pages fetched), as keys of webURL.
	WebURLs []string `json:"webUrls,omitempty"`
}

// Delegation records the optional ACP parent independently of the Assistant's sub-agent tree.
// The current turn and its state are saved with the transcript.
type Delegation struct {
	Parent string `json:"parent,omitempty"`
	// SupervisorExecution is set only by an authenticated Supervisor launch in an explicit Assistant mode.
	SupervisorExecution bool   `json:"supervisorExecution,omitempty"`
	Turn                string `json:"turn"`
	From                int    `json:"from"`
	State               string `json:"state"`
	Error               string `json:"error,omitempty"`
}

func (c *Chat) SupervisorExecution() bool {
	return c.Delegation != nil && c.Delegation.Parent == "" && c.Delegation.SupervisorExecution
}

// EffortNote is a change of the reasoning effort for a local model, written into the history
// after the message that carries it (the message of the user, the last tool result): a
// system turn after it, or its text appended to it. Kept as sent, so every later request
// renders it at the same place.
type EffortNote struct {
	Level  string `json:"level"`
	Text   string `json:"text"`
	System bool   `json:"system,omitempty"`
}

// NestedFile is the AGENTS.md (or CLAUDE.md) of a subfolder, read the first time the
// conversation touched a file there: Path is relative to the root, At the number of messages
// at that time (the system prompt carries it again once a compaction dropped that result).
type NestedFile struct {
	Path string `json:"path"`
	At   int    `json:"at"`
}

// Running is set while the assistant runs, with the stream of the completion awaited: enough
// for a pod that restarts to take the run back (plugins/ai/assistant_resume.go).
type Running struct {
	Stream string `json:"stream,omitempty"`
	// StartedAt: when the completion was asked (Unix ms); Effort: its reasoning effort.
	StartedAt     int64  `json:"startedAt,omitempty"`
	Effort        string `json:"effort,omitempty"`
	RequestEffort string `json:"requestEffort,omitempty"`
	// ProfileTools binds each offered name to its registry ID across a resumed request.
	// An empty map denies all calls. A nil map keeps Legacy dispatch.
	ProfileTools map[string]string `json:"profileTools,omitzero"`
	TodoTokens   int               `json:"todoTokens,omitempty"`
	TodoTools    bool              `json:"todoTools,omitempty"`
	// The command of the tool call running, in the keeper: a process (bash) or a console
	// (run_command), and its deadline (Unix ms).
	Proc    string `json:"proc,omitempty"`
	Console string `json:"console,omitempty"`
	Until   int64  `json:"until,omitempty"`
}

type TicketLink struct {
	ID       int64  `json:"id"`
	Role     string `json:"role"`
	Feedback int64  `json:"feedback,omitempty"`
	// Project the conversation works in (the worktree of the ticket for a development):
	// it stays there whatever worktree the window shows.
	Project string `json:"project,omitempty"`
	// Effort of the assistant chosen for the session from the complexity (auto,
	// xhigh, low): it replaces the one of the options of the user.
	Effort string `json:"effort,omitempty"`
}

// QueuedMessage is a message written during an answer, sent at the next step.
type QueuedMessage struct {
	ID          string          `json:"id"`
	Text        string          `json:"text"`
	Parts       json.RawMessage `json:"parts,omitempty"`
	Attachments json.RawMessage `json:"attachments,omitempty"`
	Display     string          `json:"display,omitempty"`
	// Event: a message of a sub-agent or of the parent, waiting for the next step.
	Event *AgentEvent `json:"event,omitempty"`
	// Author: "claude" for a message of Claude Code (MCP kanban_reply), else the user.
	Author string `json:"author,omitempty"`
}

// TodoListContext replaces the saved list result in model history. Each request carries
// its own authoritative snapshot.
const TodoListContext = "Read the current list in the conversation Todo."

// Message of the conversation: the API fields, then the fields of the page.
type Message struct {
	Role       string          `json:"role"`
	Content    json.RawMessage `json:"content,omitempty"`
	Reasoning  string          `json:"reasoning_content,omitempty"`
	ToolCalls  []ToolCall      `json:"tool_calls,omitempty"`
	ToolCallID string          `json:"tool_call_id,omitempty"`
	Name       string          `json:"name,omitempty"`

	Display     string          `json:"display,omitempty"`
	Attachments json.RawMessage `json:"attachments,omitempty"`
	Usage       json.RawMessage `json:"usage,omitempty"`
	TodoTokens  int             `json:"todoTokens,omitempty"`
	TodoBatch   string          `json:"todoBatch,omitempty"`
	Error       string          `json:"error,omitempty"`
	// Status of a tool result: ok, error, denied.
	Status string `json:"status,omitempty"`
	// Decision: how a tool call was authorized, "auto" when the permission mode accepted
	// it without a card (shown as a badge on the tool row).
	Decision string `json:"decision,omitempty"`
	// Summary shown folded: a text, or a Text to translate in the page.
	Summary json.RawMessage      `json:"summary,omitempty"`
	Diff    []assistant.DiffLine `json:"diff,omitempty"`
	Model   string               `json:"model,omitempty"`
	// Finish: why the server ended the answer (stop, length, tool_calls…), for diagnosis.
	Finish    string `json:"finish,omitempty"`
	Compacted bool   `json:"compacted,omitempty"`
	// Stuck: an answer that looped in its reasoning, or ended in it without text nor action.
	Stuck bool `json:"stuck,omitempty"`
	// Resumed: a failed answer a resume went on from; shown, not sent back to the model.
	Resumed       bool   `json:"resumed,omitempty"`
	Kind          string `json:"kind,omitempty"`
	Summarized    int    `json:"summarized,omitempty"`
	ThinkMs       int64  `json:"thinkMs,omitempty"`
	Effort        string `json:"effort,omitempty"`        // reasoning effort of the answer
	RequestEffort string `json:"requestEffort,omitempty"` // confirmed template capability and completed request
	// At: when the message was added (Unix ms; for an answer, the end of its generation).
	At int64 `json:"at,omitempty"`
	// WaitMs: time a tool call waited for the approval of the user (within its ElapsedMs).
	WaitMs int64 `json:"waitMs,omitempty"`
	// Failure of a tool call in error: usage (the call itself is wrong: a parameter missing or
	// invalid, an unknown tool…), exit (a command that ended with a code, or timed out), error.
	Failure string `json:"failure,omitempty"`
	// Term: output of a command with its colors, for the page (the model reads Content).
	// Exit: its exit code.
	Term      string               `json:"term,omitempty"`
	Exit      *int                 `json:"exit,omitempty"`
	ElapsedMs int64                `json:"elapsedMs,omitempty"`
	StartedAt int64                `json:"startedAt,omitempty"` // start of a tool call (Unix ms); its ElapsedMs is set at its end
	Mode      string               `json:"mode,omitempty"`
	Plan      string               `json:"plan,omitempty"`
	PlanState string               `json:"planState,omitempty"`
	Questions []assistant.Question `json:"questions,omitempty"`
	Answers   [][]string           `json:"answers,omitempty"`
	Notes     []string             `json:"notes,omitempty"`
	Path      []int                `json:"path,omitempty"`    // questions asked, in order (a graph)
	OffPath   *int                 `json:"offPath,omitempty"` // question where the user left the path
	AskState  string               `json:"askState,omitempty"`
	// Page drawn on the board by board_draw (tool message), and the state of the capture of
	// the screen it waits for (pending, done, refused, skipped).
	Page    *assistant.Page `json:"page,omitempty"`
	Capture string          `json:"capture,omitempty"`
	// Event of a sub-agent in its parent, or of the parent in its child (user messages of
	// kind agent_event); Wait is "parent" on the result of agent_ask until the parent answers.
	Event *AgentEvent `json:"event,omitempty"`
	Wait  string      `json:"wait,omitempty"`
	// Child: the sub-agent a tool call of the parent started or addressed.
	Child string `json:"child,omitempty"`
	// Card: an action offered by action_card (Orchestrator); Opened: the conversation
	// open_conversation moved the user into.
	Card   *assistant.ActionCard `json:"card,omitempty"`
	Opened string                `json:"opened,omitempty"`
	// Preview offered by share_preview (tool message): the card starts it on a click.
	Preview *assistant.Preview `json:"preview,omitempty"`
	// Suspect: a stuck alert raised on the step ending with this message (stuck.go); shown
	// as a card, not sent to the model.
	Suspect *Suspect `json:"suspect,omitempty"`
	// Author: "claude" for a message or the answers of Claude Code (MCP), else the user.
	Author string `json:"author,omitempty"`
	// Date and ActiveFile: noted on a message of the user when they changed since the last
	// message carrying them (Stamp); sent to the model at the end of its content, not shown.
	Date       string `json:"date,omitempty"`
	ActiveFile string `json:"activeFile,omitempty"`
	// EffortNote: the effort of the next answers, written after this message for a local
	// model (not shown: the answers show their effort).
	EffortNote *EffortNote `json:"effortNote,omitempty"`
}

type ToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// Approval is an action waiting for the user: a file change (with its diff), a command, or a
// tool of a plugin or of the kanban (Tool, its arguments in Command).
// Free and Secret are the facts the permission mode reads (not sent to the page).
type Approval struct {
	ID      string               `json:"id"`
	Call    ToolCall             `json:"call"`
	Kind    string               `json:"kind"` // edit | command | tool
	Path    string               `json:"path,omitempty"`
	Diff    []assistant.DiffLine `json:"diff,omitempty"`
	Created bool                 `json:"created,omitempty"`
	Command string               `json:"command,omitempty"`
	Tool    string               `json:"tool,omitempty"`
	// Tainted: asked because web content is in the conversation.
	Tainted bool `json:"tainted,omitempty"`
	// Free: the action stays in the free zone of the Safe mode (a command outside it, or an
	// edit out of the project and the scratch folder, sets it false).
	Free bool `json:"-"`
	// Secret: the call reads a secret path, which asks in every permission mode.
	Secret bool `json:"-"`
}
