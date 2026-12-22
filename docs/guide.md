# User guide

How to install Web IDE, connect a model, and take a change from an idea to a merged branch with the assistant and the kanban. The pictures are made on this repository by `make shots` (see [Updating the pictures](#updating-the-pictures)).

- [Install](#install)
- [Projects](#projects)
- [Connect a model](#connect-a-model)
- [The development cycle](#the-development-cycle)
  1. [Briefing: from an idea to a ticket](#1-briefing-from-an-idea-to-a-ticket)
  2. [Plan](#2-plan)
  3. [Development in a worktree](#3-development-in-a-worktree)
  4. [Test, feedback, merge](#4-test-feedback-merge)
- [Working by hand](#working-by-hand)
- [Help](#help)
- [Where the data lives](#where-the-data-lives)
- [Updating the pictures](#updating-the-pictures)

## Install

Web IDE is one program, the **pod**, that serves the interface to your browser and does the work on your machine (files, git, terminals, language servers, model calls).

- [Linux](install/linux.md): the script installs the pod as a unit started at boot, optionally served on your Tailscale network.
- [macOS](install/macos.md): download the archive of the [latest release](https://github.com/antennae-space/web-ide/releases/latest) and run `./web-ide-pod`.
- [Windows with WSL](install/windows-wsl.md): the Linux install inside WSL 2, started at your logon.
- [From the sources](install/from-sources.md).

Then, as you need them: [account and devices](howto/account-and-devices.md), [pods on the local network](howto/lan-pods.md), [a relay to reach them from anywhere](howto/self-host-relay.md), [notifications on the phone](howto/notifications.md), [a new language](howto/add-translation.md), [changing the IDE itself](howto/modify-the-ide.md).

## Projects

![The home page with the project and its icon](images/home.png)

The home page lists your projects. To add an existing folder, open *New project* and choose the folder. A project is a local folder or a folder on an SSH host (same features, through your local SSH keys). Each project gets an icon, generated from its name and editable.

Open a project from its row. Project paths line up in a column beside the names. On a narrow screen, each path appears below its project name. A leading tilde stands for the home directory on the pod that holds the project. Only projects from another pod show a pod badge. The project actions open in a menu. Each pod card shows its version below its name. The power button on the right opens its power menu. In **Services**, check a local service to share it or a remote service to link it. A checked box is green when ready, orange during a check, and red when unavailable. Open the row settings for the address, route and controls. Use the two address buttons to open a reachable URL or copy a known URL.

Use the GitHub icon beside a project whose pod reports a GitHub origin to open its repository in a new tab. The project list scrolls separately from the column with the pod power controls and shared services. The GitHub Sponsors link sits at the bottom left on desktop. On a narrow screen, use the **Projects**, **Pods** and **Services** tabs at the top.

An antenna marks a service shared from this pod. A checkmark marks an active port forward to another pod. Its badge names that pod. An active share or forward turns yellow when the service is unavailable. It turns green again when the service recovers.

Services show their last known settings as soon as the section opens. A small indicator beside the heading shows when the list refreshes. A checkbox pulses blue while you turn a service on or off. For an active port forward, you can copy its last known address or open it from a browser that can reach it. Select the info icon beside a service to read its status. The page updates the address when the entry pod replies.

A project opens in its own window, and comes back as you left it, in any browser connected to the same pod: tabs, splits, carets, terminals.

## Connect a model

The assistant talks to [llama.cpp](https://github.com/ggml-org/llama.cpp) (`llama-server`, also in router mode) or [Ollama](https://ollama.com), on your machine or on your network: open the assistant (right bar), *Add a model server*, give its address. Pick the model in the composer. Tool calling must be supported by the model and its chat template (`llama-server --jinja`).

A cloud provider (OpenAI, OpenRouter, any OpenAI-compatible API) is a server of type *OpenAI-compatible provider*, with its API key: the key stays on the pod. Type its models by hand when it does not list them. Marked *Available to sub-agents*, with a note ("strong at code, paid"), it lets your local model hand a task to a stronger one: the assistant picks it for a sub-agent, whose card shows its tokens and its cost. The default server of the sub-agents is in the *Sub-agents* tab of the settings. With an image model in the *Image generation* tab (stable-diffusion.cpp behind llama-swap, or a provider with the OpenAI images API), the assistant makes and changes images: each one is a page of the board of the conversation, and it saves it as a file when you ask.

**The lists of models.** A server tells what its models output, and each list keeps the ones that fit: the model pill of the message box, the *Plan mode*, *Sub-agents* and *Compaction* pickers take the models that write text, the *Image generation* picker those that make images. The badges tell them apart: *vision* reads images, *image* makes them. A model whose server says nothing about its outputs (Ollama, a model typed by hand) goes in every list. A model you chose stays there and stays selected, marked, even when a filter excludes it: the assistant never changes your choice for you. *Show the other models* lists, once, the models a picker hides. For an image model, the server must speak the OpenAI images API.

**The web.** In the *Web* tab of the settings, pick Brave Search (paste its API key) or a SearXNG (its address; turn its JSON format on). The assistant then searches the web (`web_search`) and reads pages (`web_fetch`). A page can hold instructions written to mislead the assistant. So, once web content is in a conversation, the top bar shows 🌐 *web content*. From then on, its commands, file changes, tools that change something and kanban writes ask you, with a line that says why. Check them before you allow them. `web_fetch` reads only the URLs you wrote, the URLs of the search results and the links of the pages it read. It never reads an address of your machine or your network. An image of an answer that comes from the web shows as a link: it loads only when you click it.

**Approvals.** The assistant asks before sensitive shell commands, even in Build mode. It asks in every mode when a tool accesses a known secret folder or file. A file change outside the project and the scratch folder needs its own approval. Choose *Refuse* to stop the pending action.

The pictures of this guide are made with Qwen3.8 27B on llama.cpp.

**Aliases** are short texts you keep at hand. Type `/` in the message box of the assistant or of an agent and pick one (`/scr`, `/ref` and `/q` are there at the start): its text goes in the box, and you can change it before you send. Edit them in the *Aliases* tab of the settings of the assistant; they are the same in every project. When a command has the same name, the command stays in the list and the alias does not show in that box.

### Try a harness profile

Open the Assistant’s Tool menu (⋮) and choose *Harness profiles…*. The same controls are in Assistant settings. *Model profile* applies to the model shown below the selector. *Conversation profile* overrides that choice for the current conversation. Choose *Use model profile* to clear the override, or choose *Legacy* to use the standard Assistant catalog for this conversation.

Choose a profile in *Inspect or edit profile*. Select a tool to view its canonical definition and stable ID. For an editable profile, select *Offer this tool to the model* to include it when the conversation can use it. Enter a *Description override* to change what the model reads. Select *Save profile* to apply edits to conversations that use the profile at their next model request. The preset named *Shell only* includes `bash`, with the usual approval checks. The other editable presets start without shell tools.

Open *Profile JSON* to edit the additional prompt, output limits, and compaction settings. Version 1 requires `version` and `enabledTools`. You can add `overrides` with a `description` for each tool ID, a `prompt`, `maxOutputTokens`, and `toolOutputChars`. A limit of zero uses the existing behavior. `compaction` accepts `autoCompact`, `compactAt` from 75 to 100, and a `server` and `model` pair. `experimental.effortTool` can hide the reasoning effort tool when Assistant settings offer it.

Use *Export JSON* to download the saved profile. Use *Import JSON* to replace the profile selected in the editor with a valid file. *Reset profile* restores the preset or clears *Custom*. Model and conversation selections stay in place when you import or reset. Tool IDs for a plugin can travel with a profile and take effect where the plugin offers those tools.

To try tool discovery, set `experimental.toolDiscovery` to `true` in the JSON of an editable profile. Save the profile and select it for the conversation. The model can use `search_tools` to find up to eight names by substring in the tool name or description. Search omits names over 160 bytes and limits its JSON result to 1024 bytes. It can use `describe_tool` with an exact name to get a description and a compact argument signature. These calls use the tools still visible in the selected profile from the latest request. Legacy and conversations with an MCP grant keep their usual catalogs.

### Connect an MCP client

Use a dedicated bearer for each client. Choose the **Developer** profile for a local coding client or the **Supervisor** profile for a remote client that manages tickets. Give each call an absolute `cwd` within a granted local project. The pod resolves symbolic links and selects the deepest registered project or worktree.

1. Find the ID of the project in its IDE URL or in `~/.web-ide/projects.json`. A registered worktree has its own ID.
2. Generate a dedicated bearer and its SHA-256 digest on the pod machine. Keep the bearer private.
   ```sh
   umask 077
   export WEB_IDE_MCP_TOKEN="$(openssl rand -hex 32)"
   printf '%s' "$WEB_IDE_MCP_TOKEN" | openssl dgst -sha256
   ```
3. Create or edit `mcp-clients.json` in the pod data folder (default `~/.web-ide`). Set its permissions to `0600`. Each entry identifies a client. Replace the digest and project ID in this example with your own. Set the project value to `true` to include its registered worktrees or `false` for only that project.
   ```json
   {
     "local-coding-client": {
       "tokenSha256": "<hex SHA-256 digest>",
       "profile": "developer",
       "projects": {"<project-id>": true},
       "assistant": true
     }
   }
   ```
4. Configure the client to call `http://127.0.0.1:4433/mcp` with the header `Authorization: Bearer <credential>`. The example configuration for this repository reads `WEB_IDE_MCP_TOKEN` for Claude Code and opencode. Give a remote client an HTTPS address for the pod. Use the granted working directory on the pod in its tool calls.

Replace the bearer in every existing MCP configuration, including Claude Code entries added from Kanban settings. Keep the access token in your browser and normal pod integrations. The pod rejects it at `/mcp`.

To revoke a manual client, remove its entry. To rotate its bearer, generate a fresh bearer and replace the digest in the same entry. The pod reads the file for each request. Use an atomic file replacement with the same private permissions. See the [MCP profile matrix](design/kanban.md#mcp-capability-profiles).

### Use the Assistant from an MCP client

Set `assistant` to `true` on the credential. Use `assistant_list` to find a conversation by title or list active conversations. Use `assistant_read` to read its messages. Use `assistant_send` to send a message. The message waits if a turn is running. A manual Developer can use `assistant_start` with a message to start a conversation in Build mode with the configured model. You can specify a mode or a model server and model. Open *Conversations of the project* in the Assistant tool to see the conversation. The main project and its worktrees share this history.

With a Developer credential that has this grant, use `kanban_develop` to start a conversation for a To do or In progress ticket. Prepare its worktree with `kanban_start` first if needed. Pass the ticket number to `kanban_develop` and use the returned conversation ID with `kanban_conversation`, `kanban_reply` or `kanban_answer`. You can also open the conversation from the ticket in the IDE.

The Assistant can read and edit files in the worktree and update the linked ticket. Approve shell commands in the IDE.

A Supervisor with an Assistant grant can use `assistant_start` with an explicit mode of `briefing`, `plan`, `build` or `orchestrator`. The turn uses the Assistant's selected chat model unless you supply a server and model. Omit the mode or use `analysis` for read-only analysis on the configured sub-agent model.

Use the same start, wait and stop steps as for [ACP delegation](#delegate-to-the-assistant-from-an-acp-session). Use the same `cwd` project or worktree throughout the turn. Use Build for project edits and Orchestrator for action cards. When a plan, command or action card needs approval, open the conversation and respond in the IDE. For a merge or release request, review the shell command before you approve it.

With an Assistant grant, a Supervisor can inspect ACP delegations with `assistant_list` and `assistant_read`. Use a `cwd` in the granted project or worktree. Both tools show the parent ACP session ID and the saved turn ID and state when available. The delegation is read-only for the Supervisor.

To continue a failed or cancelled delegation, call `assistant_resume` with its `chat` and `turn` IDs from `assistant_wait`. Use the owning credential and the same project or worktree. The result gives a new `turn` ID for `assistant_wait`. In the IDE, open the same conversation and click **Resume**. If the first step failed, click **Retry**. After a pod restart, the transcript shows interrupted tools and retains completed results.

With the same grant, a Supervisor reads and steers conversations with a current Kanban link in its granted project or worktree. Use `assistant_list` to list them, `assistant_read` to read a transcript, and `assistant_send` to send a message. The conversation keeps its existing tool set and user-approved shell permissions. The access works for a conversation started in the IDE, by a Developer over MCP, and after a pod restart.

`assistant_read` and `agent_read` select a transcript window with `last` (the number of entries to keep) and `offset` (the number of newest entries to skip). If the reply gives a `byte_offset`, pass it with the same arguments to read the rest of that window. Join the text from each reply without the byte continuation notes. Use the older-entry `offset` after you finish the window and reset `byte_offset` to zero. Read a settled transcript to keep the window stable between requests.

A Supervisor with an Assistant grant can call `assistant_todo` for a conversation within that grant. Use `list` to read the current revision and task ids. If the Todo has not been opened or used yet, use `enable` in a Build conversation before making changes. Use `add`, `update`, `remove` and `focus` for individual changes. Use `replace` with the current revision and the full ordered task list to reorder it. A Todo edit records task state without starting an Assistant turn or changing the ticket.

#### Choose the Assistant's reasoning effort

Use an optional `effort` in `assistant_start` and `kanban_develop`. These examples show the arguments of each tool.

```json
{"cwd":"/work/project","message":"Summarize the export code.","effort":"medium"}
```

```json
{"cwd":"/work/project","id":42,"effort":"dynamic"}
```

The Assistant offers fixed policies `low`, `medium` and `xhigh` (Max in the IDE). `auto` and `dynamic` select the Dynamic policy, reported as `auto`. It starts at Max and adjusts after tool results. The launch policy overrides the ticket's complexity for that conversation. Omit `effort` to use the existing Assistant or ticket policy.

The selected model must expose the requested levels through its local chat template. Dynamic requires all three levels. **Assistant settings > Sub-agents** shows available levels for its selected model when the pod can read them. The pod rejects a request when it cannot verify the levels. An unloaded model may need to be loaded in the IDE first. The current Assistant runtime sends effort levels to llama.cpp or llama-swap templates that support them.

With explicit effort, a manual Developer's `assistant_start` returns JSON with the conversation ID in `chat`. The launch result shows the requested policy. `assistant_wait` shows `step_effort` and `request_effort` when a completion used a supported template level. The first is the level the Assistant selected for the step. The second is the level sent as the conversation's template input. For local models, later changes travel in the message history and the template input stays at its first value. The Assistant bar, `assistant_list` and `assistant_read` show the latest recorded step effort and template input.

### Delegate to the Assistant from an ACP session

In **Assistant settings > Sub-agents**, choose a default server and a low-cost chat model. If both fields are unset, the pod uses the last Assistant model selection when that model is listed on a server marked *Available to sub-agents*.

The IDE provides the ACP session with a Developer credential for its registered project or worktree. Use that directory as `cwd` in every call. Each session can access its own Assistant delegations.

1. Call `assistant_start` with a short analysis request. The response gives the conversation ID in `chat`, the turn ID in `turn` and a link in `local_url`. When there is a registered relay route or a configured public address, it also gives a link in `url`.
2. Call `assistant_wait` with both IDs. It returns the state and the applicable answer, error or question. The default wait is 15 seconds, the maximum is 20 seconds, and zero returns a snapshot. The wait can expire while the Assistant keeps working. Call again with the same IDs to retrieve the result.
3. Open the conversation from the link or from *Conversations of the project* in the Assistant tool. The local link uses `localhost` and routes through the browser machine’s pod to the pod that owns the conversation. Sign in to the gateway when asked. If the turn needs input, answer in Questions or use `assistant_send` to provide more context. Use the turn ID returned by `assistant_send` for the next wait.
4. Call `assistant_stop` on a running turn. Wait for `cancelled` and check that the transcript is still in the Assistant tool.

Analysis can list directories and read files within the registered project. Use `kanban_develop` for writing in a prepared worktree. An active ACP turn or Assistant development in that worktree holds the development reservation. Shell commands require IDE approval. See [the delegation limits](design/kanban.md#acp-assistant-delegation).

Sign in once per browser profile and host. A sign-in on `127.0.0.1` is separate from one on `localhost`. When an external site opens a conversation link, the localhost gateway can continue with the session already in that browser. For a file link, click **Open** to continue.

### Steer an agent session from an MCP client

The six tools of the **Supervisor** profile run the same development path as the *Dev session* button of the Kanban, so the session appears in the *Agents* tool with its tab, its thread and its statistics. `agent_providers` lists the agents the pod can run and the models and effort values observed in this project. Each observation names its model and the ACP configuration option that supplied the values. `agent_start` takes a ticket number, a provider ID, an optional model, an optional `effort` and a message. It answers the session id at once, while the agent initializes. Its first prompt is the ticket's briefing, then your message.

Use `kanban_prepare_worktree` from the official Kanban plugin to prepare a planned ticket. Pass the ticket number as `id` and an absolute `cwd` in the local project. The tool returns the worktree's absolute `cwd`, its branch, the ticket's state and the registered project ID. It skips saved setup and leaves session launch to a separate call.

Pass the returned `cwd` to `agent_start`. The ticket needs its worktree, which `kanban_prepare_worktree` prepares, or a user or a Developer prepares first. The grant must cover the main project and its worktrees, `cwd` must be that worktree, and the ticket must be the step to develop of its lineage. The pod applies the model first and checks the effort values announced for that model. Use a value ID shown by `agent_providers`. Omit `effort` to use the provider's default behavior.

```json
{"cwd":"/work/project/.ide/worktrees/42-export","id":42,"provider":"claude","model":"sonnet","effort":"medium"}
```

The launch response shows the requested configuration as pending. The pod sends the first prompt after the agent confirms the configuration. If the agent rejects a value or fails to confirm it, `agent_read` shows the launch error. After a successful launch, `agent_list`, `agent_read` and the Agents bar show the requested and effective effort.

A worktree has one development reservation. The pod refuses a second development while an ACP turn or Assistant development holds the worktree.

`agent_list` lists sessions in the project of `cwd` and its worktrees, within the Supervisor grant. Each row gives the owner project, working directory, state, provider, model, ticket, queued prompts and statistics. `agent_read` reads one thread with the `last` and `tools` options. `agent_send` sends a prompt to the owner worktree. The prompt waits while a turn runs. `agent_stop` cancels the current turn and drops queued prompts. The session and its thread stay visible.

The permission cards and the questions of the session stay in the IDE: the user answers them in the *Agents* and *Questions* tools, and `agent_read` shows the outcome. The **Developer** profile has none of these six tools, and the pod refuses its calls. A call refused by the grant changes nothing.

## Agents: Claude Code, Codex, opencode, pi

To use Codex, install its adapter from the *Agents* tool. Run `codex login` in a terminal on the pod machine as the user running the pod. Open a Codex session in your project. The session receives a Developer credential for its project or ticket worktree, including the Kanban tools when the plugin is enabled.

The *Agents* tool (right bar) runs the coding agents installed on your machine in the IDE, through the Agent Client Protocol: Claude Code (with your subscription or API key, as in the terminal), Codex, opencode and pi. Open it, pick an agent: *Install* fetches a missing adapter (`npm`, into the data folder of the pod), opencode is installed by hand. Each session is a tab working in the project: type a prompt in the same box as the assistant (`@` for a file, `/` for the commands of the agent and your aliases, files, images and doodles from the paperclip; Enter sends and Shift+Enter adds a line, ↑ brings back a prompt sent, the dictation shows its status above the box, the draft of each session survives a reload, a prompt sent during a turn waits for its end), follow its messages, tool calls and diffs, answer its permission cards and its questions, change its mode (the colored button, or Shift+Tab) or its model (at the right) under the box, as in the assistant. The options button holds its other settings (effort…); the ring shows the context used, and a click *Compact now*. The bar on top of the message box shows the work time and cost of the session (an API equivalent under a subscription, said in its tooltip, with the total of the ticket), and on the right the ticket of the worktree and the role on it; the assistant's bar shows the cost of the conversation next to its time too, when its model has a price. The bar of a Claude Code session on a subscription shows its **daily quota**: *Day 64 % · 5 h 30 %*, what is left of today's share of the week (a seventh of it: 100 % in the morning when you keep to the pace, more after a quiet day, negative when you go faster) and of the 5-hour window, orange under 20 %, red below zero. A click opens its card: today, the 5 hours and the week with their gauges and resets, the pace of the week marked on its gauge, and Opus when your plan has it. With a *Daily budget* in dollars in Settings > Plugins > AI, the other sessions and the conversations of the assistant on a paid model show what is left of it, from the cost of the agents and the assistant since midnight at API prices; a local model shows nothing. A narrow panel shows the day only. The switch at the top right of a session (*Chat · Board · Stats*, as in the assistant) shows the images you sent in it, to draw on again, and its statistics. The eye turns on the follow mode: each file the agent edits opens in the editor. A session keeps running when you close the window or update the pod. The tabs are those of the **desk**: closing a tab hides the session (it goes on, the `+` lists it to open it again, here or on another desk), *Stop the session* in the menu of its tab ends it. The + menu folds the sessions not open on this desk in **Other sessions**: *Open “…”* brings one here, *Stop “…”* ends it. The button at the left end of the tab bar opens the **sessions panel**: every session of the project, from this desk, from another desk or from any registered worktree when the window opens the main project, with its agent, its state and the chip of its worktree; a search filters it on the title, the agent or the ticket number; tick rows one by one, or the **Select all** box at the left of the panel's head to take every row the search shows at once (the box shows a mixed state when part of the rows are picked, and clears them when they all are); press *Stop* to end the selected ones, the IDE asks first with their number, and a stopped session goes from the panel, the tabs and the Explorer. The main project also shows these worktree sessions and their live state under *Conversations & Agents* in the Explorer. The **+** of the tool sits in the corner of its zone, before the **⋮**, like the buttons of every tool; *Help: the Agents tool* is an item of that menu. The assistant too shows the conversation of the desk: each desk keeps its own. The tooltip of a tab, the header of a ticket and the Infos tool show the work time and the cost of the agents (an *API equivalent* under a subscription).

To develop the tickets with one of them instead of the assistant, choose it as the *Development agent* in the kanban settings: *Dev session* then opens its session in the worktree of the ticket, briefed with the ticket and its plan, with the kanban tools of the IDE at hand (goals, notes, *To test*). The ticket's *Open the session* brings it back.

When an agent needs you — a permission, a question of Claude, an `ask_user` — and its session is not on screen, the question opens in front of everything with what the agent said just before; *Later* leaves it in the *Questions* tool (right bar), which lists all of them. Turn *Open questions automatically* off at the top of that tool, or for one session from the menu of its tab.

## The development cycle

Each project has a kanban. A ticket goes through four stages, each one with its conversation of the assistant linked to it:

| Stage | What happens | Who |
|---|---|---|
| **New** | The need is clarified and written down | A *Briefing* conversation questions you and writes the ticket |
| **To do** | The implementation plan and its goals | *Generate the plan*: the model reads the code and writes them |
| **In progress** | The code, on its own branch and worktree | *Start development*, then *Dev session*: the model codes, tests and commits |
| **To test** | You check; feedback goes back to the model | You, then *Fix sessions*; finally merge and close |

You decide every move between stages; the model works inside one.

A new conversation starts in **Orchestrator** mode, your start page: ask it *what do we work on today?* (the tickets that can start, in order, with a button to start the first), *what did we do yesterday?* (the tickets that moved), or tell it *I have an idea…* (it opens a Briefing conversation with your idea). It changes no file and starts nothing by itself: you click its buttons. The default mode is set in the settings (*Prompt and instructions*).

### 1. Briefing: from an idea to a ticket

![Briefing: the model asks questions, then writes the ticket](images/briefing.gif)

Open the assistant and switch it to **Briefing** mode (Shift+Tab cycles through Orchestrator, Briefing, Plan and Build). Describe the need in a few words. In this mode the model changes nothing: it reads the code to understand the context, then asks its questions, one at a time, with suggested answers:

![A question of the model, with suggested answers](images/briefing.png)

When the need is clear, it writes the ticket (or several) on the kanban: description, acceptance criteria, linked files. The conversation stays linked to the ticket.

### 2. Plan

![The ticket with its plan and goals](images/plan.png)

On the ticket, *Generate the plan* starts a conversation in Plan mode: the model reads the code concerned and writes the implementation plan and the goals, each with how to check it. The ticket moves to **To do**. Edit the plan or the goals if needed, or *Redo the plan*.

### 3. Development in a worktree

![The model develops the ticket in its worktree](images/develop.gif)

*Start development* creates the branch `ticket/<n>-<slug>` and a git worktree for it in `.ide/worktrees/`, runs the setup commands of the project in it (the Console commands flagged `setup`: `npm install`, copy a `.env`…), and shows it in the same window. No conversation starts by itself: *Dev session* (the main button of the ticket while none exists) starts the model there:

- it follows the plan and the project instructions (`CLAUDE.md`, `AGENTS.md`, skills);
- it reads, searches, edits files, uses the language servers and runs commands (build, tests);
- it checks the goals one by one and commits on the ticket branch (messages start with `#<n>`);
- when done, it moves the ticket to **To test** with how to test it.

Your main folder is never touched: you can keep working there, or develop several tickets at once. Follow the work live, answer its questions, or stop and redirect it at any time.

Build conversations and sub-agent conversations have a Todo by default. Ask the Assistant to add tasks and update them as work progresses. The panel above the message box shows task status, focus and blockers. Select its heading to fold the list. The list survives reload, restart and compaction. Opening an older conversation starts with an empty Todo if it has none; it does not infer tasks from the conversation.

Each conversation has its own Todo. A task can reference a Kanban goal by id. Check the goal separately after its acceptance criteria pass. The Agents tool shows the latest native **Plan** when an ACP agent provides one.

![The development window at the end of the session](images/develop.png)

### 4. Test, feedback, merge

![The ticket to test: how to test, goals, changed files and their diff](images/review.png)

In **To test**, the ticket shows how to test, the goals, and the change against its base branch, file by file. Test it in its worktree (the worktree selector of the menu bar; its files and terminals carry the chip `#<n>`). Then:

- **Add feedback** (bug, info or new feature) for what is wrong: *Fix session* sends one feedback or all of them to the model, which fixes them in the worktree and marks them handled.
- **Rebase** on the base branch when it moved; conflicts are listed with *Continue*, *Abort* and a *Resolution session* for the model.
- **Merge** into the local base branch (`merge --no-ff` or squash), or *Create the pull request* (with `gh`).
- **Close** the ticket: the worktree is removed, the branch is kept.

Work done outside this flow (a fix committed straight on main, a ticket covered by another one) is recorded with *Change the status…* in *More actions*: any status, with a reason kept in the history; it makes no branch, worktree nor session.

A big change can be split into a **lineage**: a first ticket, the **root**, and its **steps** (the briefing proposes it, or *Make it a step of…* in the *Lineage* section of a ticket). Each step is developed in the root's worktree once the previous one is validated (*Validate the step* on the root, *Close* on a step), and the root is merged once all its steps are finished. A ticket can also wait for another lineage to be merged; a blocked ticket shows what it waits for, and *Start anyway…* goes past it. The *Roadmap* view of the board shows the lineages as rows of blocks as wide as their size, so you see what can start and how big the work ahead is.

A whole feature can be a **milestone**: create one in the *Milestones* view of the board (each card shows its progress), or choose it in the header of a ticket (*New milestone…* creates one), or let a *Briefing* on the milestone write its user stories and its tickets. Each ticket recalls the milestone and its user stories in *How to test*. The milestone page gathers its spec, its stories, its tickets (validate those to test right there) and its own feedback (*Make a ticket* turns one into a ticket of the milestone). *Review coverage* asks Claude Code whether the browser tests cover each user story: what is missing comes back as feedback of the milestone. Once its tickets are finished, its stories checked and its feedback handled, you validate the milestone: only you can. The milestone filter of the board narrows the columns and the roadmap, which groups the lineages of each milestone in a band.

A deadline that takes part of several milestones (an *MVP* before a launch) is an **objective**: *New objective* in the *Milestones* view, which lists the objectives in their order (move them with ↑ ↓), each with the milestones that give it their tickets. Choose the objective of a ticket in its header, or the *default objective* of a milestone on its page: its open tickets go into it. The objective page shows its date, its progress and its tickets grouped by milestone; you reach it once they are finished. The Orchestrator proposes the tickets of the first objective first.

![The kanban after the merge](images/kanban.png)

![The Git panel: the ticket branch merged into main](images/git.png)

## Working by hand

Everything the model does, you can do yourself, in the same windows:

![The editor with completion by gopls, and a terminal](images/editor.png)

- **Explorer**: the tree of the project, under a root row with its name that folds, and the other **roots** of the tools below or above it (the terminals, the conversations and the agent sessions with the files they changed, the SQL consoles…; a root shows when it has something). A right click on a root moves it up or down, or drag it onto another one; each desk keeps its order. A double click on a node shows it in its tool; one of another worktree or desk carries a tag at its right, and the IDE asks before it switches the worktree. A click selects, a double click opens; *Cut*, *Copy* and *Paste* in the menu of a row (or Ctrl+X, Ctrl+C, Ctrl+V on it) move or copy a file or a folder into another folder (a copy in the same folder is named *name copy*); the ⋮ of its zone holds its options (*Show the hidden files*, *Show the excluded folders*, single click, *Always select the opened file*) and its **row tints**: each row is washed with the color of what it is — green for a **test** file (`*_test.go`, `*.test.*`, `*.spec.*`, `test_*.py`, `*Test.php`), brown for a **library root** (`node_modules`, `vendor`, `dist`, `build`…: the row carries the label *library root* and its content inherits it), ochre for a **manifest** or a config file (`package.json`, `go.mod`, `tsconfig.json`, `Makefile`, `.env*`), and the color of its mark for a **marked folder** (source, tests, excluded) and everything under it. *Row tints* switches each family off, per desk; a name rule always wins over the mark of the folder, and a row with no rule of its own takes the tint of its folder. A file the language servers report in error carries a red **!**, as does each folder above it, and its name takes a red wavy underline (its Git color kept). **The same look follows the file everywhere it appears** — Recent Files (Ctrl+E), the Commit tab of Git and the results of Search show the same color, the same status letter, the same tint and the same red sign.
- **Editor**: splits, multiple carets (Alt+J next occurrence, Alt+Shift+drag or middle button for columns), folding, find and replace, Search Everywhere (Shift twice), Recent Files (Ctrl+E), the switcher (Ctrl+Tab), clipboard history (Ctrl+Shift+V), and the **open items** (*Open items* in the menu bar: every tab of the desk in one list, grouped by origin — the files, the Kanban views and tickets, the SQL consoles, the terminals, the docs, the tools — sorted by name; on a phone, the same list shows in the central area while the menus mode is open). The back and forward buttons of the mouse move in the history of the focused part: positions and tabs of the editor (like Ctrl+Alt+Left/Right), console tabs, conversations of the assistant; they never leave the project. Tabs of files sharing a name show the folders that tell them apart (src/index.ts, lib/index.ts).
- **Language servers** (gopls, typescript-language-server, pyright or pylsp, intelephense or phpactor, from the pod's `PATH`): go to definition, references, completion, rename, formatting, diagnostics. Each language is an official plugin, its *language pack* (Go, PHP, Python, JavaScript and TypeScript), which also colors its files; its server runs confined, reading the project but not writing it. typescript-language-server needs TypeScript 5 or 6 (TypeScript 7 has no `tsserver`). A language whose server is missing shows a banner over the editor: *Install* runs its package manager (npm, pip or go) in a console, into a folder of the IDE (`~/.local/share/web-ide/tools`), without touching your global installs; *Settings → Plugins* lists the servers of each pack, with *Install* and *Update*. The **Structure** tool lists the symbols of the active file as a tree: its twisties fold (a fold is kept when you switch file), a lock next to the glyph marks an exported symbol (open, green) or a private one (closed, red), its ⋮ menu (that of its zone or of its tile) sorts the tree *in the file*, *alphabetically* or *by Exportability*, and hides the private members when *Show Private Members* is unchecked; one click selects a symbol, a double click jumps to it. Typing in the focused tree (or Ctrl+F, or the magnifier) opens its **Speed Search**: the rows that match stay with their parents, the characters the query hits are highlighted, Escape brings the whole tree back. With *Always Select Opened Element*, the row of the symbol around the caret — its *opened element* — follows the caret and unfolds its folded ancestors. With *Show Package Structure*, the tree shows the whole **package view** instead: one node per file of the active file's folder served by the same language server (40 at most, `_test.go` files left out), each with its symbols under it — a file closed in the editor is opened in the server for the request, and its symbols answer all the same; a jump opens its file.
- **Terminals** in the bottom panel, opened on their own from the ⋮ of their zone or tile (*Open in a window*, a popup, or *Open in a tab*, a tab of the browser). The panel is never empty: its least is a **new tab** (`+`, or Ctrl+Shift+N) which shows a **launcher**, a grid of tiles in the style of an app drawer — *New terminal*, the saved commands of the project grouped by flag, *Run a command…* and *Edit commands…* (see [the spec](design/spec.md)). Picking a tile turns that tab into the console of the command. A right click in a terminal opens *Copy*, *Paste* and *Select all*. Arrows move in the grid, `Enter` runs the tile focused, typing filters the commands, `Escape` backs out. A tile shows ● while its command runs, its exit code once ended, and a screen button opens a `serve` command with a port as an app. The tab carries the **chip** of the worktree shown (`#<n>`, else the branch; none for the main folder): the new terminal and the commands picked run at the root of that worktree. Each **desk** has its own consoles: a console opened on desk 2 is listed there only, *Move to desk N* in the menu of its tab (or Ctrl+Alt+Shift+N, or a drop on the number of a desk) sends it to another desk where it keeps running, and removing a desk lists the consoles that end with it before you confirm.
- **Git**: changes, staging, commits, branches, history graph, side-by-side diffs, other worktrees.
- **Databases** (SQLite, PostgreSQL, Redis), **Docker** (Compose stack, containers, logs, a shell in a container), and the *Port forwards and previews* tool (SSH port forwards, app previews). Databases and Docker are official plugins: installed with the IDE, they run confined; Docker's permission *Use Docker* is as much as root on the machine of the project, so it can be revoked in *Settings → Plugins*. From a browser on the Gateway, open another pod’s project and open the preview of a saved serve command. The preview opens on a free local port on the Gateway. Close the command’s console to close the preview and free the port.
- **Debug**: a click in the gutter of a Go file (or Ctrl+F8) sets a line breakpoint, kept per worktree in `.ide/breakpoints.json` and moved with the edits (saved with the file). *Run › Debug…* (Shift+F9) picks a configuration of `.ide/debug.json`; while it has none, it offers the templates of the language packs and writes the one you pick. On the first stop, the **Debug** tool opens and takes the focus, the editor shows the line in blue: the frames of the paused thread on the left (a click opens a frame's line; the frames of libraries are folded), the variables of the frame on the right as a tree (`name = {type} value`, children loaded when a row opens), and the *Console* tab evaluates an expression in the frame. Step with the PhpStorm keys — F8 over, F7 into, Shift+F8 out, F9 resume, Ctrl+F2 stop — or the buttons in the corner of the tool; they are in the **Run** menu too. When the window is hidden, a notification says where the program stopped (and your phone, with *A debug session stopped* in *Settings → Notifications*). The tool closes with the last session, unless *Settings → Plugins → Debug* keeps it open. The language pack gives the debugger (`dlv` for Go); see [Debug](design/debug.md).
- When a program (the model, a formatter, another editor) changes an open file, the change is merged into your buffer; a real conflict opens a three-pane dialog.

All shortcuts are in *Settings → Keyboard*, with QWERTY and AZERTY presets.

*Settings → Plugins*, with a project open, turns the plugins of the IDE on or off for that project and its worktrees: a plugin turned off takes away its tool, its commands and the tools it gives the assistant, and gets its place back when turned on again. Docker is one of them.

*Install a plugin* (same page) adds an external plugin from its git repository: its address (https, ssh, or a folder of the machine) and a version constraint (`^1.2`, `~1.2`, empty for the latest). The IDE takes the highest version that fits it, shows the permissions it asks, and installs it with the ones you tick, one by one or all at once with *Accept all*: it gets nothing else. It is installed on this pod only, and used at once by the open project (its box ticked); *Update* takes the newest version of its constraint and asks again for any new permission, *Remove* takes it off the pod and off the open project. Another project that uses it (its box ticked) then says *Not installed on this pod*, with *Install*, or *Forget* to stop naming it. While the pod fetches a repository or a release, the button says what it is doing (*Searching…*, *Installing…*). While its box is ticked, its tools, tabs and commands work like the others; each of its views runs apart from the IDE, in a frame that reaches neither the network nor your data, and calls the IDE only for what you granted it. Its backend, if it has one, runs on the pod with what you granted only: neither your home nor the pod's keys, the project only with a files permission, the network only with *Reach the network*; a machine whose kernel lacks Landlock refuses to run it.

## Help

This documentation is inside the IDE, read only, and always the one of the version you run: *Help › Documentation* (also in the command palette) opens the index in a tab; links between pages, *Back* and the headings work as in a browser. A **?** next to a setting (Remote access, Notifications…) or to the kanban opens the page that explains it, at its heading; for the Agents tool, the item is *Help: the Agents tool* in the **⋮** of its zone.

## Where the data lives

- `~/.web-ide/`: settings (with their history), projects, the state of the desks, model servers, secrets (mode 0600), the access token.
- `<project>/.ide/`: conversations (`chats.db`), kanban (`kanban.db`), worktrees of the tickets, database connections, folder marks, the plugins turned off and the external ones it uses (`plugins.json`), icon. The whole folder is ignored by git (its `.gitignore` is `*`); the worktrees use the `.ide` of the main project.
- Audio and private keys never leave your machine.

To work on Web IDE itself, `make dev` runs a separate pod (port 4434, data in `~/.web-ide-dev`) next to the installed one: see [CONTRIBUTING.md](../CONTRIBUTING.md).

## Updating the pictures

```sh
make shots                         # replays the recorded conversations
node e2e/shots/shots.cjs record    # records them again with a real model (LLM_URL, LLM_MODEL)
```

The scenario (`e2e/shots/shots.cjs`) clones this repository at the commit of the recording, drives the whole cycle above in headless Chromium, and writes the PNG and GIF files in `docs/images`. The answers of the model are replayed from `e2e/shots/recording.json.gz`, so the pictures can follow the interface without a model.
