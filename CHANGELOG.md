# Changelog

All notable changes of Web IDE. The release workflow publishes the section of a version as the notes of its GitHub release.

## [Unreleased]

## [1.33.0] - 2026-12-04

### Added

- **Notification feed (#364).** The pod saves notifications before it attempts Web Push. In Settings > Notifications, a browser can read missed notifications after it reconnects. Each viewer keeps their own read state, and the pod checks project access when a viewer opens an entry.

### Changed

- **Assistant tool dispatch (#278).** A shared registry resolves native and plugin tools before the Assistant checks access and runs them. The existing tool catalog stays in order for each mode and project scope.
- **Assistant approvals (#259).** The Assistant asks before accessing known credential paths and before running commands that the shell guard flags as sensitive. Each edit outside the project and scratch folder requires its own approval.

### Fixed

- **Assistant delegation recovery (#371).** The pod records interrupted delegations after a restart. The owning MCP caller can resume a failed or cancelled turn from its last completed step under the current grant and the saved project scope.
- **ACP session visibility (#361).** The Agents tool in the main project lists sessions from its registered worktrees. This fix was already on main after v1.32.0.
- **Browser test fixtures (#271).** The Greet fixtures require explicit MCP grants and retain the write approval checks. The LSP test checks the Structure menu order. The Assistant and projects tests wait for the changed file row and the saved worktree order.

### Verification

The five browser suites changed by #271 passed in local fixture runs. The local six-shard browser matrix recorded failures. GitHub reports browser CI separately from the Release workflow.

## [1.32.0] - 2026-12-03

### Added

- **A Supervisor prepares the worktree of a planned ticket** (`kanban_prepare_worktree`), with **Kanban plugin 1.1.0** (`pod/plugins/official/official.json` pins its archives for `linux-amd64` and `linux-arm64`). Pass `id`, the planned ticket, and an absolute `cwd` in the granted local project. The tool answers `ticket`, `state`, `branch`, the absolute worktree `cwd` and the registered `project`. A *To do* ticket moves to *In progress*, and a lineage step joins the worktree of its root once its required steps are validated; the blocking tickets are reported when they are not. It runs the Kanban start service shared with the UI and `kanban_start`, so the starts of one project run one at a time, even when asked from separate worktrees. It uses the existing Git refs, checks the worktree against Git before reusing it, keeps the local edits of a reused worktree, and skips fetch, the saved setup commands and any session launch: a separate call starts a conversation or an agent.
- **The pod exposes `kanban_prepare_worktree` to a Supervisor with a worktree grant.** Discovery needs the installed official Kanban plugin to declare the tool, and the grant must cover the main project selected by `cwd` and its worktrees; a Developer keeps `kanban_start` with its saved setup commands. The worktree registration of this path is strict: a ticket and its path keep their existing association, and a path that conflicts with a registered project is refused (`pod/projects/projects.go`, `worktree.register` with `strict` in `pod/server/plugins_git.go`). A release build with the pinned archive runs the full contract of the tool in the `kanbangit` suite.

## [1.31.0] - 2026-12-03

### Added

- **A Supervisor launches the Assistant modes it is permitted to use** (AI plugin): `assistant_start` takes `analysis` by default, and an explicit `briefing`, `plan`, `build` or `orchestrator` for a Supervisor with an Assistant grant, in its granted projects and worktrees. The turn runs the same mode as the human Assistant, with the tool set scoped to the project of `cwd`, so every project grant, approval gate and sandbox rule stays: file tools exclude project metadata, symlinks and other projects, shell commands ask for IDE approval, plans and Orchestrator action cards use the IDE controls, and the delegation starts no conversation, no sub-agent, no global instruction and no plugin or host tool. MCP discovery lists only the modes the authenticated caller can use, and the launch answers the conversation and turn ids. Managed ACP delegation stays read-only: `analysis` and its `plan` alias are the only modes a managed ACP Developer can select.
- **Bounded continuation of long reports** (AI plugin): `assistant_read` and `agent_read` take `offset` beside `last` (the newest entries skipped before the window kept). The reply names the window shown and the `offset` that reads the older part, so a long transcript is read window by window. A delegation report cut at 8 KiB says so and points to the same continuation.

### Fixed

- **A Supervisor reads and steers the Assistant conversations of a ticket** (AI plugin). With an Assistant grant, `assistant_list`, `assistant_read` and `assistant_send` accept the conversations linked to a ticket of the granted project or worktree, whoever started them: a development opened in the IDE, a `kanban_develop` conversation of a Developer, and a transcript loaded after a pod restart. The grant also keeps its scope: a chat with no ticket, a sub-agent, a chat of a project outside the grant and a delegation the caller does not own stay refused, and the Supervisor gains no shell tool. The conversation steered keeps the tool set of the user's settings.

## [1.30.1] - 2026-11-23

### Added

- **Pinned projects on the home page.** *Pin* and *Unpin* in the menu of a project row. The pinned rows come first, in the order you pinned them, then the last opened. The pins are kept in this browser for the pod shown, so a reload keeps them.
- **A GitHub link on a project row** whose pod reads a GitHub remote (`remote.origin.url`). The GitHub mark opens `https://github.com/<owner>/<repo>` in a new tab. The pod sends the owner and repository name only, never the remote URL, which can hold credentials (`pod/projects/project_repositories.go`). The name goes to the other pods, so a project of another pod shows its link too.
- **Copy path** in the menu of a project row, with the full path shown as its hint.
- **A service opens its settings from its own row** (Services plugin): its button shows the address, the route, the local port, the scope and *Forget* for that service, where *Manage sharing* and *Manage links* opened every row at once.

### Changed

- **One service list on the home page** (Services plugin). The shared services and those of the other pods are one section named **Services** (its tab on a narrow screen too), one row per service with the badge of its pod. Each row is a checkbox that carries its state: green when ready, orange during a check, red when unavailable. Its address buttons stay in the row even when the service has no link or does not answer: *Open* stays disabled, *Copy* works with a known address. *Share a service* is the primary add button and is always shown.
- **Every project shows its path**, in a column beside its name, below the name on a narrow screen. A leading `~` stands for the home folder of the pod that holds the project. The heading no longer names the projects folder, and the search field is gone: the list shows every project.
- **Pod cards**: the version sits on its own line below the name, the badge of this pod says *this* in green, and the power button takes the height of the card at its right edge. The fingerprint is no longer shown. The pod badge of a project row is no longer colored.
- **The home page fills the width of the screen**: the side column reaches the right edge, and the sponsor line sits at the bottom left. On a phone the footer is hidden.

### Fixed

- Home page: the sponsor line no longer rides inside the scrolling project list, where a long list pushed it out of view. It stays at the bottom left while the projects scroll.
- Home page: every project path starts in the same column, every project row ends at the same right edge with or without its GitHub link, and the last project and service rows keep no divider.
- Services (plugin): a share or a link that fails puts its checkbox back and shows its error.

## [1.30.0] - 2026-11-23

### Added

- **Codex in the Agents tool** (`codex-acp`, adapter pinned: `@agentclientprotocol/codex-acp@2.9.0`). Install its adapter from the tool, run `codex login` in a terminal on the pod machine as the user running the pod, then open a session in your project. It gets the MCP server of the IDE, so it reads its ticket with the kanban tools when the plugin is enabled. Codex is offered as the *Development agent* in the kanban settings.
- **The Assistant's conversations over MCP**: `assistant_list`, `assistant_read`, `assistant_send` and `assistant_start` (AI plugin). Give each call your absolute project folder as `cwd`: it selects the project and the conversation store. `assistant_list` filters by title, lists the active conversations, and gives the ids, modes, tickets, sub-agents and states. `assistant_read` reads its messages, its tool calls and the questions waiting for the user. `assistant_send` sends a message; it waits if a turn is running. `assistant_start` starts a conversation, with a mode, a model server and a model when you give them. The normal approval and question cards appear in the IDE.
- **Shared services show their availability** (Services plugin). Each pod checks the loopback HTTP listeners of its enabled services with a short HEAD request every 5 seconds, and publishes the result with its service list (`services: [{id, name, health}]`). The home page shows a status dot for each service. A configured service stays visible while its listener is down, with the reason beside its name, and its address is disabled until it answers again. The page keeps the last known service names for up to 15 seconds while the peer directory fills, so the section is not empty during discovery.
- **Search and tabs on the home page**. The project list searches on the name, the path, the description and the pod. On desktop it scrolls separately from the column with the pod controls and the shared services. On a narrow screen, the **Projects**, **Pods** and **Shared services** tabs at the top reach each section; `ArrowRight` and `Enter` move between them. The Pods section shows this pod when it is paired and alone.
- **The address of a service has its icons**: open it in a new tab, or copy it. A local service opens directly only from a browser on the machine of its pod.

### Changed

- **Compact home page**: project rows show the path beside the name, and their management actions open from a menu. Only the projects of another pod show the pod badge. The version of this pod is no longer in the header: each pod row shows its version and its fingerprint. Quick project creation from the folders of the projects folder is gone; *New project* takes the folder, and *Manage sharing* and *Manage links* open on demand.
- `assistant_start` starts in Build mode, where it started in Briefing mode.

## [1.29.0] - 2026-11-13

### Added

- **Explorer roots: the Explorer navigates the whole project.** It is a list of foldable roots, one per tool, in the order you set per desk: *Conversations & Agents*, the project, *Scratches and Consoles*, *Terminals and tasks*, *Debug sessions*. Each shows what its tool has, over every desk and every attached worktree — the active conversations and agent sessions with their sub-agents and the files they changed, every console with its desk and worktree tags (an ended one dimmed, with its exit code), the debug sessions (a paused one badged, the last 5 ended ones kept), the SQL consoles under the node of their connection. A double click on a node shows it in its tool, and the IDE asks before it switches the worktree; its menu renames, moves, stops or restarts it. A right click (*Fold*, *Move up*, *Move down*) or a drag onto another root orders them. A plugin gives roots and nodes of its own (`explorerRoots` and `explorerNodes` in the manifest, `ide.setExplorerNodes`, `ide.onExplorer`, `ide.onViewTabs`, `ide.closeViewTab` and `ide.setViewTabTitle` in the sandbox API). **Database explorer 1.4.0** lists its SQL consoles in *Scratches and Consoles*, renamed and closed from their node.
- **The assistant searches the web and reads pages** (`web_search`, `web_fetch`), off until you pick a web provider in the *Web* tab of its settings: Brave Search with its API key, or a SearXNG of your own. A page can hold instructions written to mislead a model, and an injection is not detected: what an injected model can do is cut. Web content entering a conversation taints it for good — its commands, its file changes out of the scratch folder, the tools of plugins that change something and its kanban writes ask you, with a line that says why — and the top bar shows 🌐 *web content* with its sources. `web_fetch` takes only the URLs you wrote, those of the search results and the links of the pages it read, and never an address of your machine or of your network; the texts of a model render without remote images, a link instead.
- **Consolidation: the long memory of the project.** *Consolidate* in the header of the Board picks the tickets just processed (with an estimate of what the run reads) and starts a ticket of kind `consolidation`: its session reads them and their conversations, and writes their durable lessons into `AGENTS.md`, the READMEs, the skills and the glossary. One commit per lesson, each naming its tickets, so you drop the ones you reject; the run also merges or removes the rules that duplicate, contradict or go stale, each in its own commit. You review the diff, merge it like any ticket, and roll a merged consolidation back by a revert.
- **Agents: the sessions panel.** The button at the left end of the tab bar opens it: every session of the project — this desk, another desk, an attached worktree — with its agent, its state and the chip of its worktree, filtered by a search on the title, the agent or the ticket number. Tick rows one by one, or the **Select all** box for every row the search shows at once, then *Stop*: the IDE asks first with their number, and a stopped session leaves the panel, the tabs and the Explorer. The **+** menu folds the sessions not open on this desk in **Other sessions** (*Open “…”*, *Stop “…”*).
- **Images made by an image model** (`generate_image`): choose the server and the model in the *Image generation* tab of the AI settings (stable-diffusion.cpp behind llama-swap, or a provider with the OpenAI images API). The assistant draws a new image or edits a page of the board or an image of the project; each result is a page of the board, and saves as a PNG file when you ask.
- **Stuck alerts.** Rules on the steps since your last message say when a conversation may go round in circles: the same call with the same result three times, the same error three times, an edit undone, an answer stuck again after the nudge. The card sits on the last message of the step and the turn goes on; you *Ignore* a false alert or *Stop*. The statistics count the alerts by state.
- **Aliases**: short saved texts with a name, global, in the `/` list of the message box — pick one and its text goes in the box, to change before you send. Edit them in the *Aliases* tab of the assistant settings; `/scr`, `/ref` and `/q` are there at the start, following the language of the page. A command, a skill or an agent command of the same name wins.
- **An image file opens in a tab**: PNG, JPEG, WebP and GIF show the picture instead of *Binary or too large file* — fitted to the pane on a checkered background, a click for the actual size with its pixels below, drawn again when the file changes on disk.
- **HTML colors the code inside its tags**: the CSS of `<style>` and the JavaScript of `<script>`, in `.vue` and `.svelte` too. A grammar may now hand the rest of a state to another grammar (`{ embed: '<language>' }`); the end rules of the host close the embedded code whatever state it is in, so a minified line stays linear.
- **Cut, Copy and Paste of a file or a folder** in the Explorer (the menu of a row, or Ctrl+X, Ctrl+C, Ctrl+V); a copy in the same folder is named *name copy*. A right click in a terminal opens *Copy*, *Paste* and *Select all*.

### Changed

- **Much less traffic on load.** The build writes `.br` and `.gz` next to each text asset and the pod answers the variant the browser accepts; the app socket and the socket of the remote gateway negotiate permessage-deflate, for messages over 1 KB only (a 31 KB answer carries 287 bytes on the wire); the Service Worker of the relay keeps the hashed assets of a pod across releases (a 40 MB budget, least recently used first); the chunks are split so a release renames only what it changed (`vendor` for the libraries, `plugin-<id>` for each built-in plugin); the module and the catalogs of an external plugin come over HTTP (`GET /_plugins/<id>/<version>/…`), the installed version only, immutable and cached like the rest. The first load through the relay carries 563 kB for 1.84 MB of assets.
- **The opening shown by steps**: *Loading the IDE* with the kB received on the bootstrap page, then *Connecting to the pod* and *Opening the project* on the project page, each ticked and spinning, a line when a step stalls, and *Extensions n/m* in the status bar while the plugin modules load. A reload draws the **shape of the last session** first — the zones with the title of their tool, the panes with their tab titles, no file content — dimmed and inert under those steps until the project is ready.
- **One composer for the Assistant and the Agents tool**: the same box and the same drafts. The draft of each session survives a reload, ↑ and ↓ walk the prompts sent, the dictation line shows above the box, and the suggestion chips appear in an empty agent thread. `Enter` sends and `Shift+Enter` adds a line, where `Ctrl+Enter` used to send (a phone keeps `Enter` for a line).
- **One text of rules for every AI**, added to the system prompt of every role, to the MCP prompts and to the first prompt of a ticket session: the behavior expected of an agent, the STE style for explanations, and where that style applies. A template of the user does not remove it, and no setting switches it off. `AGENTS.md` asks the same of the agents working on this project.
- **The buttons of a tool sit in its corner, before its ⋮**: the **+** and the gear of the Assistant and of the Agents tool joined it, and *Help: the Agents tool* is an item of that menu. Those two tools keep one button in their head, at its left end: the toggle of their side panel. In the ⋮ menu, the core items (*Open in a tab*, *Open in a window*, *Close*) come last, after those of the tab and of the plugin.

### Fixed

- Explorer: a folder of thousands of files no longer freezes the window — the expanded tree is one flat list and only the rows in view (plus a margin) are drawn, inside a block of the full height, so the scroll memory, the arrows and *Locate* still reach the rows out of view. The rows no longer jumped and doubled the scrollbar while scrolling: the block keeps its height, the rows move by a transform, and the body of the Explorer takes no scroll anchoring.
- Debug sessions: the list goes to the worktree it was asked for, not to the one shown when the answer comes; the root keeps the last 5 ended sessions instead of every one since the window opened.
- Settings: the model chosen for image generation, Plan, the sub-agents and compaction shows again when the settings open (the options used to load after the value of the select).
- A drag of a resizer ends when you let go over the frame of a plugin: the drag captures the pointer and the frames take no pointer events while it lasts.
- The editor and a tool shown beside it are separated by a border.

## [1.28.0] - 2026-11-02

### Added

- **Live dictation.** The microphone of the Assistant and of the Agents types the words into the box as you speak, still transcribed by Whisper in your browser: dimmed while they may still change, fixed at each pause, one undo per sentence. *Live dictation* in the transcription settings turns it off (the text then comes at the stop, as before); a device too slow for it switches to that by itself.

### Fixed

- **Tools and tabs keep their scroll** when another one is shown in between: a tool on a phone, a tab of the editor area, the frame of an external plugin.
- **Kanban 1.0.1**: Board, Roadmap and Milestones keep their scroll and their state when you switch between them; Claude Code closes a merged ticket *To test* (`kanban_move`).

## [1.27.0] - 2026-11-02

### Added

- **Agents: a view switch Chat · Board · Stats** on each session, as in the Assistant (a floating switch at the top right of the chat): the board of the images and doodles sent in the session (*Reuse drawing* joins a copy to the next prompt), and the statistics of the session, its ticket and the project over a period.
- **A status bar in the Agents tool** with the work time and the cost of the session; the Assistant's bar shows its cost too.
- **The daily quota of the Claude subscription** in those bars (*Day 64 % · 5 h 30 %*) on a Claude Code session running on the plan, else the daily budget of the AI settings against the cost since midnight. A click opens a card: today, the 5 hours and the week with their gauges, the resets and the pace of the week.
- **The load journal** (Settings › Remote access › *Connection journal*, or `window.loadJournal`): the phases of the app down to the project ready, the bytes of each window and the timings of the pod.
- Claude Code closes a ticket *To test* whose branch is merged (`kanban_move`, status `done`, plugin-kanban).

### Changed

- **Faster opening of a project**: the worktrees attach in parallel, the grammars of the language packs and the questions load without holding the opening, and the modules of the plugins are asked at the answer of the pod, or before it on a reload (those of the last opening).
- **Assistant with a local model: the server's prompt cache stays valid** for the whole conversation: the earlier reasoning goes back to the model, the system prompt does not change (the date and the active file are noted on the message that saw them change), and changing the effort is written in the history.

### Fixed

- Agents: the thread stays at its end while the agent writes.

## [1.26.0] - 2026-10-30

### Changed

- **The menus behind a grid button.** The bar is compact by default: the home button, the grid button and the project. A click on the grid shows the *File* … *Help* menus in place of the project; a second click, a click outside the bar, `Escape` or a menu entry run brings the compact bar back. `F10` shows them and opens *File*. A reload or another desk shows the compact bar.
- **Phone: one row of bar.** The home button, the project in the middle, the pod and the grid button. Pressed, the grid opens the **menus mode**: the gear takes the place of the home button, the worktree selector the place of the project, and the menus (scrolled sideways), the two icon rails of the computer and the desks float over the view, which goes dim and grey. A rail icon, a menu entry, `Escape`, the grid button again or a tap on the dimmed view closes it; that tap goes no further. The desks leave the bar of the editor for the floating bar of the mode.

## [1.25.0] - 2026-10-30

### Added

- **Everything on its desk.** A console belongs to the desk it was opened on: each desk lists its own consoles, after a reload and from another machine too. *Move to desk N* (the menu of a console tab, Ctrl+Alt+Shift+N with the Console focused, or a console tab dropped on the number of a desk) sends it to another desk, where it keeps running. Removing a desk lists what ends with it (*Console “…”*) before you confirm, then ends it. The consoles of before go to the desk that had them in its tabs, else to desk 1, as do the consoles started by the assistant or the MCP.
- **Conversations as views of a desk**: the assistant shows the conversation of its desk (a new desk starts on a new one), and the Agents tool the sessions open on the desk as tabs. Closing the tab of a session hides it (it goes on, the `+` opens it again here or on another desk); *Stop the session*, in the menu of its tab, ends it. A detached assistant window starts on the conversation of its desk and then goes its own way.
- **The view in focus kept in the desk**: the tool you were on (a conversation, Git, a console…) or the editor and its active tab. Opened elsewhere — the phone through the relay — the desk shows it: the view on a phone, a highlight on a computer, never the keyboard. The windows of a desk follow it live while they are not in use; the window you are using is never moved. The home page opens the **desk last used on any device**.
- **External plugins keep a state in the desk** (`ide.desk`, `ide.setDesk`, `ide.onDesk`, `useDesk` of the SDK 1.17.0). The **Database explorer 1.3.0** keeps its tree there: the nodes expanded and the row selected, per desk; a connection that would ask a password folds quietly when restored.
- **Debug**: a click in the gutter of a Go file (or Ctrl+F8) sets a line breakpoint, kept per worktree in `.ide/breakpoints.json` and moved with the edits; a breakpoint the debugger could not set is crossed out with its reason. *Run › Debug…* (Shift+F9) picks a configuration of `.ide/debug.json`, or offers the templates of the language packs. On a stop the **Debug** tool opens with the frames of the paused thread, the variables as a lazy tree and a console evaluating in the frame; the PhpStorm keys step (F8, F7, Shift+F8, F9, Ctrl+F2), and a hidden window gets a notification. The language pack gives the debugger: `dlv` for Go (lang-go 1.2.0, grant `debugger:go`).
- **Plugin API: decorate the editor** (`editorDecorations`): a lane in the gutter, line classes, widgets at the end of a line, hovers, items of the editor's menu, marks that follow the edits.
- **Assistant: a bar over the message box** on every conversation: its generation time, the consoles it started that still run, its parent and children, its ticket and its role on it.

### Changed

- **The Kanban is an official external plugin** (plugin-kanban 1.0.0): installed and used by default like the Database explorer and Docker, its views in sandboxed frames; the AI reaches it through its methods.
- **Assistant: a simple conversation list.** The history side bar drops its *Orchestrator* group: an Orchestrator conversation is a conversation like the others (its small mode icon stays). It lists the active ones (running, waiting for you, failed, or with a child still working — an older parent comes back to *Active* with its working child under it), then the rest by sliding period: *Today*, *Yesterday*, *Last week*, *Last month*, *Last year*, *Older*. A child is nested only under an active conversation; anywhere else it is a plain line of the history, at the date of its last activity, marked with a *↳*. Shift+Tab now cycles Orchestrator → Briefing → Plan → Build (Orchestrator stays the default of a new conversation).
- In the default placement of the tools, the Console comes before the Debug tool in the bottom left zone.

### Fixed

- Consoles: output arriving after a gap waits for the gap (a reconnection lost the lines between its live output and its scrollback).
- Editor: the selection comes back in its place when the editor gets the focus again.

## [1.24.1] - 2026-10-29

1.24.0 was tagged, but its macOS build failed and it published no archive: 1.24.1 is that release, with the fix.

### Added

- **Plugins: the IDE becomes a window manager.** The core keeps the connection, the layout, the settings and the **buffers**; everything else is a **plugin** enabled per project, declared by its manifest (`plugin.json`): tools, tab views, commands, settings, assistant and MCP tools, and an optional backend in the pod. The tools that ship with the IDE are **built-in plugins** — same manifest, same API, compiled into the binary: Exec (Console and project commands), Search, Git, Previews (port forwards and app previews, now a tool of its own, out of the Docker tool), Languages, Files, Code, Kanban, AI (the assistant, the Agents tool, the doodles and the board). A manifest declares the **capabilities** it provides and requires (`terminal`, `worktrees`, `language`, `previews`); disabling a plugin warns about those that need it.
- *Settings → Plugins*, with a project open, turns the plugins on or off for that project and its worktrees: one turned off takes away its tool, its commands and the tools it gives the assistant, and gets its place back when turned on again. Files and Code are **locked**: always enabled, shown greyed. Only the plugins enabled on a project load, each with its page module of its own — a shorter first load, the phone through the relay included.
- **External plugins**: *Install a plugin* (same page) adds one from its git repository — its address (https, ssh, or a folder of the machine) and a version constraint (`^1.2`, `~1.2`, empty for the latest). The IDE takes the highest version that fits, shows the permissions it asks, and installs it with the ones you tick, one by one or all at once with *Accept all*: it gets nothing else. It is installed on this pod only, at a version of the **plugin lock**, and used at once by the open project; *Update* takes the newest version of its constraint and asks again for any new permission, *Remove* takes it off the pod and off the project, and another project that still names it says *Not installed on this pod* with *Install* or *Forget*. While the pod fetches a repository or a release, the button says what it is doing (*Searching…*, *Installing…*). Grants are revocable in Settings, enforced at once on the views and the backend.
- Confined on both sides: each view of an external plugin runs in a **sandboxed view**, an iframe of opaque origin that reaches neither the network nor your data and calls the IDE only through the sandbox API; its backend is a **confined backend**, a process started by the pod through `web-ide-pod plugin-exec` under Landlock and seccomp, speaking JSON-RPC over its stdio, and reaching only its folder, the system, its data folder, the project and the network as **granted**. A machine whose kernel lacks Landlock refuses to run it.
- What a plugin may be granted, each with its grant: the core editor in a tab of its own, its own settings, the dialogs and **modals drawn by the core** (a view of the plugin in a modal of the IDE), connections the pod opens for it, SSH tunnels, the Docker socket, a core terminal fed by the plugin, a program on the host of an SSH project (the SQLite files of an SSH project in the Database explorer), its entries of the vault, and an **AI access** per plugin and per target — read only by default, ask the user, or allowed — set by the user, never by the plugin.
- **Official plugins**: the external plugins of the antennae-space organisation, installed by the pod from archives embedded in its release (their sha256 checked, so the first boot needs no network), with the permissions of their manifest granted, used by every project unless disabled on it, confined like any other. The Database explorer and the Docker tool are them now, as are the **language packs** Go, PHP, Python, JavaScript and TypeScript. Removed by the user, an official plugin is not put back; *Settings → Plugins* lists the declined ones with *Install*. Docker's grant *Use Docker* is as much as root on the machine of the project, so it is the one to revoke first.
- **Language packs and the language host**: Go, PHP, Python, JavaScript and TypeScript leave the core for their pack — the grammar of the editor, its language servers, its test patterns. The host starts a pack's servers **as the pack's confined backend**, never as a process the core trusts: its program and the folders it needs are granted (gopls reads `GOROOT` and `GOMODCACHE`, with no network), on the host of an SSH project as its granted program. The core knows no language server any more, and keeps the grammars a project needs without any pack: plain text, Markdown, JSON, YAML, shell, CSS, HTML, SQL, Redis, nginx.
- The IDE **installs the language servers** of a pack: a file of a language whose server is missing shows a banner over the editor (*Install*, *Not now*, kept per language in the browser), which runs the pack's recipe (npm, pip or go) in a console of the project into a folder of the IDE (`~/.local/share/web-ide/tools/<pack>`) without touching your global installs; *Settings → Plugins* lists the servers of each pack with *Install* and *Update*, and the open buffers are announced again when the console ends.
- Plugins talk to each other and to the core: their **capabilities** served to the other plugins on the pod and on the page (each plugin with its **background frame** running its commands and answering the others), a modal of another plugin, links between plugins; the **bridges** of the core give a reviewed part of the consoles, the assistant and the agents to the external plugins that require them, on the grant `use:<capability>`; a plugin declares its MCP tools, asks `ask_user` questions, sends notifications, and is told when a project opens (`project.open`).
- **Shared services**: the home page of a pod shares an HTTP service of its machine (Ollama, the web UI of a daemon) with the other pods of the account — *Shared services › Share a service*, a name and the port it listens on, nothing shared by default, and the pods attached to a service listed under it (since when, requests, bytes) with *Cut*. A plugin may share one of its own; a link to the service of another pod goes over the LAN first, else through the relay.
- Writing one: the **Plugin SDK** (`plugin-sdk`: the types of the sandbox API, a UI kit over the theme tokens, a Go module for the JSON-RPC of a confined backend, importable as `antennae.space/plugin-sdk`), the plugin template repository, the how-to *Write a plugin* and the example plugin *greet*. A built-in plugin has its own **catalog** (`plugins/<id>/i18n`) for its page, the labels of its manifest and its messages in the pod.
- **Structure** tool: the symbols of the active file as a collapsible tree, with glyph discs from one table of kinds (each **glyph family** colored by the theme), twisties whose folds are kept when you switch file, one click selecting a symbol and a double click jumping to it, a lock next to the glyph marking an **exported** member (open, green) or a **private** one (closed, red), and a ⋮ menu that sorts the tree *in the file*, *alphabetically* or *by Exportability*, and hides the private members when *Show Private Members* is unchecked. Typing in the focused tree (or Ctrl+F, or the magnifier) opens **Speed Search**: only the symbols whose name fuzzy-matches stay, with the parents that lead to them, the characters the query hits highlighted; Escape brings the whole tree back. *Always Select Opened Element* keeps the row of the **opened element** selected as the caret moves, unfolding its folded ancestors. *Show Package Structure* switches to the **package view**: one node per file of the active file's folder served by the same language server (40 at most), each with its symbols under it, a jump opening its file.
- **Explorer decorations**, and the same look in every tree of the window: each row is washed with the **tint** of what it is — a **test** file, a **library root** (`node_modules`, `vendor`, `.git`, `dist`, `build`, `target`, `__pycache__`…: the row carries the label *library root* and its content inherits it), a **manifest** or config file, a **marked** folder and everything under it — each family switched off in the ⋮ of the Explorer (*Row tints*), per desk. Git status letters carry the arrows of the two columns (`M↓` worktree, `M↑` index, `M↓↑` both, `A`, `D`, `U`). A file the language servers report in error takes a red **!**, as does each folder above it, with a red wavy underline under their names (their Git color kept). **The same file row** draws the Explorer, Recent Files, the Commit tab of Git and the results of Search: the same state color, the same badge, the same tint and the same error sign wherever a file appears.
- The **corner** of a tool zone or of a tile holds the buttons of its tool, then its **⋮** **options menu** (*Open in a tab*, *Open in a window*, *Close*, then the items the tool's plugin contributes), always visible; a right click anywhere in the zone opens the same menu. The detach buttons and the ✕ of a zone and of a tile are gone, and a tool keeps no button of its own in its head, which leaves the room of the corner.
- The Console is never empty: its least is a **new tab** (`+`, or Ctrl+Shift+N) showing a **launcher**, a grid of tiles in the style of an app drawer — *New terminal*, the saved **project commands** grouped by flag, *Run a command…*, *Edit commands…* — opened too by *Go to console* (`Ctrl+P`). Picking a tile turns that tab into its console; arrows move in the grid, `Enter` runs the tile focused, typing filters the commands, Escape backs out. A tile shows ● while its command runs and its exit code once ended, and a screen button opens a `serve` command with a port as an app. The tab carries the chip of the worktree shown (`#<n>`, else the branch), and the new terminal and the commands picked run at the root of that worktree.
- A click on a **change marker** in the gutter opens the popup of its **hunk**: the two sides with two context lines around, the changed *words* highlighted, the line numbers and `+n −m`, and which hunk of the reference it is. *Revert the hunk* puts the old lines back as one undo step (an added hunk is simply removed), *Copy the old text* gives the other side, and the *HEAD* / *Saved* switch changes the before side **of the popup only** — the markers and the file are untouched, and the switch is hidden without a repository or for an untracked file. `ArrowUp` / `ArrowDown` walk the hunks of the file; Escape, a click outside, an edit, or scrolling the hunk out of view close it. A hunk longer than 14 lines per side is truncated with `… n lines hidden` and a link to the diff tab.
- A **middle click on a rail icon** opens its tool in a window of its own (the same as *Open in a window* in the ⋮ menu of its zone), whether the tool was shown in a zone or not, and leaves the layout of the window untouched. A middle click on the **⌂** button opens the projects page in a new tab of the browser. The tooltips of the icons carry the gesture.

### Changed

- Repository layout: one Go module at the root, `pod/`, `relay/` and `lib/` split out, one folder per plugin (`plugins/<id>/`: its Go package, its `web/`, its `e2e/` suite, its `i18n/`), one root `package.json` with npm workspaces. The module is `antennae.space/ide`: the repository moved to the antennae-space organisation.
- The **status bar** sits at the bottom of the window, full width, below the icon rails and the bottom strip, with the **desks** of the project on its left. It is about the part that has the focus — a file (caret position, line separator, encoding, indentation, language), a ticket view (its status, priority and size, each changed from there), a tool in a zone or as a tab — and a plugin contributes the items of its own.
- Ctrl+A selects all the text of the field it is pressed in — an editor (the folded lines included), an input, a textarea, a message box — instead of reaching the binding table or nothing at all; a terminal keeps its Ctrl+A. The hover documentation moves to Ctrl+H, free in both the QWERTY and the AZERTY preset (a QWERTY keyboard with a French browser got the documentation toast instead of a selection).
- The editor's line height is a whole number of pixels. It was a factor (13 px × 1.55 = 20.15), each block of lines rounded by the browser, so the text climbed about 0.6 px per block against the gutter, the carets, the indentation guides and the folds, which the editor places line by line.
- The language of a buffer follows the grammars: the grammars of the language packs are awaited before a restored session loads its documents, and the open buffers are detected again when the grammars change.
- e2e: the CI runs the suites in 6 shards side by side, from one build, with Chromium, gopls and the speech model cached; `run.sh --shard I/N` runs one share, and stops a suite after 300 s (`E2E_SUITE_TIMEOUT`), so a stuck suite fails instead of holding the job for hours. The multipod suite no longer waits forever on a request cut after its headers.

### Fixed

- The macOS archives build again: the pod reads the terminal mode and makes its socket pairs the macOS way (no `TCGETS`, no `SOCK_CLOEXEC` there); `make test` vets the code for macOS too.
- CI: the build knows its version (the tags are fetched), so the version checks of the plugins run; the e2e suites have a git identity, and the unstable steps of the restore, externals, commands, keeper and agent suites wait for what they check.
- A paste in a console no longer leaves stray bracketed-paste markers (`ESC[200~`): the write to the PTY fits them to the mode of the program reading it — none in canonical mode, the outer pair only in raw mode — in the pod, in the keeper, and on the SSH host of a project.
- Explorer colors and Git letters: git answers paths under the name the pod gives the repository (git resolves symlinks, the pod does not), the status letter and the count of a folder sit at the right end of the row, and the ignored paths are asked again when the Git decoration arrives after the first listing.
- The red wavy underline of a file in error was clipped by the ellipsis of a long name; it now has room below the baseline.
- A build of the IDE made of commits after a release (`v1.23.0-111-g2370845`) counts as the next minor release (1.24.0) for the `ide` constraint of a plugin, as the docs say.

## [1.24.0] - 2026-10-29

Tagged, not published: its macOS build failed. Its changes are in 1.24.1.

## [1.23.0] - 2026-10-18

### Fixed

- Relay: a tunnel through TURN no longer loses its relayed path after one hour. Its credentials are renewed at three quarters of their life, and ICE restarts on the same tunnel, so the app and its channels stay. Over the monthly quota the renewal gives no credential: the tunnel keeps its direct paths, and a bar over the app says the quota is reached. The relay logged `Expired time-windowed username` every 30 s for such a tunnel. A pod tells the relay it handles the renewal, and an older pod is never asked to.
- Relay: when the pod closes a tunnel (its ICE failed), the page is told and reconnects, instead of waiting on a dead path.
- Relay page: a tunnel that drops before the app opens is dialled again, not taken for a failover. In Members, an invite that no device opened shows no fingerprint and no *Approve*.

### Changed

- Kanban: the progress bar of a milestone or an objective fills with the finished tickets, then the tickets to test in their color.

## [1.22.0] - 2026-10-18

### Added

- Kanban objectives: an objective is a named deadline (*MVP*, a launch…) in an ordered list, with a description and an optional date. A milestone says what, an objective says when: a ticket has at most one objective apart from its milestone (the steps of a lineage take the one of their root), and a milestone may give its default objective to its open tickets and to those added later. Each objective has a page (date, progress, its tickets grouped by milestone, *Reach the objective*, which only the user can do once its tickets are finished). The *Milestones* view shows a section per objective in its order (↑ ↓), Board and Roadmap get an objective filter, and cards a badge. The models use the `kanban_objective` tool and the `objective` field of `kanban_create`, `kanban_update` and `kanban_milestone`; *what do we work on?* proposes the tickets of the first objective first. The kanban base moves to version 9.
- Kanban: *More actions › Change the status…* sets any status of a ticket, with a reason kept in its history, for work done outside the flow (committed on main, covered by another ticket). It makes no branch, worktree nor session; the order of a lineage and the open test feedback are still checked.

## [1.21.0] - 2026-10-18

### Added

- Relay teams: a monthly sponsorship of **$50 or more** is the **Team** tier, with one seat per $5 ($50 is 10 seats, $100 is 20). The sponsor is a VIP and takes no seat. The admin of the team adds its members by GitHub login or account id in Settings › Remote access › Members. The members within the seats are VIPs (`VIP · Team <name>`) for as long as the sponsorship stays at that tier. When the count falls, the members added last lose the level first.
- Organizations can sponsor at the Team tier: their admin proves it once with *Manage the team of an organization*. That second GitHub window asks `read:org` for this alone, and the relay checks the admin role and forgets the token. When an organization refuses the app, the window says so, and `web-ide-pod relay team admin <org> <login>` names the admin by hand.
- `web-ide-pod relay team list|add|remove|admin` and `make team ARGS=…`; `relay supporters` lists the members of the teams.

### Changed

- The relay base moves to version 9 (teams, team members, the kind of a sponsor).

## [1.20.0] - 2026-10-18

### Added

- Milestones on the kanban: a milestone holds a description, a spec, user stories, its tickets, feedback made into tickets, briefing conversations, notes and history. Each milestone has a page with *Validate the milestone*, which only the user can do. A ticket chooses its milestone (the steps of a lineage take the one of their root) and recalls the stories in *How to test*. The board has a third view, *Milestones*, a milestone filter, and roadmap bands per milestone. *Review coverage* asks Claude Code to check the e2e coverage of each story (the `coverage` prompt of the MCP endpoint). The kanban base moves to version 8.
- Relay levels: an account is free, **Backer** ($2 a month: 20 GB of TURN a month on the hosted relay instead of 10), **Supporter** ($5: no TURN quota) or **VIP** ($10 and more, or the VIP list: no quota and the badge). A one-time payment of $5 makes a Supporter for 30 days, $10 a VIP for 90 days, $50 a VIP for 360 days. Settings › Remote access shows the badge next to the GitHub login and the TURN quota (`Supporter · VIP`, `· 12 d` when it ends). The vault and everything else stay free at every level.
- The VIP list of a relay: `web-ide-pod relay vip add|remove|list <github-login|account-id>` (with `-note`, `-days`, `-until`) and `web-ide-pod relay supporters`. They work next to the running relay, which notices the change within 30 s, and they need no GitHub app, since an account id is enough. A new relay flag, `-quota-backer`, sets the quota of a Backer (twice `-quota` when unset).

### Changed

- Kanban: the side panel opens the board in either view; *Start development* creates the branch and the worktree only, and *Dev session* starts the development; the complexity is fixed once the development started.
- The relay base moves to version 8 (the `vips` table). Pods and relays of 1.19 keep working with 1.20: the quota messages keep their `supporter` field.

## [1.19.0] - 2026-10-18

### Added

- Help: the documentation is embedded in the pod and opens read only in a tab from *Help › Documentation* or the command palette, with working links, headings, pictures and Mermaid diagrams. A **?** next to the settings sections, the kanban and the Agents tool opens the page that explains it.
- Spanish (`es`) as a third language of the interface, the pod messages and the relay pages; the languages are listed once on each side (`web/src/i18n/languages.json`, `i18n.Languages`), so adding one is a list entry plus its catalogs.
- The assistant follows the `AGENTS.md` of a project first, and the `AGENTS.md` (else `CLAUDE.md`) of a folder the first time it reads or edits a file there, once per conversation; the context popover lists them.
- Documentation for humans and AIs: a glossary (`GLOSSARY.md`), install pages (Linux, macOS, Windows with WSL, from the sources), how-to pages (account and devices, pods on the local network, self-hosting a relay, adding a language, modifying the IDE), and a README with a Mermaid map in each area of the code. The repository is English only; `AGENTS.md` holds the instructions, `make test` checks the links of the docs.

### Changed

- One word per thing, as in the glossary:
  - the SSH *tunnels* are *port forwards* (Docker tool tab, home page, `.ide/forwards.json`: a project with `.ide/tunnels.json` is read and moved);
  - the first link carries the *access token* (no longer *pairing token*), and the *Devices* panel of Settings › Remote access is *Members* (browsers and pods);
  - the pods of an account on one network form a *cluster* (no longer a *site*);
  - the built-in AI is the *Assistant* (no longer *AI assistant*), *agent* means Claude Code, opencode or pi;
  - the kanban status *To test* is `to_test` in the base and the APIs (the base migrates; `review` is still accepted), and a lineage has a *root* and *steps*;
  - the systemd units of the pod and the keeper are *units*; the state of the desks is in `desks/` (the files of `sessions/` are read and moved there); the projects folder is `-projects` / `projects` in `config.json` (*Projects folder* in Settings and on the home page), `-workspace` and the `workspace` key still work.

  Wire formats and keys (`device.key`, `identity.json`, the relay protocol, RPC names) are unchanged, so pods and relays of 1.18 keep working with 1.19. Going back to 1.18 after this update loses the layout of the desks (it reads `sessions/`).

### Fixed

- The relay writes nothing to its base once it is closed: its WebSocket links and TURN allocations are ended and waited for, which also fixes tests failing at random when several ran at once.

## [1.18.3] - 2026-10-17

### Changed

- The sponsor line of the home page sits in the bottom-right corner of the screen; on a phone, which has no free corner, it stays under the list.

## [1.18.2] - 2026-10-17

### Changed

- The home page asks for support with a quiet line at the bottom right (“Web IDE is free and open source. If it saves you time, you can support it on GitHub.”) instead of a button in the header.
- A Supporter's TURN month reads `used / ∞` in Settings > Remote access, with a thank-you.

### Fixed

- **Link a GitHub account** always answered “only a device of the account can link it”: the Devices panel now proves possession of its device key on its relay link, for the host the relay sees (the page's on the relay origin, the relay URL of the pod on a pod origin).
- A supporter state that moves (a GitHub link made or dropped, a sponsorship event, a read of the sponsor list) reaches the pods of the account at once: Settings no longer shows the old quota until the pod reconnects.
- The window GitHub sends back to after a link ran an inline script, which the policy of the relay refuses: it stayed open and almost empty, and never told the panel. It now thanks, closes on a button, and the panel reads the link again when the window closes.


### Added

- A **Sponsor** button in the header of the home page, a plain link to GitHub Sponsors (nothing is loaded from GitHub until it is clicked), and the Sponsor button of the repository (`.github/FUNDING.yml`).
- The relay says at start whether its GitHub link is on (`relay: GitHub link on`, or what is missing), and names the keys of its env file it does not read: a file written with `GITHUB_CLIENT_ID`… instead of `WEBIDE_GITHUB_*` left the hosted relay without a link, its webhook answered by the page with a 200.

### Fixed

- The sponsor list reads people only: `Organization.databaseId` needs the `read:org` scope, which the `read:user` token of the maintainer does not have, so the whole read failed. An organization cannot link an account anyway (the OAuth link proves a person).

## [1.18.0] - 2026-10-17

### Changed

- The hosted relay reads its sponsor list through the GraphQL API of GitHub (`viewer.sponsorshipsAsMaintainer`, 100 per page, past and private sponsorships included): Sponsors has no REST API, and the endpoint it called does not exist. The Supporter rule is spelled out — **$5 a month or more** on GitHub Sponsors, a higher tier giving the same perks, a one-time payment of $5 or more counting for 30 days — and `cancelled` arrives at the end of the paid period, so a sponsorship pending cancellation keeps access until it is actually cancelled.
- The keys of the GitHub setup are the ones the code reads: `WEBIDE_GITHUB_CLIENT` and `WEBIDE_GITHUB_SECRET` (the OAuth App), `WEBIDE_GITHUB_TOKEN` (a classic token with the `read:user` scope alone, which reads the sponsor list) and `WEBIDE_GITHUB_WEBHOOK` (the secret of the Sponsors webhook), in docs/self-hosting.md and in the env template of `scripts/deploy-relay.sh`. docs/relay.md gives the setup itself: an OAuth App whose callback is `https://<domain>/_relay/github/callback`, the token and its expiry, and the webhook of the Sponsors dashboard posted to `/_relay/github/webhook`.

### Fixed

- The `sponsorship` webhook reads the real payload of GitHub (`sponsorship.sponsor`, `sponsorship.tier`; `created`, `tier_changed`, `edited`, `cancelled`, and the `pending_*` events, which change nothing) and moves one row of the cached list at a time: it no longer replaced the whole list with its in-memory copy, which a restart had emptied.
- The cached sponsor list keeps the tier, the amount and the start of each sponsorship (three columns added on migration), which the $5 rule needs; a row written by the previous versions counts again once the list has been read.

## [1.17.0] - 2026-10-16

### Added

- **Desks**: each project has numbered desks (`1 2 3 +` in the menu bar), like the virtual desktops of GNOME or KDE, each with its own layout: tabs, splits, tool zones, panel sizes. A desk has its URL (`/project/<id>/desk/2`, `/project/<id>` being desk 1): a click switches the window, a middle click opens the desk in a new tab, so each screen shows its own desk. `Ctrl+Alt+1…9` goes to a desk, `Ctrl+Alt+Shift+1…9` sends the active tab there, as do *Move to desk N* in the tab menu and dropping a tab on a desk number. Desks are renamed and removed from their menu; the files stay shared, and the Recent Files belong to the project. The current layout becomes desk 1.
- **Grid of tiles** (a desk's menu), like i3: no rails nor zones, the window is a tree of tiles. A tile is either a group of files with its tabs or one tool alone (Git, a terminal, the kanban board…), with *Open in a window* and *Close* in its corner. `Ctrl+Alt+Enter` opens a file, a tool or a new terminal in a new tile, on the right or below (`Ctrl+Alt+V` switches, a line marks the side); `Ctrl+Alt+Shift+arrows` move the focus; `Ctrl+Alt+Shift+R` resizes with the arrows (12 px, 48 with Shift). A file opens in the group of files focused last.
- **Scrolling columns** (a desk's menu), like niri or PaperWM: the same tiles in columns side by side, 3 in sight on a desktop, 2 on a tablet, the view following the focus. `Ctrl+Alt+Shift+PageUp/PageDown` move a column, `Ctrl+Alt+Shift+F` cycles its width (or drag its edge), `Ctrl+Alt+Shift+S` / `U` stack a tile in the column on its left or take it out; a strip of marks under the columns shows where you are. Switching between Grid and Scroll keeps every tile; back in Full, the tools of the tiles show in their zones.
- A console opens alone in a window of its own (`/project/<id>/console/<id>`).

### Changed

- Tools no longer open as tabs of the editor in the Full layout: a zone has *Open in a window* only.

## [1.16.1] - 2026-10-16

### Fixed

- Wake-on-LAN from a pod running under WSL (a Windows machine that stays on): the pod reads the networks of Windows and sends the magic packet through `powershell.exe`, since a broadcast does not leave the WSL 2 virtual machine. It publishes no card of its own, the ones it sees being virtual.

## [1.16.0] - 2026-10-16

### Changed

- No passkey for Wake, Shut down, Reboot and Restart on the LAN: a window on the pod itself (its token, or `127.0.0.1`) already holds the terminals of the machine, so the pod signs the action with its own key. Through the relay the browser still signs with its passkey.
- Links to the IDE given to Claude Code work without Tailscale: with no `publicUrl` set, a paired pod with a relay gives its page on the relay origin (`https://<relay>/pod/<key>`), and the local address (`http://127.0.0.1:<port>`) beside it.

### Fixed

- A page of a pod on the relay origin opened in a tab of its own (a link, a new tab) opens in the bootstrap page instead of a blank page, also before the Service Worker is installed.
- The Service Worker of the relay carries the query string of a request to the pod (it was dropped: `/open?path=` and previews with a query) and follows the redirects of the pod.

## [1.15.0] - 2026-10-16

### Added

- Power from the home page (relay milestone 7): **Wake** a pod that sleeps, and **Restart the pod**, **Reboot** or **Shut down** one that runs, from any device of the account — a phone through the relay included. The browser signs each request with its device key, and the pod it is for checks it (account, revocation list, freshness, no replay). Each action is confirmed first.
- `sudo web-ide-pod allow-shutdown` lets the pod of a user shut down and reboot its machine (a polkit rule, `-remove` takes it back), and tells the Wake-on-LAN state of the wired cards with the command that keeps it on. Without it, Reboot and Shut down are disabled with the command in their tooltip. `install.sh` prints the command.
- Wake-on-LAN: each pod tells the other pods the cards of its machine; a pod on the network of a sleeping one sends the magic packet, and when the pod of the page is not on it, the relay asks every other online pod of the account. The hosted relay carries the new messages from this version on.

## [1.14.0] - 2026-10-16

### Fixed

- A page of the relay back from sleep reconnects without reloading the app (#76). A phone that sleeps keeps its tunnel open on its side while the pod closes it; the page only noticed when ICE failed, then reloaded the app, often while the user was typing. The close of the rpc channel now drops the tunnel (its reader no longer replaces that handler), the app asks the pod when the page shows again after 5 s hidden and has the tunnel dropped when no answer comes within 4 s, and a tunnel to a pod still online is dialled again to that same pod without reloading the frame: the app takes its channels again and keeps its page and what is being typed. The draft of the assistant box is also kept in the session of the tab, for a tab the phone discarded.
- TURN over TLS on 443 now works for a client that names no ALPN protocol (#74). Pion, the WebRTC stack of the pods, dials it without one: the relay sent it to HTTPS, the allocation never came, and a pod held its answer to every browser for the 8 s cap of its candidate gathering. The relay now reads such a connection after the TLS handshake — a STUN message goes to TURN, anything else to HTTPS — and routes each connection off its accept loop. The answer of a pod comes in about 150 ms instead of 8 s.

### Changed

- The home page is one list of the projects of every pod, the last opened first, each with its icon and the badge of its pod, and one line per pod below it (this pod first): online, gateway, version and **Update this pod**, sync key. A project of another pod is edited, re-iconed and removed like one of this pod, and **New project** picks the pod it is created on. A project of a pod offline or of another protocol is greyed, the reason in its tooltip; a LAN peer reachable one way says "LAN one-way". The home button of a project of another pod goes back to the home page of the window.
- The TURN relay ports of the hosted relay are `20000-22839`, below the ephemeral range of the kernel whose outgoing connections could take them; the load-test instance uses `23000-23499`, apart from it. `deploy-relay.sh --setup` drops the firewall rule of the range the service ran with.
- The relay page opens its identity link at once, beside its store, its wordlist and the session of its device, and its journal says when the device is ready (#75). The pod of the link, or the one opened last, is named in the URL of that link (`/_relay/identity?pod=&session=`): its ICE servers come with the link, without a round trip of their own.
- The relay page signals its tunnels on its identity link (#75): one WebSocket and one TLS handshake instead of two, and the offer to the pod of the link (or the one opened last) leaves as soon as the link is open, while it proves itself and reads the revocation list and the pods. The handshake still checks the device key the pods list names, and the early tunnel is dropped for a new one when that list names another entry. `/_relay/signal` stays for the token mode and the other clients.
- A pod answers a tunnel at once and trickles its later candidates (#75): the answer leaves with the candidates gathered within 50 ms, and a TURN allocation that takes longer follows as a `candidate` message. It used to wait for the whole gathering, up to 8 s. A pod dialing another one does the same with its offer and keeps reading the candidates of the other until the channel opens; a candidate of a browser that comes before its offer is set is kept until then.

### Added

- The page of the relay is kept by its Service Worker (#73): the bootstrap page, its scripts, the identity module, the wordlist and the installable app are precached, and the page of a pod is kept under the build of its front end (a hash the pod tells in its handshake). A reload through the relay fetches no static file — it pays the connection only. A new shell on the relay installs in the background and the page offers a **Reload** bar; with the relay down, the cached page says so.
- The journal of a connection through the relay runs to the home page of the app (#75): the app tells its start, its first message from the pod and its home page, and the journal stays readable once the app is open — Settings > Remote access > Connection journal, with Copy.
- The connection card of the relay page says what each step does (#74): the sub-step it waits for and since when, the candidates and the path ICE chose, and a **Details** journal with times and a Copy button. A sub-step that stalls says what blocks and why, with Retry. The pod logs one line per tunnel step (offer, answer, ICE, handshake).
- The footer of the relay page offers **Install the app** where the browser hands it its install prompt, and the Share › Add to Home Screen hint on iOS.

## [1.13.1] - 2026-10-15

### Changed

- A relay with a domain advertises the domain alone in its ICE URLs: TURN over UDP on 3478, and TURN over TLS on 443 as the fallback of a network that blocks UDP. Each TURN URL costs a relay port on each end of a tunnel; the hosted relay advertised its domain, IPv4 and IPv6, each over UDP, TCP and TLS — up to 9 per end. A session now costs 4, about 710 simultaneous sessions on the hosted relay instead of about 236. A relay without a domain is unchanged.
- The hosted relay relays on 2840 ports (`-turn-ports 49160-51999`, was 840), and `deploy-relay.sh --setup` writes a firewall rule ufw accepts for the range (it refused `--force` with a range), replacing the old one.
- docs/load.md: the numbers of the relay under load (#72) — pages, signaling and TURN tunnels up to 500 sessions — and the wall it runs into first, its relay ports.

## [1.13.0] - 2026-10-15

### Added

- The hosted relay at **antennae.space**: a relay you can use without running one. A pod with no relay connects to `wss://antennae.space` (Settings > Remote access, where the URL is edited and the link turned on or off while the pod runs); the page of the relay pairs a device and opens its pods.
- A monthly TURN quota per account (10 GB on the hosted relay): the bytes relayed are counted per device key and aggregated per month in the base of the relay. Over the quota a browser gets no TURN credential — the bootstrap page says the quota is reached, Settings > Remote access tells the same month, and the pod is told the same figure. `-quota 10GB` sizes it on a self-hosted relay.
- GitHub Sponsors: a pod account linked to a login on the sponsor list of the repository is shown lifting the quota, and its credentials are issued over it. `-github-env` gives the relay the credentials of the check.
- `/_relay/status`, anonymous JSON: what the relay answers (up, version, uptime), the pods online, the accounts seen in the last 30 days, and what it carries — pod, browser and identity links, TURN allocations open, the size of its relay port range, resident memory, file descriptors, goroutines.
- TLS of the relay on both stacks: `-domain antennae.space` gets the certificate from autocert (certbot not needed), the HTTP and HTTPS ports answer on IPv4 and IPv6, and TURN is advertised on both addresses. A strict Content-Security-Policy on every page of the relay, HSTS on the TLS answers.
- `deploy-relay.sh --setup` brings a host up from nothing (service user, data folder, unit with the flags of the hosted relay, firewall, unattended upgrades, nightly backup timer), idempotently; `scripts/relay-watch.sh` runs off the host — it pulls the backups (30 days kept), checks `/_relay/status`, and installs the two user timers.
- `make load-relay` / `make load-relay-down` (#72): a load test of a relay. `relay/relayload` drives one over its own protocol — HTTP and WebSocket links, WebRTC tunnels with the token handshake and a payload pumped through them — in three tiers (pages, signaling, TURN), sessions ramped then held, `/_relay/status` read while it happens. `scripts/relay-load.sh` installs a second relay on the same host (its own unit, data folder, ports and a narrow TURN range) so the hosted one is never touched.
- `deploy-relay.sh --check`: the flags of the unit's `ExecStart` are looked for in the help of the new binary, on the host, before anything is replaced — `Restart=always` turns a binary that does not know a flag into a crash loop.

### Changed

- A tunnel of the load generator comes up in 2.9 s instead of 22.8 s: the offer no longer waits for the ICE gathering to finish, candidates are trickled as a browser sends them, and those that arrive early wait until the peer connection they belong to exists.
- The pod, browser and identity links refuse a frame over 1 MiB.
- docs/relay.md describes the hosted service as it runs, docs/self-hosting.md is a guide for running your own (domain and DNS, flags, systemd unit, firewall, backups, moving a pod to another relay).

## [1.12.0] - 2026-10-14

### Added

- `make deploy-relay`: the hosted relay (antennae.space) updated from the current tree — built for Linux x86_64, installed on the host, its service restarted, and the Service Worker it serves checked against the build. `RELAY_VERSION=v1.11.0` deploys a published release with its checksum, `RELAY_ROLLBACK=1` goes back to the previous binary kept on the host. The data of the relay (its base, its VAPID key, its certificate) is never touched.
- Phone: the page never zooms. `touch-action` on the document and a guard on the start of a two-finger touch: pinch and double-tap zoom are refused everywhere in the window, the overlays mounted outside the app (menus, modals, popups) included; the doodles and the board keep their own pinch. The pages served by the pod (pairing, *update this pod*, errors of a preview, the bootstrap page of the relay) are fixed too.

### Fixed

- Phone: the chat no longer zooms when the message box is edited. iOS zooms a focused field showing text under 16 px: on a phone every editable (the message box, the editors, the fields, the terminal) takes 16 px at least, a size of code this device chose above that still applying, the gutter of the editor keeping the size of the lines. A zoom the system imposes anyway is undone by re-applying the viewport.

## [1.11.0] - 2026-10-14

### Added

- Multi-pod protocol versions: each pod tells which multi-pod protocol it speaks, the home page marks a pod of another one (*older version* or *newer version*), and nothing crosses the gap — no route, no gateway of the site, no project link.
- *Update this pod* on the home page: a pod running a release offers an outdated pod the version it runs itself. The browser signs the request with its device key; the pod it names checks it against the account it pinned and its revocation list, then runs the installer it installed, outside the process it restarts. A pod that does not run as the service is given the command to run there by hand.
- Push notifications through the relay (Settings > Notifications, on the relay origin): the agent finished or asks for you, tests failed, feedback on a ticket; a switch per kind and per device, nothing while the device shows a window of the pod, a click opens the conversation or the ticket. The pod encrypts each notification for the browser (RFC 8291): the relay signs (VAPID) and forwards ciphertext only, to the registered endpoints of signed, non-revoked browsers of the same account.
- The bootstrap page of the relay installs as an app (PWA) and remembers the last pod.
- Agents tool: Claude Code, opencode and pi in tabs through the Agent Client Protocol, beside the assistant. Streamed messages, thoughts, plan, tool calls with their diffs, permission cards, mode / model / effort of the agent, Stop. The adapters are installed by the IDE on demand. A session runs in the keeper and survives the pod; an agent that ends is restarted with its session loaded.
- MCP of the IDE: the tools of the assistant for Claude Code and the CLI agents — consoles (`list_consoles`, `read_console`, `console_input`), Docker (`docker_ps`, `docker_logs`), previews (`share_preview` offered with a click, `list_previews`), and the window: `open_file`, `open_diff`, `focus`, `show_message`, `request_doodle` (the user draws, the agent gets the image).
- Work time and cost of the agents: per session (tab tooltip), per ticket (badge) and per project (Agents launcher, Infos tool) over today / 7 days / all; tokens per model from Claude, opencode and pi, priced by a table kept in the pod (`<data>/prices.json` to add models), shown as an API equivalent under a subscription.
- Agents tool: the message box of the assistant for the sessions — `@` files, `/` the commands the agent announces, images, files and doodles sent as ACP content blocks, a queue for the prompts sent during a turn (kept by the pod), ↑ / ↓ history, the agent's mode and model as the mode and model buttons of the assistant, the context ring and its popover (session time and cost, *Compact now*), full screen, the phone layout.
- Kanban: a *Development agent* setting (assistant, or Claude Code / opencode / pi of the Agents tool). With an agent, *Start development* opens one session per ticket in its worktree, briefed with the ticket; corrections go to the same session; the ticket opens it; removing the worktree ends it. Every agent session gets the MCP server of the IDE (kanban tools), and `kanban_get` / `kanban_conversation` / `/review-dev` read the session.
- Questions tool: every question waiting for you (permissions and forms of the Agents sessions — Claude's AskUserQuestion included —, `ask_user` of the assistant, and a new MCP `ask_user` for the CLI agents) in one list, and a modal with the last message of the agent that opens by itself when the question is not on screen (a setting, an override per session); a push notification on a new question.
- Agents tool: a follow mode per session (the eye of the message box) opens in the editor each file the agent edits, for Claude Code, opencode and pi.
- The Service Worker of the relay keeps the assets a pod serves as immutable: one cache per pod and per version of that pod, read before a fetch is carried through the tunnel, written under a cap of 8 MB per entry, dropped when the pod declares another version or after a month. A reload of the page no longer carries the app: 1.5 MB and 4 channels become 1.7 kB and 2. The page itself, its `/api` calls and the previews always go through the tunnel, so a cached asset never stands for a live connection.
- What a load of the relay page costs is measurable: `window.bootTimings` (the Service Worker, the device, the identity link, the signaling, the handshake, the app) and `window.httpChannels` / `window.httpBytes`, printed by the `relay` suite on the first load and on a reload.

### Changed

- A project of another pod of the LAN opens under `/_lan/pod/<key>/` of the local pod, not on a port of its own: it stays in the window of the installed app, with no warning bar of an outside site.
- On the relay page, the tunnel and the Service Worker start together: the page no longer waits for the (slow, once per browser) activation of the Service Worker before dialling the pod. A first load reaches the tunnel in 32 ms instead of 2011 ms, a reload opens the app in about 650 ms.

### Fixed

- Agents tool: *Install* failed with `ENOTEMPTY` after an interrupted npm; the IDE now removes the folders it left, runs one install at a time and shows the npm errors without its warnings.

## [1.10.0] - 2026-10-12

### Added

- The IDE installs as an app (PWA) from Chromium browsers: its own window, where shortcuts such as `Ctrl+Tab`, `Ctrl+W` or `Ctrl+N` reach the IDE.

### Changed

- Assistant: a compaction (automatic, `/compact` or asked by the model) summarizes all but the last 10 steps; one long turn alone can be cut. Every compaction keeps its card in the conversation, the last one open on its summary.
- Assistant: the reasoning of the current turn goes back to the model; an answer without text nor tool call ends the turn with an error.
- e2e: `run.sh -j N` runs the suites in parallel workers.

### Fixed

- Passkeys also offer ES256 and RS256: Google Password Manager, iCloud Keychain and Windows Hello refused an Ed25519-only passkey.

## [1.9.0] - 2026-10-12

### Added

- Remote access through a relay (`web-ide-pod relay`, open source and self-hostable): signaling, STUN and TURN (also over TLS on 443), a bootstrap page and a Service Worker. A pod started with `-relay` keeps one outbound WebSocket to it, with no port to open; from any browser on another network, the app, its terminals, its file transfers and the app previews come from the pod over WebRTC DataChannels, end to end encrypted. The token is proved inside the tunnel, bound to both DTLS fingerprints, and never reaches the relay. Settings > Remote access shows the link and its state.
- Accounts without e-mail or password: `web-ide-pod pair create` makes a 24-word recovery phrase, shown once (numbered) and never stored, with three words asked back; `pair restore`, `pair join` (a code, a terminal QR and a 4-word fingerprint), `pair status`. Each pod and each browser has its own device key and a certificate signed by the account key; every connection is a mutual proof between two certificates, so a relay that swaps an offer is refused.
- Settings > Remote access > Devices: pair a browser with the phrase (its keys unlocked by a passkey, WebAuthn PRF; recent browsers only), list the devices of the account with their fingerprint, approve a pairing request, invite a phone by QR, revoke a device (a signed list, checked by every pod).
- The pods of one account find each other on the local network with no relay: mDNS, or an address typed in Settings > Remote access > Local network. The home page shows one Projects block per pod of the account; its projects open through this pod, their page and terminals coming from the pod that holds them. A paired pod opens a LAN port (`:4436`, `-lan`); only the pods of the account are listed, each one proving its certificate bound to the TLS link.
- Pairing and revocation without a relay: `pair join` waits on the LAN and is approved in Devices on `localhost`, `pair join --phrase` joins under its own key, `pair revoke <key>` signs a list from the phrase typed. A revocation spreads from pod to pod and reaches the relay as soon as a pod of the account does.
- Markdown files open rendered in the editor: a floating button at the top right (or Alt+M) shows the source and back at about the same place, a double-click on a block shows its line in the source. Links open the files of the project, anchors scroll to their heading, images of the project are shown.

### Changed

- A new editor tab opens first, on the left of the bar (a tab already open keeps its place). The active editor tab has an inner border, thicker at the bottom.
- A tool given the focus by its shortcut keeps it when its rows are rendered again a moment later.

## [1.8.0] - 2026-10-10

### Added

- A shell command of the assistant looks as in the Console: its prompt line with a button to copy the command, its output with its ANSI colors (kept by the pod for the page, the model still reads the plain text), and its exit code in its row (red when it fails).

### Changed

- The reasoning and the tool calls of the assistant are joined in one block across its answers, until a text or a card. The last block of the conversation stays open; each one above it is folded behind a label with its number of actions, its failures and the time spent on it (generation and tool runs), opened and folded back by a click.
- The summary of a tool call no longer shrinks to nothing next to a long target.
- Roadmap of the kanban: no more column of row labels; the lineages linked by dependencies are grouped as a staircase (each one right below the one it waits for), with a gap around each group.

## [1.7.0] - 2026-10-10

### Added

- Word wrap in the editor (setting: Markdown and text files by default, every file, or never; *View › Wrap the long lines* or `Alt+Z` for the open document): long lines wrap at the width of the editor; the gutter, the carets, the folds and the guides follow the rows.
- Markdown lists continue on Enter (`- `, `1. ` numbered on, `- [ ] `); Enter on an empty item ends the list.
- The message box of the assistant is a Markdown editor: the font and the editing of the code editor (highlighting, word wrap, multiple carets, `Alt+J`, undo), Enter adds a line, `Ctrl+S` or `Ctrl+Enter` sends; `@paths` and `/commands` are highlighted. A full screen mode (`Ctrl+Shift+E`, Esc to leave) gives it the whole tool.
- LED strips around the ticket bar of the message box show the mode (Orchestrator green, Build yellow, Briefing orange, Plan blue, violet during a compaction): brighter with the focus, pulsing while the assistant works.
- Complexity of a ticket and of a test feedback (low, medium, high), estimated by the model with the plan and the feedback it adds, editable: it routes the sessions. *Briefing*, *Start development*, *Fix session* and *Fix feedbacks* run the integrated assistant with the effort of the complexity (Max, Dynamic, Low) on a click, and list every level with Claude Opus, Sonnet or Haiku; *Review* offers Opus or Sonnet.
- The cards of the board list the titles of their goals and show the time of the answers of their conversations; the ticket view shows it next to each conversation (sub-agents included, the thinking in the tooltip).

### Changed

- The message box of the assistant is docked at the bottom of the tool like an editor pane, its buttons in the order Mode, Dictate, Attach, Options, with a short placeholder (*Message…*).
- The ticket bar of a conversation sits on top of the message box: *Ticket #n*, its status, and the role of the conversation on the right.
- Plan, Briefing and Orchestrator write scratch files in `/tmp` and run the commands confined to it freely; Build changes the project and `/tmp` without asking.

### Fixed

- Build mode: a known program called by its path in a bin folder (`~/sdk/go/bin/go test`, `/usr/bin/env make`) runs freely like the same program called by its name; the prompt asks the model to call the programs by name, a variable such as `$GO` still asking.

## [1.6.0] - 2026-10-10

### Added

- *Review* of a ticket (*In progress*, *To test*): Claude Code (Opus) reviews the change of its branch, runs the tests, adds each finding as a test feedback and the verdict as a note (MCP prompt `review`). A split button: the integrated assistant will join it.
- Split buttons: *Briefing*, *Generate the plan*, *Start development* and the *Fix session* of a feedback start the integrated assistant on a click; their arrow offers Claude Code instead, in a terminal. The MCP prompt `fix` takes the id of one feedback.
- *Fix feedbacks* replaces the validation of a ticket while a test feedback is open (one session for all of them, assistant or Claude Code); the pod refuses to close the ticket or validate its step until they are handled.
- The model adds test feedback (`kanban_feedback` action `add`) and edits or deletes goals (`kanban_goal` actions `edit`, `delete`), for the assistant and Claude Code.

### Changed

- The ticket view lists the sections of its status first, then, under a rule, those of the earlier statuses, folded; lineage, linked files, attachments and history aside. A closed ticket keeps the sections with content.
- The header of a ticket keeps its main actions (*To test*: *Add feedback*, *Review*, *Validate*); the others, *Open the worktree* among them, are in *More actions*. The *Claude Code* button is gone: its actions are in the split buttons and *More actions*. *Close the ticket* is now *Validate the ticket*, shown only once its lineage is finished, else *Validate the step*.
- The priority and the size of a ticket are fixed once its development started: badges in the view, refused by the pod (a plan written later keeps the size).
- The pull request section shows once a pull request exists or can be made.

### Removed

- Linked commits (the section, `kanban_link_commit`): *Git and changes* shows the commits of the branch.

### Fixed

- The context of the llama-swap models survives a restart of the pod (kept in `llm-contexts.json`).

## [1.5.0] - 2026-10-09

### Added

- Claude Code answers the local assistant: the MCP tools `kanban_reply` (a message in a conversation linked to a ticket) and `kanban_answer` (the `ask_user` questions waiting); `kanban_conversation` lists the questions waiting. The thread marks what Claude wrote or answered.
- The Orchestrator adopts a conversation that runs on its own (`agent_adopt`), and follows from their start the developments its cards start: such a conversation becomes its sub-agent, announces itself with a note, keeps working with the user and reports when its task is over.
- The Orchestrator resumes a conversation whose last answer failed (`agent_resume`), from its last completed step, and adopts it on the way.
- `kanban_conversation` (MCP) reads the last messages only (`last`) with the tool calls, errors and notes (`tools`); the skill `/review-dev` of this repository reviews the developments in progress with it.
- Reasoning effort of the assistant (options of the message box): *Dynamic* by default, or fixed at *Max*, *Medium* or *Low*. Dynamic thinks the most after a message of the user, medium after tool results, low after a step of simple edits or bookkeeping that succeeded, the most again after a failed or refused call. The *Effort tool* switch offers `set_effort` to the model, which then chooses the level until the user writes again. The block of the reasoning shows the effort of the answer. Sent as `reasoning_effort` in `chat_template_kwargs` (Qwen 3.8 templates; Strata needs `"effort_position": "end"` to keep its conversation cache when the effort changes).
- A server of kind *OpenAI-compatible* that is llama-swap is treated as the local servers behind it: its models can think (the *Thinking* option and the effort show), and it gets the fields of llama.cpp (`chat_template_kwargs`, the progress of the prompt reading).
- Statistics of the assistant, a view next to the board (tabs *Board* / *Statistics* in its column, a button in the header): speeds of reading and writing, cache, time generating and thinking (with the estimated share of the thinking tokens), by reasoning effort, time and failures by tool, answers calling several tools at once, repeated calls, the context now estimated by part, its curve and the compactions. *This conversation* adds its sub-agents (each detailed); *Whole project* filters by model, effort and period. Followed live during an answer.
- Each message of a conversation keeps when it came (`at`); a tool call keeps its wait for the approval (`waitMs`) and the kind of its failure (`failure`: `usage` for a wrong call — a parameter missing or invalid, an unknown tool, an `old_string` not found —, `exit` for a command ending with a code, `error`).
- The local terminals survive the updates of the pod: they run in a second service, the keeper (`web-ide-keeper`, installed by `install.sh` next to the pod, replaced only when its protocol changes). Restarting the pod no longer ends the shells; the page reconnects and shows their output from where it was, without gap or duplicate. Without a keeper (`-keeper off`), the pod runs them as before.
- The conversations of the assistant survive the updates of the pod too: the answer being written goes on through the keeper (an HTTP relay keeps it), a command of the agent running (`bash`, `run_command`) is followed again, an approval waiting is asked again, without asking the model twice. The keeper speaks protocol 3.
- The terminals and the commands of the agent of an SSH project run in the keeper too, on its own connection (the host key accepted by the pod, pinned): they survive the updates of the pod.
- The keeper updates itself in place (`web-ide-keeper keeper -upgrade`, used by `install.sh`): it re-executes its new binary in the same process, keeping its local terminals and their output; it waits for the answers being written and the SSH commands (or cancels them with `-force`), closes the SSH terminals, and stays as it was when the update fails. A keeper older than this one is restarted once.

### Changed

- The conversations of the assistant: the last Orchestrator conversation first with its working children, then the other active conversations as trees, then the history by day; an ended sub-agent leaves its parent for the history of the day it ended.
- An orange dot marks a conversation waiting for an answer, a red one a conversation whose last answer failed; both stay among the active conversations. *Abandon* leaves a failed conversation (a sub-agent is stopped, its parent told). The older Orchestrator conversations with working children keep their tree at the top.
- Worktrees open in the same window: the worktree selector (and *Start development*, *Open the worktree*) switches the explorer, the search, the Git tool and the new consoles without reloading; tabs and consoles of several worktrees stay open side by side, each with a chip (`#<n>` or the branch). The selector shows *Ticket #<n>*; *Open in a new window…* keeps the former way. A development conversation keeps working in the worktree of its ticket.
- The steps of an answer are blocks: the reasoning like the tool calls, each with its duration, counted while it runs. The running block is open and follows its stream (the reasoning, the output of a command as it comes); it folds once done, unless the user toggled it.
- The system prompt asks the model to put the tool calls that do not depend on each other in one answer: fewer round trips, and less thinking between them.

### Fixed

- git run by the assistant takes `auto` as its comment character: a `git rebase --continue` no longer strips the `#<n>` subject of the ticket commits.

## [1.4.0] - 2026-10-07

### Added

- Sub-agents: the assistant delegates a task with `spawn_agent` to a child conversation (fresh context, same rights) running in the background; the child notes its progress, asks its parent and reports, its questions and report waking the parent, which replies (after asking the user if needed), writes to or stops it. What a child needs confirmed goes to the user. Cards in the parent thread, children nested under their parent in the history.
- Cloud providers: a server kind *OpenAI-compatible provider* (OpenAI, OpenRouter…) with its API key kept on the pod, models listed or typed by hand, reasoning and cost read from the stream, rate limits retried and errors explained. Servers can be offered to sub-agents with a note; the assistant picks the server and model of a child (default in the new *Sub-agents* settings tab), whose card shows its tokens and cost.
- Orchestrator mode, the default of a new conversation: it tells what to work on next (`kanban_next`) and what was done (`kanban_history`), offers actions as cards the user clicks (start the development, generate the plan, open a ticket or a conversation), and moves the user into the right conversation (`open_conversation`: an idea goes to a Briefing). It changes no file; its sub-agents may delegate once more.

### Fixed

- A message queued just as a conversation ended stayed in its queue: the conversation now starts again with it.

## [1.3.0] - 2026-10-07

### Added

- Phone layout (720 px wide or less): one bar of three rows with the menus and a single row of icons (the editor first, then the tools), one view at a time full screen, the editor brought back when a file is opened and locked until a double tap (a padlock locks it again), no field focused by itself, the caret line kept above the keyboard, and no zoom of the page.

## [1.2.0] - 2026-10-06

### Added

- Whiteboard of a conversation: its doodles as read-only pages, next to the conversation in a wide assistant or in its place in a narrow one, with zoom, pan, thumbnails and *Reuse*; *Show on the board* from a doodle of the thread.
- The assistant draws on the board: `board_draw_doodle` (layouts, flows, sketches, or annotations on a clone of a page) and `board_draw_image` (an SVG it writes, an image of the project, or a capture of the screen shared by the user); it reads back the description and the image of each page, and its pages go to the tickets like the doodles. The images sent in a conversation are pages of its board too.
- App previews: the assistant offers to try the app with `share_preview`; a click starts its command, waits for its port and opens it on a temporary HTTPS URL of the tailnet (private, the cookie of the IDE required), or public with Tailscale Funnel; it stops with its command. Listed in the new *Previews* tab of the Docker tool.

### Fixed

- A transparent GIF or WebP put under a doodle had a black background: only JPEG images are kept as JPEG.

## [1.1.0] - 2026-10-06

### Added

- Claude Code on the kanban: an MCP endpoint of the pod (`/mcp`) gives Claude Code the tools of the assistant on the tickets, the conversations of a briefing, the start of the development, and the commands `brief`, `plan`, `dev` and `fix`; its changes are shown as written by Claude.
- *Claude Code* menu of a ticket (brief, plan, develop, fix) running Claude Code in a terminal of the IDE; the setup command in the kanban settings.
- Claude Code mod (`claude-mod/`): links to the project and to the ticket of the worktree, and the files changed by Claude, above the prompt, opened in the IDE in one key; `/webide <file[:line]>`.
- `publicUrl` (config, `-public-url`): the address of the IDE in the links given to Claude Code (a Tailscale name…); `/project/<id>?ticket=<n>` opens a ticket.
- File links (`/open?path=…&line=…`): a click on a file mentioned by Claude Code opens it in the IDE.
- Lineages of tickets: the steps of a ticket are developed one after the other in its worktree and on its branch, each one once the previous one is validated, and the ticket is merged once they are finished; a ticket may wait for tickets of other lineages (merged or done). Blocked starts are refused to the models and can be forced by the user; badges on the cards, a *Lineage* section in the ticket, `parent` and `depends_on` in the kanban tools.
- The agent of the assistant runs in the pod: a conversation goes on with its window closed (or the phone asleep) and shows up again when a window opens, several conversations run at once (a number per model server, the others wait in a queue shown in the conversation and the history list), and every window following a conversation can write to it, answer its questions or confirmations, or stop it.
- Question types of `ask_user`: an idea to validate (swipe on a phone), two approaches compared side by side, items to rank (or a top N), a concrete scenario, or choices with their pros and cons; on any question "I don't know", "Up to you" and a note. A call breaking the rules of a type is refused with an error naming the question.
- Graphs of questions in `ask_user`: a follow-up is asked only when the answer leading to it is chosen, with a breadcrumb; leaving the anticipated path (free answer, "Yes, but…", "I don't know") sends the round at once so the model rethinks.
- Roadmap view of the kanban: a row per lineage, blocks as wide as the estimated size of their ticket (S, M, L, XL, written with the plan), what can start, what is blocked, and the dependencies between lineages at a glance.

### Changed

- A stopped or failed answer of the assistant resumes from its last completed step (*Resume*) or starts again from the user message (*Retry*).
- The counters of an answer show the speed of the prompt reading and the share of the prompt found in the cache of the model server.
- Reloading the page or closing it no longer stops a conversation, and a second window following it can write to it instead of being read-only.

## [1.0.0] - 2026-10-05

First release.

### Editor and project

- Block editor for large files (100,000 lines), syntax highlighting with the CSS Custom Highlight API, split panes sharing buffers, multiple carets, folding, indentation guides, find and replace, encodings and line separators, QWERTY and AZERTY shortcuts, themes (including high contrast) with keyboard navigation of the whole interface.
- File explorer with file type icons, git colors and folder marks; Search Everywhere, Recent Files, the switcher and a clipboard history.
- Three-way merge of the changes made to open files by other programs, with a resolution dialog for real conflicts.
- Code navigation through language servers: definition, references, implementations, symbols, completion, rename, formatting, diagnostics.
- Local and SSH projects, project icons, the same session in every browser.
- Terminals and commands, detachable into their own windows.
- Git panel: status, staging, commits, branches, history graph, side-by-side diffs, worktrees.
- Database explorer for SQLite, PostgreSQL and Redis; Docker tool (Compose stack, containers, logs, disk usage) and SSH tunnels.

### AI assistant and kanban

- Agent for llama.cpp and Ollama servers: reads, searches and edits the project, uses the language servers, runs commands, asks questions, follows `CLAUDE.md` / `AGENTS.md` and skills; Build, Plan and Briefing modes; context compaction; Mermaid diagrams; image, PDF and audio attachments; local dictation (Whisper in the browser); doodles to show a layout or a flow.
- Kanban per project: briefing, plan, development in a git worktree per ticket, test feedback, merge, rebase and pull request, each step with its linked conversation.

### Install

- Single binary with the front end embedded; Linux and macOS archives.
- `scripts/install.sh` installs a release as a systemd user service started at boot, optionally served over HTTPS on a Tailscale network.
- English and French interface.
