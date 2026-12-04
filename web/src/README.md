# `web/src`

The front end of the IDE, in the words of the [glossary](../../GLOSSARY.md): a window shows one project on one desk, made of tools in the tool zones around the editor area. State lives in module-level Solid signals and stores; everything the pod knows arrives through `pod/` (JSON-RPC and pushed events), and the pod is the only writer of shared data (files, sessions, conversations, tickets).

**The window**

```mermaid
flowchart LR
  main["main.tsx<br/>entry"]
  app["app<br/>base path, router, home"]
  pages["pages<br/>Home, ProjectPage"]
  tools["tools<br/>right-panel tools"]
  popups["popups<br/>Search Everywhere…"]
  settings["settings<br/>settings modal"]
  conflict["conflict<br/>merge dialog"]
  editor["editor<br/>buffer and view"]
  main --> app
  main --> conflict
  main -->|"renders"| pages
  main --> settings
  pages --> app
  pages --> conflict
  pages --> popups
  pages --> settings
  pages -->|"zones"| tools
  tools --> conflict
  tools --> editor
  popups --> editor
  settings -->|"base path"| app
  settings --> editor
  conflict --> editor
```

**Tools and plugins**

```mermaid
flowchart LR
  pages["pages"]
  tools["tools"]
  questions["questions<br/>Questions tool"]
  plugins["plugins<br/>registry, the api"]
  builtins["plugins/&lt;id&gt;/web<br/>the built-ins, outside web/"]
  editor["editor"]
  pages -->|"capabilities"| plugins
  pages --> questions
  tools -->|"capabilities"| plugins
  tools --> editor
  plugins -->|"import()"| builtins
  builtins -->|"@ide/api"| plugins
  classDef other stroke-dasharray: 4 3
  class pages,tools,builtins other
```

Diagram edges are imports of the folders, checked with a script over the `import` lines. Nearly every folder also imports `state`, `pod`, `ui`, `keys` and `i18n`: those edges are not drawn. There is no strict layering: `ui` imports `plugins` and `popups` (the editor area hosts them), `state` imports `plugins`, `settings` and `ui`. Modules therefore keep their top level free of calls into another folder. The built-in plugins (`plugins/<id>/web`) import only the plugin API.

## Components

- `main.tsx`: entry (mounts `pages`, wires the keys and the pod connection); `styles.css`: global styles and the themes' variables.
- [`app/`](app/): `base.ts` (the path the page runs under: empty on its own pod, `/_lan/pod/<key>` or `/pod/<key>` through a gateway), `router.ts` (`/`, `/project/:id`, `/project/:id/desk/:n`, detached panels), `home.ts` (one home page for the whole account)
- [`pod/`](pod/): The pod as seen by the page: `rpc.ts` (requests, pushed events, reconnection, and the bytes it carries), `transport.ts` (WebSocket, or a MessagePort to the bootstrap page through a tunnel), `loadJournal.ts` (each phase of a load, `loadMark`: a `performance.mark` and a line of the journal, with the time of the phase and what it carried — the same lines reach the journal of the bootstrap page through `traceBoot`, read them with `window.loadJournal` or Settings > Remote access > Connection journal; the summary of what the load carried is measured after the project is ready and rewritten as late modules land, and `loadPending` keeps the console table for the end of the load), `remote.ts` (requests to another pod from the home page), `power.ts`, `update.ts` (signed requests), `push.ts` (the relay device: the push subscription and its switches, the visibility of the window, and the notification feed — `loadFeed`, `markFeedRead`, `openFeedEntry`: the entries Settings reads after a reconnect or a change, opened through an opaque link the pod reauthorizes)
- [`state/`](state/): Open project and session (tabs, split tree, tool zones), settings, git state, folder marks, the phone layout (`mobile.ts`: the view shown, the keyboard, no zoom)
- [`pages/`](pages/): `Home`, `ProjectPage` (menu bar, rails, side panels, editor area, bottom tools; while the project opens, the steps of `ui/LoadingSteps.tsx`, #211, over the shape of the desk this device showed last, `ui/ShellPreview.tsx`, `shell:<project>:<desk>` in `localStorage`, #212: titles and sizes only, never the content of a file), `ProjectBar`, `Detached` (one panel alone)
- [`ui/`](ui/): Editor area (it renders the file tabs with the `fileView` of Code), the text editors of the window (`textEditors.ts`), file type icons (`fileIcons.tsx`), the shared file row of every tree (`FileRow.tsx`: Explorer, Recent Files, Commit tree, Search — `decoratePath` of `plugins/decorations.ts` answers what it shows), ANSI colors of an output (`ansi.ts`), rendered Markdown (`markdown.ts`, `Markdown.tsx`) and Markdown files (`MarkdownView.tsx`), the diagrams in full screen (`DiagramViewer.tsx`), the interface tools a window runs for the pod (`uiCalls.ts`: `ui.call`, open a file, a diff, focus a panel…; a plugin adds its own) and the embedded docs (`DocView.tsx`, see `help/`), status bar (a shell: the desks of `DeskSwitcher.tsx` on its left, the items of the focused tab or tool given by the plugins on its right), diff view (its sides from the diff sources of `diffSources.ts`), overlays (modal, prompt, pick list, context menu), the one menu of a tool, a console or a tab and the corner of a zone or of a tile (its ⋮ and the buttons the tool contributes through `toolCorner`: `toolMenu.tsx`, with the items of the tab, those the tool's plugin contributes through `toolMenu`, then the core items, always last), toasts, icons, empty states, the scroll of a tool or a tab kept while it is hidden (`scrollMemory.ts`: a hidden view is unmounted; also run in the frames of the external plugins), keyboard navigation of the toolbars and tab bars (`roving.ts`)
- [`editor/`](editor/): `Doc` (buffer, revisions, undo, file format, indentation), the completion widget's helpers (`completion.ts`: the items of the `language` service or the words of the buffer) and LSP text edits (`textEdits.ts`), `EditorView` (block rendering, Custom Highlight API, indentation guides, whitespace overlay, multiple carets, folding, soft wrap with rows read from the layout, and the decorations a plugin gives the file view: lane of marks in the gutter, rows under the text, widgets at the end of a line — `editorDecorations` of `plugins/`, #187), `carets.ts` (words, occurrences), `folding.ts` (fold ranges), `indent.ts` (indentation detection), tokenizer and grammars (a state can embed another language's grammar: the CSS and JavaScript of HTML, #227), three-way merge, line diff, sub-word moves, find bar
- [`keys/`](keys/): Binding table and QWERTY / AZERTY presets
- [`help/`](help/): `topics.json`, the map from a place of the interface to a page of the docs (`path#heading`, checked by `make test`), and the `HelpLink` (**?**); the pages open in `doc` tabs (`ui/DocView.tsx`, `state/docs.ts`)
- [`popups/`](popups/): Search Everywhere (a shell: a tab per search provider of `searchProviders.ts`, the files, symbols and actions given by the core), Recent Files and the switcher (their file rows are `ui/FileRow.tsx`, decorated like the Explorer), paste from history (the history itself: `ui/clipboard.ts`)
- [`tools/`](tools/): The Conflicts tool (`tools.tsx`) and `InfoTool`
- [`conflict/`](conflict/): Three-pane conflict dialog
- [`settings/`](settings/): Settings modal and its pages: `Members`, `Lan`, `Pods`, `Sync`, `Notifications`, `Plugins` (with a project open) (remote access and account), themes (`themes.ts`)
- [`questions/`](questions/): Questions tool: the list (`state.ts`, asked again on `questions.changed`), the modal one question at a time and its auto-open (not for a question whose thread is on screen: `showsQuestions`), the forms of `elicitation/create` (`Form.tsx`, also in the Agents thread), the card of `ask_user` (`AskCard.tsx`, its widgets `AskTypes.tsx`, its logic and types `ask.ts`), shared with the assistant
- [`plugins/`](plugins/): The plugins of the window ([plugins.md](../../docs/design/plugins.md)): `registry.tsx` (the states sent by the pod in `project.open` and `plugins.changed`, the page modules of the built-ins, each a chunk `plugin-<id>` asked by `import()` as `project.open` answers (`preloadPlugins`, the locked ones first) and activated once the project is open, a placeholder meanwhile — and at the next opening asked before the answer, from the list the window kept in `localStorage` (`warmPluginModules`, `plugins.warm:<project>`, #206), their tools, tab views `plugin:<id>/<view>` and commands; an external plugin's module is built by `external.tsx`: its tools and tab views in sandboxed frames, `sandbox.ts` the frame's document, its bootstrap and the boundary of the sandbox API, `sandbox-api.ts` its types, copied by the plugin SDK: add, never remove), `api.ts` (the `api` a module gets: `rpc` to its backend, events, `openFile`, `openView`, port forwards and previews of the core, `ui` with `FileRow`, `explorer.decorate` of `decorations.ts`), `types.ts`, `capabilities.ts` (capabilities as services: the types of `terminal`, `commands` and `git`, `provide` by a plugin, `capability()` for the core, `undefined` while the provider is off), `services.ts` (the capabilities of the external plugins, served by their background frame to the other external plugins, `ide.use`, and to the core through an adapter, #155), `links.ts` (`contributes.links`: a parameter of the address opening a view); the built-ins are not here: each one is `plugins/<id>/web` at the root of the repository (its [README](../../plugins/README.md)). The tools of the enabled plugins join `toolPanels` (`pages/ProjectPage.tsx`) and the tiles; their default zone comes from `state/zones.ts` (`setPluginZones`), which keeps the place of a disabled one
- [`i18n/`](i18n/): `t()` and the catalogs of the core (English source strings, `languages.json`, one catalog per other language); the built-in plugins' catalogs (`plugins/<id>/i18n`) are merged at build, `pluginT(id)` is the `t()` of a plugin's `api` (its catalog, then the core's)

## Invariants and pitfalls

- **A drag goes through `dragPointer`** (`ui/drag.ts`): it captures the pointer on the handle and turns off the pointer events of the iframes (`body.dragging`). Listeners on `window` alone lose the release over the frame of a plugin or a preview, and the drag stays stuck to the mouse.
- **Solid empties a container** whose only child is dynamic: a node mounted by hand (the editor view) needs its own element (`.editor-mount`).
- **View callbacks run under `untrack`** (`useEditorView`), otherwise an effect calling `setSelection` subscribes to what the callback reads.
- **Editor blocks use `width: max-content`**, otherwise lengthening the longest line re-lays out the whole file.
- **`--line-height-code` is a length in whole pixels, not a factor** (`state/settings.ts`): the browser rounds the height of each block of 64 lines, so a fractional line height (13 px × 1.55 = 20.15) makes the text climb about a pixel per block against the gutter, carets and guides, which `view.ts` places at `padTop + row * lineHeight`.
- **Editor rows are not lines** once something is folded: positions go through `lineTop` / `lineAtY` (`rowOf`, `lineOfRow`), never `line * lineHeight`. Folding splits a block (`splitText` then a move to a new element), which loses the DOM selection: it is set again afterwards.
- **The editor overlays share the global CSS**: a class such as `.tab` (editor tabs) also styles an element of the whitespace overlay; overlay elements use short editor-specific names.
- **The browser draws no caret at the end of a non-empty selection**: with several carets the editor hides the native caret and draws them all.
- **`caretPositionFromPoint` at the left edge** of the text can land in the gutter: `offsetAt` keeps the point inside the content.
- **No `push(...bigArray)`** (stack overflow on large pastes): copy in a loop.
- **A Solid store merges objects**: `setChat('running', {})` clears nothing; write `{ stream: undefined }`.
- **DOMPurify** drops attributes containing `-->` (Mermaid sources are stored URI-encoded) and HTML inside `foreignObject` (Mermaid uses `htmlLabels: false`).
- **Copy through `copyText`** (`ui/clipboard.ts`), not `navigator.clipboard.writeText`: the text then goes to the clipboard history. A popup gives the focus back with `keepFocus` (`state/focus.ts`). A content editable element puts its caret at the start when it gets the focus back: the editor's view puts its own selection back on a focus that is not a click in its text (`editor/view.ts`).
- **Side buttons of the mouse** (`keys/mouse.ts`): cancelled on `mouseup` (Chromium goes back in the browser history otherwise) and sent to the focused part (`focusPart`, which they do not change): `navigate` of `state/project.ts` (positions and tabs, recorded by `openFile`, `openTab` and `activateTab`), `navigateConsoles`, `navigateChats`.
- **The language of a buffer is detected from the grammars it knows**: `openProject` starts the ask for the grammars of the language packs (`editor/packGrammars.ts`) in parallel with the attaches and does not wait for it before loading the documents of a restored session; `onGrammarsChanged` (`editor/languages.ts`) re-detects the open buffers when the grammars arrive, before the views re-highlight (`doc.langChosen` spares a chosen language).
- **`state/project.ts` never imports `plugins/registry.tsx`** (the registry imports the project state, and a cycle would evaluate the registry and the core modules it pulls before `session` exists, which the pages read at their mount): `openProject` takes the loader of the plugin modules as an argument (`onPlugins`, `preloadPlugins`, #206).

## Tests

`cd web && npm run check` (tsc and the catalogs); browser suites ([../../e2e/README.md](../../e2e/README.md)): `editing`, `editor`, `features`, `explorer`, `popups`, `keyboard`, `mousenav`, `mobile`, `desks`, `llm`, `kanban`, `perf` and the others by tool.
