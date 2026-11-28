// State of the Agents tool: the ACP sessions of the worktrees of the window (plugins/ai/acp),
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
  /** Worktree the session runs in (set by the page). */
  project?: string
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

function upsert(info: AgentInfo, project?: string) {
  setSessions((l) => {
    const i = l.findIndex((s) => s.id === info.id)
    if (i < 0) return [...l, { ...info, project }]
    if (info.seq < l[i].seq) return l
    const next = [...l]
    next[i] = { ...info, project: l[i].project }
    return next
  })
}

/** Sessions of a worktree of the window (its project by default). */
function setList(list: AgentInfo[], pid = home()?.id) {
  setSessions((l) => [...l.filter((s) => s.project !== pid), ...list.map((s) => ({ ...s, project: pid }))])
  if (pid === home()?.id) {
    listed = true
    seed()
  }
}

export async function refreshAgents() {
  for (const pid of attachedIds()) await requestIn<AgentInfo[]>(pid, 'agents.list').then((l) => setList(l, pid), () => {})
  for (const id of Object.keys(threads)) void loadThread(id)
}

/** Follows the worktrees attached to the window: their sessions join the list (once, at the activation). */
export function watchAgents() {
  // Another desk shown: its sessions of before, if any (desk 1).
  createRoot(() => createEffect(on(() => api.desks.current(), () => listed && seed(), { defer: true })))
  createRoot(() =>
    createEffect(
      on(
        () => attachedIds(),
        (ids, prev) => {
          for (const pid of ids) if (!prev?.includes(pid)) requestIn<AgentInfo[]>(pid, 'agents.list').then((l) => setList(l, pid), () => {})
          for (const pid of prev ?? []) if (!ids.includes(pid)) setList([], pid)
        },
      ),
    ),
  )
}

export async function loadThread(id: string) {
  const r = await requestIn<{ info: AgentInfo; entries: Entry[] }>(projectOf(id), 'agents.get', { id })
  upsert(r.info)
  setThreads(id, reconcile({ seq: r.info.seq, entries: r.entries ?? [] }))
}

onPod('agents.created', (info: AgentInfo, from) => upsert(info, from ?? home()?.id))
onPod('agents.changed', (info: AgentInfo, from) => upsert(info, from ?? home()?.id))
onPod('agents.closed', (e: { id: string }) => {
  setSessions((l) => l.filter((s) => s.id !== e.id))
  setThreads(produce((t) => delete t[e.id]))
  if (deskOf().get().open.includes(e.id)) hideAgent(e.id)
})
// An event older than the thread loaded is already in it.
onPod('agents.entry', (e: { id: string; seq: number; index: number; entry: Entry }) => {
  const th = threads[e.id]
  if (!th || e.seq <= th.seq) return
  setThreads(e.id, produce((t) => {
    t.seq = e.seq
    t.entries[e.index] = e.entry
  }))
})
onPod('agents.append', (e: { id: string; seq: number; index: number; text: string }) => {
  const th = threads[e.id]
  if (!th || e.seq <= th.seq || !th.entries[e.index]) return
  setThreads(e.id, produce((t) => {
    t.seq = e.seq
    t.entries[e.index].text = (t.entries[e.index].text ?? '') + e.text
  }))
})

// Follow mode: an edit done opens its file, once per tool call, in the windows showing the session.
const followed = new Set<string>()
onPod('agents.entry', (e: { id: string; entry: Entry }) => {
  const x = e.entry
  if (x.kind !== 'tool' || x.status !== 'completed' || !sessions().find((s) => s.id === e.id)?.follow) return
  const paths = x.locations?.length ? x.locations : (x.content ?? []).filter((c) => c.type === 'diff' && c.path).map((c) => c.path!)
  if (!paths.length || (x.toolKind !== 'edit' && !x.content?.some((c) => c.type === 'diff'))) return
  const key = `${e.id}:${x.toolId}`
  if (followed.has(key) || document.visibilityState === 'hidden') return
  followed.add(key)
  void openFile(paths[0]).catch(() => {})
})

// ---------- actions ----------

const call = <T = unknown>(id: string, method: string, params: Record<string, unknown> = {}) => requestIn<T>(projectOf(id), method, { id, ...params })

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
export const restartAgent = (id: string) => call(id, 'agents.restart')
export const closeAgent = (id: string) => call(id, 'agents.close')

export async function createAgent(agent: string, project = home()?.id) {
  const info = await requestIn<AgentInfo>(project, 'agents.create', { agent })
  upsert(info, project)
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
