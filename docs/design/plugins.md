# Plugins

Status: **phases 1 to 3 done, phase 4 developed, phase 5 decided** (2026-10-24, [Phase 4](#phase-4-official-external-plugins): Database, Docker and the languages become external plugins; 2026-10-25, [Phase 5](#phase-5-the-kanban-and-the-ai-external): the Kanban, the Agents tool, the assistant and the doodle). Milestone *Plugins, phase 1*: the core of the plugin system (#113), then Docker (#114) and the database (#115) moved onto it, all built-in, one lineage. The core is in place (#113), and Docker (#114) and the Database explorer (#115) are plugins: phase 1 is done. Whether Git, the editor, the kanban and the assistant become plugins too is decided after Docker (see [Decisions](#decisions)). The direction was explored on 2026-10-16.

## Vision

The IDE becomes a **window manager**: the core handles the connection (pod, relay, LAN, identity), the layout (rails, tool zones, panes, tabs, desks), the settings and the **buffers**. Everything else is a plugin, enabled per project: Git, Console, kanban, Docker, database, assistant, agents, questions, conflicts, structure… Even the text editor is a plugin: the default view of a buffer, one alternative view among others (rendered Markdown, diff…).

The tools that ship with the IDE are **built-in plugins**: same manifest, same API as an external one, compiled into the binary. The API is then complete by construction, since the IDE's own tools use nothing else.

## Why the buffers stay in the core

The buffer of a file, its sync with the disk (`buffer.synced`, `fs.changed`) and its conflicts are read by the assistant, the language servers, the diff, the conflict resolution and every alternative view. The view of a buffer is a plugin; the buffer itself is not. A rendered Markdown view reads the buffer, not the disk, so it follows the edits live.

## Shape of a plugin

A folder: `plugins/<id>/` of the repository for a built-in one (#133), `~/.web-ide/plugins/<id>/<version>/` for an external one, installed from its repository ([Phase 3](#phase-3-external-plugins)):

```
plugin.json   id, name, version, apiVersion, permissions, provides / requires, contributes
web/index.js  ES module, already built, loaded by the page
bin/…         optional backend: a process speaking JSON-RPC over stdio, any language
i18n/fr.json  its own catalog (the English text is the key, as in the IDE)
```

A built-in plugin has the same shape, with its sources instead of built files: `plugin.json` and its Go package (`*.go`) at the top, `web/` (its page module, built into the chunk `plugin-<id>`), `i18n/<lang>.json` (its catalogs, #136), `e2e/` (its browser suites, found by `e2e/run.sh`), `README.md`.

- **Texts** (#136): a plugin's catalogs (`i18n/<lang>.json`, one per language of `languages.json` but English) hold the texts of its page module, of its manifest's labels and of its messages in the pod, in one file per language. Its `api.t()` / `api.tn()` look in its catalog, then in the core's (the shared texts: *Cancel*, *Save*… stay core, a plugin carries only its own). The page merges the built-ins' catalogs at build (`web/src/i18n`: the core shows the labels of their manifests before their modules load); the Go package embeds them and adds them in its `init` (`i18n.Add` of `lib/i18n`). `make test` finds a text missing from its catalog (`web/scripts/i18n-check.mjs`, `lib/i18n` tests) and a key both in a plugin's catalog and the core's.

- **Backend**: a built-in plugin implements the Go interface `plugins.Plugin` inside the pod (`plugins/<id>/*.go`, its `plugin.json` embedded, listed by `pod/plugins/builtin`): `Register(host)` adds its RPC methods, named `<id>.<method>`, and its assistant tools, each one a schema and a handler that gets the project's `runtime`; an external one is a process started by the pod on demand and stopped a while after the last window leaves, like a language server. Same contract on both transports. Go's `plugin` package is ruled out (same toolchain, same build, Linux only).
- **Front end**: the module's `activate(api)` returns the components of its contributions, by id (`tools`, `views`, `commands`). The `api` (`web/src/plugins/api.ts`): `rpc()` to its backend, `on()` for the events (`fs.changed`, `git.changed`, `plugins.changed`…), `openFile`, `openView` (a tab of one of its views, with a serializable state), `t()`, the port forwards and the app previews of the core (`forwards`, `previews`: core features any plugin may show), and components of `ui/`. Solid is shared through an import map, so a plugin does not ship its own. A built-in plugin's `web/` is imported by the bundle (`web/src/plugins/registry.tsx`), given the same `api`; it imports the API as `@ide/api`, `@ide/types`, `@ide/capabilities` (an alias of `web/src/plugins/`), and one `node_modules` at the root (npm workspaces) gives it the page's `solid-js`.
- **Example**: Previews. `plugins/previews/` (manifest, the `tunnels.*` and `preview.*` methods) and `plugins/previews/web/` (the tool). Docker was the first example (#114), until it became the external plugin [plugin-docker](https://github.com/antennae-space/plugin-docker) (#148).
- **The manifest is the pod's**: the page gets the manifests and their state on the project in `project.open`, then `plugins.changed`; the page module brings only the components.
- **Lazy loading**: only the plugins enabled on the project are loaded, which also shortens the first load (the iPhone through the relay).

## Contribution points

| Point | Notes |
|---|---|
| Tab view | `TabKind` (`state/project.ts`) becomes open: `plugin:<id>/<view>`, with a serializable state for the desk (diff, table, ticket today) |
| Alternative view | by file pattern (`openWith`), source ↔ rendered toggle or side by side; the editor is the default view of text |
| Tool | `zones.ts` takes plugin ids, each with a default zone (after the tools of the core), and keeps the place of a disabled one; a badge on the rail icon (like Problems); a tool also renders as a tile ([desks](desks.md)) |
| Assistant tools | schema + backend handler, offered to the assistant, to Claude Code (`/mcp`) and to the ACP agents from one declaration. The assistant gets those of the plugins enabled on its project; the MCP endpoint serves every project (the `cwd` comes with each call), so it filters discovery by the MCP grant and refuses a call where the plugin is disabled |
| Commands | Search Everywhere, keymap shortcuts, menus (explorer, editor, tab context menus) |
| Settings | a JSON schema rendered as a section of the settings, synced like the others |
| Languages | grammars (already one module per language), language server command, test patterns |
| Decorations | explorer badges (#121), status bar items of the focused tab or tool (#127), marks and hovers in the file view of another plugin (#187) |
| Tool menu | items added after the core items of the [options menu](../../GLOSSARY.md) (the ⋮) of a tool or of a tab of one of its views (#175): `toolMenu[toolId or viewId]()` |
| Explorer roots | a root of the Explorer and its nodes, or nodes into the root of another plugin ([explorer.md](explorer.md)): `explorerRoots`, `explorerNodes[rootId]()` |
| Tool corner | the buttons of a tool in the [corner](../../GLOSSARY.md) of the zone or of the tile that shows it, before the ⋮ (#176): `toolCorner[toolId or viewId]()` — a tool keeps no button of its own in its head |

Phase 1 opens the points the moved tools need: tool, tab view, assistant tools, commands (#113). The others open when a plugin needs them.

### MCP authorization

The pod applies the [MCP profile matrix](kanban.md#mcp-capability-profiles) to the resolved tool and its owner. It uses the same owner and tool checks for discovery and calls. Plugin enablement and capability requirements still apply to the authorized project. A manifest declaration, including an action that declares read access, does not grant MCP access.

An operator may add a `pluginTools` object to a Developer credential in `mcp-clients.json`. Map a plugin ID to a list of exact tool names. This grants the plugin the requested operation with its existing permissions on the granted main project or family. Grant it only for reviewed tools. The pod reserves the policies for the AI, Kanban, database and Docker plugins.


## Capabilities between plugins

Plugins depend on each other: Docker, Git and the kanban open consoles; the kanban needs the worktrees of Git and the conversations of the assistant. A manifest declares the **capabilities** it `provides` and `requires` (`console` provides `terminal`, `git` provides `worktrees`, `ai` provides `browser`, `kanban` requires both). Disabling a plugin on a project warns about the plugins that require it. (Not *services*: a service is an HTTP service shared between pods, see the [glossary](../../GLOSSARY.md).)

As long as Console and Git stay in the core, `terminal` and `worktrees` are provided by the core itself, so a plugin can already require them.

The assistant becomes a **consumer**: today `assistant/defs.go`, `assistant_tools.go` and `mcp_ide.go` know Docker, the consoles, the previews; tomorrow each plugin declares its tools and the assistant offers those of the plugins enabled on the project (a shorter prompt where Docker is off).

Coupling measured on the front end (imports, 2026-10-16): Docker, database, Git and Console depend on the core (`ui/`, `web/src/pod/rpc.ts`, `i18n`, `keys`, `state/project`) plus `console/consoles`, `llm/previews` or `editor/doc` only; the kanban and above all the assistant (`llm/`, which imports kanban, docker, doodle, console, editor, questions…) are the hubs. The Docker tool held the Port forwards and Previews tabs: since #114 they are a tool of the core of their own, *Port forwards and previews* (the Previews plugin since #119: `plugins/previews/web/`), also offered to plugins through the `api`.

## What Docker added to the API

Moving Docker (#114) found what the API of #113 lacked; each gap was added to the API, not worked around:

- **The calling window** (`plugins.Call.Window`): events pushed to it (`docker.log`) and streams it holds until it stops them or leaves (`Hold` / `Release`).
- **Options of a conversation** (`Call.Options`): what the page module gives for the assistant (`assistantOptions`: the Compose profiles chosen in the tool), read by its assistant tools. The MCP passes none; the tool then takes its own parameters.
- **Usage errors** (`plugins.UsageError`), counted apart by the statistics of the assistant.
- **A plain summary** of a tool result (`Result.Summary`, raw: a text to translate or a plain one).
- On the page: the plugin's **state in the desk** (`api.desk(defaults)`, saved under `plugins.<id>` of the desk; the former `docker` key is moved there), the **project** (`isLocal`), the **terminal** capability (`terminal.open`), menus, prompt and ANSI colors in `ui`.

## What the database added to the API

- **Events to every window of the project** (`Call.Emit`: `db.changed`, `db.consoleState`).
- **Coded errors** (`plugins.CodedError{Code, Data}`): `db_password` reaches the page as before, which asks the password and tries again; the core no longer knows the error of the database.
- **Tab views with their state**: `plugin:database/sql` and `plugin:database/table`, their connection, database, table and the text of a console in `tab.state` (`api.setViewState`), so the state goes with the tab when it splits or moves to another desk. A desk saved before (kinds `sql` / `table`, `sqlText`) is migrated when read.
- On the page: the **editor** (`api.editor`: `Doc`, the view of a tab, the cursor of the status bar), the **keymap** (`api.keys`; a command of the manifest has default `keys` and `replaces`, the former id whose shortcuts still apply: `sql.execute` is now `database.execute`), the **panes** (`isActive`, `activate`), `openText`, `Modal`, `pick`, `copyText`, `tn`, `fmtDate`, `ssh.info`, and the `opened` contribution (called when the project opens, after a reconnection, or when the plugin is enabled again).

## What Exec added to the API

Exec (#116) is the first plugin the rest of the IDE *uses*: a dozen parts of the page open or show consoles.

- **Capabilities are services.** The plugin providing one registers its implementation (`api.provide('terminal', …)`); the core asks `capability('terminal')` (`web/src/plugins/capabilities.ts`), another plugin `api.use('terminal')`. It is `undefined` while the provider is off, and the caller hides what needs it (*New terminal* in the tile launcher, a console tab falls back). The types of the services are the core's: `terminal` (consoles, open, show, the terminal view, navigate) and `commands` (the saved commands, their editor).
- On the pod, `capabilityOn(rt, c)`: the core tools of the assistant and the MCP that need a capability (`toolNeeds`: the consoles and saved commands need `terminal`) are offered and run only with it. They stay the assistant's: its approvals and its resume after a restart hold them, and they move with AI.
- **Namespaces** (`namespaces` in the manifest): the methods and actions of a plugin keep the names they had in the core (`console.create`, `commands.run`, `console.new`); a name with a prefix of the namespaces is taken as it is, by `Host.Handle` and by `api.rpc`.
- Events: `EmitOthers` (all the windows of the project but the caller: `console.created`) and `EmitFamily` (the main project and its worktrees: `commands.changed`).
- Page: `rpcIn` / `notifyIn` (a worktree attached to the window), a **channel** of the tunnel per terminal, `project.current` / `root` / `attached`, `showTool`, `tiles`, `theme` (font, terminal colors, tab size), `editor.View`, `keys.setDynamic` (the actions of the saved commands), `ui.WorktreeChip` and `ui.tabDrop`, the **hosts** contribution (a modal mounted by the window: the commands editor), commands with `inTerminal`.
- The console shown and the order of the console tabs moved from `session.bottom` to the desk state of the plugin (`plugins.exec`), migrated when read. The Problems tool left the console module for the core (`tools/problems.tsx`) until Languages.
- The setup command of the old kanban settings moves to the saved commands when the project opens.

## What Search added to the API

- **Search providers** (`searchProviders` contribution, `web/src/popups/searchProviders.ts`): Search Everywhere is a shell with a tab per provider (id, label, placeholder, order, `inAll`: its share of All, `delay`, `max`, `minChars`, `find`). The core gives the files, the symbols and the actions; Search gives the text. A tab whose provider is off falls back to All.
- **Tool placement**: a tool of the manifest names the tool it comes `before` in its zone by default (Search before Git, the Database explorer before the Assistant), so that a plugin keeps the place the tool had in the core.
- `api.rpc` takes an `AbortSignal`; `api.project.relPath`.
- On the pod, the plugin holds `search.grep`; `search.files` stays core (the explorer, Search Everywhere, the assistant's `find_files`), and so does the assistant's `search_text`, which moves with AI.

## What Git added to the API

- **Diff sources** (`diffSources` contribution, `web/src/ui/diffSources.ts`): the diff view is the core's, the sides of a `diff` tab come from its `source` (git when unset, as the desks saved before): `load(tab, work)`, `live`, `revision`, `label`, `Actions` (Stage / Unstage). `api.openDiff` opens a diff tab of the plugin's source.
- The **git service** (`capability('git')`): the status, its revision, the state of a file or a folder (explorer colors, Recent Files), the ignored files, the branches (project bar, kanban base), a file at a revision (the change markers of the editor).
- `worktrees` is the Git plugin's: the core provides no capability any more; *Start development* of the kanban needs it.
- The tab and the heights of the Git tool moved to its desk state (`plugins.git`, migrated).
- `fmtAgo`, `ui.FileIcon`, `project.basename`, `files.read`.

## What Previews added to the API

- **Global methods** (`Host.HandleGlobal`): a method without a project (`Call.Runtime` nil), always answered, for the home page and the pod-wide state: `tunnels.all`, `tunnels.close`, `tunnels.closeAll`, `preview.*` (a preview names its project).
- **The pod lent to built-ins** (`Host.Pod()`): the runtime of another project, the name and host of a project, events to every window or to a project, and, until #137, the pod-wide managers of the port forwards and of the previews (now the Previews plugin's). `Window.Project()`.
- **Lifecycle hooks**: `Host.OnProjectOpen(f)` (a window opens a project where the plugin is enabled: the enabled port forwards of an SSH project open) and `Host.OnWindows(f)` (the number of windows of the pod, in order: the forwards close `ForwardIdle` after the last one). The server knows nothing of the forwards any more.
- **Home contribution** (`PluginModule.home(api)`): a component of the home page, whatever the projects (the open port forwards).
- The **previews** capability (list, open, close, public, URL), used by the assistant's card, `share_preview` of the agents and the launcher of the Console; `share_preview` and `list_previews` stay the assistant's, offered with `previews` on. `api.transport.inTunnel`.
- `api.forwards` and `api.previews` (#114) are gone: the previews are `api.use('previews')`. A removal is a change of version, but no plugin outside the IDE existed yet: v1 keeps its number, this exception is the only one.

## What Languages added to the API

- **Buffer events** (`api.buffers`): the buffers of the window (`list`, `get`, `version`), and `onOpen`, `onSave`, `onClose`; the plugin announces them to the servers (`didOpen`, `didChange`, `didSave`, `didClose`), the core no longer does.
- **The active editor** (`api.editor.active()`): the text view of the active tab and its buffer, null when another editor has the focus. The code actions (`lsp.definition`, `references`, `rename`, `format`, `hover`, `nav.fileStructure`…) are commands of the plugin with the same ids (shortcuts kept), run on it; the menus offer only the actions that are there.
- The **language** capability, asked by the editor of the core: the diagnostics of a file, the files in error (`errorPaths`, which the Explorer colors with their folders), the completion (null when a file has no server: the editor offers the words of the buffer), Ctrl+click, the Problems tool. The completion widget and its helpers (`editor/completion.ts`) and the LSP text edits (`editor/textEdits.ts`) stay the editor's.
- `api.editor.serverLanguage` / `serverLanguageId`, `wordStart`, `isWordChar`, `toOffsets`, `applyToString`, `settings`; `api.project.fileUri` / `pathFromUri`; `api.files.write`; `api.notify`; `api.activeFile`.
- The tab of the Problems tool moved to the desk state of the plugin (migrated). The assistant tools `lsp_*` stay the assistant's, offered with `language` on.

## What Files and Code added to the API

- **Locked plugins** (`required` in the manifest): always enabled; `plugins.set` refuses to turn them off, Settings → Plugins shows them checked, greyed, *Always on*. Files and Code have no method of their own: the files and the buffers are the core's (`fs.*`, `buffer.*`).
- **`fileView`**: the view of the file tabs, given by Code (the editor of a file buffer, its find bar, rendered Markdown, the change markers, the editing actions while it is active). The editing kit stays the core's, shared with the SQL consoles and the docs: `Doc`, `EditorView`, the completion widget, the find bar, `MarkdownView` (`api.editor`); a view registers its editor (`api.editor.register`) for `api.editor.active()`.
- **Explorer contributions**: `explorerItems(entry)` (Exec: *Open a terminal here*) and `fileDecorations` (`ignored(paths)`, `decorate(path, dir)`: Git's colors and status letters, `state(path, dir)` deprecated since #179); the Explorer asks no other plugin. The **files** service: `reveal`, `createIn`.
- `api.buffers` (`load`, `error`, `save`, `cursor`, `saveCursor`, `target`), `api.conflicts.open`, `api.keys.actionOf` / `run`, `api.folders` (the marks of the folders), `api.explorer`, `api.recentFiles`, `api.activePath`, `api.project.name`. The folders expanded and the options of the Explorer moved to the desk state of Files (migrated).
- `api.desk().set` changes the state in place, created once from a copy of the defaults: an array pushed (the folders expanded) is seen, and the defaults are never shared.
- `api.desks` (#198): the desk shown (`current`), the key of a desk (`key(n)`, what a console carries), `list`, `add`, `onRemove(f)` (what of the plugin ends with a desk removed: the items listed in the confirmation and the end; Exec gives its consoles) and `drag(f)` (something of the plugin dragged, taken by a desk number of the bar). The `terminal` capability adds `all` (the consoles of every desk; `consoles` is the desk shown), `move(id, n)` and `toDesk(n)`.

## What Kanban added to the API

A built-in plugin from #122 to #158, then external ([The Kanban, moved](#the-kanban-moved-158)).

- **The tickets service** (`tickets`): the tickets of the project, a summary, a whole ticket with its blockers, open a ticket, the board, a milestone, an objective, start a conversation or the development of a ticket, the labels of a status and of a role, the worktree of a ticket. The assistant (the ticket part of its top bar), the Orchestrator and the project bar (the worktrees of the tickets, the ticket banner) use it, and hide their ticket parts without it.
- **The assistant and agents services**: `assistant` (the conversation shown, a new one, send, open one) and `agents` (the catalog, show a session, the stats of a ticket), which the Kanban starts its conversations and sessions through; the AI plugin provides them (#123).
- **View contributions**: `viewTitle(tab)`, the title of a tab from its state (`#126 Status bar…`), and `aloneViews`, the views alone in their tile on a desk of tiles, like a tool (the board).
- The board, ticket, milestone and objective tabs are views `plugin:kanban/<view>`, the number in the tab state; a desk saved before is migrated. The links `?ticket=`, `?milestone=`, `?objective=` open them through the service. The hosts of the plugins are mounted in a detached tool window too.
- `api.panes.closeTab`, `api.project.info` / `showWorktree`, `api.ui.Markdown` / `HelpLink`, `api.fmtSize`, `api.podPath`.
- On the pod: the methods moved to `plugins/kanban`; the core services reach it through `Pod().Services()` (store, projects, config, keeper, desks, the token and the MCP address (the assistant's model is the AI's since #138); the kanban manager is the plugin's own since #135). The `kanban_*` tools of the assistant (AI) call its exports, offered with `tickets` on; since #135 the MCP ones are its own and the AI's (`Host.MCPTool`).

## What AI added to the API

- **The AI plugin** (`ai`): the Assistant and Agents tools, the turn loop and its tools, sub-agents, the Orchestrator, compaction, doodles and the board of a conversation, speech recognition. It provides `assistant` (with `navigate`, the previous or next conversation: the side buttons of the mouse and the shortcuts, which stay the core's like those of the consoles) and `agents` (with the stats of the project, shown by the Info tool). Off: no Assistant nor Agents, `assistant.*` refused; the MCP for Claude Code stays the core's, but `request_doodle` (the doodle editor is the AI's).
- **Interface calls** (`ui.call`, answered with `ui.result`): the pod asks a window to run a tool of the interface (open a file or a diff, focus a panel, show a message, offer a preview), for the MCP and the assistant alike (`ui/uiCalls.ts`, `server/ui_calls.go`). A plugin adds its own: the **`uiTools`** contribution (AI: a page of its board, a doodle asked by an agent).
- What stays core: rendered Markdown and its diagrams in full screen (`ui/markdown.ts`, `ui/Markdown.tsx`, `ui/DiagramViewer.tsx`, now mounted by every project window), the question card of `ask_user` (`questions/AskCard.tsx`, `ask.ts`), the Questions tool.
- `api.window.detached`, `api.settings.open`, `api.plugins.assistantOptions`, `api.questions` (`AskCard`, `Form`, `formAnswerText`, `answerStrings`, `showsQuestions`), `api.editor.lineHunks`, `api.ui.openDiagram` / `Switch`, `api.project.rootOf` / `resolve`.
- On the pod: `Host.OnStart` / `OnStop` (the conversations that ran are taken back, saved when the pod stops); `Pod.Stopping`, `Plugin(id)` (a plugin uses another's exports: the AI the Kanban's), `UICall`, `AssistantTools` / `RunAssistantTool` / `AssistantToolReadOnly` (the tools of the other plugins), `Notify` (a `Note` since #135), `NoteAsks` (`QuestionsChanged` since #138), `CommandsText` / `StartSaved`, `SharePreview`; `Window.Watch` (the conversation a window shows); `Services.Models`. The kit of the tools (arguments, results, console tools, a conversation read) moved to `internal/assistant` (now `pod/assistant`, the engine of the assistant being `plugins/ai/engine` since #138), the shell commands without a terminal to `runtime` (`RunShell`, `FollowShell`), both shared with the MCP.

## Loading on demand

The page module of each built-in is a chunk of its own, `plugin-<id>` (`web/vite.config.ts`: rolldown's `advancedChunks`, only the files of the plugin's folder, without their dependencies, so what the core shares stays with it; a library only a plugin uses, such as xterm, gets a chunk loaded with it). The registry (`plugins/registry.tsx`) maps each id to a loader. The answer of `project.open` starts the loads of the enabled plugins at once, the locked ones first (`preloadPlugins`, #206), while the worktrees attach and the grammars arrive; `pluginsOpened` **activates** them once the project is open — the load and the activation are apart, and each module is activated once. A disabled plugin is never downloaded.

- A **reload asks before the answer**: `rememberWarm` keeps, in `localStorage` under `plugins.warm:<project>`, the ids of the plugins the project enabled with a page module, each external one with the version of its bundle, and `warmPluginModules` starts them at the mounting of the project window, right after the `project.open` request is sent (#206). A built-in module evaluates nothing until it is activated (its events of the pod are kept by its `on` until `bindApi`), so a chunk remembered for a plugin the project no longer enables is dead weight, never a tool. An external bundle is fetched by `fetchBundle`, which keeps one ask per plugin and reuses it: the pod answers the bundle it has *now*, so a remembered version neither runs an old bundle nor asks twice for a new one (`dropBundle` when the states say another version).
- While a module loads, its tools and its tab views show a **placeholder** (*Loading…*), not the fallback of a disabled plugin; the file tabs wait for Code.
- What asks a service as the project opens waits for it (`whenProvided`: a `?ticket=` link waits for the Kanban, `?chat=` for the AI).
- The modules subscribe to the events of the pod as they load: a gateway keeps those subscribed before the activation (the AI's `on`).
- The home page loads only the built-ins that have a part of it (`homeIds`: Previews).
- Measured by the `perf` suite (2026-10-19, local): the home page went from 1636 KB of JS (one bundle) to 827 KB; a project window with every plugin enabled still loads them all (1682 KB, about 150 ms to the editor and its tools either way), less for each plugin off (the AI 256 KB, the Kanban 127 KB, Exec and xterm 355 KB…).

## What the status bar added to the API

- **`StatusItem`**: `id`, `text`, `icon`, `title`, `testid`, and an `action` (a click) or a `menu` (its options, opened above the item). Read in a memo: an item changes with what it shows.
- **Contributions**: `fileStatus(tab)` (a file tab; the plugin giving `fileView`: Code), `viewStatus(tab)` (a tab of the plugin's views: Kanban, a ticket's status, priority and size) and `toolStatus[toolId]()` (a tool in focus, in a zone or as a tab).
- The core keeps the bar (`ui/StatusBar.tsx`): the desks on its left, the choice of the focus (`focusPart`: the active tab of the focused pane, or the tool shown in the focused zone; a phone: the editor view) and the rendering. The file items (caret, line separator, encoding, indentation, language) moved to Code (`plugins/code/status.ts`); `api.editor.cursor()` reads the caret the view sets.

## What the layout added to the API

Moving the business code into the plugins (#134, milestone *Repository layout*) found two gaps on the pod side:

- **Parts of the runtime** (`runtime.Part(key, make)`, `pod/runtime/parts.go`): the per-project state of a plugin (its manager, its connections), made on first use; a part that is a `Stopper` stops with the project (`Stop(false)`) or the pod (`Stop(true)`: what the keeper holds survives), an `Idler` is told a while after the last window left. The runtime exposes what makers need: `Emit`, `Pool`, `Store`, `SettingsID`. The language servers, the database connections and docker are parts; their packages are the `internal/` of their plugin, so nothing else can import them.
- **Capabilities on the pod side** (`pod/caps`): `Host.Provide(name, impl)` for a capability of the manifest's `provides`, `Pod.Capability(rt, name)` (nil when no plugin enabled on the project provides it); each one an interface of that file. `Language` (Languages): the `lsp_*` tools of the AI reach the servers through it; `Search` (Search, #137): the search_text tool of the AI; `Previews` (Previews, #137): share_preview and list_previews of the AI and the MCP. The AI also provides `browser`: the `mcp:playwright` tool source of the Assistant (Build mode, the `browserMCP` harness experiment).
- **The pod-wide managers leave the pod** (#137): the port forwards and the previews are the Previews plugin's; `Pod.Forwards()`, `Pod.Previews()` and `Pod.SharePreview` are gone, `Pod.Authorized` (a request with the token, for a private preview) and `Host.HandlePreview` (the previews asked through the tunnel) take their place. A removal is a change of version, but no plugin outside the IDE exists yet: v1 keeps its number, as for `api.forwards` in #119. The consoles and the saved commands stay core (`pod/console`, `pod/commands`): the Exec plugin keeps its methods and its page side, and is locked (decision 6).
- **Tools for the MCP only** (#135): `Host.MCPTool(tool)`, its name listed in the manifest's `contributes.mcpTools` (one namespace with `assistantTools`). Its `Run` gets the `MCPScope` of the call: the project of the folder of the client (`cwd`) and its main project, the ticket of the worktree, the public address of the IDE, the language of the interface; `Needs` names a capability it also needs. Refused where its plugin is disabled, like an assistant tool. The schema helpers are `plugins.MCPSchema`, `Str`, `StrList`, `Enum`. The Kanban provides its ticket tools. The AI provides `kanban_develop`, `kanban_conversation`, `kanban_reply` and `kanban_answer` with `Needs: tickets`. The core provides saved commands, IDE tools and `ask_user`.
- **The kanban leaves the pod** (#135): its package is `plugins/kanban/kanban` (not `internal/`: the AI uses its types) and its manager is made by the plugin in `Register`, closed in `OnStop`; `Services.Kanban` is gone, the AI reaches it through `Pod.Plugin("kanban")`. `Pod.Notify(Note)` sends any push notification (kind, path, tag, urgency, texts per language) and replaces `Notify(asks, …)` and `NotifyFeedback`: the AI and the Kanban write their texts, the server only sends. The `OnStop` hooks run the last registered first, so a plugin stops before those it uses. The migration of the old kanban setup setting into a saved command is the plugin's (`OnProjectOpen`, and before a worktree is set up). Removals again, kept in v1 as in #119 and #137.
- **ACP Assistant delegation** (#286): the pod authenticates the project and ACP parent of the managed Developer credential and passes them to the AI plugin. The AI plugin checks ownership for Assistant and linked ticket calls. It uses the existing conversation store and turn loop. See [the delegation contract](kanban.md#acp-assistant-delegation).

- **The AI leaves the pod** (#138): the plugin makes the model servers and the conversations (`llm.Manager`, with the keeper relay of the answers being written) in `Register` and closes them in `OnStop`; the sessions of the Agents tool are a part of the runtime of a local project, made when a window opens it or on first use. The core reaches them through hooks only: `Host.Questions(source)` (the Questions tool lists and answers the questions of a source; `plugins.Question` and `plugins.Option` are core types), `Pod.QuestionsChanged(project, asked)` (in place of `NoteAsks`), `Host.Vault(map)` (a map of the synced vault: the AI's `llm`, the API keys; the database secrets stay core), and the `agents` capability (`caps.Agents`: the Kanban gives a ticket to its development agent, finds its session, purges the sessions of a removed worktree, reads the time of the conversations). `Services.LLM`, `ChatLoc`, `AgentsMCP`, `runtime.Agents` and `Pod.NoteAsks` are gone (removals kept in v1 again); `Services.Version` is new. The packages move with it: `plugins/ai/llm`, `plugins/ai/acp`, `plugins/ai/engine` (the conversation, the prompts, the tools of each mode, the sub-agents, out of `pod/assistant`, which keeps the tool kit) and `plugins/ai/internal/stats`; the first three are not `internal/`, since the tests through the RPC of a whole pod set fake model servers and read the conversations.

## What Services added to the API

The shared services (#78, `plugins/services`, relay.md *Services*) are pod-wide like the previews, and talk to the other pods: two points of the core, which keeps the connection.

- **The routes of the pods** (`Host.HandlePeer(h)`): the requests the other pods of the account send to `/_peer/<plugin id>/` (prefix stripped). The core lets through a pod that proved its certificate on the transport only — a LAN link (`lan.Manager`) or the handshake of a pod-to-pod WebRTC tunnel (`relayclient`) — and puts it in the context (`identity.PeerOf`); a window of the pod's own origin (token and all), a browser, a token are refused (403), and a gateway never forwards `/_peer/` (`lan.PodsOnly`): the end pod would take the browser for the gateway. Through WebRTC an answer streams on its `http:<n>` channel; a `conn:<n>` channel carries a byte stream of HTTP/1.1 for these routes only, so a WebSocket goes through (`pod/server/peer.go`).
- **Reaching another pod** (`Pod.Peers()`, #79): `Transport()` sends a request to `http://<device key>/_peer/…` of another pod of the account — the LAN when it is a peer this pod dialed, else pod to pod through the relay (`multipod.PeerClient`: one tunnel per pod, opened at the first request, closed after 10 minutes with no connection), chosen per request; `Route(key)` (`lan`, `relay-direct`, `relay-turn`, `idle`, with the addresses of the pair), `List()` (the pods with what they advertise). The pod that serves knows the route of each request too (`tunnel.RouteOf`).
- **What a pod advertises** (`Host.Advertise(name, f)`, `Pod.AdvertiseChanged()`): a part of what the other pods know of it, under `advertised.<name>` of its encrypted project list (`multipod.List`) and of the `$info` of its LAN links (`lan.PeerView.Advertised`); published again on a change (the list debounced, the LAN peers told at once).

## What Explorer decorations added to the API

The decoration of a path in the Explorer was one string (`state(path, dir)`, a class on its name): it could not hold a status letter, a category, nor a background. #179 splits it into **channels**, each one shown in its own place of the row.

- **`FileDecoration`** (`web/src/plugins/types.ts`): `state` (color of the name, `git-modified`…), `badge` (letter at the end of the row), `kind` (`test` | `library` | `manifest` | `ignored` | `marked`), `tint` (family of the background of the row: `--tint-test`… in `styles.css`), `label` (text after the name, “library root”). All optional: a plugin answers only for what it knows.
- **`FileDecorations.decorate(path, dir)`** replaces `state(path, dir)`, kept as a deprecated alias: the core folds a `state()` answer into the `state` channel, so a plugin built before #179 (and every installed external one) still colors the tree. **`apiVersion` stays 1**: `decorate()` is an addition, not a change of what follows.
- **The core merges** (`web/src/plugins/decorations.ts`): `decorateEntry(path, dir)` walks the decorations of the enabled plugins and takes the first value of each channel — Git fills `state` + `badge`, Files fills `kind` + `tint` + `label` from the marks of the folders. `decoratePath(path, dir)` adds what the core knows (`error`) and answers `api.explorer.decorate(path, dir)`; `api.explorer.decorations()` still gives the raw list (its `ignored()` is async, the others are not).
- **What Files puts in `kind` + `tint` + `label`** (#182, `plugins/files/web/tints.ts`): built-in rules, the first one that answers wins, and the own answer of an entry beats what its folder passes down. 1. its **name**: a test pattern (`*_test.go`, `*.test.*`, `*.spec.*`, `test_*.py`, `*Test.php`, `*Test.java`, `*_test.rs`) → `test`; a manifest or config file (`package.json`, `go.mod`, `composer.json`, `tsconfig.json`, `Makefile`, `compose.yml`, `.env*`) → `manifest`; the name of a **library root** (`node_modules`, `vendor`, `.git`, `.venv` / `venv`, `dist`, `build`, `target`, `out`, `Pods`, `__pycache__`, `.terraform`, `coverage`, at any depth) → `library` with the label *library root*. 2. the **mark of the folder itself** (`source` → `marked`, `tests` → `test`, `excluded` → `ignored`, with the label of the mark). 3. the mark of the **nearest marked folder above** it (`markOf(path)`, `web/src/state/folders.ts`, next to `mark` in `api.folders`). 4. the git-ignored set, which the Explorer reads itself. No rule: the row inherits what its folder has. Each family is switchable from the ⋮ of the Explorer (*Row tints* submenu, saved in the desk: `tintTests`, `tintLibrary`, `tintManifests`, `tintMarks`, `tintIgnored`); a family switched off answers nothing, so the row falls through to the next rule or to the inherited one — the switch acts on the tint and the label only (an ignored file keeps its dimmed name, an excluded folder is still hidden by its own option).
- **Inheritance is the core's**: a plugin answers on the folder only; the Explorer passes `kind`, `tint` and `label` down to its content, as it already did for `ignored` and `excluded`. The own value of an entry wins over the inherited one.
- **What Git puts in `state` + `badge`** (#180): `git status` has two columns, the **worktree** and the **index**; `state.ts` reads them apart (`workOf`, `indexOf`) and answers the color of the stronger one — `conflict`, `untracked`, `deleted`, `added`, `modified` (worktree), `staged` (index only) — and the letter with the arrows (`M↓`, `M↑`, `M↓↑`, `A↑`, `D↓`, `U`, `C`). The `git` service exposes them as `fileState` / `fileBadge` / `dirState` / `dirBadge`; a folder takes the state of its content and the arrows of the changes found below it. The Explorer renders the letter (`git-*` class on `.tree-badge`), Git never writes text into a name.
- **The rendering** (#183): every tree draws its file rows with the **shared file row** (`web/src/ui/FileRow.tsx`, given to the plugins as `api.ui.FileRow`) and asks the same resolver, `decoratePath(path, dir)` (`web/src/plugins/decorations.ts`, `api.explorer.decorate`) — the merged channels plus `error`, the mark of the language servers. The Explorer, Recent Files (`web/src/popups/RecentFiles.tsx`), the Commit tree (`plugins/git/web/FileTree.tsx`) and the file rows of Search (`plugins/search/web/GlobalSearch.tsx`) thus show the same color, letter, label, tint and sign for a file; each keeps its own handlers and its own slots (`icon`, `after`, `end`). `styles.css` holds one block for all of them: the tint on the row (`[data-tint]`, a `color-mix` wash given no specificity by `:where`, so `:hover`, `.selected` and `.active` keep their background), the state on `.tree-name`, `.tree-label` after the name, `.tree-badge` at its end, each Git color defined once as a `--git-*` variable. **The error of a file is not a channel** (#181, #184): Languages exposes `errorPaths()`, the core builds from it the set of the files in error and of each folder above (`errorMarked()`), the row puts an *error sign* (`.tree-error-sign`, a red `alert` icon) in its right column, next to the status letter, and the Explorer alone asks for the red wavy underline under the names (`.has-error`, written after the Git states — the Git color of the name is kept).
- `fileDecorations` stays a **built-in** contribution: `SandboxContributions` (external plugins) has views, commands and services only; the SDK needs no change until we open it.
- **A menu of a menu**: a `MenuItem` may carry `items` (#182) — the core renders it as a submenu opened at the right edge of the item (hover or ArrowRight, ArrowLeft / Escape back to the menu). A `toolMenu` uses it for a family of options, like the *Row tints* of the Explorer.

## What the Explorer roots added to the API

The Explorer showed the files of the project only. #239 opens it to every tool ([explorer.md](explorer.md)): a plugin gives **roots** (`explorerRoots`: `id`, `label()`, `icon`, `order`, `nodes()`) and puts **nodes** into the root of another one (`explorerNodes[rootId]()`). `api.explorer.roots()` merges them; the Explorer of Files orders them by the desk, hides the empty ones and draws them in its flat list, the project root among them. A node (`ExplorerNode`) is data: its label, icon, `path` (a file), `children()`, `project`, `desk`, `badge`, `dimmed`, `open()` and `menu()`; the Explorer draws its tags, asks before a switch of worktree, and keeps the open nodes in its desk. The shared file row takes drag handlers for the roots (`draggable`, `onDragStart`…). `apiVersion` stays 1.

An **external** plugin (#244) declares its roots in its manifest (`contributes.explorerRoots`: `id`, `label` from its catalogs, `icon`, `order`) and the roots of others it fills (`contributes.explorerNodes`: `scratches`). Its frames push the nodes as plain data, `ide.setExplorerNodes(root, nodes)` (`SandboxExplorerNode`: `open` says a double click comes back; `menu` holds tool menu items; `path` is relative to the project), clamped by the page (200 nodes, 4 levels, short texts) and kept per frame (`web/src/plugins/externalExplorer.ts`): a tab view of each console gives its own, and they go when the frame stops. A double click or a choice of the menu goes back to that frame (`ide.onExplorer`: `{root, node, item?}`). A root it does not name is refused. Its node ids are scoped by the plugin (`<plugin>:<id>`); siblings with the same id, pushed by several frames, are one node with the children of all (each console tab gives its console under the node of its connection). `register({ background })` runs once in its background frame, which starts at the activation when the manifest has either field: the place for nodes that live with the project. Only the active tab of a pane is mounted, so a hidden tab has no frame: `ide.onViewTabs(f)` gives the background frame the tabs of its views open on the desk shown (`{view, key, title, state}`, again at each change), and `ide.closeViewTab(view, key)` closes one; `ide.setViewTabTitle(view, key, title)` names one (a console renamed from its node). The SQL consoles of plugin-database are listed that way.

## What the editor decorations added to the API

The file view is Code's (`fileView`); another plugin could not mark it. The **`editorDecorations`** contribution (#187) is what a plugin gives that view, read per file tab: the debug host is its first user ([debug.md](debug.md#in-the-editor)).

- **`EditorDecorations`** (`web/src/plugins/types.ts`), each provider given the path of the file and read in an effect (it may follow the plugin's state): `gutter(path)` (marks in the lane of the gutter: `id`, `line`, `class`, `title`), `lines(path)` (a class on a whole line: the execution line, the line of the selected frame), `widgets(path)` (text at the end of a line: an inline value), `gutterClick(path, line, e)`, `gutterMenu(path, line)`, `menu(path, offset)` (items of the context menu of the text), `hover(path, offset)` (a tooltip: `text`, or `content` drawn by the plugin, which may hold a tree), and `moved(path, marks)` (an edit changed the line of these ids, or removed them).
- **`undefined` vs `[]`**: a provider that answers `undefined` does not decorate that file; `gutter()` answering `[]` decorates it with no mark. The lane exists only for a decorated file, and the gutter widens only then — a window where no plugin decorates costs nothing.
- **The rendering** (`web/src/editor/view.ts`): a **decoration lane** in the gutter, left of the numbers and right of the change markers (`ed-decos`), a layer of full-width rows under the text (`ed-lineclasses`), and widgets placed after the end of their line (`ed-widgets`), like the placeholders of the folds. All are virtual: only the rendered lines get an element, and each one spans the rows of its line (soft wrap) or is skipped (a folded line). A click anywhere in the lane reaches `gutterClick`, mark or not; a right click reaches `gutterMenu`. The hover of the text asks the diagnostics first, then the providers, after the same delay.
- **They follow the edits**: like the change markers, the marks move with the lines (a line inserted above pushes them down), and one whose line lost its content is dropped; `moved` reports the new lines (or the removal) to the plugin, which keeps its own list. Ids are scoped per plugin by Code (`<plugin>:<id>`), lines are 0-based.
- **A plugin styles its own classes** (its own CSS, as Previews does for xterm); the core gives the lane, the rows and the widget their place, and a muted italic look.
- `editorDecorations` is a **built-in** contribution, like `fileDecorations`: an external plugin gets a sandbox bridge for it later. The fixture is the test plugin Hello on `deco.txt` (suite `decorations`).
- The rows of the plugins are drawn over the current line (#189): the execution line shows on the caret's line.

## What the Debug tool added to the API

The page of the Debug plugin (#189, [debug.md](debug.md#the-debug-tool)) needed three points of the `api`, open to every plugin: `api.settings.values()` (the values of its own settings, `contributes.settings`, with their defaults; `stored(key)` and `store(key, value, label)` read and write a value it edits on its own page, not declared, in the same synced settings: the aliases of the AI, #229), `api.hideTool(tool)` (closes the zone of one of its tools when it shows it: the tool closed at the end of a session) and `api.toolShown(tool)`. The menu bar has a **Run** menu for the commands `debug.*`, hidden while no action of it exists (a menu shows only when one of its actions does).

## API v1

Frozen with #118: `apiVersion: 1` in every manifest. An addition keeps v1; a removal or a change of what follows is a new version.

**Manifest** (`plugin.json`): `id`, `name`, `version`, `apiVersion`, `required`, `permissions` (for an external plugin, grant names: `files:read`, `files:write`, `net`, `exec`, `core:<method>`), `provides` / `requires` (capabilities), `namespaces` (prefixes of its methods and actions besides its id), `ide`, `plugins` and `assets` (an external plugin, #128), `contributes`: `tools` (`id`, `label`, `icon`, `zone`, `before`), `tabViews`, `assistantTools`, `mcpTools` (#135), `commands` (`id`, `label`, `category`, `keys`, `replaces`, `inTerminal`).

**Pod** (`pod/plugins`): `Plugin{Manifest(), Register(Host)}`; `Host.Handle(method, handler)`, `Host.HandleGlobal`, `Host.AssistantTool(tool)` (`ReadOnly` since #253: it runs without asking in a tainted conversation; an action of an external plugin is `ReadOnly` when its access is `read`, its other tools are not), `Host.MCPTool(tool)` (#135), `Host.Pod()`, `Host.OnProjectOpen`, `Host.OnWindows`, `Host.OnStart`, `Host.OnStop`, `Host.Provide` (#134), `Host.HandlePreview` (#137), `Host.Questions`, `Host.Vault` (#138), `Host.HandlePeer`, `Host.Advertise` (#78); `i18n.Add` (#136, `lib/i18n`: the catalogs of a plugin); `Pod.Capability` (#134), `Pod.Notify(Note)` (#135), `Pod.QuestionsChanged` (#138), `Pod.AdvertiseChanged` (#78), `Pod.Peers` (#79); a `Call` carries the `Runtime` of the project, `Params`, `Lang`, the `Window` (push, held streams), `Emit` / `EmitOthers` / `EmitFamily`, the `Options` of a conversation; `Result`, `UsageError`, `CodedError`.

**Page** (`web/src/plugins/api.ts`): `rpc` / `rpcIn` / `notify` / `notifyIn` / `channel`, `on`, `t` / `tn` / `fmtDate` / `fmtAgo`, `project`, `files`, `buffers`, `activeFile`, `ssh`, `desk` (its state in the desk), `provide` / `use` (capabilities), `showTool`, `tiles`, `theme`, `openFile` / `openView` / `setViewState` / `openDiff` / `openText`, `panes`, `editor`, `keys`, `transport`, `ui` (with `FileRow`, the shared file row of every tree, #183), `explorer.decorate(path, dir)` (#179, the merged decoration of a path, with `error` since #183), `folders.markOf(path)` (#182, mark of the nearest marked folder above). The module's `activate(api)` returns its contributions: `tools`, `views`, `fileView`, `commands`, `hosts`, `searchProviders`, `diffSources`, `explorerItems`, `fileDecorations` (`ignored`, `decorate`; `state` deprecated), `editorDecorations` (#187: `gutter`, `lines`, `widgets`, `gutterClick`, `gutterMenu`, `menu`, `hover`, `moved`), `assistantOptions`, `viewTitle`, `aloneViews`, `fileStatus`, `viewStatus`, `toolStatus`, `toolMenu`, `toolCorner`, `uiTools`, `opened`; its `home(api)` a part of the home page.

**Capabilities**: on the pod, the interfaces of `pod/caps` (`Language`, `Search`, `Previews`); on the page, `terminal` and `commands` (Exec), `git` and `worktrees` (Git), `previews` (Previews), `language` (Languages), `files` (Files), `tickets` (Kanban), `assistant` and `agents` (AI), their types in `web/src/plugins/capabilities.ts`.

## Decisions

Taken on 2026-10-19:

1. **Trust**: built-in plugins are trusted code, with their permissions declared in the manifest. Phase 1 has only built-in plugins, so nothing is installed yet. *Superseded for external plugins on 2026-10-20*: they are confined, views and backend ([Phase 3](#phase-3-external-plugins)).
2. **SSH projects**: the backend of a plugin runs on the pod and reaches the project through `runtime` (local or SSH), as the assistant tools do. A `runsOn: "target"` may come later.
3. **Install**: not in phase 1. A plugin is enabled or disabled per project in *Settings → Plugins*, saved in `.ide/plugins.json` of the main project (`{"disabled": ["docker"]}`): every other plugin is enabled, so a new built-in shows on every project.
4. **Developing a plugin**: not in phase 1. Loading from a folder with hot reload comes once the API is stable.
5. **How far**: step by step. Phase 1 is the core, Docker, then the database. After it: everything becomes a plugin ([Phase 2](#phase-2-everything-is-a-plugin)).

Added on 2026-10-23, at the end of the *Repository layout* milestone:

6. **How far, answered**: not everything. **Explorer, Editor and the consoles stay core and locked** — `pod/console` and `pod/commands` stay packages of the pod, the Exec plugin keeps its page side, its `console.*` / `commands.*` methods and is `required` like Files and Code; the rest of the business code is in plugins (`plugins/search`, `plugins/previews`, languages, database, docker…). Security does not depend on this split: built-in plugins are trusted code and external ones are confined (phase 3), but keeping the terminal in the core means no external plugin can ever provide it.

## Phase 2: everything is a plugin

Decided on 2026-10-19, once Docker and the database had proved the API (decision 5 answered: yes). The core keeps the window manager: connection, layout, desks, tabs, settings, keymap, buffers and their sync, conflict resolution, help, the plugin registry; plus **shells** that plugins feed:

- **Search Everywhere** is a shell; each plugin contributes a **search provider** (files, symbols, actions, text, tickets…), a new contribution point (#117).
- **The diff view** is generic (two texts, or a change); Git, the kanban and the assistant give it their content (diff sources, #118).
- **Questions** stays in the core: the assistant, the agents and `ask_user` of the MCP all use it.

The plugins, grouped by domain (one plugin, several tools and views), in their order (milestone *Plugins, phase 2*: #116 Exec, #117 Search, #118 Git, #119 Previews, #120 Languages, #121 Files and Code, #122 Kanban, #123 AI, #124 loading on demand, #125 semantic search):

| Plugin | Tools and views | Provides / requires |
|---|---|---|
| Exec | Console tool (terminals, tasks), project commands (#116, done; locked, #137) | provides `terminal`, `commands` |
| Search | Search tool (text, regex), the text provider of Search Everywhere (#117, done) | provides `search` (the search_text tool of the AI, #137) |
| Git | Git tool, git content of the diff view (#118, done) | provides `worktrees`, `git` |
| Previews | Port forwards and previews tool (#119, done) | requires `terminal`, provides `previews` |
| Languages | language servers, Problems, Structure (its tree, its ⋮ menu, its sort, its exported / private lock, its Speed Search filter, its caret follow and its package view), the Symbols provider (#120, done; its look, #169; its locks, #170; its filter, #171; its package view, #172) | provides `language` |
| Files | Explorer, file provider (locked, #121, done) | provides `files` |
| Code | file editor, the default view of a text buffer (locked, #121, done) | |
| Kanban | Kanban tool, board, ticket, milestone and objective views (#122, done; its store and its MCP ticket tools, #135; its assistant tools are the AI's) | provides `tickets`, requires `terminal`, `worktrees` |
| AI | Assistant, Agents, doodles, whiteboard (#123, done) | provides `assistant`, `agents` |

- **Locked plugins** (`required` in the manifest): Files and Code cannot be disabled, nor Exec since #137 (decision 6), nor Services (#78: pod-wide, nothing to turn off in a project); Settings → Plugins shows them checked and greyed.
- **Languages apart from Code**: the editor without language servers (a slow SSH project).
- `apiVersion: 1` is frozen after Git ([API v1](#api-v1)).
- Then the **page modules load on demand** (`import()`, #124, done): a disabled plugin is not downloaded ([Loading on demand](#loading-on-demand)).
- A **semantic search** (embeddings by a local model) is a new provider of Search, after the move.

## Migration order

One ticket per step, the e2e suites of the moved tool passing before each merge:

1. Core: manifest, registry, capabilities, open zones and tab kinds, assistant tools from the plugins, per-project enabling. *(phase 1, #113, done; proved by the test plugin `hello`)*
2. Docker: the least coupled, it proves the API. *(phase 1, #114, done)*
3. Database *(phase 1, #115, done)*, then Console (the `terminal` capability).
4. Git (the `worktrees` capability), then the editor and rendered Markdown as views of a buffer.
5. Kanban, then the assistant last.

`apiVersion: 1` is frozen after Git (#118, [API v1](#api-v1)).

## Phase 3: external plugins

Decided on 2026-10-20 (milestone *Plugins, phase 3*, #128-#131). Built-in plugins stay trusted code in the bundle and the pod; an **external plugin** is installed from its own repository and **confined from the start**, views and backend, a model stricter than Zed's.

### Why confined

A plugin of this IDE reaches more than the machine it runs on. The pod's device key (`~/.web-ide/device.key`) lets its holder pass for the pod with the relay and the pods of the LAN, which open their terminals to it; `secrets.json` holds the API keys of the vault. In the browser, the device key is non-extractable but **usable** by any script of the origin while the session is unlocked (an hour after its last use, [relay](relay.md)), and a window on `127.0.0.1` holds the terminals of every LAN pod without a passkey. VS Code, PhpStorm (unconfined) or Zed (WebAssembly, but native language servers unconfined) risk one machine; here, one plugin risks every machine of the account.

| Part of a plugin | What a hostile one gets, unconfined | Severity |
|---|---|---|
| Backend `bin/` | the machine as the user, the pod's key (so the other pods), the vault, `~/.ssh`; lasts after the IDE closes | critical |
| View on the origin, `127.0.0.1` | every LAN pod: terminals, files, power, no passkey | critical |
| View on the origin, relay | every pod of the account while the session is unlocked, plus a fake passkey prompt | high to critical |
| View in a sandboxed iframe | what its grants allow, through the proxy | low |
| Manifest, catalogs | data only | very low |

### Source, versions, lock

- **One git repository per plugin**, one semver tag per version. Its `plugin.json` adds to [API v1](#api-v1): `ide` (a semver constraint on the IDE, `^1.24`), versioned requirements of other plugins (`"plugins": {"git": "^1"}`), besides the capabilities, and `assets`.
- **Release assets**: the tag carries one archive per architecture (`linux-amd64`, `linux-arm64`): `plugin.json`, `index.js` in `web/`, built as one file (its own Solid and CSS), `bin/` when it has a backend, `i18n/`. No compiled code in the repository, no toolchain on the pod.
- **Resolution like Composer**: the pod lists the tags (`git ls-remote --tags`), takes the highest matching the constraint and compatible with the IDE, the API and the installed plugins, downloads the asset of its architecture and checks it.
- **The lock** (`~/.web-ide/plugins.lock`): per plugin its URL, constraint, version, asset sha256 and grants. **Per pod, not synced**: a project opened on a pod lacking one of its plugins says so. A locked version is never downloaded again under the same tag: an asset whose hash changed is refused.

### Grants

The manifest's `permissions` become **grants**, accepted one by one by the user at install, asked again when an update adds one, revocable in *Settings → Plugins*: the project's files (read, or read-write), network, core methods it may call (`fs.read`, `openFile`…), running programs. Without a grant, the backend and the view are refused at the boundary, not by the plugin's goodwill.

### Sandboxed views

- An `<iframe sandbox="allow-scripts">` without `allow-same-origin`: an **opaque origin**, so no access to the page, IndexedDB, `localStorage`, cookies, the Service Worker or the top navigation.
- The page fetches the bundle itself (through the tunnel on the relay origin: the Service Worker does not serve an opaque origin) and injects it as `srcdoc` with a CSP `default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: blob:; connect-src 'none'`: no network, so nothing it is given can leave. A plugin needing the network asks its backend.
- One `MessageChannel` carries a **sandbox API**, a serializable part of the page API: `rpc` (its own `<id>.*` methods and the granted core ones), `on`, `openFile`, `openView`, `setViewState`, `t`, `toast`, the theme tokens, the shortcuts and the focus relayed. No shared `ui/` components; nothing drawn outside its frame.
- Contribution points open to external plugins: tools, tab views, commands, settings, assistant tools; the others open when one needs them.

### Confined backend

- `bin/` is started by a re-exec of the pod (`web-ide-pod plugin-exec`) that applies **Landlock** (files: its folder read-only, the project as granted, nothing else; so neither `~/.web-ide/` nor the home) and **seccomp**, then execs it; TCP connect and bind only with the network grant (Landlock network rules). Its children inherit the confinement.
- JSON-RPC over stdio, the same contract as `plugins.Plugin`; started on demand, stopped a while after the last window leaves, like a language server.
- A kernel without Landlock refuses to start it: no unconfined fallback.

### Steps

1. Install from a git repository (#128): resolution, assets, lock, *Settings → Plugins* (install by URL, update, remove, grants); listed, not runnable yet.
2. Sandboxed views (#129): the first usable external plugin, UI only.
   Done in #129: an external plugin used by the project and installed is enabled (its `provides` were not given to the others until #155, its `requires` must be there). The page gets the `index.js` of its `web/` folder (at most 5 MB) and its catalogs over HTTP (#208), under the base of the page: `GET /_plugins/<id>/<version>/index.js` and `/_plugins/<id>/<version>/i18n.json` (the catalogs of its languages), with the cookie of the window or through the tunnel like the rest of the app (`pod/server/plugin_files.go`). Only the installed version is found, so the files are `immutable`, gzipped once in memory, and the Service Worker of the relay keeps them across loads and releases. A page asks `plugins.bundle {id}` over the WebSocket when the version it knows is not the installed one, or when the pod is older and answers its page there; a page before #208 asks it at every load. The core builds its module (`web/src/plugins/external.tsx`): each tool and tab view a frame, its commands in a hidden frame made on the first one; the registry, the zones of its tools and the placeholders are the built-ins'. A frame's `srcdoc` (`web/src/plugins/sandbox.ts`) is its CSP, the theme as CSS variables (sent again when it changes), the bootstrap, then the module, which calls `ide.register({views: {id: (el, ide) => …}, commands: {id: (ide) => …}})`. The sandbox API in the frame: `ide.view` (`{id, state}`), `rpc`, `on`, `openFile`, `openView(view, state, title)`, `setViewState(state)`, `t` / `tn` (its own catalog), `toast`, `theme` / `onTheme`, `lang`. The page answers on the frame's `MessagePort` and is the boundary: `rpc` to its `<id>.*` methods, or a core method with the grant `core:<method>`; `on` to its namespace only; the keys with a modifier, Escape and F1-F12 relayed to the keymap while the frame has the focus. A frame moved in the page loads again and gets a new channel. A tool or a tab view hidden then shown again is a new frame: the bootstrap reports its scroll and gets it back in `init` (`web/src/ui/scrollMemory.ts`), as for the core's views. On the relay origin the app is itself a frame of the bootstrap page, which a plugin's frame reaches as `window.top`: the bootstrap page hears the app's frame only. Settings: no contribution point yet, for any plugin.
3. Confined backend (#130), alongside #129.
   Done in #130. The manifest names it, `backend: "bin/<name>"` (an executable of the archive, checked at the install), and describes its assistant tools in `contributes.toolSchemas` (description, properties, required: listed without starting it; MCP-only tools from #156). `pod/plugins/confine` is `web-ide-pod plugin-exec`: on one locked thread, no new privileges, Landlock (the best ABI of the kernel; read and run the plugin's folder, `/usr`, `/lib*`, `/bin`, `/sbin`, `/etc`, `/proc/self`; read-write its data folder `<data>/plugin-data/<id>/`, which is its `HOME` and `TMPDIR`, and `/dev/null` and the random devices; the project read with `files:read`, read-write with `files:write`; TCP bind and connect handled unless `net`, from ABI 4; abstract unix sockets and signals scoped from ABI 6), then seccomp (the arch checked; EPERM for the sockets `AF_UNIX`, `AF_NETLINK`, `AF_PACKET`, and `AF_INET*` without `net`; ptrace, process_vm, mounts, namespaces (unshare, setns, clone with their flags; clone3 answers ENOSYS), bpf, perf, modules, kexec, keys, userfaultfd, io_uring), then `execve` of the backend with a clean environment. `pod/plugins/backend` speaks JSON-RPC 2.0 over its stdio, one message per line (8 MB at most): the pod asks `initialize {apiVersion, plugin, version, grants, project: {id, root, local}}`, `call {method, params, lang}`, `tool {name, args, lang}` (answered `{content, summary, error}`), `shutdown`; the backend asks `core {method, params}` (the pod runs that method of the core in the project, with the grant `core:<method>` only) and sends `emit {event, data}` (its `<id>.*` events, to the windows of the project). One process per plugin and project, a runtime part `ext:<id>` (`pod/server/handlers_plugins_backend.go`): started on the first call, stopped with the project and when it is idle, stopped when the plugin is updated or removed; a call waits two minutes at most; three deaths in a minute leave it off until the project opens again; its error output goes to `backend.log` of its data folder (1 MB). An unknown `<id>.*` method of an enabled external plugin goes to its backend; its assistant tools join the built-ins' for the assistant and the MCP. A project over SSH is reached through the core calls (the backend runs on the pod). A kernel without Landlock: the call says so, nothing starts.
   Done in #128: `pod/plugins/install` (`semver.go` constraints `^ ~ >= > <= < =`, `*`, `||`, a bare version; `resolve.go` `git ls-remote --tags` then the `plugin.json` of a tag by a shallow clone, the first fitting the IDE, the API and the installed plugins, else the reason of the highest; `install.go` the archive of the architecture over https (http only to 127.0.0.1 in the tests), at most 100 MB, its sha256 against the lock, extracted with only files, folders and links staying inside, its `plugin.json` equal to the tag's, then `<data>/plugins/<id>/<version>/`; `lock.go`). The RPCs: `plugins.resolve {url, constraint}` → `{url, tag, version, manifest, grants}`, `plugins.install {url, constraint, version, grants}`, `plugins.update {id, grants?}` (answers the version and the new `grants` to accept, or `upToDate`), `plugins.remove {id}`; each sends `plugins.changed` to every open project. The lock: `{"plugins": {id: {url, constraint, version, sha256, grants}}}`. `.ide/plugins.json` gains `external: {id: url}`, the external plugins a project uses; a `State` gains `external {url, version, grants, installed}`; enabled from #129 when the project uses it.
4. Grants enforced end to end (#131)
   Done in #131: grants revocable in *Settings → Plugins* (`plugins.grants`: the lock, the registry, the backends started again; the frames check the current grants); `plugins.host` tells the Landlock ABI of the pod; the example [plugin-greet](https://github.com/antennae-space/plugin-greet) (its own repository, a release workflow per arch; `hello` stays the core's test plugin); the how-to [Write a plugin](../howto/write-a-plugin.md). `core:<method>` is needed for every core method, `fs.*` included.

## Phase 4: official external plugins

Decided on 2026-10-24 (milestone *Plugins, phase 4*). Phase 3 proved that an external plugin can be installed and confined with `plugin-greet`; phase 4 proves the API on real tools, and gives the ecosystem its first bricks and examples: **Database, Docker and the language servers leave the repository**, each for its own repository in the GitHub organisation [antennae-space](https://github.com/antennae-space). What they lack becomes API, open to every external plugin, as phases 1 and 2 did for the built-ins.

### What leaves, what stays

| Today | Phase 4 | Why |
|---|---|---|
| Database (`plugins/database`, removed in #144) | [plugin-database](https://github.com/antennae-space/plugin-database), external and official (#144, done) | a tool with a UI, a backend, secrets and AI tools: the full API |
| Docker (`plugins/docker`, removed in #148) | [plugin-docker](https://github.com/antennae-space/plugin-docker), external and official (#148, done) | a backend reaching a socket of the system, a terminal fed by a plugin |
| Languages (`plugins/languages`) | stays built-in: the **language host** | the LSP client, Problems, Structure, the Symbols provider |
| The servers of `Defaults` (`plugins/languages/internal/lsp/lsp.go`, removed in #149), the grammars (`web/src/editor/grammars`) | **language packs**, external, one per language: `lang-go` (#146), `lang-php`, `lang-python`, `lang-typescript` (#149), all done | data and a server to run, no UI |
| AI (`plugins/ai`) | stays built-in in phase 4; external in [phase 5](#phase-5-the-kanban-and-the-ai-external) | it reads the kanban, runs the tools of the other plugins, calls the windows (`ui.call`), runs the ACP agents, which cannot run confined: phase 5 has the core run them |

Explorer, Editor and the consoles stay core and locked (decision 6). Later, on the same model: a **debug host** (a DAP client, built-in) fed by the packs' debug adapters ([debug](debug.md)), `plugin-adb`.

### Official plugins

The external plugins of the organisation are **official**: installed by default on a new pod and used by every project unless disabled, so a pod keeps its Database and Docker tools after the move. The pod release embeds their archives, with their sha256, so the first boot needs no network; an update comes from their repositories like any external plugin. They are confined like the others: official means trusted to be installed, not trusted to run unconfined.

Done in #142:

- **The list**: `pod/plugins/official/official.json`, per plugin its repository, the constraint of its updates, the version this IDE ships and the sha256 of its archive per architecture. The release workflow runs `scripts/official.mjs linux-<arch>` before the `go build` of each Linux arch: the archives of the list (the address of its `plugin.json` at the tag), their sha256 checked, go to `pod/plugins/official/archives/current/`, embedded (`go:embed`). A development build embeds none: the pod downloads them (`=<version>` of their repository), the same sha256 checked. macOS builds have none and install none (their backends need Landlock).
- **At start** (`official.Ensure`, after the lock is read): a plugin of the list the pod lacks is installed; one installed from the same repository at a lower version is upgraded; one installed from another repository is left alone; a failure is logged and tried again at the next start.
- **Permissions, decided on 2026-10-24**: an official plugin gets the permissions of its manifest, **granted without asking** (still confined, revocable in *Settings → Plugins*); on an upgrade, the ones granted before and those new in the version, so a permission the user revoked stays revoked.
- **Projects**: every project uses an official plugin unless its id is in `disabled` of `.ide/plugins.json`, as a built-in (`ResolveChoices`; `plugins.setEnabled` writes `disabled` for it).
- **Removed** (`plugins.remove`): the lock's `declined` keeps it out at the next starts; *Settings → Plugins* lists the declined ones (`plugins.declined`) with *Install*, which installs it from its repository like any plugin, official again (`Locked.Official`: a repository of the list), out of `declined`.
- Tests: `WEBIDE_OFFICIAL_DIR` (with `WEBIDE_TEST_PLUGINS`) replaces the list and the archives of the build; the e2e suite `official`.

### Language packs

A **language pack** is an external plugin that contributes to the language host instead of a tool: per language, its grammar (data, as `web/src/editor/grammars/index.ts` already is), its language servers (the command, the languages, the settings: one `Spec` of today), its test patterns, its debug adapter (below), later its **project templates**. The host starts the servers of a pack **as the pack's confined backend**, never as its own process: a server declared by a pack gets the grants of the pack, not the trust of the host.

What a server needs outside the project (the Go module cache, the toolchain, a cache of its own) is a **path grant**, decided on 2026-10-24: the pack names a folder and its candidates, the pod resolves it on the host to the first that exists, the grant shows the real path. A folder covers what it holds (Landlock grants a hierarchy), so there is no pattern; read only unless the grant says write; a path covering the whole home, `~/.web-ide` or `~/.ssh` is always refused. The server's program is named by the pack, found by the pod on the host's `PATH`, and granted to read and run that file only.

Done in #145:

- **The manifest**: `contributes.languages: [{id, name, extensions, markers, languageIds?, grammar?: "grammars/<id>.json", servers: [{argv, paths?: [{name, candidates, access?, env?}], pathDirs?}], tests?}]`. A server's program is a bare name, asked as the grant `program:<name>`; each folder as `path:<NAME>`. A pack may have no view nor backend. A grammar may hand the rest of a state to the grammar of another language, a pack's or the core's: a rule `{ embed: "<language id>" }` after the end rules of the state, which end the embedded code whatever state it is in (the HTML of the core embeds `css` in `<style>` and the pack's `javascript` in `<script>`, #227).
- **Resolution** (`pod/plugins/install/paths.go`): candidates `$NAME/rest`, `~/rest` or absolute, the first existing (the first entry of a list variable), **without running any program** (`go env` would run a program a pack names, unconfined).
- **Local project**: the language host starts a pack's server as `env -i … web-ide-pod plugin-exec …` (`server/plugins_packs.go`): its environment only (`HOME` its data folder, so its caches; `PATH` its `pathDirs` and the system's; a folder with `env` as a variable), Landlock: the program's file, the folders granted (read, or write), the project read only; seccomp: no network unless the pack has `net`.
- **SSH project**: its granted program by its name on the host, through the project's runner, as the built-in servers (nothing confines a remote process).
- **The host** (`plugins/languages`): the specs of the packs the project uses win over the defaults of the same language (`lsp.PackSpec`, `Manager.UsePacks`); the page maps the packs' extensions to their servers (`setPackLanguages`) and takes their grammars (`plugins.grammars`, a layer between the built-in grammars and the user's, `editor/packGrammars.ts` — awaited before a restored session detects the language of its documents, and the open buffers are detected again when they arrive); their test patterns join the project's (`runtime.PackTests`).
- Settings words the grants (*Run gopls (a language server, confined)*, *Use the folder GOMODCACHE of this machine*); an official pack gets them without asking.

Done in #146: [lang-go](https://github.com/antennae-space/lang-go), the first pack, official: the Go grammar of the editor (as data), gopls with `GOROOT` (its `bin` on the server's `PATH`) and `GOMODCACHE` granted read only, `GOTOOLCHAIN=local` and `GOPROXY=off` (it has no network: no toolchain nor module download), the test pattern `{name}_test.go`. Go left the core: `lsp.Defaults`, the extension mappings of the pod and the page, the built-in grammar, the test pattern of `runtime/related.go`. Two additions for it: a candidate `@<program>/rest`, the real path of a program found on the host's `PATH` (`@go/../..` is the `GOROOT` of the `go` there), still without running it; `servers[].env`, literal variables (not `PATH`, `HOME`, `TMPDIR`).

Done in #149: [lang-php](https://github.com/antennae-space/lang-php) (intelephense, then phpactor), [lang-python](https://github.com/antennae-space/lang-python) (pyright, basedpyright, then pylsp) and [lang-typescript](https://github.com/antennae-space/lang-typescript) (typescript-language-server, two languages, `typescript` and `javascript`, each its grammar and its server instance), official. The core now knows no language server (`lsp.Defaults` gone, nor any extension mapping of the pod or the page) and keeps the grammars a project needs without any pack: plain text, Markdown, JSON, YAML, shell, CSS, HTML, SQL and Redis (the Database consoles), nginx. Their test names (`test_{name}.py`, `{name}Test.php`, `{name}.spec.ts`) are the packs'; the core keeps the usual `{name}Test`, `{name}_test`, `{name}.test`. A server that is a script runs with its interpreter and its package granted (`NODE` = `@node/../..`, the package from the real path of the program, a venv from `@pylsp/../..`); a candidate refused (one holding the home) now leaves the next one a chance. Tested by the e2e suite `langpacks` with intelephense, pyright, pylsp and typescript-language-server installed by npm and pip.

Done in #153: **the IDE installs a pack's server**. A server gives a recipe, `install: {manager: npm | pip | go, packages}` (package names only: no space, quote nor shell character); the core builds the command and runs it in a task console of the project, after the user asks for it, into the pack's **folder of tools**, `$XDG_DATA_HOME/web-ide/tools/<pack>` (`~/.local/share/…`, not under `~/.web-ide`, so the path grants may read it): `npm install -g --prefix "$D/npm"`, `python3 -m venv "$D/venv"` then its pip, `GOBIN="$D/go/bin" go install` (`server/plugins_tools.go`). Its `npm/bin`, `venv/bin`, `go/bin` come first on the PATH a pack's program and its `@program` folders are looked up with; over SSH the same folder on the host, the server started through `sh -c` with that PATH. The page asks `lsp.servers` (each server of the packs the project uses: where it is, or missing, its recipe and command, the package manager lacking) and `lsp.install`: a file of a language with no server found shows a banner over the editor (*Install*, *Not now*, kept per language in the browser), and *Settings → Plugins* lists the servers of each pack with *Install* / *Update*. When the console ends, the servers are looked for again (a missing server is not cached) and the open buffers announced again. The packs give recipes from their 1.1.0: gopls (go), intelephense, pyright, typescript-language-server with TypeScript 5 (npm), basedpyright and pylsp (pip).

Done in #188: **a pack declares its debug adapter**. `contributes.debuggers: [{type, label, languages?, argv, transport: stdio | tcp, paths?, pathDirs?, env?, install?, templates: [{label, request, config}]}]` — the same checks as a server (a bare program, `paths` as `path:<NAME>`, a literal `env`, a recipe of `install` into the pack's folder of tools), plus the grant `debugger:<type>`, the `request` of `launch | attach | listen`, and `{port}` in `argv` only for `tcp`. An adapter is **not confined**: it traces a process, opens sockets and runs the user's program, so the **core** runs it itself (`server/plugins_debuggers.go`, never `plugin-exec`) with the trust of a saved command, here or on the host of an SSH project through its runner, its tools folder first on the `PATH`. The host of the protocol is the built-in `plugins/debug` ([debug](debug.md)); lang-go 1.2.0 gives `dlv dap` with its recipe and its templates.

A **project template** is a contribution of a pack: a raw one is data (files and a `.ide` filled in), a framework one (Symfony, Angular, Android…) names the commands that create it, which the core runs in a console the user sees, after the user agrees; the confined backend never runs them itself. Templates planned: PHP (raw, Symfony), JavaScript/TypeScript (raw, Angular, Vue), Java (raw, Android), Go, Rust, Python, C, C#.

### The AI uses the plugins too

Every plugin serves the human and the AIs alike: **one declaration of an action gives a command of the UI and an assistant/MCP tool**, as the assistant tools of a manifest already do. What a plugin opens to the AI is the user's choice, per plugin:

- **Database**: an AI policy per connection, read-only by default; a write is refused or asked through `ask_user`. The password stays in the vault: the AI names a connection, never sees its secret.
- **Docker**: `docker_ps` and `docker_logs` stay assistant tools of the plugin (a shell reaches Docker anyway).
- **Debug** (later, [debug](debug.md#the-ai)): one DAP session per worktree, so an agent debugs in its own worktree, and the user can watch it.

### API bricks

Each opens to every external plugin, with its grant when it reaches past the plugin:

| Brick | For | Notes |
|---|---|---|
| The core editor in a plugin tab (#151, done) | the SQL consoles | `tabViews[].editor {lang, size?, keys?}`: the core's editor on a virtual `Doc` above the plugin's frame, its text kept in the tab's state (`$text`); `ide.editor` in the frame (below) |
| Vault entries (#143, done) | the passwords of the connections | grant `vault`: core calls `vault.get` / `vault.set` / `vault.delete {key}`, entries `plugin:<id>/<key>` of `secrets.json`, synced with the vault; a plugin reaches its own entries only, one by one, never a listing |
| Connections opened by the pod (#143, done) | a connection, the adb server | grant `dial`: the core call `dial {host, port}` makes the pod connect and hand the socket to the backend (below). A grant `net:<host>:<port>` was dropped: Landlock filters ports only and the pod does not see the backend's `connect` |
| SSH tunnels by the core (#143, done) | a connection through SSH | grant `ssh`: `dial` with `ssh {host, port, user, auth, keyPath?, password?}`, the pod's SSH pool opens the channel (its agent and the keys of `~/.ssh` stay the pod's), bridged to a socketpair handed to the backend |
| A socket passed by the pod (#147, done; devices later) | the Docker socket, USB for adb | the core call `socket {name: "docker"}` (grant `socket:docker`, worded *as much as root*): the pod connects to `$DOCKER_HOST` (unix), the rootless `$XDG_RUNTIME_DIR/docker.sock` or `/var/run/docker.sock` (the host's through the SSH connection of an SSH project) and hands the connection over on fd 3, as `dial`; no question per use, the grant is the decision |
| A core terminal fed by a plugin (#147, done) | `docker exec`, `adb shell` | the core call `terminal.open {title}` (grant `terminal`): a console of the core (`console.Manager.AttachStream`) whose input and output are a socketpair, one end handed to the backend; its resizes reach the backend as the notification `terminal.resize {console, cols, rows}`; closing it closes the socket, and the plugin closing it ends it; `ide.showConsole(id)` shows it. The core stays the only one drawing terminals |
| A program on the host of an SSH project (#152, done) | SQLite files of an SSH project | the core call `exec {argv, dir?}` (grant `exec:<name>`, worded *Run sqlite3 on the host of an SSH project (not confined there)*): the project's runner runs it in the project, answers `{output}` (4 MB at most); refused on a local project, where a backend runs its programs itself, confined |
| Modals drawn by the core (#154, done) | the connection form, confirms, passwords | `ide.confirm` / `ide.prompt` / `ide.pick`: the dialogs of the core (`ui/overlay.tsx`), centered; `contributes.modals [{id, label}]` and `ide.openModal(view, state, {title, size})`: a frame of that view in a modal of the core (`external.tsx`), closed by `ide.closeModal(result)` or the user (null). Guards: only while the user is in the frame (`document.activeElement`, as `copyText`), the title always `<plugin> · <title>`, one plugin modal at a time, sizes capped (480, 680, 920 px wide, 80% high), Escape and ✕ always close |
| Settings of a plugin (#151, done) | every plugin | `contributes.settings {properties}` (string, number, boolean, enum), rendered under its row in Settings → Plugins, kept in the synced settings (`pluginSettings.<id>`); `ide.settings` / `ide.onSettings` in its frames, the core call `settings.get` for its backend |
| State in the desk of an external plugin (#200, done) | Database (its tree) | `ide.desk` (its `plugins.<id>` of the desk shown, null when none), `ide.setDesk(state)` (replaces it: JSON of 64 KB at most), `ide.onDesk(f)` (pushed when it changes from elsewhere: another desk shown, another window on the same desk; not the echo of its own `setDesk`); the same entry as `api.desk` of a built-in |
| Pack contributions | the language packs | grammars, servers, test patterns, templates, read by the host from the manifest |

### Editor tabs, settings and actions

Done in #151:

- **The editor in a tab**: the frame of such a tab gets `ide.editor`: `text()`, `selection()` (synchronous: the page pushes the text, 1 MB at most, and the selection), `setText`, `insert`, `mark(range)` (frames a statement), `focus`, `setWords` (completion words besides the text's: tables, columns), `onChange`, `onSelection`, `onKey(name)` for the manifest's `keys` while the editor has the focus. The core's completion, find and grammars work as in a file.
- **Actions**: `contributes.actions [{id, label, description, properties, required, access: read|write, target?}]`. One declaration gives the method `<id>.<action>` of its backend (its views call it: the user acts, no policy), the assistant and MCP tool `<id>_<action>` (dashes as underscores), and a palette command when it needs no argument.
- **The AI policy**: an action that reads always runs for the AI. One that writes follows the user's choice for its target (the value of its `target` argument; `*` without one), in Settings → Plugins → *AI access*: **read only** (the default: the tool answers why and where to change it), **ask me** (a question of the pod, `aiWrite`: *Allow once* / *Deny*), **allowed**. Kept in the synced settings (`pluginAI.<id>.<target>`); the targets listed are those its backend declares (core `ai.targets {targets: [{id, label}]}`, kept in `ai-targets.json` of the pod). The plugin cannot set the policy: no API does.
- An external plugin updated is built again in the page from its new manifest and bundle (its new views, settings and actions).

### Database, moved (#144)

Done in #144: the Database explorer is [plugin-database](https://github.com/antennae-space/plugin-database) (id `database`, views `sql`, `redis` with the IDE's editor, `table`, its tool `database`), official, built on the SDK; `plugins/database` is gone, and with it pgx, go-redis and SQLite from the pod.

- **Its data**: its connections per main project and its SQL history in its data folder, its remembered secrets in its vault. The pod moves those of the built-in once (`server/plugins_migrate.go`): the secrets `<project>/<conn>` of `secrets.json` to `plugin:database/…` and `sql-history/` at its first start (`migrations.json`), `.ide/connections.json` of a project when the plugin's backend first starts on it (an SSH project's is on its host). An old console tab keeps its text (`state.text`, taken by the plugin).
- **Its connections**: SQLite files of the project opened by its backend (`files:write`), Postgres and Redis through `dial` (each destination allowed once by the user), SSH tunnels by the pod (`ssh`). SQLite files of a project over SSH go through the `sqlite3` command of its host (#152, plugin-database 1.1.0): the core call `exec` (grant `exec:sqlite3`), `-safe` (a statement runs no program and opens no other file), `-readonly` for the read-only queries, each statement a process (autocommit only).
- **For the AI**: the actions `database_connections`, `database_schema`, `database_query` (read-only, enforced by the database: a read-only transaction for Postgres, `query_only` for SQLite, the read commands of Redis) and `database_execute` (writes: the user's AI access per connection, read only by default).
- **What the move added to the API**: `project.main` at `initialize` (the plugin keys its data by the main project of a worktree); coded errors through the sandbox (a backend's JSON-RPC error with `data.code` becomes a coded error of the page, and `err.code` / `err.data` in the frame; the core's `auth_required` reaches the backend coded too); `openView(view, state, title, key)` (several tabs of one view); `ide.copyText` (while the user is in the frame); what the frame sends before its channel waits for it, and is copied as plain JSON (a store of Solid is a Proxy).

### Docker, moved (#148)

Done in #148: the Docker tool is [plugin-docker](https://github.com/antennae-space/plugin-docker) (id `docker`, its tool `docker`), official, built on the SDK; `plugins/docker` is gone.

- **Its backend reaches Docker through the socket the pod opens** (`socket:docker`, below), and nothing else: the Engine API by the Go client over that connection, and **Compose as a library** (`github.com/docker/compose/v5`), not the `docker` command (a confined backend can neither run it against a socket nor reach `~/.docker`). The containers it makes carry the labels of `docker compose`, so the command and the tool see the same stack; it needs no Compose installed on the host.
- **Consoles**: a shell in a container (`docker exec`: an exec with a TTY, its resizes from the console) and the long Compose actions (recreate, rebuild, pull, down, down with volumes: their progress as `docker compose` prints it) open consoles of the core (`terminal`), shown by `ide.showConsole`.
- **Files**: the Compose file, its `.env` and what it includes are read by the backend on a local project (`files:read`); over SSH, the Compose file and its `.env` through the core (`core:fs.read`), and a Compose file that includes or extends another file is refused there.
- **For the AI**: `docker_ps` and `docker_logs`, its assistant tools (`toolSchemas`), with the Compose profiles chosen in the tool, which its backend keeps per main project (a frame gives no `assistantOptions`).
- **Limits**: images pulled anonymously (no `~/.docker/config.json` nor credential helper: a private registry fails); the log streams a window left running stop with the backend, eight at most; the tool's tab is not kept in the desk (a frame of a tool has no state).
- Tested by the e2e suite `docker` against the local Docker (the release archive, or `E2E_PLUGIN_DOCKER`); the socket of an SSH project is checked by hand.

### Connections opened by the pod

Done in #143. A backend cannot open the network itself without the broad grant `net`; with `dial`, the pod opens each connection for it:

- **The socket**: a backend inherits fd 3, one end of a `socketpair(AF_UNIX, SOCK_SEQPACKET)` (the other end is the pod's). The core call `dial` answers `{fd: n}`; the socket comes on fd 3 in a message whose text is `n`, with SCM_RIGHTS. seccomp only refuses `socket()` of AF_UNIX: receiving on an inherited one is allowed. A TCP connection is handed as it is; an SSH channel, which is no socket of the system, is bridged to a socketpair.
- **Destinations, decided on 2026-10-24**: the first connection of a plugin to a destination (`host:port`, `host:port via user@host:port` through SSH) asks the user in the Questions tool (a question of the pod, `pod:<n>`: *Allow*, *Allow once*, *Deny*; unanswered in two minutes: denied). *Allow* is kept in the lock (`Locked.Destinations`, kept across versions), listed in *Settings → Plugins* where each one can be taken out (`plugins.destinations`), and asked again then.
- **SSH keys**: a key path must be in `~/.ssh`; the pod reads it, the plugin never does.
- The same channel will carry the Docker socket and USB devices (#147).

### SDK and template

- **`plugin-sdk`** (#140): an npm package (installed from git, `git+https://github.com/antennae-space/plugin-sdk.git#v1.x`) with the types of the sandbox API, a **UI kit** in Solid using the theme tokens (so an external tool looks like a built-in one: controls, view and toolbar, tabs, splitter, list, tree, virtual table, menu, modal, icons) and a **Vite preset** building the page module as one ES module (the CSS injected by the module, the assets inlined, a second file refused); a Go module, `antennae.space/plugin-sdk/backend`, speaking the backend's JSON-RPC (`initialize`, `call`, `tool`, `core`, `emit`); the JSON Schema of the manifest. Its major version is `apiVersion`.
- **The sandbox API's types** live in the IDE, `web/src/plugins/sandbox-api.ts`: `serveFrame` answers each `FrameCall` (tsc fails on one left unanswered) and sends `PageMessage`s; the SDK keeps a copy, which its CI compares with the IDE's `main`. Change it only to add while `apiVersion` is 1.
- **Theme tokens**: what the page sets on its root, `--bg`, `--bg-2`, `--bg-3`, `--bg-hover`, `--bg-active`, `--fg`, `--fg-muted`, `--fg-faint`, `--line`, `--accent`, `--accent-fg`, `--sel-bg`, `--cur-line`, `--danger`, `--warn`, `--ok`, `--info`, `--match-bg`, `--match-cur-bg`, `--gutter`, `--conflict-bg`, the code font and the sizes (`--font-code`, `--font-size-code`, `--line-height-code`, `--font-size-ui`, `--ligatures`), `--focus-outline-width`, `--focus-dim`, and `color-scheme` (`themeVars()`: every variable set inline on the root, so a new token reaches the frames); and `--ide-head-inset` (#141), the room the IDE's own buttons take over the frame's top right corner (the corner group of a zone or of a tile: the buttons of the tool and its ⋮: `headInset()` of `sandbox.ts`, measured again when the frame is resized), which a built-in tool leaves in its header and the kit's toolbar leaves too.
- **`plugin-template`** (#141): a GitHub template repository to start a plugin from, built on the SDK: a tool (list and table from the backend, reloaded on its event), a tab view with its state, a command with a shortcut, an assistant tool, a tested Go backend, catalogs, CI and the release workflow per architecture; `scripts/rename.sh <id> <Name> <owner/repo>` makes it yours. `plugin-greet` stays the smallest example; [Write a plugin](../howto/write-a-plugin.md) starts from the template.

Done in #175 (the `toolMenu` contribution point):

- **On the page**: `toolMenu[toolId or viewId]()` in the contributions, read when the ⋮ menu of the tool's zone or tile opens, its items added after those of the tab and before the core ones (*Open in a tab*, *Open in a window*, *Close*), always last. `toolMenuFor` (`plugins/registry.tsx`) resolves the enabled plugin owning the tool, or the one of `plugin:<id>/<view>`. A built-in tool whose plugin contributes nothing shows only the core items; Structure was the first real tool to move its own ⋮ there.
- **In a frame**: `ide.setToolMenu([{id, label, hint?, title?, checked?, disabled?, separator?}])` pushes the items of the tool (or of the tab it shows), `ide.onToolMenu(({item}) => …)` brings back the choice the user made — items cross as data plus a call, as `setStatus` / `onStatus` do (#157). Pushed, not pulled: a frame that changes its items pushes them again; a frame that never pushed any contributes nothing. Clamped like the statuses: 12 items, ids of 100 characters, labels of 200, titles of 300.
- **Follow-up commits, in their own repositories**: `plugin-sdk` takes the new copy of `sandbox-api.ts` (its CI compares it with the IDE's `main`) and a `toolMenu` helper in the kit's toolbar, which leaves the room of the corner buttons (`--ide-head-inset`); `plugin-template` shows one item in its tool, with its labels in its catalogs.

Done in #176 (the `toolCorner` contribution point):

- **On the page**: `toolCorner[toolId or viewId]()` in the contributions, the buttons the tool puts in the **corner** of the zone or of the tile showing it, rendered by the core (`CornerButtons` of `ui/toolMenu.tsx`) before the ⋮. `toolCornerFor` (`plugins/registry.tsx`) resolves the enabled plugin the same way. A tool has no button of its own in its head any more: Explorer, Structure, Git and Kanban keep their title only, and the room the head leaves for the corner is measured (`--corner-w`) instead of fixed. The corner keeps no close button either: *Close* is an item of the ⋮ menu. A frame keeps its own toolbar and leaves `--ide-head-inset`, which now covers the whole corner group.

Done in #270 (the Assistant and the Agents tools joined the corner):

- `toolCorner: { assistant, agents }` and `toolMenu: { agents }` in `plugins/ai/web/index.tsx`. The buttons are built in `llm/corner.tsx` and `agents/corner.tsx`, where their signals live too (`settingsOpen`, `sessionsPanel`): the core draws the corner outside the tool, so the state a corner button switches cannot stay in the tool's component. The **+** of each tool, and the gear of the assistant, sit in the corner before the ⋮; *Help: the Agents tool* is an item of that menu, through `api.ui.openHelp(topic)` (the core's `openDoc(docTarget(topic))`, what `ide.help` already does for a frame).
- Those two tools keep one button in their head: the toggle of their side panel (*Conversations of the project*, *Sessions of the project*), at its left end. A tool shown in a window of its own has no corner (`DetachedTool` renders none): both render their corner buttons in their head when `api.window.detached()`.

### Steps

1. The SDK and its UI kit (`plugin-sdk`), then the template (`plugin-template`).
2. Official plugins: installed by default, their archives in the release.
3. The bricks of the database: the backend side (connections opened by the pod, SSH tunnels, vault entries: #143), the view side (the core editor in a plugin tab, the settings of a plugin, actions with an AI policy: #151, done); then `plugin-database` and `plugins/database` removed (#144).
4. The pack contributions of the language host, then `lang-go`, the servers and grammar of Go removed from the core.
5. The bricks of Docker (the socket passed by the pod, a core terminal fed by a plugin: #147), then `plugin-docker` and `plugins/docker` removed (#148).
6. The other packs: `lang-php`, `lang-python`, `lang-typescript` (#149).
7. Project templates; then the debug host, then `plugin-adb`, when there is time.

## Phase 5: the Kanban and the AI external

Decided on 2026-10-25 (milestone *Plugins, phase 5*). The Kanban and the AI leave the repository too, the AI as three plugins: the Agents tool, the assistant, and the doodle they share. Each becomes official, external and confined; what they lack becomes API, open to every external plugin.

### What leaves

| Today | Phase 5 | Provides |
|---|---|---|
| Kanban (`plugins/kanban`) | [plugin-kanban](https://github.com/antennae-space/plugin-kanban), id `kanban` | `tickets` |
| The Agents tool (`plugins/ai/acp`, `plugins/ai/web/agents`) | [plugin-acp-agents](https://github.com/antennae-space/plugin-acp-agents), id `acp-agents`, its tool `agents` | `agents`, `threads` |
| The assistant (the rest of `plugins/ai`) | [plugin-assistant](https://github.com/antennae-space/plugin-assistant), id `assistant` | `assistant`, `threads` |
| The doodle (`plugins/ai/web/llm/doodle`, `request_doodle`) | [plugin-doodle](https://github.com/antennae-space/plugin-doodle), id `doodle` | `doodle` |
| The transcription (`plugins/ai/web/llm/whisper.worker.ts`) | stays in the core, a service offered to the plugins | |

Each can be disabled on its own: a project using Claude Code only loads no assistant. The ids of the tools (`kanban`, `assistant`, `agents`) do not change, so the desks and the tabs need no migration but the plugin's id of their views.

### How they run, decided on 2026-10-25

- **What cannot run confined is run by the core**, on a grant the user sees at the install, never by an unconfined plugin (official still means trusted to be installed, not to run unconfined):
  - `agent:<name>`: the core starts the ACP agent of the catalog in the keeper (so a session outlives a restart of the pod), unconfined as today, with the MCP server of the IDE and its token; the backend speaks ACP over the pipes the core hands it (`dial`'s channel). The agents are installed by the core from the recipes of #153 (`install {manager: npm, packages}`).
  - `shell`: the core runs a command of the assistant in the project, unconfined, its output streamed to the backend (`runtime.RunShellIn` today); `terminal` stays for the commands shown in a console.
  - `tools`: the backend lists and runs the assistant tools of the other plugins (`RunAssistantTool`), each refused where its plugin is disabled.
  - `ui`: a call to the windows of the project (`ui.call`: open a file, a diff, show a message).
  - Requests kept by the keeper: an HTTP request to a model server sent by the keeper, its answer read back after a restart of the pod (the keeper relay of `llm` today).
- **The transcription is a service of the core**: `ide.transcribe()` in a frame (grant `microphone`) records and transcribes in the page (Whisper, as today) and gives the text only; a sandboxed frame has neither the microphone nor the network to fetch the model.

### Services between external plugins

Today an external plugin's `provides` are not given to the others. They are, from phase 5:

- **On the pod**: the core call `plugin {id, method, params}` runs a method of another plugin's backend, allowed when the caller `requires` a capability that plugin provides; the callee sees the caller's id. Its events reach the caller's backend when it subscribes (`plugin.on`).
- **On the page**: a capability of an external plugin is a set of calls and events relayed by the page between frames, and a proxy for the core where it uses one (the ticket of a worktree in the project bar, the `?ticket=` links). A plugin opens another's view and gets its result back (`ide.openModal` of a view of another plugin: the doodle drawn for the assistant).
- **Links**: `contributes.links [{param, view}]`: `?ticket=12` opens the view `ticket` of the plugin, in place of the core knowing the Kanban.

Done in #155:

- **Resolution**: built-ins and externals in one pass (`plugins.ResolveChoices`, `settle`): the `provides` of an enabled external count, so a chain of externals is on together and off with its first; `Provider(states, capability)` is the one serving it (a built-in first, then the externals by id).
- **On the pod** (`server/plugins_services.go`): `service.call {capability, method, params, lang?}` is refused unless the caller `requires` the capability, an enabled external with a backend provides it (a built-in's service is reached through `core:<method>` only: it runs unconfined, and `requires` is no grant) and the method is `<provider>.*`; the provider's backend gets `call {method, params, lang, from}`. `service.on {capability}` adds the caller to the listeners of the provider's backend: what that backend emits (`<provider>.*`) also reaches the running listeners as the notification `event {event, data}`. `Pod.CallPlugin(ctx, project, method, params)` lets a built-in run any method, an external's by its backend.
- **On the page** (`web/src/plugins/services.ts`): the hidden frame of the commands is the plugin's **background frame**, made when the plugin is activated if it provides a capability; its module registers `services: {<cap>: {method: fn}}`, publishes values (`ide.publish(cap, key, value)`, kept by the page, those published while the frame starts included) and events (`ide.emit(cap, event, data)`), for its capabilities only. A frame of a plugin requiring it uses `ide.use(cap)`: `call(method, ...args)` (to the background frame of the provider, refused while none serves it), `value(key)`, `onValue(key, f)`, `on(event, f)`. `ide.openModal(view, state, {plugin})` opens a modal view of the provider of a capability the caller requires, titled with the provider's name. `registerAdapter(cap, make)`: an external serving a capability the core knows becomes `capability(cap)` through it (the tickets of the Kanban, #158). A module built again (an update) disposes of its background frame.
- **Links**: `contributes.links [{param, view, type?: number|string}]`, the view one of its tab views, the parameters `open`, `questions`, `assistant`, `chat` and `desk` the core's; `web/src/plugins/links.ts` opens them for the enabled plugins (key the value, state `{[param]: value}`). The Kanban declares `ticket`, `milestone`, `objective`; `?chat=` stays the core's until the assistant moves (#166).
- Tested by the e2e suite `capabilities` (two plugins, `alpha` and `beta`, their backend `e2e/fixtures/capabilities-backend`) and `TestServiceCallRefusals`, `TestExternalProviders`.

### Bridges

Decided on 2026-10-25, done in #167. A capability a built-in provides runs unconfined, and `requires` is no grant: an external plugin does not reach it as it reaches another external's. The Kanban leaving before the AI still needs the AI, though, and later the AI leaving needs what stays built-in. A **bridge** is the core's code exposing a reviewed part of a built-in capability to the external plugins requiring it, on the grant `use:<capability>` worded at the install; what crosses it is checked by the bridge.

- **On the page** (`web/src/plugins/bridges.ts`): `ide.use(cap)`, when no external serves the capability and a built-in does, is its bridge: `assistant` (`newChat` with a mode, a title and a ticket, `send`, `openChat`, `loadConfig`; the values `chat` and `config`), `agents` (`show`, `catalog`), `terminal` (`open {cwd, command, title, kind}`, the folder within the project: a command run as the user, `show`).
- **On the pod** (`server/plugins_bridges.go`): `service.call` on a built-in provider runs the bridge's method: `agents` with `agents.develop`, `agents.ticketSession`, `agents.purge`, `agents.chatTimes` (`caps.Agents`), the project the caller's main project or one of its ticket worktrees.
- `ide.showWorktree(project)` shows a worktree of the window's project.
- Grants `use:assistant`, `use:agents`, `use:terminal`. Tested by `TestAgentsBridge` and the e2e suite `capabilities` (a console opened, a conversation started, a bridge refused without its grant).


- **MCP tools of an external plugin**: `contributes.mcpTools` with their schemas, run by its backend with the scope of the call (the project of the client's folder, its main project, the ticket of its worktree, the public address, the language), as `Host.MCPTool` does for a built-in. The `kanban_*` tools are the Kanban's, `kanban_conversation`, `kanban_reply` and `kanban_answer` included: it reads and answers the thread of a ticket through `threads`, whichever plugin holds it.
- **Git by the core**: grants `git` (state, branches, changes, patches, merged or not) and `git:write` (worktrees added and removed, branches, merge, a pull request through `gh`), the core calls running `pod/git` in the project; the backend runs no `git` itself (a confined backend cannot reach `~/.gitconfig` nor the keys).
- **Notifications**: grant `notify`, the core call `notify {kind, query?, tag?, event?, urgency?, texts}` (`Pod.Notify` today), the push notifications of the pod.
- **Hooks of the project**: the events `project.open` and `worktree.setup` to the backend; the saved commands read and written (`commands.list`, `commands.save`, `commands.start`), so the setup of a worktree stays a saved command.
- **Statuses**: `viewStatus` of a tab of the plugin's views (a ticket's status, priority and size) given by its frame.
- **Tab views** (#158): `ide.project` (`{id, main, name, root, local}`, pushed again when the window shows another worktree), `ide.setTitle(title)` and `ide.closeView()` of its tab, `ide.showTool(id)` of one of its tools, `tabViews[].alone` (a tab of its own in the Full mode, `aloneViews`).
- **The tickets adapter** (#158, `web/src/plugins/adapters.ts`): an external plugin serving `tickets` is `capability('tickets')` through it: its values `tickets` (the summaries) and `labels` (`{status, role, blocker}`), its calls `get`, `open`, `openBoard`, `openMilestone`, `openObjective`, `startChat`, `startWork`, `worktreeProject`.
- **The AI reaches the Kanban by its methods** (#158): `Pod.CallPlugin` and `kanban.*`, built-in or external alike, no Go type shared. The `kanban_*` tools of the assistant and the Orchestrator's `kanban_next` and `kanban_history` stay declared by the AI (its modes choose them) and run in the Kanban, `kanban.assistantTool {name, args, context}`, the context the conversation (`{chat: {id, title, ticket}, mode, doodles}`, the pages of its board for `kanban_create` and `kanban_update`), the answer a tool result and `linked` (a Briefing conversation linked to the ticket it created). The AI also calls `kanban.get`, `kanban.markdown`, `kanban.worktreeTicket`, `kanban.chat.link`, `kanban.renameChat`.
- **Its data**: `<project>/.ide/kanban.db` stays where it is for a local project (`files:write`); the base of a remote project moves from the pod's store to the plugin's data folder, once.

Done in #156:

- **MCP tools**: `contributes.mcpTools`, each described in `toolSchemas` and run by the backend (checked at the install). `tools/list` and `tools/call` of `/mcp` take them beside the built-ins' (`server/plugins_mcp_ext.go`): the backend of the project of the client's folder gets `mcp {name, args, lang, scope: {project, main, ticket, url}}`, answered `{content, error}`; refused where the plugin is disabled.
- **Questions**: `contributes.questions: true`. The Questions tool lists those of the backends **running** in the main project and its worktrees (`questions.list {}` → its questions; none is started to ask), their ids made the core's, `ext:<plugin>:<project>:<id>`, `source` the plugin's id, the asker its name by default; an answer goes to `questions.answer {id, option, action, content}` of that project's backend. The core call `questions.changed {asked?, id?}` tells the windows, `asked` a push notification as an agent's (`server/plugins_questions_ext.go`).
- **Notifications**: grant `notify`, the core call `notify {kind, query?, tag?, event?, urgency?, texts: {<lang>: {title, body}}}`: a kind the devices choose from (`push.Kinds`), the English title required, opening its own project. Use `query` for link parameters the plugin declares. Give each parameter a short opaque identifier. Use `event` for an identifier that stays the same on retry. The optional `tag` coalesces Web Push for this plugin and project. The pod uses a localized project notification label in the feed and in Web Push (`server/plugins_notify.go`).
- **Hooks**: `contributes.hooks: ["project.open"]`: when a window opens a project where the plugin is enabled, its backend starts and gets the notification `project.open {}`.
- **Saved commands**: the methods of Exec, `commands.list`, `commands.save`, `commands.run`, reached with `core:<method>` as any core method; the setup of a worktree is the Kanban's own (#158), no hook of the core.

Done in #157 (`server/plugins_git.go`):

- **Git** (grant `git`, worded *Run git in the project with your keys (fetch, push; its hooks run)*): the core call `git {args, dir?}` runs git through the project's runner (this machine or the SSH host), unconfined, in the main folder of the project or one of its `.ide/worktrees/*` (never `.ide` itself nor outside), answering `{output, truncated}` (4 MB). Refused: `-c` but `core.quotepath` and `color.ui`, `-C`, `--git-dir`, `--work-tree`, `--exec-path`, `--upload-pack`, `--receive-pack`, `--exec`, `--ext-diff`, `--textconv`, `--output`, `--config-env`, `--namespace`, an `ext::` address, `config` without `--get`, `filter-branch` and the subcommands that run tools. The hooks of the repository run, as for the user: the grant says it.
- **gh** (grant `gh`): `gh {args, dir?}`, `gh pr …` and `gh --version` only.
- **Worktree projects** (grant `worktrees`): `worktree.register {owner, title, path, strict?}` returns `{project}`, the project `<main>-t<owner>` of a folder of `.ide/worktrees`. With `strict`, registration refuses a path already used by another project or a ticket project registered at a different path. `worktree.unregister {owner}` closes the runtime and removes the project and its desk. `worktree.setup {path}` runs the saved setup commands for up to 15 minutes and returns `{output, ok, error?}`. `ide.keepOut {}` keeps `.ide` out of the repository.
- **Statuses**: a tab frame's `ide.setStatus([{id, text, title?, menu?: [{id, label, checked?, disabled?}]}])` (8 items, 50 choices) are the `viewStatus` of its tab; a choice comes back as `ide.onStatus(({item, choice}) => …)`.
- **Markdown, links, help**: `ide.markdown(text)` answers the core's HTML (`renderMarkdown`, sanitized); `ide.openLink(url)` opens an http(s) address while the user is in the frame (a frame has no popups); `ide.help(topic)` a topic of `web/src/help/topics.json`. The kit of the SDK draws them (`Markdown`, `HelpLink`), with `fuzzy`; its menus stay in the frame (`openMenu`).

### The Kanban, moved (#158)

Done in #158: the Kanban is [plugin-kanban](https://github.com/antennae-space/plugin-kanban) (id `kanban`, its tool `kanban`), official, built on the SDK; `plugins/kanban` is gone. Its backend keeps the base, the workflow and the git of a ticket (through the core's `git` and `gh`), its frames the board and the views, its background frame the `tickets` capability (the core's adapter).

- **Manifest**: `uses` lists the capabilities a plugin calls when they are there, without needing them (the Kanban: `assistant`, `agents`, `commands`); its frames reach them by `ide.use` all the same, and a plugin reaches its own capability (its frames share state through its background frame).
- **Bridges**: `assistant.show`, `agents.show` (a session), and `commands` (grant `use:commands`: `load`, `edit`, the value `list`), the saved commands of the project.
- **Backends**: `initialize` gives the project's `name`, and its main project's `mainRoot` and `mainName` (a worktree's backend knows the kanban's folder, and Landlock opens it); `emit {family: true}` reaches the windows of the main project and its worktrees; `git {anyExit}` answers the exit code instead of failing. `worktree.unregister` asked by the worktree's own backend closes its runtime once the call is answered; a git call of that backend meanwhile runs in the main project.
- **Git** (#157, refined): the options of git itself are refused only before the command (`rev-parse --git-dir` is allowed), `-c core.commentchar` and `-c core.editor=true` (a rebase going on by itself) are allowed.
- **Frames**: the title a tab frame gives (`setTitle`) is kept by the window, not the desk (two windows would write it in turn); `ide.showWorktree` answers once the worktree shows.
- **Dialogs of a frame** (`confirm`, `prompt`, `pick`) and its modal views (`openModal`) open while the user is in the frame, and also within 2 s of its last dialog answered (a pick, then the text of its choice), after a choice in its status items or in its tool menu (the ⋮), and within 10 s of a call the page made to its background frame on a click of the user (a card of the assistant starting a ticket). A dialog titled with the plugin's name shows it once.
- **Data**: the base of a project of this machine stays in its `.ide/kanban.db`; those of the projects over SSH (`kanban/*.db` of the pod) move to the plugin's data folder, once (`migrateKanban`). A desk's `plugin:kanban/*` tabs need no migration.
- **Tests**: the e2e suites `kanban`, `kanbangit`, `kanbanai`, `kanbanagents` and `milestones` (in `e2e/suites/`) run on the release archive, or `E2E_PLUGIN_KANBAN`; the Go tests of the base are the plugin's. The core keeps the tests of its own part: the MCP without the Kanban, the AI's cards and tools refused without `tickets`.

### Threads

A conversation of the assistant and a session of an agent are both a **thread**, kept and shown the same way:

- **The thread kit of the SDK**: in Go (`plugin-sdk/thread`), one SQLite schema (the messages, their parts: text, thinking, tool call, attachment; the turns and their usage) and the statistics (speeds, the time generating, thinking and in the tools, the failures of the tools, the context and its compactions); in the page, the thread, the message box and the statistics panel. Each plugin keeps its base in its data folder.
- **The sessions of the agents get the statistics of the assistant**: each `session/update` a part of the base, the speeds measured on the streamed chunks (the agents give no time of pure generation), the context from what the agent reports (input and cache read of the last turn; a percentage only when the agent gives the size of its window), the time of a tool from its `tool_call` to its last `tool_call_update`. The files of the sessions of today are imported at the first start; the prices (`prices.json`) and the statistics of a ticket go with the Agents.
- **The capability `threads`**, given by both: list, read, send, answer a question; the Kanban and its MCP tools see no difference between a conversation and a session.
- **Questions** (#156): `contributes.questions` opens the Questions tool to an external source (`ask_user` of the assistant, the permissions of an agent), its backend listing and answering them (`Host.Questions` today).

### Settings pages

`contributes.settingsPages [{id, label, icon?}]`: a view of the plugin drawn by the core in the right column of Settings, with its entry in the side bar, titled with the plugin's name, its frame living while the page is open. `contributes.settings` stays for simple values. The models of the assistant are its settings page; their API keys are its entries of the vault (`vault`), synced as today.

### Steps

1. Services between external plugins and links (#155); their MCP tools, questions, notifications, hooks of the project (#156).
2. Git by the core, statuses of the tabs, the kit's missing pieces (#157); then `plugin-kanban`, `plugins/kanban` removed (#158).
3. The thread kit of the SDK, Go and page (#159).
4. Settings pages of the plugins (#160).
5. The transcription as a service of the core (#161).
6. `plugin-doodle` (#162).
7. The agents run by the core, `agent:<name>` (#163), then `plugin-acp-agents`, its sessions in the thread base with the statistics (#164).
8. `shell`, `tools`, `ui`, the requests kept by the keeper (#165); then `plugin-assistant`, `plugins/ai` removed (#166).

## Open questions

- Answered on 2026-10-20 ([Phase 3](#phase-3-external-plugins)): the install source (a git repository, semver tags, release assets, a lock per pod, not synced) and the views of an external plugin (a sandboxed iframe).
- A catalog of plugins (like Packagist), signed releases: after phase 3.
