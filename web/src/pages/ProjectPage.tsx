// Main window of a project: menu bar, icon rails, side panels, editor area, bottom tools.
import { createEffect, createRoot, createSignal, For, type JSX, on as track, onCleanup, onMount, Show, untrack } from 'solid-js'
import { createMutable } from 'solid-js/store'
import { Dynamic } from 'solid-js/web'
import { RpcError, formatRate, on as onPod, podRates, podState } from '../pod/rpc'
import { followNotification } from '../pod/push'
import { loadMark, loadPending, loadRetry } from '../pod/loadJournal'
import {
  activeLeaf, activeTab, closeTab, conflictedDocs, cycleTab, docsVersion, home, mutate, navigate as navHistory, openProject, reopenProject,
  openFile, closeEmptyPane, saveAll, session, setConflictOpener, setSize, sizesFor, splitPane, closeProject, moveTabToDesk, switchDesk,
} from '../state/project'
import { desk, desks, onDeskGone } from '../state/desks'
import { cycleWidth, focusDirection, moveColumnBy, scrollMode, stackTile, tileMode, unstackTile, registerTileTools, resizeTile, showToolTile, startResize, swapDirection, tileTools, toggleSplit, detachTool } from '../state/tiles'
import { pluginHosts, pluginsOpened, pluginTools, preloadPlugins, refreshPlugins, toolCornerFor, warmPluginModules } from '../plugins/registry'
import { openLinks } from '../plugins/links'
import { tileLauncher } from '../ui/tileLauncher'
import { useScrollMemory } from '../ui/scrollMemory'
import { deskPath, navigate, route } from '../app/router'
import { defaultPlacement, moveTool, normalizePlacement, showTool, shownIn, toggleTool, toolsIn, zoneOf, zones, type Zone } from '../state/zones'
import { applyDeskFocus, holdDeskFocus } from '../state/deskFocus'
import { focusEditor, focusPart, setFocusPart, trackFocus } from '../state/focus'
import { focusEditorQuietly, isTyping, lockEditor, mobileView, phone, revealCaret, setMobileView } from '../state/mobile'
import { settings, updateSettings } from '../state/settings'
import { goHome, homeBase } from '../app/home'
import { EditorArea, tabTitle } from '../ui/EditorArea'
import { CornerButtons, toolMenuItems } from '../ui/toolMenu'
import { StatusBar } from '../ui/StatusBar'
import { capability, whenProvided } from '../plugins/capabilities'
import '../ui/uiCalls'
import { DiagramViewer } from '../ui/DiagramViewer'
import { ConflictsTool } from '../tools/tools'
import { InfoTool } from '../tools/InfoTool'
import { QuestionModal, QuestionsTool } from '../questions/QuestionsTool'
import { questions, refreshQuestions, resetQuestions, showQuestion } from '../questions/state'
import { openConflict } from '../conflict/ConflictDialog'
import { docsIndex, openDoc } from '../state/docs'
import { openSettings } from '../settings/SettingsModal'
import { actionOf, registerAction, runAction, shortcutOf } from '../keys/bindings'
import { onMouseNav } from '../keys/mouse'
import { contextMenu, focusBeforeMenus, prompt, type MenuItem } from '../ui/overlay'
import { Icon } from '../ui/icons'
import { offerIdeUntrack } from '../state/ideTracked'
import { errorToast, toast } from '../ui/toast'
import { t, tn } from '../i18n'
import { ProjectBar } from './ProjectBar'
import { DeskSwitcher } from '../ui/DeskSwitcher'
import { dragPointer } from '../ui/drag'
import { LoadingSteps } from '../ui/LoadingSteps'
import { loadShell, saveShell, shellOf, ShellPreview } from '../ui/ShellPreview'
import { SearchEverywhereHost, searchEverywhere } from '../popups/SearchEverywhere'
import { RecentFilesHost, recentFiles } from '../popups/RecentFiles'
import { ClipboardHistoryHost, pasteFromHistory } from '../popups/ClipboardHistory'
import { OpenItems } from '../ui/OpenItems'
import { Modal } from '../ui/overlay'

/** Tools of the four zones, the core's then those of the enabled plugins; their placement comes from state/zones. */
export const toolPanels: Record<string, { label: string; icon: string; component: () => JSX.Element; badge?: () => number }> = createMutable({
  questions: { label: 'Questions', icon: 'question', component: QuestionsTool, badge: () => questions().length },
  conflicts: { label: 'Conflicts', icon: 'conflict', component: ConflictsTool },
  info: { label: 'Infos', icon: 'info', component: InfoTool },
})

registerTileTools(toolPanels)

// The tools of the enabled plugins join the zones, the tiles and the keymap; a plugin disabled
// leaves them, its place in the zones kept. Only what changed is replaced: a panel shown stays
// mounted when the states of the plugins change for something else (its frame keeps its calls).
let placedTools: ReturnType<typeof pluginTools> = []
createRoot(() =>
  createEffect(() => {
    const list = pluginTools()
    untrack(() => {
      const ids = new Set(list.map((p) => p.id))
      for (const p of placedTools)
        if (!ids.has(p.id)) {
          delete toolPanels[p.id]
          delete tileTools[p.id]
        }
      for (const p of list) {
        const cur = toolPanels[p.id]
        if (cur && cur.component === p.component && cur.label === p.label && cur.icon === p.icon && cur.badge === p.badge) continue
        toolPanels[p.id] = { label: p.label, icon: p.icon, component: p.component, badge: p.badge }
        tileTools[p.id] = { label: p.label, icon: p.icon, component: p.component }
      }
    })
    placedTools = list
    const offs = list.map((p) => registerAction(`tool.${p.id}`, () => toggleToolFocus(p.id)))
    onCleanup(() => offs.forEach((off) => off()))
  }),
)


/** Opens a project, asking for the SSH password / passphrase when the pod needs one. */
export async function openWithAuth(id: string, desk = 1) {
  let creds: { password?: string; passphrase?: string } | undefined
  for (;;) {
    try {
      const r = await openProject(id, creds, desk, preloadPlugins)
      pluginsOpened(r.plugins)
      offerIdeUntrack(r.ideTracked)
      return r
    } catch (e) {
      if (e instanceof RpcError && e.code === 'auth_required') {
        const v = await prompt({ title: t('SSH connection'), label: e.message, password: true })
        if (v === null) throw e
        creds = e.data?.kind === 'passphrase' ? { passphrase: v } : { password: v }
        continue
      }
      throw e
    }
  }
}

/** Global actions of a project window. */
export function useProjectActions() {
  setConflictOpener(openConflict)
  const offs = [
    registerAction('file.saveAll', () => void saveAll()),
    registerAction('view.splitRight', () => splitPane(session.activePane, 'row')),
    registerAction('view.splitDown', () => splitPane(session.activePane, 'col')),
    registerAction('view.closeTab', () => {
      const l = activeLeaf()
      if (l.active) closeTab(l.id, l.active)
      else closeEmptyPane(l.id) // an empty tile
    }),
    registerAction('view.closeOthers', () => {
      const l = activeLeaf()
      l.tabs.filter((x) => x !== l.active).forEach((x) => closeTab(l.id, x))
    }),
    registerAction('view.closeAll', () => {
      const l = activeLeaf()
      ;[...l.tabs].forEach((x) => closeTab(l.id, x))
    }),
    // New file or folder: beside the active file, else at the root.
    // F10: the menus of the bar, then the first one opened.
    registerAction('menu.open', () => {
      setMenusShown(true)
      // The nav is mounted by the signal: the click comes right after it.
      queueMicrotask(() => barMenuBtns()[0]?.click())
    }),
    registerAction('view.nextTab', () => cycleTab(1)),
    registerAction('view.prevTab', () => cycleTab(-1)),
    registerAction('nav.back', () => navHistory(-1)),
    registerAction('nav.forward', () => navHistory(1)),
    registerAction('nav.previousConversation', () => capability('assistant')?.navigate(-1)),
    registerAction('nav.nextConversation', () => capability('assistant')?.navigate(1)),
    registerAction('nav.previousConsole', () => capability('terminal')?.navigate(-1)),
    registerAction('nav.nextConsole', () => capability('terminal')?.navigate(1)),
    // The side buttons of the mouse move in the history of the focused part.
    onMouseNav((dir) => {
      const part = focusPart()
      const tool = part === 'editor' ? 'editor' : shownIn(session, part)
      if (tool === 'editor') navHistory(dir)
      else if (tool === 'assistant') capability('assistant')?.navigate(dir)
      else if (tool === 'console') capability('terminal')?.navigate(dir)
    }),
    registerAction('settings.open', () => openSettings()),
    registerAction('help.docs', () => openDoc(docsIndex)),
    registerAction('help.guide', () => openDoc('docs/guide.md')),
    registerAction('help.glossary', () => openDoc('GLOSSARY.md')),
    registerAction('help.shortcuts', () => openSettings('keys')),
    registerAction('search.everywhere', () => searchEverywhere('all')),
    registerAction('palette.open', () => searchEverywhere('actions')),
    registerAction('nav.gotoFile', () => searchEverywhere('files')),
    registerAction('nav.gotoSymbol', () => searchEverywhere('symbols')),
    registerAction('nav.recentFiles', () => recentFiles('recent')),
    registerAction('nav.switcher', () => recentFiles('switcher')),
    registerAction('edit.pasteHistory', () => pasteFromHistory()),
    registerAction('conflict.resolve', () => {
      const list = conflictedDocs()
      if (!list.length) return false
      openConflict(list[0])
    }),
  ]
  onCleanup(() => offs.forEach((f) => f()))
}


// Where the keyboard lands in a tool given the focus: its terminal, its prompt, the selected
// row of its tree, its first field, else its first button.
// A tool just shown may still be loading: the preferred targets are awaited a few frames.
const focusTargets = ['.xterm-helper-textarea', '.cmd-launcher .cmd-tile[tabindex="0"]', '.ai-composer .ed-content', '[role=tree] [aria-selected=true]', '[role=tree] [tabindex]', '.tree-row.active', '.tree-row', 'input:not([type=checkbox]), textarea']
const fallbackTarget = '.panel-body button:not(:disabled), .tool-body button:not(:disabled), [tabindex="0"]:not(.corner-btn), button:not(:disabled):not(.corner-btn)'
/** The corner group is the chrome of the zone, not a target of the keyboard. */
const inCorner = (x: HTMLElement) => !!x.closest('.zone-corner, .tile-corner')

function focusZone(zone: Zone, tries = 10, from = document.activeElement) {
  const el = document.querySelector<HTMLElement>(`.zone-${zone}`)
  if (!el) return
  // A phone does not focus a field: the keyboard would open (the user touches it to type).
  const visible = (x: HTMLElement | null) => x && x.offsetParent !== null && !(phone() && isTyping(x))
  const target = focusTargets.map((s) => el.querySelector<HTMLElement>(s)).find(visible)
  // While it waits, the user may put the focus elsewhere (a modal opened…): it stays there.
  const moved = () => document.activeElement !== from && document.activeElement !== document.body
  if (!target && tries > 0) return void requestAnimationFrame(() => !moved() && focusZone(zone, tries - 1, from))
  ;(target ?? (phone() ? el : ([...el.querySelectorAll<HTMLElement>(fallbackTarget)].find((x) => visible(x) && !inCorner(x)) ?? el))).focus()
  // The rows of a tool still loading can be rendered again: the focus is given back if it is
  // lost in the next frames.
  if (tries > 0) keepZoneFocus(zone, 30)
}

function keepZoneFocus(zone: Zone, frames: number) {
  requestAnimationFrame(() => {
    if (focusPart() !== zone) return
    if (document.activeElement === document.body) focusZone(zone, 0)
    else if (frames > 0) keepZoneFocus(zone, frames - 1)
  })
}

/** Shortcut of a tool: shows it and gives it the focus; hides it when it has the focus already. */
function toggleToolFocus(id: string) {
  if (!toolPanels[id]) return false
  // A Grid desk has no zones: the tool is a tile.
  if (tileMode() && !phone()) return showToolTile(id)
  const z = zoneOf(session, id)
  if (!z) return false
  if (shownIn(session, z) === id && focusPart() === z) {
    mutate((s) => toggleTool(s, id))
    setFocusPart('editor')
    focusEditor()
    return
  }
  mutate((s) => showTool(s, id))
  setFocusPart(z)
  requestAnimationFrame(() => focusZone(z))
}

/** Tools of the switcher, in the order of the rails. */
const switcherTools = () =>
  zones.flatMap((z) => toolsIn(session, z)).filter((id) => toolPanels[id]).map((id) => ({ id, label: toolPanels[id].label, icon: toolPanels[id].icon, shortcut: shortcutOf(`tool.${id}`) }))

/** Escape in a tool gives the focus back to the editor (not in a terminal, nor when the tool used the key). */
function escapeToEditor(e: KeyboardEvent) {
  if (e.key !== 'Escape' || e.defaultPrevented || e.ctrlKey || e.altKey || e.shiftKey || e.metaKey) return
  const target = e.target as HTMLElement
  if (!target.closest?.('.zone') || target.closest('.xterm')) return
  e.preventDefault()
  setFocusPart('editor')
  focusEditor()
}

// ---------- menu bar ----------

// Actions of each menu; '-' draws a separator.
const menus: [string, string[]][] = [
  ['menu|File', ['file.newFile', 'file.newFolder', '-', 'file.save', 'file.saveAll', '-', 'nav.gotoFile', '-', 'view.closeTab', 'view.closeOthers', 'view.closeAll', '-', 'conflict.resolve', '-', 'settings.open']],
  ['menu|Edit', ['edit.undo', 'edit.redo', '-', 'edit.pasteHistory', '-', 'edit.duplicateLine', 'edit.deleteLine', 'edit.toggleComment', '-', 'edit.nextOccurrence', 'edit.allOccurrences', '-', 'search.find', 'search.global']],
  ['menu|Navigate', ['search.everywhere', 'nav.recentFiles', '-', 'nav.back', 'nav.forward', '-', 'nav.gotoLine', 'nav.gotoSymbol', 'nav.fileStructure', '-', 'nav.related', 'nav.test']],
  ['menu|Code', ['lsp.definition', 'lsp.implementation', 'lsp.typeDefinition', 'lsp.superMethod', 'lsp.references', 'lsp.hover', '-', 'lsp.rename', 'lsp.format', '-', 'edit.fold', 'edit.unfold', 'edit.foldAll', 'edit.unfoldAll']],
  ['menu|View', ['view.splitRight', 'view.splitDown', '-', 'view.toggleLeft', 'view.toggleRight', 'view.toggleBottom', 'view.resetTools', '-', 'view.visualFocus', 'view.focusOutline', 'view.focusDim', '-', 'view.whitespace', 'view.wordWrap', 'view.markdown', '-', 'console.new', 'palette.open']],
  ['menu|Run', ['debug.run', 'debug.editConfigurations', '-', 'debug.resume', 'debug.pause', 'debug.stepOver', 'debug.stepInto', 'debug.forceStepInto', 'debug.stepOut', '-', 'debug.rerun', 'debug.stop', '-', 'debug.toggleBreakpoint']],
  ['menu|Tools', ['tool.questions', 'tool.conflicts', 'tool.info', '-', '@tools']],
  ['menu|Help', ['help.docs', 'help.guide', 'help.glossary', '-', 'help.shortcuts']],
]

/** The menus with an action available (Run comes with the Debug plugin). */
const shownMenus = () => menus.filter(([, ids]) => ids.some((id) => id === '@tools' || (id !== '-' && actionOf(id))))

// Menu entries switching a setting, shown with a check box.
const menuChecks: Record<string, () => boolean> = {
  'view.visualFocus': () => settings.visualFocus,
  'view.focusOutline': () => settings.focusOutline,
  'view.focusDim': () => settings.focusDim,
  'view.whitespace': () => settings.editor.showWhitespace,
}

/**
 * Whether the menu bar shows its menus instead of the project block. Not a setting: the menus
 * come with a click on the grid button and go back on their own (a second click, a click
 * outside the bar, `Escape`, or a menu entry run).
 */
const [menusShown, setMenusShown] = createSignal(false)
const [openItemsShown, setOpenItemsShown] = createSignal(false)

/** The bar and its phone counterpart (the floating menus): what belongs to the menus mode. */
const inMenusBar = (at: Element | null | undefined) => at?.closest?.('.menubar, .phone-overlays')

/** The menu buttons of the bar — on a phone they are in the floating row, not in the bar itself. */
const barMenuBtns = () => [...document.querySelectorAll<HTMLElement>('.menubar .menu-btn, .phone-overlays .menu-btn')]

/** A menu of the bar closed: the compact bar comes back unless another one of the bar took its place. */
function menuClosed(target?: Node) {
  const at = target instanceof Element ? target : target?.parentElement
  if (inMenusBar(at)) return
  setMenusShown(false)
}

function openMenu(e: MouseEvent, ids: string[]) {
  const btn = e.currentTarget as HTMLElement
  const r = btn.getBoundingClientRect()
  // The action runs where the focus was (the menu buttons do not take it), the editor otherwise.
  const prev = focusBeforeMenus()
  // @tools: the tools of the enabled plugins.
  ids = ids.flatMap((id) => (id === '@tools' ? pluginTools().map((p) => `tool.${p.id}`) : [id])).filter((id) => id === '-' || actionOf(id))
  const items: MenuItem[] = ids.map((id) =>
    id === '-'
      ? { separator: true, label: '' }
      : {
          label: t(actionOf(id)?.label ?? id),
          hint: shortcutOf(id),
          checked: menuChecks[id]?.(),
          action: () => {
            if (prev && prev !== document.body && prev.isConnected && !inMenusBar(prev)) prev.focus()
            else focusEditor()
            requestAnimationFrame(() => runAction(id) || toast(t('Action not available here'), 'info'))
          },
        },
  )
  // Left and Right open the menu beside.
  const onSide = (dir: -1 | 1) => {
    const all = barMenuBtns()
    all[(all.indexOf(btn) + dir + all.length) % all.length]?.click()
  }
  contextMenu(new MouseEvent('contextmenu', { clientX: r.left, clientY: r.bottom + 2 }), items, { onSide, onClose: menuClosed })
}

/** The menus of the bar: in the bar itself, or in the floating row of a phone. */
const menuButtons = () => (
  <For each={shownMenus()}>
    {([label, ids]) => (
      <button class="menu-btn" onMouseDown={(e) => e.preventDefault()} onClick={(e) => openMenu(e, ids)}>
        {t(label)}
      </button>
    )}
  </For>
)

export function PodStatus(props: { compact?: boolean }) {
  return (
    <div class="pod-status" title={`Pod: ${t(podState())}`}>
      <span class={`dot dot-${podState()}`} />
      <Show when={!props.compact}>
        <span class="rate" title={t('Download rate (pod → page)')}>↓ {formatRate(podRates().down)}</span>
        <span class="rate" title={t('Upload rate (page → pod)')}>↑ {formatRate(podRates().up)}</span>
      </Show>
    </div>
  )
}

function MenuBar() {
  const conflicts = () => (docsVersion(), conflictedDocs().length)
  // A middle click on ⌂ opens the projects page of the entry pod in a new tab of the browser.
  const openHomeTab = async () => window.open((await homeBase()) + '/', '_blank')
  // ⌂ opens the projects page. On a phone, while the menus mode is open, that place holds the
  // settings button instead (the mode stays open) and the grid button closes the mode.
  const homeButton = (asSettings = false) => {
    const title = () =>
      asSettings
        ? shortcutOf('settings.open')
          ? `${t('Settings')} (${shortcutOf('settings.open')})`
          : t('Settings')
        : [t('Projects'), t('Middle click opens the projects in a new tab')].join(' · ')
    return (
      <button
        class="icon-btn"
        title={title()}
        data-testid="home-btn"
        onClick={() => (asSettings ? openSettings() : void goHome())}
        onMouseDown={(e) => {
          if (e.button !== 1 || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return
          e.preventDefault()
          void openHomeTab()
        }}>
        <Icon name={asSettings ? 'gear' : 'home'} />
      </button>
    )
  }
  // Phone: the tail of the bar, the pod state without its rates and the grid button.
  const tail = (compact: boolean) => (
    <>
      <Show when={conflicts()}>
        <button class="badge warn" onClick={() => mutate((s) => (s.right.panel = 'conflicts'))}>
          {tn(conflicts(), '{n} conflict', '{n} conflicts')}
        </button>
      </Show>
      <PodStatus compact={compact} />
      {compact ? (
        menusToggle()
      ) : (
        <button class="icon-btn" title={`${t('Settings')} (${shortcutOf('settings.open')})`} onClick={() => openSettings()}>
          <Icon name="gear" />
        </button>
      )}
    </>
  )
  // The menus are behind this button: pressed while they are shown, and it stays there on a phone
  // while the mode is open, so that one tap brings the compact bar back.
  const menusToggle = () => {
    const key = () => shortcutOf('menu.open')
    return (
      <button
        class="icon-btn menus-toggle"
        classList={{ on: menusShown() }}
        aria-pressed={menusShown()}
        title={key() ? `${t('Menus')} (${key()})` : t('Menus')}
        data-testid="menus-toggle"
        onMouseDown={(e) => e.preventDefault()}
        onClick={() => setMenusShown((v) => !v)}
      >
        <Icon name="apps" />
      </button>
    )
  }
  // The menus shown with no menu open: a click outside the bar or `Escape` brings the compact bar back.
  createEffect(
    track(menusShown, (shown) => {
      if (!shown) return
      const down = (e: MouseEvent) => {
        const at = e.target as Element | null
        if (inMenusBar(at) || at?.closest?.('.ctx-menu')) return
        setMenusShown(false)
      }
      const key = (e: KeyboardEvent) => {
        if (e.key === 'Escape') setMenusShown(false)
      }
      document.addEventListener('mousedown', down, true)
      document.addEventListener('keydown', key, true)
      onCleanup(() => {
        document.removeEventListener('mousedown', down, true)
        document.removeEventListener('keydown', key, true)
      })
    }),
  )
  // Another desk shown: the compact bar.
  createEffect(track(desk, () => setMenusShown(false)))
  return (
    <Show
      when={!phone()}
      fallback={
        <header class="menubar phone" data-testid="phone-bar">
          <div class="menubar-row">
            {homeButton(menusShown())}
            <span class="grow" />
            <ProjectBar part={menusShown() ? 'branch' : 'title'} />
            <span class="grow" />
            {tail(true)}
          </div>
        </header>
      }
    >
    <header class="menubar">
      {homeButton()}
      {menusToggle()}
      <Show when={menusShown()} fallback={<ProjectBar />}>
        <nav class="menus">{menuButtons()}</nav>
      </Show>
      <span class="grow" />
      <button class="menu-btn" onClick={() => setOpenItemsShown(true)}>{t('Open items')}</button>
      {tail(false)}
    </header>
    </Show>
  )
}

/**
 * Phone, menus mode: the menus, the open items, the two rails and the desks float over the view.
 * They are mounted **inside** the body of the view (not in the bar, not on the viewport): they
 * stay glued to it whatever the device — a safe area, a scrolled page — instead of being placed
 * by a computed top.
 */
function PhoneOverlays() {
  return (
    <div class="phone-overlays" data-testid="phone-overlays">
      <div
        class="phone-scrim"
        data-testid="phone-scrim"
        onPointerDown={(e) => {
          e.preventDefault()
          setMenusShown(false)
        }}
      />
      <nav class="menus">{menuButtons()}</nav>
      <OpenItems onSelect={() => setMenusShown(false)} />
      <Rail side="left" />
      <Rail side="right" />
      <div class="phone-desks">
        <DeskSwitcher />
      </div>
    </div>
  )
}

/**
 * Phone: shows a view full screen — the editor, or a tool brought to the front — and gives it
 * the focus (the editor without the keyboard: a double tap opens it).
 */
function showView(id: string) {
  setMobileView(id)
  if (id === 'editor') {
    setFocusPart('editor')
    requestAnimationFrame(focusEditorQuietly)
    return
  }
  mutate((s) => showTool(s, id))
  const z = zoneOf(session, id)
  if (z) {
    setFocusPart(z)
    requestAnimationFrame(() => focusZone(z))
  }
}

/**
 * Phone: the view follows what the user opens. A tool shown by any way (shortcut, menu, the
 * assistant) comes to the front, a file opened brings the editor back, a tool closed too.
 */
function MobileSync() {
  // Another view: the editor is locked again.
  createEffect(() => mobileView() !== 'editor' && lockEditor())
  // Becoming a phone (a narrower window), the part in use stays in front.
  let wasPhone = phone()
  createEffect(() => {
    const now = phone()
    if (now && !wasPhone) {
      const part = focusPart()
      setMobileView(part !== 'editor' ? (shownIn(session, part) ?? 'editor') : 'editor')
    }
    wasPhone = now
  })
  // The tools restored with the session stay behind the editor.
  let prev: Record<string, string | null> | undefined
  createEffect(() => {
    const now = Object.fromEntries(zones.map((z) => [z, shownIn(session, z)]))
    if (phone() && prev) {
      for (const z of zones) if (now[z] && now[z] !== prev![z]) setMobileView(now[z]!)
      if (mobileView() !== 'editor' && !Object.values(now).includes(mobileView())) setMobileView('editor')
    }
    prev = now
  })
  let lastTab: string | undefined
  let started = false
  createEffect(() => {
    const tab = activeTab()
    const key = tab ? `${tab.kind}:${tab.path ?? tab.title}` : undefined
    if (phone() && started && key && key !== lastTab) setMobileView('editor')
    // Another file: the editor is locked again.
    if (started && key !== lastTab) lockEditor()
    lastTab = key
    started = true
  })
  return null
}

// ---------- rails & side panels ----------

function Rail(props: { side: 'left' | 'right' }) {
  let el!: HTMLElement
  const bottom: Zone = props.side === 'left' ? 'bottomLeft' : 'bottomRight'
  // On a phone the rail floats over the view and can overflow: the view shown stays in sight.
  createEffect(() => {
    if (!phone()) return
    const id = mobileView()
    queueMicrotask(() => el?.querySelector<HTMLElement>(`[data-id="${id}"]`)?.scrollIntoView({ block: 'nearest' }))
  })
  return (
    <nav class={`rail rail-${props.side}`} ref={el} classList={{ 'rail-dragging': !!dragged() }} aria-label={props.side === 'left' ? t('Panels') : t('Tools')}>
      <RailGroup zone={props.side} />
      <span class="grow" />
      <RailGroup zone={bottom} />
    </nav>
  )
}

// Icon dragged between the groups of the rails, and where it would land.
const [dragged, setDragged] = createSignal<string | null>(null)
const [dropAt, setDropAt] = createSignal<{ zone: Zone; index: number } | null>(null)

function RailGroup(props: { zone: Zone }) {
  const current = () => shownIn(session, props.zone)
  const list = () => toolsIn(session, props.zone).filter((id) => toolPanels[id])
  // On a phone the rails are the floating overlays: no drag nor middle click, a tap shows the
  // tool full screen (and closes the menus mode), a tap on the tool shown brings the editor back.
  const onPhone = () => phone()
  const pressed = () => (onPhone() ? mobileView() : current())
  // Insertion index among the icons of the group, the dragged one left out.
  const indexAt = (el: HTMLElement, y: number) => {
    const btns = [...el.querySelectorAll<HTMLElement>('.rail-btn')].filter((b) => b.dataset.id !== dragged())
    const i = btns.findIndex((b) => y < b.getBoundingClientRect().top + b.offsetHeight / 2)
    return i < 0 ? btns.length : i
  }
  const marker = (id: string) => {
    const d = dropAt()
    if (!d || d.zone !== props.zone) return false
    return list().filter((x) => x !== dragged())[d.index] === id
  }
  return (
    <div
      class="rail-group"
      role="toolbar"
      aria-orientation="vertical"
      data-zone={props.zone}
      classList={{ 'drop-end': dropAt()?.zone === props.zone && dropAt()!.index === list().filter((x) => x !== dragged()).length }}
      onDragOver={(e) => {
        if (!dragged()) return
        e.preventDefault()
        setDropAt({ zone: props.zone, index: indexAt(e.currentTarget, e.clientY) })
      }}
      onDrop={(e) => {
        e.preventDefault()
        const id = dragged()
        if (id) mutate((s) => moveTool(s, id, props.zone, indexAt(e.currentTarget, e.clientY)))
        setDragged(null)
        setDropAt(null)
      }}
    >
      <For each={list()}>
        {(id) => (
          <button
            class="rail-btn"
            classList={{
              active: pressed() === id,
              focused: !onPhone() && current() === id && focusPart() === props.zone,
              'drop-before': marker(id),
              dragging: dragged() === id,
            }}
            data-id={id}
            draggable={onPhone() ? undefined : 'true'}
            title={onPhone() ? t(toolPanels[id].label) : [t(toolPanels[id].label), t('Middle click opens it in a window')].join(' · ')}
            aria-pressed={pressed() === id}
            // A middle click opens the tool in a window of its own, leaving this layout as it was.
            onMouseDown={(e) => {
              if (e.button !== 1 || onPhone() || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey || dragged()) return
              e.preventDefault() // no autoscroll
              detachTool(id)
            }}
            onClick={() => {
              if (onPhone()) {
                setMenusShown(false)
                showView(mobileView() === id ? 'editor' : id)
                return
              }
              mutate((s) => toggleTool(s, id))
              if (current() === id) setFocusPart(props.zone)
            }}
            onDragStart={(e) => {
              e.dataTransfer!.effectAllowed = 'move'
              e.dataTransfer!.setData('text/plain', id)
              setDragged(id)
            }}
            onDragEnd={() => {
              setDragged(null)
              setDropAt(null)
            }}
          >
            <Icon name={toolPanels[id].icon} size={18} />
            <Show when={toolPanels[id].badge?.()}>
              <span class="rail-badge" />
            </Show>
          </button>
        )}
      </For>
    </div>
  )
}

function Resizer(props: { onDrag: (delta: number) => void; dir: 'x' | 'y' }) {
  const down = (e: PointerEvent) => {
    let last = props.dir === 'x' ? e.clientX : e.clientY
    const move = (ev: PointerEvent) => {
      const cur = props.dir === 'x' ? ev.clientX : ev.clientY
      props.onDrag(cur - last)
      last = cur
    }
    dragPointer(e, move, { cursor: props.dir === 'x' ? 'col-resize' : 'row-resize' })
  }
  return <div class={`resizer resizer-${props.dir}`} onPointerDown={down} />
}

/** One zone with its tool, a side panel when `width` is given. */
function ZonePanel(props: { zone: Zone; width?: number; style?: JSX.CSSProperties }) {
  const id = () => shownIn(session, props.zone)!
  const items = () => toolMenuItems({ zone: props.zone })
  const side = props.zone === 'left' || props.zone === 'right'
  const [el, setEl] = createSignal<HTMLElement>()
  // A tool shown again (another one was in the zone, the phone showed another part) is where it was.
  useScrollMemory(el, () => `tool:${id()}`)
  return (
    <aside
      ref={setEl}
      class={`zone zone-${props.zone}`}
      classList={{ side, [`side-${props.zone}`]: side, focused: focusPart() === props.zone }}
      data-tool={id()}
      data-focus={props.zone}
      tabIndex={phone() ? -1 : undefined}
      style={props.width ? { width: `${props.width}px` } : props.style}
      onContextMenu={(e) => contextMenu(e, items())}>
      <CornerButtons kind="zone" title={toolPanels[id()] ? t(toolPanels[id()].label) : id()} items={items} buttons={() => toolCornerFor({ tool: id() })} />
      <Show when={toolPanels[id()]} keyed>
        {(p) => <Dynamic component={p.component} />}
      </Show>
    </aside>
  )
}

function BottomStrip() {
  let el!: HTMLDivElement
  const left = () => shownIn(session, 'bottomLeft')
  const right = () => shownIn(session, 'bottomRight')
  const both = () => !!left() && !!right()
  return (
    <>
      <Resizer dir="y" onDrag={(d) => setSize('bottom', Math.max(100, Math.min(innerHeight - 224, sizesFor().bottom - d)))} />
      <div class="bottom" ref={el} style={{ height: `${sizesFor().bottom}px` }}>
        <Show when={left()}>
          <ZonePanel zone="bottomLeft" style={{ flex: both() ? `0 0 ${sizesFor().split * 100}%` : '1 1 0' }} />
        </Show>
        <Show when={both()}>
          <Resizer dir="x" onDrag={(d) => setSize('split', Math.max(0.15, Math.min(0.85, sizesFor().split + d / el.offsetWidth)))} />
        </Show>
        <Show when={right()}>
          <ZonePanel zone="bottomRight" style={{ flex: '1 1 0' }} />
        </Show>
      </div>
    </>
  )
}

export function ProjectPage(props: { id: string }) {
  const [error, setError] = createSignal('')
  const [ready, setReady] = createSignal(false)

  // The desk of the URL (the home page links to the desk last shown on this device).
  const urlDesk = () => {
    const r = route()
    return r.name === 'project' ? (r.desk ?? 1) : 1
  }
  // The whole load of the window, asked again after a reconnection that cut it short (#204):
  // a project whose channel dropped mid-open is opened again, and its journal written whole.
  let opening = false
  const open = async () => {
    if (opening) return
    opening = true
    setError('')
    try {
      // The request of the project is sent first, then the modules this project used at its last
      // opening are asked (#206): they share the link with the answer of `project.open`, not with
      // the app bundle, and the activation still waits for the states of the project.
      const opened = openWithAuth(props.id, urlDesk())
      warmPluginModules(props.id)
      await opened
      const links = new URLSearchParams(location.search)
      const notification = links.get('notification')
      if (notification) void followNotification(notification).catch(errorToast)
      // Opened from a ticket to run its conversation: show the assistant.
      if (links.has('assistant')) {
        mutate((s) => showTool(s, 'assistant'))
        history.replaceState(null, '', location.pathname)
      }
      // A link of a plugin (contributes.links): /project/<id>?ticket=<n> of the Kanban.
      if (openLinks(links)) history.replaceState(null, '', location.pathname)
      // /project/<id>?chat=<id> opens the conversation in the Assistant.
      const chatId = links.get('chat')
      if (chatId) {
        void whenProvided('assistant').then(async (a) => {
          if (home()?.id !== props.id) return
          await a.openChat(chatId)
          if (home()?.id !== props.id) return
          if (tileMode() && !phone()) showToolTile('assistant')
          else showView('assistant')
          const url = new URL(location.href)
          if (url.searchParams.get('chat') === chatId) {
            url.searchParams.delete('chat')
            history.replaceState(null, '', url)
          }
        }).catch(errorToast)
      }
      // The questions are not on the critical path of a load (#204, #205): a pod slow to list them
      // (its plugins asked one by one) must not hold the page nor its journal, and a question
      // already waiting does not pop up (`resetQuestions` keeps `first` until its refresh). Their
      // line comes when the pod answers, after the project is ready.
      const qAt = performance.now()
      const settled = loadPending() // the questions hold the table of the journal until the pod answers
      const asked = resetQuestions().then(
        () => {
          settled()
          loadMark('questions', { ms: Math.round(performance.now() - qAt) })
        },
        (e) => {
          settled()
          throw e
        },
      )
      // Older links show the first pending question. New links name the question.
      if (links.has('questions')) {
        history.replaceState(null, '', location.pathname)
        mutate((s) => showTool(s, 'questions'))
        void asked.then(() => showQuestion(links.get('questions') || undefined))
      }
      // Opened from a file link of Claude Code while no window had the project.
      const openArg = links.get('open')
      if (openArg) {
        history.replaceState(null, '', location.pathname)
        const [, path, line] = /^(.*?)(?::(\d+))?$/.exec(openArg)!
        void openFile(Number(line) > 0 ? { path, line: Number(line) - 1 } : path)
      }
      // The URL names the desk shown (a removed desk of an old link opened desk 1).
      if (urlDesk() !== desk()) navigate(deskPath(props.id, desk()), true)
      setReady(true)
      loadMark('ready', { ms: Math.round(performance.now()) }) // the whole load of the window
      applyDeskFocus()
      window.name = `project-${props.id}` // see openWorktreeWindow
    } catch (e) {
      setError((e as Error).message)
    } finally {
      opening = false
    }
  }
  onMount(() => void open())
  useProjectActions()
  // The shape of the desk shown, kept on this device for the next opening (#212): written a second
  // after it changes, once the project is ready. A phone has its own layout and keeps none.
  const preview = phone() ? null : loadShell(props.id, urlDesk())
  let shellTimer: ReturnType<typeof setTimeout> | undefined
  createEffect(() => {
    if (!ready() || phone()) return
    const shell = shellOf(session, sizesFor(), (z) => shownIn(session, z), (id) => (toolPanels[id] ? t(toolPanels[id].label) : id), tabTitle, tileMode())
    const id = props.id
    const n = desk()
    clearTimeout(shellTimer)
    shellTimer = setTimeout(() => saveShell(id, n, shell), 1000)
  })
  onCleanup(() => clearTimeout(shellTimer))
  // The URL is the desk shown: a desk link, the history or a shortcut switches the window.
  createEffect(
    track(urlDesk, (n) => {
      if (!ready() || n === desk()) return
      holdDeskFocus()
      switchDesk(n).then(applyDeskFocus, (e) => {
        applyDeskFocus()
        toast((e as Error).message, 'warn')
        navigate(deskPath(props.id, desk()), true)
      })
    }),
  )
  onDeskGone(() => {
    toast(t('This desk was removed: back to desk 1'), 'warn')
    navigate(deskPath(props.id, 1), true)
  })
  const goDesk = (n: number) => {
    if (!desks.desks.some((d) => d.n === n)) return false
    navigate(deskPath(props.id, n))
  }
  const sendToDesk = (n: number) => {
    if (n === desk() || !desks.desks.some((d) => d.n === n)) return false
    // The Console has the focus: its console shown goes, not the tab of the editor.
    const part = focusPart()
    if (part !== 'editor' && shownIn(session, part) === 'console') return capability('terminal')?.toDesk(n) ?? false
    const l = activeLeaf()
    if (!l?.active || n === desk() || !desks.desks.some((d) => d.n === n)) return false
    void moveTabToDesk(l.id, l.active, n).catch((e) => toast((e as Error).message, 'warn'))
  }
  // A closed zone gives the focus back to the editor.
  createEffect(() => {
    const part = focusPart()
    if (part !== 'editor' && !shownIn(session, part)) setFocusPart('editor')
  })
  const offs = [
    registerAction('view.toggleLeft', () => mutate((s) => (s.left.panel = s.left.panel ? null : (toolsIn(s, 'left')[0] ?? null)))),
    registerAction('view.toggleRight', () => mutate((s) => (s.right.panel = s.right.panel ? null : (toolsIn(s, 'right')[0] ?? null)))),
    registerAction('view.resetTools', () => mutate((s) => (s.placement = normalizePlacement(defaultPlacement())))),
    registerAction('view.visualFocus', () => updateSettings((s) => (s.visualFocus = !s.visualFocus), 'Visual focus')),
    registerAction('view.focusOutline', () => updateSettings((s) => (s.focusOutline = !s.focusOutline), 'Focus outline')),
    registerAction('view.focusDim', () => updateSettings((s) => (s.focusDim = !s.focusDim), 'Dim out of focus')),
    registerAction('view.whitespace', () => updateSettings((s) => (s.editor.showWhitespace = !s.editor.showWhitespace), 'Whitespace')),
    registerAction('tile.launcher', () => void tileLauncher()),
    registerAction('tile.toggleSplit', () => toggleSplit()),
    registerAction('tile.resize', () => startResize()),
    registerAction('tile.growWidth', () => resizeTile('row')),
    registerAction('tile.shrinkWidth', () => resizeTile('row', -12)),
    registerAction('tile.growHeight', () => resizeTile('col')),
    registerAction('tile.shrinkHeight', () => resizeTile('col', -12)),
    // The columns of the Scroll mode.
    registerAction('tile.column.left', () => scrollMode() && moveColumnBy(-1)),
    registerAction('tile.column.right', () => scrollMode() && moveColumnBy(1)),
    registerAction('tile.column.width', () => scrollMode() && cycleWidth()),
    registerAction('tile.stack', () => scrollMode() && stackTile()),
    registerAction('tile.unstack', () => scrollMode() && unstackTile()),
    ...(['left', 'right', 'up', 'down'] as const).flatMap((d) => [registerAction(`tile.focus.${d}`, () => focusDirection(d)), registerAction(`tile.swap.${d}`, () => swapDirection(d))]),
    ...[1, 2, 3, 4, 5, 6, 7, 8, 9].flatMap((n) => [registerAction(`desk.go.${n}`, () => goDesk(n)), registerAction(`desk.send.${n}`, () => sendToDesk(n))]),
    registerAction('view.toggleBottom', () => mutate((s) => toggleTool(s, 'console'))),
    ...Object.keys(toolPanels).map((id) => registerAction(`tool.${id}`, () => toggleToolFocus(id))),
    onPod('pod.reconnected', async () => {
      // The open was cut short by the lost channel: ask it again, journal included (#204).
      if (!ready()) {
        loadRetry()
        void open()
        return
      }
      await reopenProject()
      void refreshQuestions()
      void refreshPlugins()
    }),
    // A worktree shown besides goes by itself (state/project).
    onPod('project.closed', (e: { id: string }) => {
      if (e.id !== home()?.id) return
      toast(t('The project was closed (changed or deleted)'), 'warn')
      void goHome()
    }),
  ]
  document.addEventListener('keydown', escapeToEditor)
  onCleanup(() => {
    offs.forEach((f) => f())
    document.removeEventListener('keydown', escapeToEditor)
    closeProject()
  })

  return (
    <Show
      when={ready()}
      fallback={
        <Show when={!error() && preview} fallback={
          <div class="center-msg">
            <Show when={error()} fallback={<LoadingSteps />}>
              <p class="danger">{error()}</p>
              <button class="btn" onClick={() => void goHome()}>
                {t('Back to the projects')}
              </button>
            </Show>
          </div>
        }>
          {(s) => <ShellPreview shell={s()} />}
        </Show>
      }
    >
      <div class="app" classList={{ 'visual-focus': settings.visualFocus, 'focus-outline': settings.focusOutline, 'focus-dim': settings.focusDim, phone: phone() }}>
        <MenuBar />
        <MobileSync />
        <For each={pluginHosts()}>{(Host) => <Host />}</For>
        <SearchEverywhereHost />
        <RecentFilesHost tools={switcherTools} onTool={toggleToolFocus} />
        <ClipboardHistoryHost />
        <Show when={openItemsShown()}><Modal title={t('Open items')} onClose={() => setOpenItemsShown(false)}><OpenItems onSelect={() => setOpenItemsShown(false)} /></Modal></Show>
        <QuestionModal />
        <DiagramViewer />
        <Show when={phone()}>
          {/* One view at a time, full screen: the editor stays mounted under the tools. */}
          <div class="workbench phone-body" data-view={mobileView()} onPointerDown={trackFocus} onFocusIn={trackFocus}>
            <main class="center" data-focus="editor" classList={{ hidden: mobileView() !== 'editor' }} onFocusIn={() => setTimeout(revealCaret, 300)}>
              <EditorArea statusBar />
            </main>
            <Show when={mobileView() !== 'editor' && zoneOf(session, mobileView())}>{(z) => <ZonePanel zone={z()} />}</Show>
            {/* The mode: the menus, the open items, the two rails and the desks float over the view, glued to it. */}
            <Show when={menusShown()}>
              <PhoneOverlays />
            </Show>
          </div>
        </Show>
        <Show when={!phone() && tileMode()}>
          {/* Grid desk: the tree of tiles is the whole window (state/tiles.ts). */}
          <div class="workbench grid-desk" onPointerDown={trackFocus} onFocusIn={trackFocus}>
            <main class="center" data-focus="editor">
              <EditorArea />
            </main>
          </div>
        </Show>
        <Show when={!phone() && !tileMode()}>
        <div class="workbench" onPointerDown={trackFocus} onFocusIn={trackFocus}>
          <Rail side="left" />
          <div class="work">
            <div class="work-top">
              <Show when={shownIn(session, 'left')}>
                <ZonePanel zone="left" width={sizesFor().left} />
                <Resizer dir="x" onDrag={(d) => setSize('left', Math.max(160, Math.min(700, sizesFor().left + d)))} />
              </Show>
              <main class="center" data-focus="editor">
                <EditorArea />
              </main>
              <Show when={shownIn(session, 'right')}>
                <Resizer dir="x" onDrag={(d) => setSize('right', Math.max(200, Math.min(800, sizesFor().right - d)))} />
                <ZonePanel zone="right" width={sizesFor().right} />
              </Show>
            </div>
            <Show when={shownIn(session, 'bottomLeft') || shownIn(session, 'bottomRight')}>
              <BottomStrip />
            </Show>
          </div>
          <Rail side="right" />
        </div>
        </Show>
        {/* The status bar is the last row of the window: full width, under the bottom strip and
            the icon rails, the desks on its left. The phone keeps it inside the editor pane,
            hidden with it, and shows the desks in the floating bar of its menus mode. */}
        <Show when={!phone()}>
          <StatusBar desks />
        </Show>
      </div>
    </Show>
  )
}
