# Exec plugin

The Console tool (terminals and tasks) and the saved commands of a project. It provides the `terminal` and `commands` capabilities. A built-in plugin: [plugins.md](../../docs/design/plugins.md); `plugin.json` is its manifest. It is **locked** (`required`, like Files and Code): the consoles are core (decision 6 of plugins.md).

- **Pod** (`*.go`, package `exec`): The `console.*` and `commands.*` methods (a console and a command run from a window take the desk of that window; `console.move` gives a console to another desk, [desks.md](../../docs/design/desks.md)), kept as named through the namespaces of its manifest, on the core managers: `pod/console` (the consoles of the runtime, `Runtime.Consoles`) and `pod/commands` (the saved commands, `.ide/commands.json` of the main project). The tools of the consoles stay the assistant's, offered only with `terminal` on (`toolNeeds` in `pod/server/handlers_plugins.go`).
- **Page** (`web/`, the chunk `plugin-exec`): `consoles.tsx` (one xterm per console, and the *new tab* the Console always has), the launcher of that tab (`Launcher.tsx`, the grid of tiles: a new terminal, the commands grouped by flag, *Run a command…*, *Edit commands…*), the saved commands `commands.ts` and `CommandsModal.tsx`, the root *Terminals and tasks* of the Explorer `explorer.ts` ([explorer.md](../../docs/design/explorer.md)).
- **E2e** (`e2e/`, run by `e2e/run.sh`): commands, deskconsoles (with the root of the Explorer).

The desk-removal end (`closeConsoles`) reports the consoles that did not close: the core keeps the desk visible when it throws, and an entry already gone from the local list is skipped, so a retry closes only the failed ones. A manual close that fails keeps its item in the local list, so the desk removal still lists it. Its closer is injectable for the suite (`window.__execCloseFail`, a Set of titles, undefined in normal use), which drives success and failure on its own inert terminals without stopping a real user console.

The page module imports the plugin API only (`@ide/api`, `@ide/types`, `@ide/capabilities`); the Go package imports the core of `pod/`.
