// The open items of the current workspace: every tab of the desk, grouped by origin and sorted
// by name. The desktop shows the list in a modal; on a phone it shows in the central area while
// the menus mode is open. Both read the same session state (`state/project.ts`) and use the same
// focus and close actions, so no second navigation state exists.
import { For, Show, type JSX } from 'solid-js'
import { activateTab, closeTab, getDoc, leaves, session, type TabState } from '../state/project'
import { tileTools } from '../state/tiles'
import { decoratePath } from '../plugins/decorations'
import { keepFocus } from '../state/focus'
import { FileRow } from './FileRow'
import { FileIcon } from './fileIcons'
import { Icon } from './icons'
import { tabTitle } from './EditorArea'
import { WorktreeChip } from './WorktreeChip'
import { t } from '../i18n'

export interface OpenItem {
  /** The pane the tab belongs to (what `activateTab` and `closeTab` take). */
  pane: string
  tab: TabState
  title: string
}

/** The group an item belongs to, by the kind of its tab. */
function groupOf(tab: TabState): string {
  if (tab.kind === 'file' || tab.kind === 'diff') return t('Files')
  if (tab.kind.startsWith('plugin:kanban/')) return t('Kanban')
  if (tab.kind.startsWith('plugin:database/')) return t('SQL consoles')
  if (tab.kind === 'console') return t('Console')
  if (tab.kind === 'doc') return t('Docs')
  if (tab.kind === 'text') return t('Text')
  if (tab.kind === 'tool') return t('Tools')
  return t('Other')
}

/** The compact icon of a tab by its kind (the file rows take the file icon). */
function iconOf(tab: TabState): string {
  if (tab.kind.startsWith('plugin:kanban/')) return 'kanban'
  if (tab.kind.startsWith('plugin:database/')) return 'database'
  if (tab.kind === 'console') return 'terminal'
  if (tab.kind === 'doc') return 'info'
  if (tab.kind === 'diff') return 'branch'
  if (tab.kind === 'text') return 'text'
  if (tab.kind === 'tool') return tileTools[tab.tool!]?.icon ?? 'apps'
  if (tab.kind.startsWith('plugin:')) return 'plug'
  return 'file'
}

/** Every tab of the desk, grouped by origin, the groups and the items sorted by name. */
export function openItems(): { group: string; items: OpenItem[] }[] {
  const groups = new Map<string, OpenItem[]>()
  for (const pane of leaves()) {
    for (const id of pane.tabs) {
      const tab = session.tabs[id]
      if (!tab) continue
      const group = groupOf(tab)
      groups.set(group, [...(groups.get(group) ?? []), { pane: pane.id, tab, title: tabTitle(tab) }])
    }
  }
  return [...groups]
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([group, items]) => ({ group, items: items.sort((a, b) => a.title.localeCompare(b.title)) }))
}

export function OpenItems(props: { onSelect?: () => void }) {
  const restoreFocus = keepFocus()
  const pick = (item: OpenItem) => {
    activateTab(item.pane, item.tab.id)
    restoreFocus()
    props.onSelect?.()
  }
  const close = (item: OpenItem) => {
    closeTab(item.pane, item.tab.id)
    restoreFocus()
    props.onSelect?.()
  }
  return (
    <div class="open-items" data-testid="open-items">
      <For each={openItems()}>
        {(group) => (
          <section aria-label={group.group}>
            <h3 class="open-group">{group.group}</h3>
            <div class="open-list" role="list">
              <For each={group.items}>{(item) => itemRow(item, pick, close)}</For>
            </div>
          </section>
        )}
      </For>
    </div>
  )
}

/** One row: the shared file row for the tabs with a path, a compact row for the others. */
function itemRow(item: OpenItem, pick: (i: OpenItem) => void, close: (i: OpenItem) => void): JSX.Element {
  const closeBtn = (
    <button class="icon-btn" title={t('Close')} aria-label={t('Close {item}', { item: item.title })} onClick={() => close(item)}>
      <Icon name="close" size={14} />
    </button>
  )
  const path = item.tab.path
  if (path) {
    // The same decoration as in the Explorer (#183): the color of the Git state, the status
    // letter, the red sign. The save state comes from the open buffer, file tabs only.
    const deco = decoratePath(path, false)
    return (
      <FileRow
        rowClass="open-item"
        twist={false}
        noIndent
        role="listitem"
        name={item.title}
        path={path}
        deco={deco}
        error={deco.error}
        icon={<span class="open-icon"><FileIcon name={item.title} /></span>}
        end={
          <>
            <WorktreeChip path={path} />
            <Show when={item.tab.kind === 'file' && getDoc(path)?.dirty()}>
              <span class="open-dirty" title={t('Unsaved changes')}>●</span>
            </Show>
            {closeBtn}
          </>
        }
        onClick={() => pick(item)}
      />
    )
  }
  return (
    <div class="open-item" role="listitem" onClick={() => pick(item)}>
      <span class="open-icon"><Icon name={iconOf(item.tab)} size={14} /></span>
      <span class="open-name">{item.title}</span>
      {closeBtn}
    </div>
  )
}
