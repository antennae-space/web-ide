// The assistant runs in the pod (docs/design/architecture.md): this module shows the conversation it
// runs and sends what the user does. The pod announces every change of a conversation
// (assistant.update) and streams the answer being written (llm.delta, followed with llm.attach);
// a conversation goes on when the window closes, and any window can follow or stop it.
import { produce, reconcile } from 'solid-js/store'
import { createEffect, createRoot, createSignal, on as track } from 'solid-js'
import { approval, chat, chatTrail, config, deskChat, emptyChat, leaveChat, resetChat, live, loadModels, newId, prefs, refreshChats, setApproval, setChat, setIncomingDraft, setLive, setShells, type Chat, type ChatMessage, type Mode, type Part, type PermissionMode, type Shell } from './state'
import { activeFile, answerStrings, detached, home, on, pluginAssistantOptions, relPath, request, t, toast } from '../plugin'
import type { AnswerEntry } from '../plugin'

interface DeltaEvent {
  stream: string
  /** First event of llm.attach: everything written so far. */
  snapshot?: boolean
  startedAt?: number
  content?: string
  reasoning?: string
  tool?: string
  tokens?: number
  speed?: number
  promptDone?: number
  promptTotal?: number
  promptCache?: number
  promptSpeed?: number
}

on('llm.delta', (d: DeltaEvent) => {
  if (d.stream !== live.stream) return
  const now = Date.now()
  if (d.snapshot) {
    setLive({
      content: d.content ?? '',
      reasoning: d.reasoning ?? '',
      tool: d.tool ?? '',
      tokens: d.tokens ?? 0,
      speed: d.speed ?? 0,
      promptDone: d.promptDone ?? 0,
      promptTotal: d.promptTotal ?? 0,
      promptCache: d.promptCache ?? 0,
      promptSpeed: d.promptSpeed ?? 0,
      startedAt: d.startedAt || now,
      firstAt: d.content || d.reasoning || d.tool ? d.startedAt || now : 0,
      thinkStart: d.reasoning ? d.startedAt || now : 0,
      thinkEnd: d.reasoning && (d.content || d.tool) ? now : 0,
    })
    return
  }
  setLive(
    produce((l) => {
      if (d.reasoning) {
        if (!l.thinkStart) l.thinkStart = now
        l.reasoning += d.reasoning
      }
      if (d.content || d.tool) {
        if (l.thinkStart && !l.thinkEnd) l.thinkEnd = now
        if (d.content) l.content += d.content
        if (d.tool) l.tool = d.tool
      }
      if (!l.firstAt && (d.content || d.reasoning || d.tool)) l.firstAt = now
      if (d.tokens) l.tokens = d.tokens
      if (d.speed) l.speed = d.speed
      if (d.promptTotal) {
        l.promptDone = d.promptDone ?? 0
        l.promptTotal = d.promptTotal
        l.promptCache = d.promptCache ?? 0
      }
      if (d.promptSpeed) l.promptSpeed = d.promptSpeed
    }),
  )
})

const resetLive = { content: '', reasoning: '', tool: '', startedAt: 0, firstAt: 0, thinkStart: 0, thinkEnd: 0, tokens: 0, speed: 0, promptDone: 0, promptTotal: 0, promptCache: 0, promptSpeed: 0 }

/** State of a conversation in the pod. */
export type RunState = 'idle' | 'running' | 'queued' | 'waiting_user' | 'compacting'

/** States of the conversations running in the pod (the side bar shows them). */
export const [runStates, setRunStates] = createSignal<Record<string, RunState>>({})

interface Update {
  id: string
  state: RunState
  ahead?: number
  stream?: string
  title: string
  mode?: Mode
  permissionMode?: PermissionMode
  ticket?: Chat['ticket']
  requestedEffort?: Chat['requestedEffort']
  effortPolicy?: Chat['effortPolicy']
  harness?: Chat['harness']
  delegationTurn?: string
  queue: Chat['queue']
  approval?: Chat['approval']
  resetAt?: number
  nested?: Chat['nested']
  server: string
  model: string
  parent?: string
  agent?: Chat['agent']
  children?: string[]
  dismissed?: boolean
  genMs?: number
  cost?: number
  tainted?: string[]
  from: number
  count: number
  messages?: ChatMessage[]
}

let attached: AbortController | null = null

/** Follows the answer being written (its stream in the pod). */
function attach(stream: string | undefined) {
  if ((stream ?? '') === live.stream) return
  attached?.abort()
  attached = null
  setLive({ ...resetLive, stream: stream ?? '', startedAt: stream ? Date.now() : 0 })
  if (!stream) return
  attached = new AbortController()
  request('llm.attach', { stream, watch: true }, attached.signal).catch(() => {})
}

function applyState(state: RunState, ahead = 0) {
  setLive({ busy: state !== 'idle', state, ahead, compacting: state === 'compacting' })
}

on('assistant.update', (u: Update) => {
  // The first update this window sees can be idle, for example after a reconnect.
  listSoon()
  setRunStates((s) => {
    const next = { ...s }
    if (u.state === 'idle') delete next[u.id]
    else next[u.id] = u.state
    return next
  })
  if (u.id !== chat.id) return
  setChat(
    produce((c) => {
      if (u.from >= 0) c.messages.splice(u.from, c.messages.length - u.from, ...(u.messages ?? []))
      if (c.messages.length > u.count) c.messages.length = u.count
      c.title = u.title
      c.mode = u.mode
      c.permissionMode = u.permissionMode
      c.ticket = u.ticket
      c.requestedEffort = u.requestedEffort
      c.effortPolicy = u.effortPolicy
      c.harness = u.harness
      c.delegation = u.delegationTurn ? { turn: u.delegationTurn } : undefined
      c.queue = u.queue ?? []
      c.resetAt = u.resetAt
      c.nested = u.nested
      c.server = u.server
      c.model = u.model
      c.approval = u.approval
      c.parent = u.parent
      c.agent = u.agent
      c.children = u.children
      c.dismissed = u.dismissed
      if (u.genMs) c.genMs = u.genMs
      if (u.cost) c.cost = u.cost
      c.tainted = u.tainted
    }),
  )
  setApproval(u.approval ?? null)
  // A run that ends: its model may have been loaded meanwhile, with its real context.
  if (live.busy && u.state === 'idle') loadModels().catch(() => {})
  applyState(u.state, u.ahead)
  attach(u.state === 'idle' ? undefined : u.stream)
  rememberActive()
})

/** The consoles this conversation started that still run (the shells of its bar). */
export async function loadShells(id: string) {
  try {
    const r = await request<{ shells: Shell[] }>('assistant.shells', { id })
    if (id === chat.id) setShells(r.shells ?? [])
  } catch {
    setShells([])
  }
}

on('assistant.shells', (e: { id: string; shells: Shell[] }) => {
  if (e.id === chat.id) setShells(e.shells ?? [])
})

// The list of the conversations follows their titles and dates (at most once a second).
let listTimer: ReturnType<typeof setTimeout> | undefined
function listSoon() {
  if (listTimer) return
  listTimer = setTimeout(() => {
    listTimer = undefined
    refreshChats()
  }, 1000)
}

/**
 * A conversation waits for the user (a change or a command to confirm): a toast with a way
 * to open it when this window shows another one, and a notification of the system when the
 * page is hidden (if allowed).
 */
on('assistant.attention', (e: { id: string; title: string; kind: string; sub?: boolean }) => {
  const text = e.sub
    ? e.kind === 'command'
      ? t('Sub-agent “{title}” asks to run a command', { title: e.title })
      : t('Sub-agent “{title}” asks to change a file', { title: e.title })
    : e.kind === 'command'
      ? t('“{title}” asks to run a command', { title: e.title })
      : t('“{title}” asks to change a file', { title: e.title })
  if (e.id !== chat.id) toast(text, 'warn', { label: t('Open'), run: () => void openChat(e.id) }, 10000)
  if (document.hidden && 'Notification' in window && Notification.permission === 'granted') new Notification('Web IDE', { body: text, tag: e.id })
})

/** The Orchestrator moved the user into another conversation: the windows showing it follow. */
on('assistant.open', (e: { chat: string; from: string }) => {
  if (e.from === chat.id) openChat(e.chat).catch(() => {})
})

on('assistant.error', (e: { id: string; error: string }) => {
  if (e.id === chat.id) console.warn('agent', e.error)
})

on('pod.reconnected', () => {
  if (chat.messages.length) openChat(chat.id).catch(() => {})
  loadStates()
})

/** The conversations running in the pod for this project. */
export async function loadStates() {
  try {
    setRunStates(await request<Record<string, RunState>>('assistant.states'))
  } catch {
    /* no project */
  }
}

// ---------- the conversation shown ----------

// Where the conversation shown was kept before the desks had it (read once, then removed).
const activeKey = () => `webide.llm.active.${home()?.id ?? ''}`

/** The desk keeps the conversation shown, once it has a message (not from a detached window: a view of its own). */
function rememberActive() {
  if (!detached() && chat.messages.length && deskChat().get().chat !== chat.id) deskChat().set((s) => (s.chat = chat.id))
}

let pendingChatOpen: object | undefined

/** Shows a conversation: its messages and its state, then follows it. */
export async function openChat(id: string, record = true) {
  const pending = {}
  pendingChatOpen = pending
  const r = await request<{ chat: Chat; state: RunState; ahead: number }>('assistant.open', { id }).catch((error) => {
    if (pendingChatOpen === pending) pendingChatOpen = undefined
    throw error
  })
  if (pendingChatOpen !== pending) return
  pendingChatOpen = undefined
  if (record) leaveChat(id)
  setChat(reconcile({ ...r.chat, queue: r.chat.queue ?? [] }))
  setApproval(r.chat.approval ?? null)
  // A first message prepared for the user goes to the message box, once.
  if (r.chat.draft) {
    setIncomingDraft(r.chat.draft)
    request('assistant.draft', { id }).catch(() => {})
  }
  applyState(r.state, r.ahead)
  attach(r.state === 'idle' ? undefined : r.chat.running?.stream)
  rememberActive()
  loadShells(id)
}

/** Shows the conversation shown before (-1) or after (1); one deleted since is skipped. */
export async function navigateChats(dir: -1 | 1) {
  const from = dir < 0 ? 'back' : 'forward'
  const to = dir < 0 ? 'forward' : 'back'
  const cur = chat.messages.length ? chat.id : null
  for (let id = chatTrail[from].pop(); id; id = chatTrail[from].pop()) {
    if (id === cur) continue
    try {
      await openChat(id, false)
    } catch {
      continue
    }
    if (cur) chatTrail[to].push(cur)
    return
  }
}

let chatProject = ''

/**
 * Shows the conversation of the desk: the one it showed last, or a new one. Called when the panel
 * opens; then follows the desk (another desk shown, another window on the same desk). A detached
 * window starts on it and then goes its own way.
 */
export async function restoreActive() {
  const pid = home()?.id ?? ''
  if (!pid || pid === chatProject) return
  const changed = chatProject !== ''
  const first = !changed
  chatProject = pid
  if (changed) {
    setChat(reconcile(emptyChat()))
    setShells([])
    chatTrail.back = []
    chatTrail.forward = []
  }
  loadStates()
  if (first && !detached()) createRoot(() => createEffect(track(() => deskChat().get().chat, () => void showDeskChat(), { defer: true })))
  if (!pendingChatOpen) await showDeskChat()
}

async function showDeskChat() {
  let id = deskChat().get().chat
  if (id === '') {
    // A desk that never showed one: the conversation of before the desks, once.
    try {
      id = localStorage.getItem(activeKey())
      localStorage.removeItem(activeKey())
    } catch {
      /* private mode */
    }
    if (id && !detached()) deskChat().set((s) => (s.chat = id))
  }
  if (id && id !== chat.id) await openChat(id).catch(() => {})
  else if (!id && chat.messages.length) resetChat()
}

// ---------- what the user does ----------

/** Mode of the conversation shown: a new one starts in the default mode of the settings. */
export function currentMode(): Mode {
  return chat.mode ?? (chat.messages.length ? 'build' : prefs.defaultMode)
}

const modeCycle: Mode[] = ['orchestrator', 'briefing', 'plan', 'build']

/** Mode after the current one (Shift+Tab). */
export const nextMode = (): Mode => modeCycle[(modeCycle.indexOf(currentMode()) + 1) % modeCycle.length]

export function setMode(mode: Mode) {
  if (currentMode() === mode) return
  setChat('mode', mode)
  if (chat.messages.length) request('assistant.set', { id: chat.id, mode }).catch(() => {})
}

/** Permission mode of the conversation: what the assistant may do without asking (Safe by default). */
export function currentPermissionMode(): PermissionMode {
  return chat.permissionMode ?? 'safe'
}

const permissionCycle: PermissionMode[] = ['manual', 'safe', 'yolo']

/** Permission mode after the current one (a click on the pill). */
export const nextPermissionMode = (): PermissionMode => permissionCycle[(permissionCycle.indexOf(currentPermissionMode()) + 1) % permissionCycle.length]

export function setPermissionMode(mode: PermissionMode) {
  if (currentPermissionMode() === mode) return
  setChat('permissionMode', mode)
  if (chat.messages.length) request('assistant.set', { id: chat.id, permissionMode: mode }).catch(() => {})
}

/** Options of the user sent with each message: they change how the assistant runs. */
export function assistantOptions() {
  const file = activeFile()
  return {
    think: prefs.think,
    effort: chat.requestedEffort ?? chat.ticket?.effort ?? prefs.effort,
    effortTool: prefs.effortTool,
    tools: prefs.tools,
    autoCompact: prefs.autoCompact,
    compactAt: prefs.compactAt,
    compactServer: prefs.compactServer,
    compactModel: prefs.compactModel,
    planServer: prefs.planServer,
    planModel: prefs.planModel,
    activeFile: file ? relPath(file) : undefined,
    plugins: pluginAssistantOptions(),
  }
}

/** The options changed in the settings: a running conversation uses them from its next step. */
export function syncOptions() {
  if (live.busy) request('assistant.set', { id: chat.id, options: assistantOptions() }).catch(() => {})
}

export function isBusy() {
  return live.busy
}

/**
 * Sends a message of the user (queued by the pod while the conversation runs). display: what
 * the bubble shows when it differs from the text sent (commands); from: the conversation
 * restarts from this message (an edited message).
 */
export async function send(text: string, parts: Part[], attachments: ChatMessage['attachments'], display?: string, from?: number) {
  if (!config.server || !config.model) throw new Error(t('Choose a server and a model'))
  await request('assistant.send', {
    id: chat.id,
    text,
    parts,
    attachments: attachments?.length ? attachments : undefined,
    display,
    server: config.server,
    model: config.model,
    mode: currentMode(),
    permissionMode: currentPermissionMode(),
    harness: chat.harness || undefined,
    options: assistantOptions(),
    ticket: chat.ticket,
    adoptedBy: chat.adoptedBy,
    title: chat.title,
    from,
  })
}

/** Same as send: the pod queues the message when the conversation runs. */
export const enqueue = send

export function unqueue(id: string) {
  request('assistant.unqueue', { id: chat.id, queued: id }).catch(() => {})
}

/** The user answers the questions of a tool message: the assistant goes on with them. */
export async function answerQuestions(index: number, answers: (AnswerEntry | null)[][], notes: string[] = [], path?: number[], offPath?: number) {
  await request('assistant.answer', { id: chat.id, index, answers: answerStrings(answers), notes, path, offPath })
}

/** The user accepts the plan of a tool message: Build mode, then its execution. */
export async function executePlan(index: number) {
  await request('assistant.plan', { id: chat.id, index, state: 'accepted' })
  await send(t('The plan is accepted: carry it out now, step by step.'), [], [], t('Execute the plan'))
}

export function dismissPlan(index: number) {
  request('assistant.plan', { id: chat.id, index, state: 'dismissed' }).catch(() => {})
}

/** The answer of the user to a change or a command waiting for them. */
export function answerApproval(allow: boolean) {
  const a = approval()
  if (!a) return
  request('assistant.approve', { id: chat.id, approval: a.id, allow }).catch(() => {})
}

/** Index of the last message written by the user (not a summary), -1 when none. */
function lastUserIndex(): number {
  let i = chat.messages.length - 1
  while (i >= 0 && (chat.messages[i].role !== 'user' || chat.messages[i].kind === 'summary')) i--
  return i
}

/** Steps (answers with tool calls) done since the last user message: a resume keeps them. */
export function stepsSinceUser(): number {
  return chat.messages.slice(lastUserIndex() + 1).filter((m) => m.role === 'assistant' && m.tool_calls?.length).length
}

/** The model chosen differs from the one of the conversation: offered to go on with it. */
export function otherModel(): boolean {
  return !!config.server && !!config.model && !!chat.model && (config.server !== chat.server || config.model !== chat.model)
}

/** The model chosen, sent when the conversation goes on with it. */
const chosen = (switchModel: boolean) => (switchModel ? { server: config.server, model: config.model } : {})

/** Goes on from the last completed step (after an error or a stop), with the model chosen when switchModel. */
export async function resume(switchModel = false) {
  if (live.busy) return
  await request('assistant.resume', { id: chat.id, turn: chat.delegation?.turn, ...chosen(switchModel) })
}

/** Asks again from the last user message (after an error or a stop), with the model chosen when switchModel. */
export async function retry(switchModel = false) {
  if (live.busy) return
  await request('assistant.retry', { id: chat.id, turn: chat.delegation?.turn, ...chosen(switchModel) })
}

/** Abandons a conversation that failed: it is no longer shown as failed (a sub-agent is stopped). */
export async function dismiss(id = chat.id) {
  await request('assistant.dismiss', { id })
  listSoon()
}

export function stop() {
  request('assistant.stop', { id: chat.id }).catch(() => {})
}

/** Manual compaction from the panel or /compact (with optional instructions). */
export async function compactNow(instructions = '') {
  if (live.busy) return
  await request('assistant.compact', { id: chat.id, instructions, options: assistantOptions() })
}

export { newId }
