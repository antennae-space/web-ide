# Glossary

The words of Web IDE, one meaning each. Docs, code, UI texts and AI agents use them as defined here; *Avoid* lists the words not to use for the same thing. No implementation details: those live in the READMEs of the code and in [docs/design](docs/).

## Machines, network, identity

**Pod**
The Web IDE program on one machine: it serves the interface to the browser and does the work there (files, git, terminals, models).
_Avoid_: server, host, agent

**Keeper**
A second program next to the pod that holds the terminals and the model answers being written, so the pod restarts without losing them.
_Avoid_: daemon

**Unit**
A pod or keeper installed as a systemd user unit, started at boot.
_Avoid_: service

**Relay**
An optional server that introduces browsers and pods across networks; it carries only signaling, TURN and encrypted data. Hosted at antennae.space, or self-hosted.
_Avoid_: proxy, server

**Level**
What an account gives the project, which sets its TURN quota on the relay: free, Backer, Supporter or VIP, from its GitHub sponsorship and the VIP list. The best live one counts; they do not add up.
_Avoid_: tier (a tier is the price on GitHub Sponsors, a level is what the relay grants), plan, supporter (for the level itself)

**Backer**
The level of a $2 monthly sponsor: the TURN quota is raised (20 GB on the hosted relay).

**Supporter**
The level of a $5 monthly sponsor, or of $5 paid once (for 30 days): no TURN quota (fair use).
_Avoid_: sponsor (for the level: a sponsor is the person on GitHub, at any level)

**VIP**
The level of a $10 monthly sponsor and above, of $10 or $50 paid once (90 or 360 days), of a person on the VIP list, or of a member of a team within its seats: no TURN quota, and the VIP badge.

**Team**
The tier of a monthly sponsorship of $50 or more, by a person or an organization: the sponsor's team, whose admin adds members who become VIPs. The owner takes no seat.
_Avoid_: company, organization (an organization is one kind of owner)

**Seat**
A place in a team: one per $5 of the monthly sponsorship ($50 is 10 seats).

**VIP list**
The people the admin of a relay makes VIPs by hand (`web-ide-pod relay vip`), by GitHub login or by account id, with an optional end and a note only the admin sees.

**Tunnel**
The encrypted WebRTC connection between a browser and a pod, or between two pods, set up through the relay.
_Avoid_: relay link, channel

**Load journal**
The list of the phases of one load of the app, each with its time and what it carried: the tunnel and the handshake (kept by the bootstrap page of the relay), then the phases of the app itself — its script, its first message from the pod, `project.open` with the timings the pod answers, when the page modules of the plugins were asked (from the list kept for the project, or with the answer), each module that landed, the worktrees, the language packs — down to the project ready, and the bytes split tunnel / cache / socket. Read it in Settings > Remote access > Connection journal, or with `window.bootJournal` and `window.loadJournal`.
_Avoid_: boot log, timings panel

**Port forward**
A local port that reaches an address seen from the SSH host of a project.
_Avoid_: tunnel, SSH tunnel
The RPC methods and the event of the Port forwards tool are still `tunnels.*`, and `.ide/tunnels.json` is read when `forwards.json` is missing (older pages and projects).

**Service**
An HTTP service of a pod's machine (Ollama, a web UI) shared with the other pods of the account, which reach it on a port of their own machine.
_Avoid_: share, shared port

**Account**
The identity shared by a user's members: a key derived from a recovery phrase.
_Avoid_: user, login

**Recovery phrase**
The 24 words the account key comes from; shown once, never stored.
_Avoid_: seed, mnemonic, password

**Device**
A browser holding its own key, certified by the account.
_Avoid_: client, machine; a pod is not a device

**Member**
A device or a pod of the account.
_Avoid_: device (for a pod), peer, node
On the wire and in storage a member is still called a device (the relay's `devices` message and `device` fields, `device.key`, `identity.json`, the text `device revoked`), so that releases keep talking; each such name says so in a comment.

**Pairing**
Adding a browser or a pod to an account: the recovery phrase typed, or an invite approved by a device already in it.
_Avoid_: enrolment, join (as a noun)

**Access token**
The secret of the first link of a pod (`?token=`) that opens it in a browser, with no account.
_Avoid_: pairing token

**Revocation**
A signed list of the members the account no longer accepts, spread by the relay and from pod to pod.
_Avoid_: ban

**Cluster**
The pods of one account that see each other on the local network.
_Avoid_: site, LAN
On the wire and in storage the cluster is still called `site` (the relay protocol fields and the `site` message, the `/api/pods` field, the `webide.relay.site` key of the bootstrap), so that a relay and pods of different releases keep talking; each such field says so in a comment.

**Gateway**
The pod of a cluster the relay sends browsers to; the role moves when it leaves.
_Avoid_: master, leader

**Vault**
The secrets synced between the pods of the account (API keys, database passwords), off by default and encrypted.
_Avoid_: keychain

**Settings sync**
The pods of one account share their settings through the relay, which stores only ciphertext.

**Notification feed**
The notes the pod keeps, committed before any push: a window that was away, a device with a kind off, and a device whose push failed all read the same entries back, with the read state of each viewer.
_Avoid_: inbox, history, log

## Projects and the window

**Project**
A folder, local or on an SSH host, opened in the IDE, with its own kanban, conversations and project commands.
_Avoid_: repo, workspace

**Projects folder**
The folder where a pod makes new projects (`~/Apps` by default).
_Avoid_: workspace
The flag `-workspace` and the `workspace` key of `config.json` are still read, and so are the RPCs `workspace.get`, `workspace.set` and `workspace.dirs` (with the `workspace` field of the answer) that pods and pages of different releases call.

**Worktree**
A git worktree of a project, made for a ticket in development; it shares the kanban and the conversations of its project.
_Avoid_: branch, clone

**Desk**
One arrangement of a project's window: its layout mode, tabs, consoles and previews. A project has one or more.
_Avoid_: workspace, session
The pod stores the state of a desk in `desks/` (it was `sessions/`, read and moved on first use); on the wire it is still called `session` (`session.update`, `session.changed`), so that a page and a pod of different releases keep talking. Its **desk key** is the project id for desk 1, `<project>@<n>` for the others (`desks.Key`): the desk a console belongs to.

**Tool**
A part of the window shown from a rail icon: Explorer, Git, Kanban, Console…
_Avoid_: panel, view; for what a model calls, see *Tool call*

**Rail** / **Tool zone**
The icon bars on both sides of the window / the four corners where the tools show.
_Avoid_: sidebar

**Corner**
The group of buttons at the top right of a tool zone or of a tile: the buttons of the tool (`toolCorner`), then the **⋮** of its options menu. It has no close button of its own: *Close* in that menu, or the rail icon of the tool. The head of a tool leaves their room; a tool has no button of its own in its head, apart from the button that opens its side panel, at the left end. A tool shown in a window of its own has no corner and keeps its buttons in its head.
_Avoid_: toolbar, header buttons

**Options menu**
The **⋮** of a tool's zone or of its tile (and the menu of a tab, and a right click on either): the items of the tab, then the items the tool's plugin contributes (`toolMenu`), then the core items, always last (*Open in a tab*, *Open in a window*, *Close*).
_Avoid_: context menu, kebab menu

**Menus button**
The 2×2 grid of the menu bar: it replaces the project block with the File, Edit… menus, and the compact bar comes back on its own. Not a setting. On a phone it sits at the right end of the bar and stays pressed while the menus mode is open — one tap there closes it (the home button becomes the gear while the mode is open).
_Avoid_: hamburger menu, app launcher

**Open items**
Every tab open on the desk of the window, listed in one place: the files and the diffs, the Kanban views and tickets, the SQL consoles, the terminals, the docs, the tools. The desktop opens the list from the menu bar as a modal; on a phone, it shows in the central area while the menus mode is open. Selecting an item shows its tab, and *Close* closes it with the usual tab rules.
_Avoid_: switcher (the recent-files popup), workspace

**Console**
A tab of the Console tool: a **terminal** (an interactive shell) or a **task** (one command running).

**Project command**
A command saved in a project (`serve`, `test`, `setup`…), run as a task.
_Avoid_: script, saved command

**Preview**
A web app of a project shown through the pod, openable on any device.

**Buffer**
The text of an open file, shared live by every window and AI.
_Avoid_: document

**Plugin** ([plugins](docs/design/plugins.md))
A part of the IDE enabled per project, declared by a manifest: tools, tab views, assistant tools, MCP tools, commands, and an optional backend in the pod.
_Avoid_: extension, add-on, module

**Built-in plugin**
A plugin that ships compiled into the IDE, with the same manifest and API as an external one.

**Page module** ([plugins](docs/design/plugins.md#loading-on-demand))
What a plugin runs in the page: for a built-in, its `plugins/<id>/web`, built as a chunk of its own (`plugin-<id>`); for an external one, the bundle the pod serves, run in sandboxed frames. The window asks it as `project.open` answers, and at the next opening, from the list it kept for that project, before the pod answers (#206); it is activated once, and a plugin disabled on the project is never downloaded.
_Avoid_: plugin bundle (the bundle is the archive of an external plugin), front end

**Contribution**
What a plugin adds at one contribution point of the IDE: a tool, a tab view, an assistant tool, a tool of the MCP only, a command, a settings section, items of a tool's *options menu*…

**Catalog**
The texts of one language, by English text: the core's (`web/src/i18n`, `lib/i18n`), or a plugin's (`plugins/<id>/i18n`, for its page and its pod side), looked in first by the plugin.
_Avoid_: dictionary, translation file

**External plugin** ([plugins](docs/design/plugins.md#phase-3-external-plugins))
A plugin installed from its own git repository, at a version of the plugin lock; confined: its views in a sandboxed iframe, its backend under Landlock.

**Plugin lock**
`~/.web-ide/plugins.lock`: the external plugins installed on a pod, each with its version, the hash of its asset and its grants. Per pod, not synced.

**Grant**
A permission of an external plugin accepted by the user (the project's files, a folder of the host, network, connections the pod opens for it, its entries of the vault, a core method…); without it the boundary refuses the call. A connection's destination is allowed apart, at its first use.
_Avoid_: permission (what the manifest asks)

**Confined backend**
The backend of an external plugin: a process of the pod started through `plugin-exec` under Landlock and seccomp, which reaches only its folder, the system, its data folder, the project and the network as granted, and speaks JSON-RPC over its stdio.
_Avoid_: sandboxed process, plugin server

**Sandboxed view**
A view of an external plugin, run in an iframe of opaque origin that speaks to the IDE only through the sandbox API.

**Locked plugin**
A built-in plugin the IDE cannot run without (Files, Code): always enabled, shown greyed in Settings → Plugins.

**Official plugin** ([plugins](docs/design/plugins.md#official-plugins))
An external plugin of the antennae-space organisation, installed by the pod from an archive embedded in its release, with its permissions granted, and used by every project unless disabled on it; confined like any external plugin. Removed by the user, it is not put back.
_Avoid_: core plugin, first-party plugin

**Language host** ([plugins](docs/design/plugins.md#language-packs))
The built-in plugin that runs the language servers of the language packs and shows what they give: Problems, Structure, symbols, completion. Today the Languages plugin.

**Language pack** ([plugins](docs/design/plugins.md#language-packs))
An external plugin that gives one language to the language host: its grammar, its language servers (run confined on this machine with the pack's grants: its program, the folders of the host it needs; on the host of an SSH project as its granted program), its test patterns, its debug adapter (run by the core on its grant `debugger:<type>`, not confined), later its project templates. A server it gives a recipe is installed by the IDE into the pack's *folder of tools* (`~/.local/share/web-ide/tools/<pack>`), looked up before the PATH.
_Avoid_: language plugin, language extension

**Debug host** ([debug](docs/design/debug.md))
The built-in plugin that runs the debug sessions with the adapters of the language packs and shows them: the Debug tool, the breakpoints in the editor.

**Debug adapter** ([debug](docs/design/debug.md#the-language-packs))
The program a language pack names that speaks the Debug Adapter Protocol for one runtime; run by the core on its grant, not confined.
_Avoid_: debugger (for the adapter itself)

**Debug configuration** ([debug](docs/design/debug.md#configurations))
A named way to start or reach a program under the debugger (launch, attach or listen), an entry of `.ide/debug.json`.
_Avoid_: run configuration, launch config

**Debug session** ([debug](docs/design/debug.md#the-debug-tool))
One run of a debug configuration, a tab of the Debug tool, from its start to its end.

**Breakpoint** / **Logpoint** ([debug](docs/design/debug.md#the-breakpoints))
A line where a debug session stops, optionally on a condition or a hit count; a logpoint writes a message to the console instead of stopping.

**Execution line** / **Library frame** ([debug](docs/design/debug.md#in-the-editor))
The line where a paused program is, its top frame: a blue arrow in the gutter and a blue row in the editor. A library frame is a frame whose file is outside the worktree (the Go module cache, GOROOT): dimmed, and folded in the Debug tool.

**Glyph family** ([plugins](docs/design/plugins.md#language-packs))
The group a symbol kind belongs to, which gives its color: *type*, *function*, *variable*, *value*, *other*. `plugins/languages/web/kinds.json` is the one table of the kinds (name, glyph, family) the Structure tool, the Symbols tab, the file structure list and the assistant's `lsp_*` tools read; a theme colors each family (`--sym-type`…) and the detail of a symbol (`--sym-detail`).

**Exportable** / **Private member** ([plugins](docs/design/plugins.md#language-packs))
Whether a symbol is visible outside its file. `plugins/languages/web/visibility.json` is the one table of rules the Structure tool and the pod read: Go, an uppercase first letter (*Greeter* exported, *maxFrame* private); JavaScript and TypeScript, `export`, and `private`, `protected` or `#field` for the reverse; Python, a leading underscore for private; PHP, its modifiers. A language with no entry has no badge.
_Avoid_: public member (for *exported*), visible symbol

**Speed Search** ([plugins](docs/design/plugins.md#language-packs))
The inline filter of a tree (Structure today): typing in the focused tree, Ctrl+F or the magnifier opens a box, and only the symbols whose name fuzzy-matches the query stay, along with the parents that lead to them, the characters the query hits highlighted. Escape clears it and brings the folds back.
_Avoid_: filter box, quick open (for the file list)

**Opened element** ([plugins](docs/design/plugins.md#language-packs))
The innermost symbol containing the caret. *Always Select Opened Element* keeps its row selected in the Structure tree as the caret moves, unfolding its folded ancestors as needed.

**Package view** ([plugins](docs/design/plugins.md#language-packs))
The second view of the Structure tree, switched by *Show Package Structure*: the symbols of the *package* — the files of the folder of the active file served by the same language server, `app.php` apart from a Go package — each file as a foldable node with its symbols under it, at most 40 of them. A file not open in an editor is opened in the server for the request, then closed.
_Avoid_: package tree (the pod's Go packages), folder view

**Project template** ([plugins](docs/design/plugins.md#language-packs))
What a new project starts from, given by a language pack: files and a `.ide` filled in, or the commands of a framework that the core runs in a console the user sees.
_Avoid_: skeleton, boilerplate, scaffold

**Settings page** ([plugins](docs/design/plugins.md#settings-pages))
A view of a plugin drawn by the core as a page of Settings, with its entry in the side bar; for what simple values (`contributes.settings`) cannot hold, like the models of the assistant.

**AI access** ([plugins](docs/design/plugins.md#editor-tabs-settings-and-actions))
What the AI may do with a plugin's actions that change something, per target (a connection): read only (the default), ask the user, or allowed; set by the user in Settings → Plugins, never by the plugin.
_Avoid_: AI permission (a grant is the plugin's), AI policy (in UI texts)

**Plugin SDK**
The `plugin-sdk` repository: the types of the sandbox API, a UI kit using the theme tokens, and a Go module for the JSON-RPC of a confined backend.

**Diff source**
What gives the diff view the two sides of a diff tab (Git: the working tree, the index, HEAD, a commit).

**Hunk**
One run of lines changed between the two sides of a diff, with its lines before and after. The gutter marks the hunks of the open file, a click on a mark opens the popup of its hunk, and *Revert the hunk* puts its old lines back.
_Avoid_: chunk, block (a block is a chunk of lines in the editor), change group

**Search provider**
What gives Search Everywhere one kind of results (files, symbols, actions, text…) and its tab: the core or a plugin.

**Decoration** ([plugins](docs/design/plugins.md#what-explorer-decorations-added-to-the-api))
What the plugins say about a path shown in **any** tree of the window (Explorer, Recent Files, Commit tab, Search), merged channel by channel by the core: `state` (color of the name), `badge` (letter at the end of the row), `kind`, `tint` (family of the background of the row), `label` (text after the name). A folder passes `kind`, `tint` and `label` to its content.
_Avoid_: decorator, highlight (a search match is a highlight)

**Editor decoration** ([plugins](docs/design/plugins.md#what-the-editor-decorations-added-to-the-api))
What a plugin puts on the file view of another plugin (#187): a mark in the **decoration lane** of the gutter, a class on a whole line, text at the end of a line, a hover, menu items. They follow the edits of the buffer, the plugin being told of each move.
_Avoid_: gutter icon (one kind of them), overlay

**File row** ([plugins](docs/design/plugins.md#what-explorer-decorations-added-to-the-api))
The shared row component (`web/src/ui/FileRow.tsx`, `api.ui.FileRow`) every tree draws its files with (#183): twist, icon, name colored by its state, label, error sign, status letter, then the slots of the tree. A tree keeps its own handlers and slots, none draws a name by hand.
_Avoid_: tree item, file item

**Explorer root** ([explorer](docs/design/explorer.md))
A foldable row at the top level of the Explorer and the tree below it, one per tool: the project (its files), Conversations & Agents, Scratches and Consoles, Terminals and tasks, Debug sessions. The user orders them per desk.
_Avoid_: section, group, content root

**Explorer node** ([explorer](docs/design/explorer.md))
An item a plugin puts in an Explorer root: a console, a session, a thread, a file a thread changed. A double click shows it in its tool.
_Avoid_: entry (an entry is a file or a folder of the tree), item

**Kind** ([plugins](docs/design/plugins.md#what-explorer-decorations-added-to-the-api))
The category of a path in a tree: `test`, `library`, `manifest`, `ignored`, `marked`. A symbol kind is another thing (see *Glyph family*).
_Avoid_: category, type (for a path)

**Tint** ([plugins](docs/design/plugins.md#what-explorer-decorations-added-to-the-api))
The family of the background wash on the row of a tree, one per kind (`--tint-test`…). A tint never covers the background of a selected, active or hovered row.
_Avoid_: background color, highlight

**Row tint** ([plugins](docs/design/plugins.md#what-explorer-decorations-added-to-the-api))
The tint of a whole row of the Explorer, as PhpStorm tints a test file or a library root. Switched per family in the ⋮ of the Explorer (*Row tints*: tests, library roots, manifests, marked folders, ignored files), per desk.
_Avoid_: row color, stripe

**Library root** ([plugins](docs/design/plugins.md#what-explorer-decorations-added-to-the-api))
A folder taken as a root of dependencies or of build output, by name and at any depth (`node_modules`, `vendor`, `.git`, `dist`, `build`, `target`, `__pycache__`…). Its row is tinted `library` and carries the label *library root*; its content inherits both.
_Avoid_: dependency folder, excluded folder (a mark, another thing)

**Badge** ([plugins](docs/design/plugins.md#what-explorer-decorations-added-to-the-api))
The letter at the end of the row of a tree: a status letter, with the arrows of the Git columns (Git: `M↓` worktree, `M↑` index, `M↓↑` both, `A`, `D`, `U`, `C`). The glyph of a symbol kind and the language badge of a file icon are not badges.
_Avoid_: status letter (in code: `badge`)

**Error sign** ([plugins](docs/design/plugins.md#what-explorer-decorations-added-to-the-api))
The red `!` on the row of a file the language servers report in error, and on each folder above it (#181, #184), in the right column next to the status letter. It is not a decoration channel: the row keeps its Git color and takes a red wavy underline under its name.
_Avoid_: badge (the status letter), marker, dot

**Index column** / **Worktree column**
The two halves of a `git status` entry: what changed in the index (staged: `M↑`), what changed in the worktree (`M↓`). The Explorer colors and letters a file from both.
_Avoid_: status column (the kanban has one, with that name), staging area

**Capability**
A named feature a plugin or the core provides and others require (`terminal`, `worktrees`), with the service that does it: the consoles of `terminal`. An external plugin's is served to the other external plugins only, by its background frame and its backend (`ide.use`, `service.call`).
_Avoid_: service (an HTTP service shared between pods), dependency (a ticket waiting for another)

**Bridge** ([plugins](docs/design/plugins.md#bridges))
The core's code exposing a reviewed part of a capability a built-in provides (the consoles, the assistant, the agents, the saved commands) to the external plugins requiring or using it, on the grant `use:<capability>`.

**Background frame** ([plugins](docs/design/plugins.md#services-between-external-plugins))
The hidden frame of an external plugin: it runs its commands and serves the capabilities it provides to the frames of the other plugins.

**Part** ([plugins](docs/design/plugins.md#what-the-layout-added-to-the-api))
The per-project state a plugin keeps in the runtime of a project (its language servers, its database connections), made on first use and stopped with the project.
_Avoid_: extension, module

**Interface tool**
A tool of the MCP or of the assistant that a window of the IDE runs for the pod (`ui.call`): open a file or a diff, focus a panel, show a message; a plugin adds its own (the AI: a page of its board).

## AI

**AI**
Any model at work in a project: the assistant or an agent.

**Model server**
An endpoint that serves models: llama.cpp, Ollama, an OpenAI-compatible cloud.
_Avoid_: backend, provider

**Input modality**
What a model accepts in a request: text, images, video, audio. Told by the model server for a loaded model (`Caps.Vision`, `Caps.Video`, `Caps.Audio`); a model that reads images has *vision*.

**Output modality**
What a model produces: text, images, audio, video. Told by the model server in `/v1/models` (`architecture.output_modalities`, `capabilities.image_generation`), kept apart of the inputs (`Caps.OutputModalities`). The lists of the assistant filter on them: the chat lists take the models that write text, the *Image generation* picker those that make images.
_Avoid_: capability (the inputs and features a model accepts), bare "modality" (say input or output)

**Vision**
The input of a model that reads images. The word is kept for the input, so that *image* names the output of a model that makes images.
_Avoid_: image (for an input), multimodal

**Unclassified model**
A model whose server tells nothing about its outputs (Ollama, a model typed by hand, a provider with no metadata). Every list shows it, like the other capabilities a server does not tell.
_Avoid_: unknown model (the inputs have their own `Caps.Known`)

**Assistant**
The AI built into the IDE: it runs in the pod against a model server, in the Assistant tool.
_Avoid_: AI assistant, integrated assistant, local assistant, agent

**Reasoning effort**
How much reasoning a model is asked to do. An ACP agent announces the effort levels for its current model. The Assistant has fixed policies and a Dynamic policy that selects a level at each step.

**Secret folder**
A known folder of credentials that the assistant asks before it accesses. The same check applies to individual credential files such as `.env`.

**Tool kit**
What the tools of the assistant and those of the MCP share, kept in the core (`pod/assistant`): the definition of a tool, its arguments and result, the console tools, `ask_user`. The rest of the assistant (conversation, prompts, the tools of each mode) is the *engine* of the AI plugin.
_Avoid_: toolbox, SDK

**Tool Registry**
The Assistant's index of native definitions and plugin contributions. Each tool has an internal identity made of its owner and canonical name. The registry resolves a model-facing name before authorization and dispatch.

**Tool source**
A registry owner for definitions coming from one named external server. The Assistant normalizes the server's `tools/list` into its own definitions and dispatches through the same authorization pipeline. One tool source exists today: `mcp:playwright`, the official Playwright MCP pinned by the AI plugin. A tool source is not a generic MCP import: one known server, one pinned version, one fixed argument set.
_Avoid_: MCP bridge, external tool

**Test origin allowlist**
The per-project list of local origins (`http(s)` on `localhost` or a loopback address, with the exact port) that the Playwright MCP source may navigate to. Saved under Settings > AI > Browser testing. An origin outside it, a `file:` path outside the project or the scratch folder, and a tool outside the fixed operation set are denied before the request reaches the server.

**Legacy catalog**
The ordered list of tool definitions the Assistant normally sends to a model for a turn. It follows the conversation mode, model options, project capabilities and any MCP grant.

**Harness profile**
A saved set of choices for the Assistant's model-facing tools, prompt and output settings. A conversation can use its model's profile or select its own.

**Tool discovery**
An optional way for a model to search and describe the tools offered to it by its harness profile. The Assistant checks current visibility before it returns metadata.

**CodeMode**
An experimental way for the Assistant to run a model-written JavaScript program that can call authorized tools within an isolated run.

**Agent**
A coding agent program (Claude Code, Codex, opencode, pi) the IDE runs through ACP, in the Agents tool.
_Avoid_: CLI agent, external agent; for the assistant

**Conversation**
A thread of the assistant: the messages, its tool calls and its mode.
_Avoid_: chat, session

**Todo**
The ordered tasks of one Assistant conversation. Each task has a stable id and a status. A Todo can show an active task, blockers and references to Kanban goals. A task records work in progress. A Kanban goal records acceptance.

**Session**
A run of an agent, from its start to its end, with its thread.
_Avoid_: conversation; for the state of a desk

**Thread** ([plugins](docs/design/plugins.md#threads))
The messages of a conversation or of a session, their parts (text, thinking, tool calls, attachments) and their usage, kept in one SQLite schema of the plugin SDK and shown by its thread kit; the capability `threads` lists, reads and answers them, whichever plugin holds them.
_Avoid_: chat, history

**Mode**
How the assistant works in a conversation: Orchestrator, Build, Plan, Briefing.
_Avoid_: persona

**Permission mode**
What the assistant may do without asking in a conversation: Manual asks for every action with an effect (reads stay free), Safe keeps the free zone and the taint rules (the default), Yolo accepts automatically apart from the secret class. Saved per conversation and inherited by its sub-agents; the Mode gates (the Build writes, the ticket and its worktree, Landlock, seccomp) stay as they are. A call the mode accepts shows `auto` on its tool row.
_Avoid_: AI permission, approval mode, yolo mode

**Tool call**
A function an AI calls (read a file, run a command, an MCP tool of the IDE) and its result.
_Avoid_: tool

**Supervisor**
**Supervisor**
An MCP identity that manages work in granted projects and reads their state. With an Assistant grant it starts its own Assistant delegations in read-only analysis or an explicit Assistant mode, uses its own text conversations, inspects the delegations of its grant, and reads or steers the conversations a ticket links in its granted project or worktree.

**Developer**
An MCP identity that uses development tools in granted projects or worktrees. The IDE gives each ACP session its own managed Developer credential for its registered project.

**Assistant delegation**
A bounded Assistant task owned by the Supervisor credential or ACP session that requests it. It has a conversation in the Assistant tool.

**Instructions**
The files a project gives every AI: `AGENTS.md` at the root and in its folders.
_Avoid_: memory, rules

**Skill**
A folder with a `SKILL.md`, loaded by an AI when its description matches the task.

**Alias**
A short text of the user with a name, global, kept in the synced settings: chosen in the `/` list of a message box, it puts its text in the box, to change before sending. A command of the same name comes first.
_Avoid_: snippet, template, command (a command runs, an alias only writes)

**Sub-agent**
A child run the assistant starts for a side task, with its own context.
_Avoid_: worker

**Stuck alert**
A card in a conversation of the assistant: rules on its last steps say it may go round in circles (the same call with the same result, the same error, an edit undone, an answer stuck twice). The turn goes on; the user ignores it (a false alert) or stops the turn.
_Avoid_: loop (the reasoning loop is one of its rules), warning

**Tainted conversation**
A conversation of the assistant that web content entered (a result of `web_search` or `web_fetch`, or a message of a tainted sub-agent or parent). It stays tainted, after a compaction too. Its commands, file changes out of `/tmp`, tools of plugins that change something and kanban writes ask the user; the top bar shows *web content* with its sources.
_Avoid_: untrusted conversation, web mode

**Web provider**
The service `web_search` asks: Brave Search (with its key) or a SearXNG of the user. Set in the *Web* tab of the settings of the assistant; none by default, and then no web tool.
_Avoid_: search provider (a tab of Search Everywhere), search engine

**Compaction**
Replacing the start of a long conversation with a summary to free context.

**Effort note**
A change of the reasoning effort of the assistant on a local model, written into the history sent where it happened (a system turn, or text after a message of the user or a tool result), so that the request keeps one effort and the server its prompt cache.
_Avoid_: effort message

**Daily quota**
What is left of today's share of the Claude subscription (a seventh of its 7-day window), shown with its 5-hour window in the bar of a Claude Code session on that plan; or what is left of a daily budget in dollars, in the bars of the other sessions and of the Assistant on a paid model. 100 % at the start of the share, negative when the use runs ahead of the pace.
_Avoid_: quota alone (the TURN quota of the relay)

**Question**
Something an AI asks the user and waits for, gathered in the Questions tool.
_Avoid_: prompt

**STE style**
The way agents write explanations: the spirit of ASD-STE100 (Simplified Technical English) without its dictionary. Short sentences, one instruction per sentence, active voice, one word for one meaning, six sentences per paragraph at most. Names, paths, commands, code and error messages stay as they are.

**Agent rules**
The one text every AI follows, for all users and all projects, always active, with no setting (`assistant.AgentRules`): the behavior of an AI, the STE style, and where the style applies. A template of the user does not remove it.
_Avoid_: instructions (the files of a project), system prompt (the rules are a part of it)

**Reference point**
A short code an AI gives to each item of a list of 3 or more (F1 findings, D1 decisions, O1 options, R1 risks, Q1 questions, A1 actions), kept during the conversation, so that the user answers with the code. Short answers have none.

## Kanban

**Ticket**
A unit of work of a project's kanban, from its description to its merge. Its tile on the board is its **card**.
_Avoid_: issue, task

**Status**
Where a ticket stands: New → To do → In progress → To test (`to_test`) → Done, or Abandoned.
_Avoid_: column, stage

**Briefing**
Turning an idea into tickets: the assistant in Briefing mode questions the user and writes them.

**Plan**
How a ticket will be done, written before its development.
_Avoid_: spec

**Goal**
One checkable result a ticket must reach.
_Avoid_: criterion, acceptance

**Feedback**
A remark made while testing a ticket (info, bug, feature), checked once handled.
_Avoid_: comment, review

**Note**
A decision recorded on a ticket.
_Avoid_: comment, report

**Lineage**
A ticket, its **root**, and its **steps**, developed one after the other in the root's worktree and merged together.
_Avoid_: epic, chain, children

**Dependency**
A ticket of another lineage that must be merged before this one starts.
_Avoid_: blocker, prerequisite

**Development reservation**
The claim one ACP session or Assistant conversation holds on a worktree during development. It covers every ticket developed in that worktree.

**Complexity**
How hard a ticket's work is (low, medium, high); it picks the model and the effort of its conversations and sessions.
_Avoid_: difficulty

**Size**
How much work a ticket holds, S to XL.
_Avoid_: estimate

**Milestone**
The tickets of one feature, across lineages, with its spec, its user stories and its feedback; always validated by the user.
_Avoid_: epic, release, sprint

**User story**
What a user can do once a milestone is done; checked by the user, and the base of its e2e coverage review.

**Objective**
A named deadline (MVP, a launch…) in an ordered list: the tickets of several milestones and lone ones due together; reached by the user once they are finished. A milestone says what, an objective says when.
_Avoid_: release, target, goal, version

**Review**
A reading of a ticket's change by a model, before its merge.
_Avoid_: test, To test

**Consolidation** ([consolidation](docs/design/consolidation.md))
A ticket of kind `consolidation`, started by the user, whose session moves the durable lessons of the tickets just processed (its sources) into the *Instructions*, the READMEs, the skills and the glossary, one commit per lesson; merged like any ticket, rolled back by a revert.
_Avoid_: memory, sleep, learning

## Planned

Terms of work not merged yet; each one moves to its section, or goes, when its ticket is merged.

**Referent** (#34)
The conversation a ticket's development asks when the plan does not answer: by default the one that wrote the plan.
_Avoid_: planner, supervisor

**Worktree holder** (#46)
The step of a lineage whose development currently uses the lineage's worktree.

**Agent desk** ([desks](docs/design/desks.md))
A desk bound to an agent's session or a development conversation and its worktree; the AI acts there only.

**Activity** ([desks](docs/design/desks.md))
The list of the desks of every project with what runs in them, and the way to end them.

## Conflicts

None open: every conflict found while writing this glossary was fixed (#96-#100). A naming problem found later goes here, then to a ticket.

