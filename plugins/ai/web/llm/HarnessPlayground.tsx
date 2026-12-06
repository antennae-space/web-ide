import { createMemo, createSignal, For, onMount, Show } from 'solid-js'
import { request, t } from '../plugin'
import { assistantOptions, currentMode } from './assistant'
import { chat, config, live, setChat } from './state'

interface ToolDefinition {
  function: { name: string; description?: string; parameters: unknown }
}

interface Tool {
  id: string
  name: string
  definition: ToolDefinition
  selectable: boolean
}

interface Profile {
  version: 1
  enabledTools: string[]
  overrides?: Record<string, { description: string }>
}

interface Inspection {
  server: string
  model: string
  tools: Tool[]
}

interface Settings {
  ids: string[]
  profiles: Record<string, Profile>
  modelProfile: string
}

function profileLabel(id: string) {
  switch (id) {
    case 'legacy': return t('Legacy')
    case 'pi': return 'Pi'
    case 'opencode': return 'OpenCode'
    case 'hermes': return 'Hermes'
    case 'deepseek': return 'DeepSeek'
    case 'shell-only': return t('Shell only')
    case 'local': return t('Local')
    case 'custom': return t('Custom')
    default: return id
  }
}

const serialize = (p: unknown) => JSON.stringify(p, null, 2)

export function HarnessPlayground() {
  const conversation = chat.id
  const [inspection, setInspection] = createSignal<Inspection>()
  const [settings, setSettings] = createSignal<Settings>()
  const [editing, setEditing] = createSignal('legacy')
  const [selectedTool, setSelectedTool] = createSignal('')
  const [json, setJSON] = createSignal('')
  const [busy, setBusy] = createSignal(false)
  const [error, setError] = createSignal('')
  const [page, setPage] = createSignal<'tools' | 'json'>('tools')
  let fileInput!: HTMLInputElement
  const sameConversation = () => chat.id === conversation
  const override = () => sameConversation() ? chat.harness ?? '' : ''
  const effective = () => override() || settings()?.modelProfile || 'legacy'
  const editable = () => editing() !== 'legacy'
  const saved = () => settings()?.profiles[editing()]
  const dirty = () => editable() && json() !== serialize(saved())
  const tools = () => inspection()?.tools ?? []
  const tool = () => tools().find((item) => item.id === selectedTool()) ?? tools()[0]
  const draft = createMemo<Profile | undefined>(() => {
    if (!editable()) return
    try {
      const p: Profile = JSON.parse(json())
      if (p?.version === 1 && Array.isArray(p.enabledTools)) return p
    } catch { /* The JSON editor keeps incomplete input. */ }
  })

  function edit(id: string) {
    setEditing(id)
    setJSON(id === 'legacy' ? '' : serialize(settings()?.profiles[id]))
    setError('')
    if (id === 'legacy') setPage('tools')
  }

  async function action(run: () => Promise<void>) {
    setBusy(true)
    setError('')
    try {
      await run()
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(false)
    }
  }

  const modelTarget = () => ({ server: inspection()?.server, model: inspection()?.model })
  const exists = () => Boolean(chat.server || chat.messages.length || live.busy)
  onMount(() => void action(async () => {
    const result = await request<Inspection>('assistant.harness.inspect', {
      id: exists() ? conversation : undefined, ticket: exists() ? undefined : chat.ticket,
      server: config.server, model: config.model, mode: currentMode(), options: assistantOptions(),
    })
    setInspection(result)
    setSettings(await request<Settings>('llm.harness', modelTarget()))
    edit(effective())
  }))

  function selectModel(id: string) {
    return action(async () => {
      setSettings(await request<Settings>('llm.harness', { ...modelTarget(), action: 'select', id }))
      if (!dirty()) edit(effective())
    })
  }

  function selectConversation(id: string) {
    return action(async () => {
      if (exists()) await request('assistant.set', { id: conversation, harness: id })
      if (!sameConversation()) return
      setChat('harness', id || undefined)
      if (!dirty()) edit(effective())
    })
  }

  function save(actionName: 'save' | 'reset', profile?: string) {
    return action(async () => {
      const id = editing()
      setSettings(await request<Settings>('llm.harness', { ...modelTarget(), action: actionName, id, profile }))
      edit(id)
    })
  }

  function changeTool(id: string, enabled: boolean) {
    const p = draft()
    if (!p) return
    const enabledTools = enabled ? [...new Set([...p.enabledTools, id])] : p.enabledTools.filter((item) => item !== id)
    setJSON(serialize({ ...p, enabledTools }))
  }

  function changeDescription(id: string, description: string) {
    const p = draft()
    if (!p) return
    const overrides = { ...p.overrides }
    if (description) overrides[id] = { description }
    else delete overrides[id]
    setJSON(serialize({ ...p, overrides }))
  }

  function exportFile() {
    const pretty = new Blob([json()], { type: 'application/json' })
    const file = pretty.size <= 128 * 1024 ? pretty : new Blob([JSON.stringify(saved())], { type: 'application/json' })
    const url = URL.createObjectURL(file)
    const link = document.createElement('a')
    link.href = url
    link.download = `${editing()}.harness.json`
    link.click()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  }

  async function importFile(file?: File) {
    if (!file) return
    if (file.size > 128 * 1024) {
      setError(t('Harness profile must be UTF-8 JSON under 128 KiB'))
      return
    }
    await action(async () => {
      const id = editing()
      const bytes = await file.arrayBuffer()
      let profile: string
      try {
        profile = new TextDecoder('utf-8', { fatal: true }).decode(bytes)
      } catch {
        throw new Error(t('The profile file is not valid UTF-8'))
      }
      setSettings(await request<Settings>('llm.harness', { ...modelTarget(), action: 'save', id, profile }))
      edit(id)
    })
  }

  return (
    <div class="form ai-harness" data-testid="harness-playground" aria-busy={busy()}>
      <Show when={error()}><p class="warn" role="alert">{error()}</p></Show>
      <Show when={settings()} fallback={<Show when={busy()}><p>{t('Loading…')}</p></Show>}>
        <div class="ai-harness-selectors">
          <label class="field">
            <span>{t('Model profile')}</span>
            <select data-testid="harness-model" value={settings()?.modelProfile} disabled={busy() || !inspection()?.model} onChange={(e) => void selectModel(e.currentTarget.value)}>
              <For each={settings()?.ids}>{(id) => <option value={id} selected={id === settings()?.modelProfile}>{profileLabel(id)}</option>}</For>
            </select>
            <span class="muted small ai-harness-model-name">{inspection()?.model || t('Choose a server and a model')}</span>
          </label>
          <label class="field">
            <span>{t('Conversation profile')}</span>
            <select data-testid="harness-conversation" value={override()} disabled={busy() || !sameConversation()} onChange={(e) => void selectConversation(e.currentTarget.value)}>
              <option value="" selected={!override()}>{t('Use model profile')}</option>
              <For each={settings()?.ids}>{(id) => <option value={id} selected={id === override()}>{profileLabel(id)}</option>}</For>
            </select>
            <span class="muted small" data-testid="harness-active">{t('Active profile: {name}', { name: profileLabel(effective()) })}</span>
          </label>
        </div>
        <label class="field">
          <span>{t('Inspect or edit profile')}</span>
          <select data-testid="harness-edit" value={editing()} disabled={busy()} onChange={(e) => edit(e.currentTarget.value)}>
            <For each={settings()?.ids}>{(id) => <option value={id} selected={id === editing()}>{profileLabel(id)}</option>}</For>
          </select>
        </label>
        <Show when={editable()}>
          <div class="ai-tabs" role="group" aria-label={t('Harness profile editor')}>
            <button type="button" class="ai-tab" classList={{ active: page() === 'tools' }} aria-pressed={page() === 'tools'} onClick={() => setPage('tools')}>{t('Tools')}</button>
            <button type="button" class="ai-tab" classList={{ active: page() === 'json' }} aria-pressed={page() === 'json'} onClick={() => setPage('json')}>{t('Profile JSON')}</button>
          </div>
        </Show>
        <Show when={page() === 'tools'}>
          <Show when={tool()} fallback={<p class="muted">{t('No tools available for this conversation.')}</p>}>
            {(entry) => <>
              <label class="field">
                <span>{t('Tool definition')}</span>
                <select data-testid="harness-tool" value={entry().id} onChange={(e) => setSelectedTool(e.currentTarget.value)}>
                  <For each={tools()}>{(item) => <option value={item.id} selected={entry().id === item.id}>{item.name}</option>}</For>
                </select>
              </label>
              <code class="muted small ai-harness-model-name">{entry().id}</code>
              <Show when={editable()}>
                <label class="ai-harness-check">
                  <input type="checkbox" data-testid="harness-tool-enabled" checked={!!draft()?.enabledTools.includes(entry().id) && entry().selectable} disabled={busy() || !draft() || !entry().selectable} onChange={(e) => changeTool(entry().id, e.currentTarget.checked)} />
                  {t('Offer this tool to the model')}
                </label>
                <label class="field">
                  <span>{t('Description override')}</span>
                  <textarea rows="2" data-testid="harness-description" value={draft()?.overrides?.[entry().id]?.description ?? ''} disabled={busy() || !draft() || !entry().selectable} onInput={(e) => changeDescription(entry().id, e.currentTarget.value)} />
                </label>
              </Show>
              <details>
                <summary>{t('Canonical definition')}</summary>
                <pre>{serialize(entry().definition)}</pre>
              </details>
            </>}
          </Show>
        </Show>
        <Show when={page() === 'json'}>
          <label class="field">
            <span>{t('Profile JSON')}</span>
            <textarea class="mono" rows="12" spellcheck={false} data-testid="harness-json" value={json()} disabled={busy()} onInput={(e) => setJSON(e.currentTarget.value)} />
          </label>
        </Show>
        <Show when={editable()}>
          <div class="ai-harness-actions">
            <button type="button" class="btn primary" disabled={busy() || !dirty()} onClick={() => void save('save', json())}>{t('Save profile')}</button>
            <button type="button" class="btn" disabled={busy()} onClick={() => void save('reset')}>{t('Reset profile')}</button>
            <button type="button" class="btn" disabled={busy()} onClick={() => fileInput.click()}>{t('Import JSON')}</button>
            <input ref={fileInput} type="file" accept=".json,application/json" data-testid="harness-import" hidden onChange={(e) => {
              const file = e.currentTarget.files?.[0]
              e.currentTarget.value = ''
              void importFile(file)
            }} />
            <button type="button" class="btn" disabled={busy() || dirty()} onClick={exportFile}>{t('Export JSON')}</button>
          </div>
        </Show>
      </Show>
    </div>
  )
}
