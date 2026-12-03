// State of the Agents tool: the ACP sessions of the project and its worktrees (plugins/ai/acp),
// their threads loaded when a tab is shown and kept up to date by the events of the pod.
import { createEffect, createRoot, createSignal, on } from 'solid-js'
import { createStore, produce, reconcile } from 'solid-js/store'
import type { DiffLine } from '../llm/state'
import type { Totals } from './stats'
import { api, attachedIds, home, lineHunks, onPod, openFile, requestIn, t } from '../plugin'
import type { FormSchema } from '../plugin'

export interface ConfigOption {
  id: string
  name: string
  category?: string
  type: string
  currentValue: string
  options?: { value: string; name: string; description?: string }[] | { group: string; name: string; options: { value: string; name: string }[] }[]
}

export interface AgentInfo {
  id: string
  agent: string
  name: string
  title: string
  cwd: string
  state: 'starting' | 'ready' | 'busy' | 'asking' | 'error'
  requestedEffort?: string
  effectiveEffort?: string
  error?: string
  crashed?: boolean
  config?: ConfigOption[]
  usage?: { used: number; size: number }
  /** The prompts waiting for the end of the turn, and what a prompt may hold. */
  queue?: { text: string; attachments?: number }[]
  caps?: { image: boolean; embeddedContext: boolean }
  /** The slash commands the agent announces. */
  commands?: { name: string; description: string; input?: { hint?: string } }[]
  /** Work time and cost of its turns (agents/stats.tsx). */
  stats?: Totals
  /** It runs on a plan (Claude's), not an API key. */
  subscription?: boolean
  /** The files its completed edits changed, absolute (the Explorer, docs/design/explorer.md). */
  files?: string[]
  started: number
  /** Ticket the session develops (kanban), 0 or absent for none. */
  ticket?: number
  /** Its questions open by themselves (or not), overriding the setting; absent: the setting. */
  autoOpen?: boolean
  /** Follow mode: the file of each edit of the agent opens in the editor. */
  follow?: boolean
  seq: number
  /** Registered project that owns the session. */
  project: string
  worktree?: { title: string; ticket?: number }
}

/** The state of a session, in the words of the tool (tabs, panel, menus). */
export const stateLabel = (s: AgentInfo['state']) =>
  ({ starting: t('agent|Starting'), ready: t('agent|Ready'), busy: t('agent|Working'), asking: t('Waiting for you'), error: t('Stopped') })[s]

export interface ToolContent {
  type: 'content' | 'diff' | 'terminal'
  text?: string
  path?: string
  oldText?: string | null
  newText?: string
}

export interface Entry {
  kind: 'user' | 'agent' | 'thought' | 'tool' | 'plan' | 'permission' | 'question' | 'notice' | 'error'
  text?: string
  /** Images (a file of the session) and files of a user prompt. */
  attachments?: { name: string; kind: 'image' | 'text'; file?: string; mime?: string }[]
  time: number
  toolId?: string
  title?: string
  toolKind?: string
  status?: string
  content?: ToolContent[]
  locations?: string[]
  plan?: { content: string; priority?: string; status?: string }[]
  options?: { optionId: string; name: string; kind: string }[]
  outcome?: string
  /** A question (a form): its fields, and the answer sent. */
  schema?: FormSchema
  answer?: Record<string, unknown>
}

export interface CatalogAgent {
  id: string
  name: string
  package?: string
  hint?: string
  installed: boolean
  missing?: string
}

const [sessions, setSessions] = createSignal<AgentInfo[]>([])
export { sessions }
// The sessions stay in the pod, with the project; each desk shows the ones it opened, as tabs
// (docs/design/desks.md, Conversation as a view): a tab closed hides the session, Stop ends it.
interface AgentsDesk extends Record<string, unknown> {
  open: string[]
  active: string | null
  /** The sessions of before were given to desk 1 once. */
  seeded: boolean
}
const deskOf = () => api.desk<AgentsDesk>({ open: [], active: null, seeded: false })

/** The session shown on the desk. */
export const active = () => deskOf().get().active

/** Shows a session on the desk, opening its tab there. */
export function setActive(id: string | null) {
  deskOf().set((s) => {
    s.active = id
    if (id && !s.open.includes(id)) s.open.push(id)
  })
}

/** Closes the tab of a session on the desk: it goes on running, listed in Other sessions. */
export function hideAgent(id: string) {
  deskOf().set((s) => {
    s.open = s.open.filter((x) => x !== id)
    if (s.active === id) s.active = s.open.find((x) => sessions().some((y) => y.id === x)) ?? null
  })
}

/** The sessions open on the desk, in the order of their tabs; the others of the project. */
export const shown = () => deskOf().get().open.flatMap((id) => sessions().filter((s) => s.id === id))
export const others = () => sessions().filter((s) => !deskOf().get().open.includes(s.id))

// The sessions running before the desks had them open on desk 1 (once the sessions are listed).
let listed = false
function seed() {
  if (deskOf().get().seeded) return
  const all = api.desks.current() === 1 ? sessions().map((s) => s.id) : []
  deskOf().set((s) => {
    s.seeded = true
    for (const id of all) if (!s.open.includes(id)) s.open.push(id)
  })
}

/** Threads of the sessions loaded, by id. */
const [threads, setThreads] = createStore<Record<string, { seq: number; entries: Entry[] }>>({})
export { threads }

export const projectOf = (id: string) => sessions().find((s) => s.id === id)?.project

const sessionOrder = (a: AgentInfo, b: AgentInfo) => a.started - b.started || a.id.localeCompare(b.id)
let snapshotChanges: Map<string, AgentInfo | null> | undefined

function upsert(info: AgentInfo) {
  setSessions((l) => {
    const i = l.findIndex((s) => s.id === info.id)
    if (i >= 0 && (info.project !== l[i].project || info.seq < l[i].seq)) return l
    snapshotChanges?.set(info.id, info)
    if (i < 0) return [...l, info].sort(sessionOrder)
    const next = [...l]
    next[i] = info
    return next
  })
}

export async function refreshAgents() {
  const p = home()
  if (!p) return
  const changes = (snapshotChanges = new Map())
  try {
    // Worktree windows keep the scope of their attachments. A main project window has
    // one snapshot, which already includes its attached as well as unattached worktrees.
    const list = p.parent
      ? (await Promise.all(attachedIds().map((id) => requestIn<AgentInfo[]>(id, 'agents.list')))).flat()
      : await requestIn<AgentInfo[]>(p.id, 'agents.family')
    if (snapshotChanges !== changes || home()?.id !== p.id) return
    const byId = new Map<string, AgentInfo>()
    for (const info of list) if (!byId.has(info.id)) byId.set(info.id, info)
    for (const [id, info] of changes) {
      const saved = byId.get(id)
      if (!info) byId.delete(id)
      else if (!saved || (saved.project === info.project && saved.seq <= info.seq)) byId.set(id, info)
    }
    setSessions([...byId.values()].sort(sessionOrder))
    listed = true
    seed()
    for (const id of Object.keys(threads)) {
      if (byId.has(id)) void loadThread(id).catch(() => {})
      else setThreads(produce((t) => delete t[id]))
    }
  } catch {
    // The next open or reconnect refreshes the snapshot.
  } finally {
    if (snapshotChanges === changes) snapshotChanges = undefined
  }
}

/** Keep the session list in sync with the window's project and worktrees. */
export function watchAgents() {
  // Another desk shown: its sessions of before, if any (desk 1).
  createRoot(() => createEffect(on(() => api.desks.current(), () => listed && seed(), { defer: true })))
  createRoot(() =>
    createEffect(on(() => home()?.id, () => {
      listed = false
      snapshotChanges = undefined
      setSessions([])
      setThreads(reconcile({}))
      loadingThreads.clear()
    }, { defer: true })),
  )
  createRoot(() =>
    createEffect(on(() => home()?.parent && attachedIds(), (ids) => {
      if (ids) void refreshAgents()
    }, { defer: true })),
  )
}

// A snapshot can cross a push on the wire. Replay entries received during the load.
type ThreadEvent = { id: string; seq: number; index: number } & ({ entry: Entry } | { text: string })
const loadingThreads = new Map<string, ThreadEvent[]>()

export async function loadThread(id: string) {
  const owner = sessions().find((s) => s.id === id)
  if (!owner) return
  const received: ThreadEvent[] = []
  loadingThreads.set(id, received)
  try {
    const r = await call<{ info: AgentInfo; entries: Entry[] }>(id, 'agents.get')
    if (loadingThreads.get(id) !== received || projectOf(id) !== owner.project) return
    upsert({ ...r.info, project: owner.project, worktree: owner.worktree })
    setThreads(id, reconcile({ seq: r.info.seq, entries: r.entries ?? [] }))
    for (const event of received) applyThreadEvent(event)
  } finally {
    if (loadingThreads.get(id) === received) loadingThreads.delete(id)
  }
}

onPod('projects.changed', () => {
  if (home() && !home()?.parent) void refreshAgents()
})
onPod<AgentInfo>('agents.created', upsert)
onPod<AgentInfo>('agents.changed', upsert)
onPod('agents.closed', (e: { id: string }, from) => {
  const owner = projectOf(e.id)
  if (owner && owner !== from) return
  snapshotChanges?.set(e.id, null)
  setSessions((l) => l.filter((s) => s.id !== e.id))
  loadingThreads.delete(e.id)
  setThreads(produce((t) => delete t[e.id]))
  if (home() && deskOf().get().open.includes(e.id)) hideAgent(e.id)
})

function applyThreadEvent(e: ThreadEvent) {
  const th = threads[e.id]
  if (!th || e.seq <= th.seq) return
  setThreads(e.id, produce((t) => {
    if ('entry' in e) t.entries[e.index] = e.entry
    else if (t.entries[e.index]) t.entries[e.index].text = (t.entries[e.index].text ?? '') + e.text
    else return
    t.seq = e.seq
  }))
}
function receiveThreadEvent(e: ThreadEvent, from?: string) {
  if (projectOf(e.id) !== from) return
  loadingThreads.get(e.id)?.push(e)
  applyThreadEvent(e)
}
onPod('agents.entry', receiveThreadEvent)
onPod('agents.append', receiveThreadEvent)

// Follow mode: an edit done opens its file, once per tool call, in the windows showing the session.
const followed = new Set<string>()
onPod('agents.entry', (e: { id: string; entry: Entry }, from) => {
  const x = e.entry
  if (x.kind !== 'tool' || x.status !== 'completed' || !sessions().find((s) => s.id === e.id && s.project === from)?.follow) return
  const paths = x.locations?.length ? x.locations : (x.content ?? []).filter((c) => c.type === 'diff' && c.path).map((c) => c.path!)
  if (!paths.length || (x.toolKind !== 'edit' && !x.content?.some((c) => c.type === 'diff'))) return
  const key = `${e.id}:${x.toolId}`
  if (followed.has(key) || document.visibilityState === 'hidden') return
  followed.add(key)
  void openFile(paths[0]).catch(() => {})
})

// ---------- actions ----------

const call = <T = unknown>(id: string, method: string, params: Record<string, unknown> = {}) => {
  const owner = projectOf(id)
  if (!owner) return Promise.reject(new Error(t('agent session not found')))
  const p = home()
  return p?.parent
    ? requestIn<T>(owner, method, { id, ...params })
    : requestIn<T>(p?.id, method, { id, project: owner, ...params })
}

/** A piece of a prompt besides its text: an image (base64) or the text of a file. */
export interface AgentPart {
  kind: 'image' | 'text'
  name: string
  mime?: string
  data?: string
  text?: string
}

export const promptAgent = (id: string, text: string, parts: AgentPart[] = []) => call(id, 'agents.prompt', { text, parts })
export const unqueueAgent = (id: string, index: number) => call<{ text: string }>(id, 'agents.unqueue', { index })
export const agentImage = (id: string, file: string) => call<string>(id, 'agents.image', { file })
export const cancelAgent = (id: string) => call(id, 'agents.cancel')
export const answerAgent = (id: string, index: number, option: string) => call(id, 'agents.answer', { index, option })
export const configAgent = (id: string, config: string, value: string) => call(id, 'agents.config', { config, value })
export const followAgent = (id: string, value: boolean) => call(id, 'agents.follow', { value })
export const autoOpenAgent = (id: string, value: boolean | null) => call(id, 'agents.autoOpen', { value })
export const restartAgent = (id: string) => call(id, 'agents.restart')
export const closeAgent = (id: string) => call(id, 'agents.close')

export async function createAgent(agent: string, project = home()?.id) {
  const info = await requestIn<AgentInfo>(project, 'agents.create', { agent })
  upsert(info)
  setActive(info.id)
  return info
}

export const catalog = (project = home()?.id) => requestIn<{ agents: CatalogAgent[]; local: boolean }>(project, 'agents.catalog')
export const installAgent = (agent: string) => requestIn<CatalogAgent[]>(home()?.id, 'agents.install', { agent })

// ---------- diffs ----------

/** Lines of a diff with 2 lines of context, gaps between the hunks. */
export function diffLines(oldText: string | null | undefined, newText: string): DiffLine[] {
  const a = oldText ? oldText.split('\n') : []
  const b = newText.split('\n')
  const hunks = lineHunks(a, b) ?? [{ a: [0, a.length], b: [0, b.length] }]
  const out: DiffLine[] = []
  let shown = 0 // lines of a already out
  const ctx = 2
  for (const h of hunks) {
    const from = Math.max(shown, h.a[0] - ctx)
    if (from > shown) out.push({ t: '…', text: 'line {n}', n: from + 1 })
    for (let i = from; i < h.a[0]; i++) out.push({ t: ' ', text: a[i] })
    for (let i = 0; i < h.a[1]; i++) out.push({ t: '-', text: a[h.a[0] + i] })
    for (let i = 0; i < h.b[1]; i++) out.push({ t: '+', text: b[h.b[0] + i] })
    shown = h.a[0] + h.a[1]
    const to = Math.min(a.length, shown + ctx)
    for (let i = shown; i < to; i++) out.push({ t: ' ', text: a[i] })
    shown = to
  }
  return out
}
