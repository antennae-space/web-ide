// State of the Assistant: model servers, models, and the current conversation. Kept at
// module level so that switching panels does not lose a running answer.
import { createSignal } from 'solid-js'
import { createStore, reconcile } from 'solid-js/store'
import type { DoodleDoc } from './doodle/model'
import { api, detached, home, on, request } from '../plugin'
import type { PreviewSpec, Question } from '../plugin'

export interface ServerView {
  id: string
  name: string
  kind: 'auto' | 'llamacpp' | 'ollama' | 'openai'
  url: string
  hasKey: boolean
  context?: number
  /** Conversations the server runs at once (1 by default: one GPU). */
  parallel?: number
  /** Models typed by the user (a provider without /models, or to set capabilities). */
  models?: ModelConf[]
  /** Told to the model choosing a server for a sub-agent. */
  note?: string
  /** Offered to the sub-agents. */
  children?: boolean
}

export interface ModelConf {
  id: string
  context?: number
  tools: boolean
  vision: boolean
  thinking: boolean
}

/** Reasoning effort: xhigh thinks the most. */
export type Effort = 'xhigh' | 'medium' | 'low'

export interface Caps {
  vision: boolean
  video: boolean
  audio: boolean
  tools: boolean
  thinking: boolean
  reasoningEfforts?: string[]
  known: boolean
  /** What the model produces, spelled by the server ("text", "image", "audio", "video").
   *  Empty when it says nothing (Ollama, a model typed by hand): the model is then
   *  unclassified and every list shows it (#275). The fields above are its inputs. */
  outputModalities?: string[]
}

export interface Model {
  id: string
  size?: number
  details?: string
  state?: string
  context?: number
  caps: Caps
}

/** Which list of the Assistant a model is offered to: the chat pickers (the model of the
 *  conversation, the Plan mode, the sub-agents, the summarizing model) take the models that
 *  write text; the Image generation picker those that make images. */
export type ModelUse = 'chat' | 'image'

/** A model fits a list when it outputs what the list sends: chat sends text, Image generation
 *  sends an image prompt. Unknown outputs (no list: Ollama, a typed model, a server that gives no
 *  metadata) fit both, like the other unknown capabilities. */
export function fitsModel(m: Model, use: ModelUse): boolean {
  const out = m.caps.outputModalities ?? []
  if (!out.length) return true
  return out.includes(use === 'chat' ? 'text' : 'image')
}

/** The models a picker shows: the eligible ones, the saved choice kept among them (a saved
 *  model is never hidden, never reset: it stays selected and marked, and an id the server does
 *  not list appears as an unlisted choice), and all of them once the user asks for the others. */
export function shownModels(models: Model[], use: ModelUse, saved: string, reveal = false): Model[] {
  const list = models.filter((m) => reveal || fitsModel(m, use) || m.id === saved)
  if (saved && !list.some((m) => m.id === saved)) {
    list.push({ id: saved, caps: { vision: false, video: false, audio: false, tools: false, thinking: false, known: false } })
  }
  return list
}

/** How many models a picker hides: the "Show the other models" line. */
export function hiddenModels(models: Model[], use: ModelUse, saved: string): number {
  return models.filter((m) => !fitsModel(m, use) && m.id !== saved).length
}

/** The model loadModels picks on a server with no chosen model: a loaded model that declares its
 *  text output first, then a loaded unclassified one, each group in the order the server lists
 *  them. Undefined when nothing writes text. */
export function pickChatModel(models: Model[]): Model | undefined {
  const chat = models.filter((m) => fitsModel(m, 'chat'))
  for (const group of [chat.filter((m) => (m.caps.outputModalities?.length ?? 0) > 0), chat.filter((m) => !(m.caps.outputModalities?.length ?? 0))]) {
    const pick = group.find((m) => m.state === 'loaded') ?? group[0]
    if (pick) return pick
  }
  return undefined
}

export interface ToolCall {
  id: string
  type: 'function'
  function: { name: string; arguments: string }
}

export type Part =
  | { type: 'text'; text: string }
  | { type: 'image_url'; image_url: { url: string } }
  | { type: 'input_audio'; input_audio: { data: string; format: string } }
  | { type: 'input_video'; input_video: { url: string } }

export interface Attachment {
  name: string
  kind: 'image' | 'video' | 'audio' | 'pdf' | 'text' | 'doodle'
  size: number
  /** Small preview (data URL) for images and video frames. */
  thumb?: string
  note?: string
  /** Vector document of a doodle (to open it again) and the description sent with it. */
  doodle?: DoodleDoc
  description?: string
  /** PNG of a doodle (data URL): the pod joins it to the tickets the model writes. */
  png?: string
  /** Size of an image as sent (its page on the board). */
  w?: number
  h?: number
}

export interface Usage {
  prompt: number
  completion: number
  cached?: number
  perSecond?: number
  durationMs?: number
  /** Speed of the prompt reading (tokens not found in the cache). */
  promptPerSecond?: number
}

export interface ChatMessage {
  role: 'user' | 'assistant' | 'tool'
  content?: string | Part[]
  reasoning_content?: string
  tool_calls?: ToolCall[]
  tool_call_id?: string
  name?: string
  // Fields of the page only (removed before sending).
  /** What the user typed (content also holds the text of the attachments). */
  display?: string
  /** 'claude' and 'mcp' mark messages from MCP clients. */
  author?: string
  /** Date and active file noted by the pod on a message of the user when they changed: the
   *  model reads them at the end of its content, the bubble does not show them. */
  date?: string
  activeFile?: string
  attachments?: Attachment[]
  usage?: Usage
  error?: string
  /** A failed answer a resume went on from: shown, not sent back to the model. */
  resumed?: boolean
  /** Tool result: ok, error, or refused by the user. */
  status?: 'ok' | 'error' | 'denied'
  /** How the tool call was authorized: 'auto' when the permission mode accepted it without a card. */
  decision?: string
  /** Short summary of a tool result shown folded: a text, or a text of the pod to translate. */
  summary?: string | SummaryText
  /** Diff of a file change, shown under the tool call. */
  diff?: DiffLine[]
  /** Output of a command with its colors (ANSI), when it has some; and its exit code. */
  term?: string
  exit?: number
  /** Model that wrote this answer (the model can change during a conversation). */
  model?: string
  /** Replaced by a summary: kept for display, not sent anymore. */
  compacted?: boolean
  /** Summary written by a compaction (role user), and the number of messages it replaces;
   *  the task of a sub-agent, an event of a sub-agent or of its parent, a reminder to report. */
  kind?: 'summary' | 'agent_task' | 'agent_event' | 'agent_nudge'
  summarized?: number
  /** Time spent thinking, and from the request to the end of the answer (ms). */
  thinkMs?: number
  /** Reasoning effort of an answer; on a set_effort result, the level the model chose. */
  effort?: Effort
  requestEffort?: Effort
  /** When it was added (ms); approval wait of a tool call (ms); kind of its failure. */
  at?: number
  waitMs?: number
  failure?: 'usage' | 'exit' | 'error'
  elapsedMs?: number
  /** Start of a tool call (ms); its elapsedMs is set when it ends. */
  startedAt?: number
  /** Mode in which an answer was written. */
  mode?: Mode
  /** Plan proposed with exit_plan_mode (tool message), and what the user did with it. */
  plan?: string
  planState?: 'pending' | 'accepted' | 'dismissed'
  /** Questions asked with ask_user (tool message), the answers, and their state. */
  questions?: Question[]
  answers?: string[][]
  /** Optional note the user adds to each question (one per question, '' when absent). */
  notes?: string[]
  /** A graph of questions: the questions asked, in order, and where the user left the path. */
  path?: number[]
  offPath?: number
  askState?: 'pending' | 'answered' | 'skipped'
  /** Page drawn on the board with board_draw (tool message), and the capture of the screen
   *  it waits for. */
  page?: ModelPage
  capture?: 'pending' | 'done' | 'refused' | 'skipped'
  /** App offered by share_preview (tool message): its card starts it. */
  preview?: PreviewSpec
  /** Stuck alert raised on the step ending with this message: a card, not sent to the model. */
  suspect?: { rule: 'repeat' | 'error' | 'revert' | 'loop'; reason: ChatMessage['summary']; detail: string; state: 'open' | 'ignored' | 'stopped' }
  /** Event of a sub-agent in its parent, or of the parent in the child (kind agent_event). */
  event?: AgentEvent
  /** 'parent' on the result of agent_ask until the parent answers. */
  wait?: 'parent'
  /** Sub-agent started or addressed by this tool call of the parent. */
  child?: string
  /** Action offered by action_card (Orchestrator), and the conversation open_conversation
   *  moved the user into. */
  card?: ActionCard
  opened?: string
}

export interface ActionCard {
  kind: 'start_dev' | 'open_ticket' | 'generate_plan' | 'open_conversation'
  ticket?: number
  chat?: string
  label: string
  reason?: string
  state?: 'done' | 'failed'
  result?: string
}

/** Status of a sub-agent (pod/assistant/subagents.go). */
export type AgentStatus = 'running' | 'waiting_parent' | 'done' | 'blocked' | 'stopped' | 'error'

export interface SubAgent {
  task: string
  files?: string[]
  status: AgentStatus
  depth: number
  note?: { title: string; text: string }
  question?: string
  asked?: number
  report?: string
  changed?: string[]
  error?: string
  /** A conversation of its own followed by an Orchestrator (agent_adopt). */
  adopted?: boolean
}

export interface AgentEvent {
  child: string
  title: string
  type: 'note' | 'question' | 'report' | 'message'
  head?: string
  text: string
  status?: AgentStatus
  files?: string[]
  from?: string
}

/** A page of the board drawn by the model: its document, the description it read, images. */
export interface ModelPage {
  name: string
  doc: DoodleDoc
  description: string
  thumb?: string
  png?: string
}

/** A text written by the pod and translated here: t(key, params), or tn(n, key, other, params). */
export interface SummaryText {
  key: string
  other?: string
  n?: number
  params?: Record<string, any>
  prefix?: string
  suffix?: string
}

export type { Question, QuestionOption, QuestionType } from '../plugin'

export interface DiffLine {
  t: ' ' | '+' | '-' | '…'
  /** For a gap ('…'), a text to translate with n ("line {n}"). */
  text: string
  n?: number
}

export interface Chat {
  id: string
  title: string
  created: number
  updated: number
  server: string
  model: string
  messages: ChatMessage[]
  harness?: string
  /** Index from which reported usages count again (after a compaction). */
  resetAt?: number
  /** Instruction files of subfolders added to the context when the assistant first touched them (relative paths). */
  nested?: { path: string }[]
  /** Set while the assistant runs, with the stream of the completion awaited: a reloaded page resumes it. */
  running?: { stream?: string }
  /** Messages written during an answer, sent at the next step. */
  queue?: QueuedMessage[]
  /** Plan: explore and propose without changing files; Build (default): act. */
  mode?: Mode
  /** What the assistant may do without asking: Manual asks for every action with an effect,
   *  Safe keeps the free zone (the default), Yolo accepts automatically apart from the secret class. */
  permissionMode?: PermissionMode
  /** Kanban ticket this conversation works on, and its role (docs/design/kanban.md). */
  /** project: where the conversation works (the worktree of its ticket for a development). */
  /** effort: chosen for the session from the complexity of the ticket, instead of the one of the options. */
  ticket?: { id: number; role: ChatRole; feedback?: number; project?: string; effort?: 'auto' | Effort }
  mcpProject?: string
  mcpTextOnly?: boolean
  delegation?: { turn: string }
  requestedEffort?: 'auto' | Effort
  effortPolicy?: 'auto' | Effort
  options?: { effort?: 'auto' | Effort }
  /** Change or command waiting for the user. */
  approval?: Approval
  /** A sub-agent: the conversation that started it, and its task; the sub-agents started here. */
  parent?: string
  agent?: SubAgent
  /** Page only: the Orchestrator whose card started this conversation (sent with its first message). */
  adoptedBy?: string
  children?: string[]
  /** Consoles this conversation started (run_command, run_saved_command): the pod keeps their ids. */
  consoles?: string[]
  /** Time spent generating its own answers (ms); the bar adds the one of its children. */
  genMs?: number
  /** What its own answers cost, in dollars (0: a local model); the bar adds its children's. */
  cost?: number
  /** The sources of the web content in it (web_search, web_fetch): its actions ask the user. */
  tainted?: string[]
  /** Abandoned by the user after an error. */
  dismissed?: boolean
  /** First message prepared by the Orchestrator, for the message box. */
  draft?: string
}

export type ChatRole = 'briefing' | 'plan' | 'dev' | 'correction' | 'resolve'

export type Mode = 'build' | 'plan' | 'briefing' | 'orchestrator'

/** Permission mode of a conversation: what the assistant may do without asking. */
export type PermissionMode = 'manual' | 'safe' | 'yolo'

export interface QueuedMessage {
  id: string
  text: string
  parts: Part[]
  attachments?: Attachment[]
  display?: string
}

export interface ChatInfo {
  id: string
  title: string
  updated: number
  model?: string
  /** A sub-agent: its parent and its status. */
  parent?: string
  status?: AgentStatus
  tokens?: number
  cost?: number
  mode?: Mode
  ticket?: number
  /** Something waits for the user (questions, a plan, an approval) or for the parent. */
  waiting?: boolean
  /** Its last answer ended in an error. */
  failed?: boolean
  /** Time this conversation spent generating its answers (ms). */
  genMs?: number
  /** The files its write tools changed, absolute (the Explorer, docs/design/explorer.md). */
  files?: string[]
}

/** The provider of web_search and web_fetch (search "": the tools are off). */
export interface WebConfig {
  search?: '' | 'brave' | 'searxng'
  searxng?: string
  hasBraveKey?: boolean
}
export const [config, setConfig] = createStore<{ servers: ServerView[]; server: string; model: string; childServer?: string; childModel?: string; imageServer?: string; imageModel?: string; web?: WebConfig }>({ servers: [], server: '', model: '' })
export const [models, setModels] = createSignal<Model[]>([])
export const [modelsError, setModelsError] = createSignal('')
export const [modelsLoading, setModelsLoading] = createSignal(false)
export const [serverKind, setServerKind] = createSignal('')

export const [chat, setChat] = createStore<Chat>(emptyChat())
export const [chatList, setChatList] = createSignal<ChatInfo[]>([])

/** A console the conversation shown started, still running (assistant.shells). */
export interface Shell {
  id: string
  title?: string
  command?: string
  since?: number
}

export const [shells, setShells] = createSignal<Shell[]>([])

/**
 * Answer being streamed, with its counters: request start, first token, reasoning span,
 * tokens so far, speed told by the server, progress of the prompt reading (tokens read,
 * total, tokens found in the cache, reading speed).
 */
export const [live, setLive] = createStore({
  /** The conversation shown runs in the pod (state other than idle). */
  busy: false,
  state: 'idle' as 'idle' | 'running' | 'queued' | 'waiting_user' | 'compacting',
  /** Queued: conversations before this one for the model server. */
  ahead: 0,
  content: '',
  reasoning: '',
  tool: '',
  stream: '',
  compacting: false,
  startedAt: 0,
  firstAt: 0,
  thinkStart: 0,
  thinkEnd: 0,
  tokens: 0,
  speed: 0,
  promptDone: 0,
  promptTotal: 0,
  promptCache: 0,
  promptSpeed: 0,
})

/** Live speed in tokens per second (server value, else measured since the first token). */
export function liveSpeed(now = Date.now()): number {
  if (live.speed) return live.speed
  if (!live.firstAt || live.tokens < 2) return 0
  const s = (now - live.firstAt) / 1000
  return s > 0.2 ? live.tokens / s : 0
}

/** Action waiting for the user: a file change (diff) or a command (Plan mode). */
export interface Approval {
  id: string
  call: ToolCall
  /** tool: a tool of a plugin or of the kanban, its arguments in command. */
  kind: 'edit' | 'command' | 'tool'
  path?: string
  diff?: DiffLine[]
  created?: boolean
  command?: string
  tool?: string
  /** Asked because web content is in the conversation. */
  tainted?: boolean
}
export const [approval, setApproval] = createSignal<Approval | null>(null)

export const [prefs, setPrefs] = createStore({
  think: true,
  /** Reasoning effort: auto lets the assistant choose at each step; effortTool lets the model change it. */
  effort: 'auto' as 'auto' | Effort,
  effortTool: false,
  tools: true,
  /** Local speech recognition: Whisper model and language. */
  whisperModel: 'base',
  whisperLang: 'auto',
  /** Dictation typed in the box as the user speaks (else transcribed at the stop). */
  whisperLive: true,
  /** Send audio files as such to models that accept audio (else transcribed in the page). */
  audioToModel: false,
  /** Automatic compaction at compactAt % of the context, by the given model ('' = chat model). */
  autoCompact: true,
  compactAt: 75,
  compactServer: '',
  compactModel: '',
  /** History side bar open (when it is not always shown). */
  sidebarOpen: false,
  /** Board of the conversation: a column when the assistant is wide (with its share of the
   *  width), else shown instead of the conversation. */
  boardOpen: false,
  boardView: 'chat' as 'chat' | 'board',
  boardSplit: 0.5,
  /** What the column of the board shows: the pages, or the statistics. */
  sideView: 'board' as 'board' | 'stats',
  /** The view of a session of the Agents tool (its switch), and the share of the session when
   *  the board or the statistics are a column next to it. */
  agentsView: 'chat' as 'chat' | 'board' | 'stats',
  agentsSplit: 0.5,
  /** Model of the Plan mode ('' server: the model of the conversation). */
  planServer: '',
  planModel: '',
  /** Mode of a new conversation. */
  defaultMode: 'orchestrator' as Mode,
})
try {
  const p = JSON.parse(localStorage.getItem('webide.llm.prefs') ?? 'null')
  if (p) setPrefs(p)
} catch {
  /* private mode */
}
/** A message prepared for the message box (the draft of a conversation opened for the user). */
export const [incomingDraft, setIncomingDraft] = createSignal('')

export function savePrefs() {
  try {
    localStorage.setItem('webide.llm.prefs', JSON.stringify(prefs))
  } catch {
    /* ignore */
  }
}

export function newId() {
  return Date.now().toString(36) + Math.random().toString(36).slice(2, 8)
}

export function emptyChat(): Chat {
  const now = Date.now()
  return { id: newId(), title: '', created: now, updated: now, server: '', model: '', messages: [] }
}

export function currentModel(): Model | undefined {
  return models().find((m) => m.id === config.model)
}

/** Context size of the current model in tokens (0 when unknown). */
export function contextSize(): number {
  const server = config.servers.find((s) => s.id === config.server)
  if (serverKind() === 'ollama' && server?.context) return server.context
  return currentModel()?.context ?? 0
}

/** Rough token count of a message (images count for a fixed amount). */
export function estimateTokens(m: ChatMessage): number {
  let chars = 0
  let media = 0
  if (typeof m.content === 'string') chars += m.content.length
  else
    for (const p of m.content ?? []) {
      if (p.type === 'text') chars += p.text.length
      else media++
    }
  for (const c of m.tool_calls ?? []) chars += c.function.name.length + c.function.arguments.length
  return Math.ceil(chars / 3.5) + media * 800 + 8
}

/** Tokens the next request will use, from the last reported usage plus what came after. */
export function contextUsed(): number {
  const msgs = chat.messages
  let i = msgs.length - 1
  let extra = 0
  for (; i >= 0; i--) {
    const m = msgs[i]
    if (m.compacted) break
    // Usages reported before the last compaction counted the replaced messages.
    if (m.role === 'assistant' && m.usage && i >= (chat.resetAt ?? 0)) return m.usage.prompt + m.usage.completion + extra
    extra += estimateTokens(m)
  }
  return extra + 1500 // system prompt and tool definitions
}

let loaded = false
let loading: Promise<void> | null = null
/** Servers and models; later calls wait for the first load instead of skipping it. */
export function loadConfig(force = false): Promise<void> {
  if (loading && !force) return loading
  loaded = true
  loading = (async () => {
    const c = await request('llm.config')
    setConfig(reconcile(c))
    if (config.server) await loadModels()
  })()
  return loading
}

/** Configuration returned by the pod (servers saved or deleted from this window or another). */
export function applyConfig(c: any) {
  setConfig(reconcile(c))
}
on('llm.config', applyConfig)
on('pod.reconnected', () => {
  if (loaded) loadConfig(true).catch(() => {})
})

let modelsSeq = 0
export async function loadModels() {
  const seq = ++modelsSeq
  const asked = config.server
  if (!asked) {
    setModels([])
    return
  }
  setModelsLoading(true)
  setModelsError('')
  try {
    const r = await request<{ kind: string; models: Model[] }>('llm.models', { server: asked })
    if (seq !== modelsSeq) return
    setModels(r.models)
    setServerKind(r.kind)
    // A saved choice is never replaced, and neither is one made while the list was loading:
    // only a server with no chosen model picks one, and only among the models that write text
    // (#275). The server left, nothing is picked.
    if (config.model || config.server !== asked) return
    await select(asked, pickChatModel(r.models)?.id ?? '')
  } catch (e) {
    if (seq !== modelsSeq) return
    setModels([])
    setModelsError((e as Error).message)
  } finally {
    if (seq === modelsSeq) setModelsLoading(false)
  }
}

export async function select(server: string, model: string) {
  const changed = server !== config.server
  setConfig({ server, model })
  await request('llm.select', { server, model }).catch(() => {})
  if (changed) await loadModels()
}

// ---------- conversations ----------

let chatListSeq = 0
let chatListProject = ''
export async function refreshChats() {
  const project = home()?.id
  if (!project) return
  if (project !== chatListProject) {
    chatListProject = project
    setChatList([])
  }
  const seq = ++chatListSeq
  const list = await request<ChatInfo[]>('llm.chats.list').catch(() => undefined)
  // A refresh after an Assistant update can finish before the refresh at opening.
  if (seq === chatListSeq && home()?.id === project && list) setChatList(list)
}

// ---------- history of the conversations shown ----------

/** Conversations shown before (back) and after (forward) the one shown, for the mouse buttons. */
export const chatTrail = { back: [] as string[], forward: [] as string[] }

/** Remembers the conversation shown before another one; a new one never sent is not kept. */
export function leaveChat(next?: string) {
  if (!chat.messages.length || chat.id === next) return
  const b = chatTrail.back
  if (b[b.length - 1] !== chat.id) b.push(chat.id)
  if (b.length > 50) b.shift()
  chatTrail.forward.length = 0
}

/**
 * The conversation the desk shows (docs/design/desks.md, Conversation as a view): its id, null for
 * a new one, '' while the desk never showed one.
 */
export const deskChat = () => api.desk<{ chat: string | null }>({ chat: '' })

/** The window shows a new conversation (nothing in the pod until its first message). */
export function resetChat() {
  leaveChat()
  if (!detached() && deskChat().get().chat) deskChat().set((s) => (s.chat = null))
  setChat(reconcile(emptyChat()))
  setShells([])
  setApproval(null)
  request('assistant.watch', { id: chat.id }).catch(() => {})
}

export async function renameChat(id: string, title: string) {
  await request('llm.chats.rename', { id, title })
  if (chat.id === id) setChat('title', title)
  refreshChats()
}

export async function deleteChat(id: string) {
  await request('llm.chats.delete', { id })
  chatTrail.back = chatTrail.back.filter((x) => x !== id)
  chatTrail.forward = chatTrail.forward.filter((x) => x !== id)
  if (chat.id === id) resetChat()
  refreshChats()
}

