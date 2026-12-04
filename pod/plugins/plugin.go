package plugins

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"antennae.space/ide/lib/tunnel"
	"antennae.space/ide/pod/assistant"
	"antennae.space/ide/pod/hfcache"

	"antennae.space/ide/pod/commands"
	"antennae.space/ide/pod/config"
	"antennae.space/ide/pod/desks"
	"antennae.space/ide/pod/keeper"
	"antennae.space/ide/pod/projects"
	"antennae.space/ide/pod/runtime"
	"antennae.space/ide/pod/settingsync"
	"antennae.space/ide/pod/store"
)

// Plugin is a built-in plugin: its manifest, and what it registers in the pod.
type Plugin interface {
	Manifest() Manifest
	Register(h Host)
}

// Host is what the pod gives a plugin at registration.
type Host interface {
	// Handle adds the RPC method <plugin id>.<method>, or the method as named when it has a
	// prefix of the plugin's namespaces (console.create).
	Handle(method string, h Handler)
	// AssistantTool adds a tool offered to the assistant and the MCP; its name must be listed
	// in the manifest.
	AssistantTool(t AssistantTool)
	// MCPTool adds a tool offered to the MCP only; its name must be listed in the manifest.
	MCPTool(t MCPTool)
	// HandleGlobal adds a method without a project (Call.Runtime nil: the home page), always
	// answered: the switch of a project hides the plugin there, not the state of the pod.
	HandleGlobal(method string, h Handler)
	// Pod is what the pod lends its built-in plugins beyond one project.
	Pod() Pod
	// OnProjectOpen is called when a window opens a project where the plugin is enabled.
	OnProjectOpen(f func(rt *runtime.Runtime))
	// OnWindows is called with the number of windows of the pod each time it changes, in order;
	// the pod is locked meanwhile: f must not call it back (it arms a timer, say).
	OnWindows(f func(n int))
	// OnStart is called once the pod is ready (the conversations that ran are resumed), OnStop
	// when it stops (they are saved for the next pod), the last registered first: a plugin
	// stops before the ones it uses (AI before Kanban, whose bases it writes).
	OnStart(f func())
	OnStop(f func())
	// Provide gives a capability of the manifest's provides to the others and the core: an
	// interface of pod/caps.
	Provide(capability string, impl any)
	// HandlePreview serves the previews the page asks through the tunnel of the relay (the
	// Previews plugin): f is the handler of a preview id, false when there is none.
	HandlePreview(f func(id string) (http.Handler, bool))
	// HandlePeer serves the requests the other pods of the account send to /_peer/<plugin id>/
	// (the prefix stripped): the shared services. Who asks is a pod that proved its certificate
	// on the transport (identity.PeerOf of the request's context); anything else is refused
	// before h.
	HandlePeer(h http.Handler)
	// Advertise publishes a part of what the other pods of the account know of this pod, under
	// name: in its encrypted project list and in the $info of its LAN links (the shared
	// services). f gives it at each publication; Pod.AdvertiseChanged publishes it again.
	Advertise(name string, f func() any)
	// Questions adds a source of the Questions tool (the sessions of the agents, the
	// conversations of the assistant); Pod.QuestionsChanged tells the windows to ask again.
	Questions(q Questions)
	// Vault adds a map of the synced vault (the API keys of the model servers): its entries go
	// to the other pods of the account when the vault is on (docs/design/relay.md).
	Vault(m settingsync.VaultMap)
}

// Pod is the pod as a built-in plugin sees it: the projects, the events to every window, and
// its pod-wide services.
// PackLanguage is a language of a language pack (#145), installed and used by a project.
type PackLanguage struct {
	Pack     string
	Language Language
}

// PackServer is a server of a language pack on a project: Path where its program is ("" when
// missing), its recipe, the command installing it, and Needs, the package manager missing to
// run that command ("" when it is there).
type PackServer struct {
	Pack     string         `json:"pack"`
	PackName string         `json:"packName"`
	Lang     string         `json:"lang"`
	Language string         `json:"language"`
	Program  string         `json:"program"`
	Path     string         `json:"path,omitempty"`
	Install  *ServerInstall `json:"install,omitempty"`
	Command  string         `json:"command,omitempty"`
	Needs    string         `json:"needs,omitempty"`
}

// PackDebugger is a debug adapter of a language pack (#188, docs/design/debug.md): the pack that
// declares it and the debugger of its manifest.
type PackDebugger struct {
	Pack     string   `json:"pack"`
	PackName string   `json:"packName"`
	Debugger Debugger `json:"debugger"`
}

// PackDebuggerServer is an adapter of a pack on a project: Path where its program is ("" when
// missing), its recipe, the command installing it, and Needs, the package manager lacking to run
// that command ("" when it is there).
type PackDebuggerServer struct {
	Pack     string `json:"pack"`
	PackName string `json:"packName"`
	Type     string `json:"type"`
	Label    string `json:"label"`
	// Languages are the languages it debugs: the files where the gutter takes breakpoints.
	Languages []string       `json:"languages,omitempty"`
	Program   string         `json:"program"`
	Path      string         `json:"path,omitempty"`
	Install   *ServerInstall `json:"install,omitempty"`
	Command   string         `json:"command,omitempty"`
	Needs     string         `json:"needs,omitempty"`
}

type Pod interface {
	// PackLanguages are the languages of the packs the project of rt uses (all the installed
	// ones for a nil rt).
	PackLanguages(rt *runtime.Runtime) []PackLanguage
	// PackCommand is the command starting a server of a pack on the project of rt: confined
	// (plugin-exec) on this machine, its granted program on the host of an SSH project.
	PackCommand(rt *runtime.Runtime, pack string, s LanguageServer) ([]string, error)
	// PackServers are the servers of the packs the project of rt uses: found or missing, and
	// how the IDE installs them (#153).
	PackServers(rt *runtime.Runtime) []PackServer
	// InstallServer installs a server of a pack in the pack's folder of tools, in a console of
	// the project (on its host over SSH), and answers the console.
	InstallServer(rt *runtime.Runtime, pack, program string) (string, error)
	// PackDebuggers are the debug adapters of the packs the project of rt uses (#188).
	PackDebuggers(rt *runtime.Runtime) []PackDebugger
	// PackDebuggerServers are those adapters, found or missing, and how the IDE installs them.
	PackDebuggerServers(rt *runtime.Runtime) []PackDebuggerServer
	// DebuggerCommand is the command starting an adapter of a pack on the project of rt: not
	// confined (the grant debugger:<type>), on the host of an SSH project through its runner.
	DebuggerCommand(rt *runtime.Runtime, pack string, d Debugger) ([]string, error)
	// InstallDebugger installs an adapter of a pack in the pack's folder of tools, in a console
	// of the project, and answers the console.
	InstallDebugger(rt *runtime.Runtime, pack, dtype string) (string, error)
	// Runtime opens the runtime of a project (a preview of another project of the pod).
	Runtime(project string) (*runtime.Runtime, error)
	// OpenRuntime is the runtime of a project if a window has it open.
	OpenRuntime(project string) *runtime.Runtime
	// Project is the name of a project and its SSH host.
	Project(id string) (name, host string, ok bool)
	// Broadcast sends an event to every window of the pod; Emit to the windows of a project.
	Broadcast(event string, data any)
	Emit(project, event string, data any)
	// EmitFamily sends an event to the windows of a main project and of its worktrees, but the
	// window except ("" for none).
	EmitFamily(root, event string, data any, except string)
	// CloseRuntime closes the runtime of a project (a worktree removed).
	CloseRuntime(project string)
	// Services are the stores and managers of the pod (the conversations, the desks…).
	Services() *Services
	// CapabilityOn tells whether a project has a capability (worktrees, terminal…).
	CapabilityOn(rt *runtime.Runtime, capability string) bool
	// Capability is what provides a capability on the project of rt (an interface of
	// pod/caps), nil when no enabled plugin provides it.
	Capability(rt *runtime.Runtime, capability string) any
	// Stopping tells that the pod is stopping (the work running is left to the next pod).
	Stopping() bool
	// Plugin is a plugin of the pod by id, to use its exports (the AI uses the Kanban's).
	Plugin(id string) (Plugin, bool)
	// CallPlugin runs a method of a plugin in a project, a method of an external plugin by its
	// backend (#155): how a built-in reaches an external plugin.
	CallPlugin(ctx context.Context, project, method string, params any) (json.RawMessage, error)
	// UICall asks a window of project to run a tool of the interface (open_file, focus…): the
	// window showing the conversation chat first. With wait, it waits for its answer: window
	// tells whether a window was there, answered whether it answered in time.
	UICall(ctx context.Context, project, chat, tool string, args any, wait bool, timeout time.Duration) (res UIResult, window, answered bool)
	// AssistantTools lists contributions from enabled plugins in catalog order.
	AssistantTools(rt *runtime.Runtime) []AssistantToolDescriptor
	// AssistantTool resolves the first contribution with this name, even when disabled.
	AssistantTool(name string) (AssistantToolDescriptor, bool)
	// Notify sends a push notification to the devices that want its kind and show no window
	// (a conversation that ended, a test feedback added to a ticket).
	Notify(n Note)
	// QuestionsChanged tells the windows of the root of project that its questions changed;
	// asked names who just asked one (a push notification), "" for none.
	QuestionsChanged(project, asked string)
	// The saved commands of a project, as the tools read them, and one started (a console).
	CommandsText(rt *runtime.Runtime) (text string, n int, err error)
	StartSaved(rt *runtime.Runtime, id string, restart bool, check func(commands.Command) error) (cmd commands.Command, console, running string, err error)
	// Authorized tells whether an HTTP request carries the token of the pod (a private preview).
	Authorized(r *http.Request) bool
	// AdvertiseChanged publishes again what the plugins advertise (Host.Advertise).
	AdvertiseChanged()
	// Peers is the way to the other pods of the account: their routes of the pods (/_peer/).
	Peers() Peers
	// Gateway returns this pod and the elected gateway of its cluster, by device key.
	Gateway() (own, elected string)
}

// Peers reaches the other pods of the account (the linked services).
type Peers interface {
	// Transport sends a request to http://<device key>/_peer/… of another pod: the LAN when it is
	// a peer, else pod to pod through the relay, chosen per request.
	Transport() http.RoundTripper
	// Route is the way a request to the pod at key goes now (tunnel.Route*).
	Route(key string) tunnel.Route
	// List is the pods of the account, online or not, with what they advertise.
	List() []PeerPod
}

// PeerPod is another pod of the account.
type PeerPod struct {
	Key        string                     `json:"key"`
	Name       string                     `json:"name"`
	Online     bool                       `json:"online"`
	Advertised map[string]json.RawMessage `json:"advertised,omitempty"`
}

// UIResult is the answer of a window to a tool of the interface.
type UIResult struct {
	Content string          `json:"content"`
	Summary json.RawMessage `json:"summary"`
	Status  string          `json:"status"`
	// A page drawn by board_draw.
	Page *assistant.Page `json:"page,omitempty"`
	// Image drawn by the user for request_doodle of the MCP (a data URL of a PNG).
	Image string `json:"image,omitempty"`
}

// Services are the stores and managers of the pod lent to the built-in plugins, with the
// address the agents reach the pod at.
type Services struct {
	Store    *store.Store
	Projects *projects.Registry
	Cfg      *config.Config
	Keeper   *keeper.Client
	Desks    *desks.Store
	// MCPBase is the address of the MCP endpoint for the agents (else the listen address of Cfg).
	MCPBase      string
	ACPMCPToken  func(project, session string) (string, error)
	RevokeACPMCP func(project, session string)
	Version      string
	// Commands are the saved commands of the project of rt.
	Commands func(rt *runtime.Runtime) ([]commands.Command, error)
	// Models caches the speech recognition models downloaded for the page.
	Models *hfcache.Cache
}

// Note is a push notification (docs/design/relay.md): its kind (a switch of the devices,
// pod/push), the path of the app it opens, its tag (a newer one with the same tag replaces
// it), its urgency (normal, high) and its texts in a language.
//
// The pod commits every note to its feed (pod/push/feed.go). Source is the identity of who
// emitted it, chosen by the pod and not by a text of a producer (tests, questions, assistant,
// plugin:<id>), and Event the stable id of that emission in its source ("" when the source has
// none): the feed keeps one entry per project, source and event.
// Project is the owner project or worktree ("" for a note of the pod), and Ref an
// opaque id of the item it points at — never a command, an answer, a secret, nor a tool output.
type Note struct {
	Kind, Path, Tag, Urgency string
	Source, Event            string
	Project, Ref             string
	Text                     func(lang string) (title, body string)
}

// Call is one call of a plugin: the project it runs in (local or SSH, through its runtime),
// its parameters and the language of the user.
type Call struct {
	Runtime *runtime.Runtime
	Params  json.RawMessage
	Lang    string
	// Window is the window of an RPC call (nil for an assistant tool).
	Window Window
	// EntryPod is the authenticated LAN pod serving this window, when it passed through one.
	EntryPod string
	// Emit sends an event to every window of the project (nil for an assistant tool);
	// EmitOthers to every one but the window that called; EmitFamily to the windows of the
	// main project and of its worktrees.
	Emit       func(event string, data any)
	EmitOthers func(event string, data any)
	EmitFamily func(event string, data any)
	// Options are the plugin's options of the assistant's conversation (nil from the MCP): what
	// the page module gave for it (assistantOptions), e.g. the Compose profiles active.
	Options json.RawMessage
}

// Window is the window that called a method: the events pushed to it, and the streams it
// holds (a log followed) until it stops them or leaves.
type Window interface {
	Push(event string, data any)
	// Done is closed when the window leaves.
	Done() <-chan struct{}
	// Hold keeps a stream of the window under an id; Release stops and forgets it.
	Hold(id string, stop func())
	Release(id string)
	// Project is the project the window shows ("" on the home page); ID tells windows apart.
	Project() string
	// Desk is the desk the window shows, as desks.Key of its project ("" on the home page); Home
	// is that project, the window's own even for a call into one of its worktrees.
	Desk() string
	Home() string
	ID() string
	// Watch records the conversation of the assistant the window shows (the tools of the
	// interface run in that window first).
	Watch(chat string)
}

// Handler answers an RPC method of a plugin.
type Handler func(ctx context.Context, c Call) (any, error)

// AssistantTool is a tool a plugin offers to the assistant, Claude Code (/mcp) and the ACP
// agents, from one declaration.
type AssistantTool struct {
	Name        string
	Description string
	// Props are the JSON schemas of the parameters; Required their required names.
	Props    map[string]any
	Required []string
	// ReadOnly: it changes nothing, so it runs without asking in a conversation holding web
	// content (the others ask there, plugins/ai/assistant_web.go).
	ReadOnly bool
	Run      func(ctx context.Context, c Call) (Result, error)
}

// AssistantToolDescriptor is the pod's view of a contribution. Run checks the current
// plugin and project again. The model supplies only the arguments.
type AssistantToolDescriptor struct {
	Owner    string
	Def      assistant.Def
	ReadOnly bool
	Run      func(context.Context, *runtime.Runtime, json.RawMessage, string, assistant.Options) (assistant.ToolResult, error)
}

// UsageError tells that the call itself is wrong (a parameter missing or invalid), as the
// statistics of the assistant count it.
type UsageError struct{ Msg string }

func (e UsageError) Error() string { return e.Msg }

// CodedError is an error the page tells apart by its code (db_password: ask the password and
// try again), with data for it; its message is Err, translated.
type CodedError struct {
	Code string
	Data map[string]string
	Err  error
}

func (e *CodedError) Error() string { return e.Err.Error() }

// ErrorCode is its code and data (a backend gets them, plugins/backend.Coded).
func (e *CodedError) ErrorCode() (string, map[string]string) { return e.Code, e.Data }
func (e *CodedError) Unwrap() error                          { return e.Err }

// Result of an assistant tool: the text read by the model, the summary shown to the user.
// An error status tells the model the call failed.
type Result struct {
	Content string
	// Summary is assistant.T(…).Raw() to translate, or assistant.Plain(…).
	Summary json.RawMessage
	Error   bool
}
