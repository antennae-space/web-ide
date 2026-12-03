// Kanban and git: development started from a ticket creates its branch and worktree, opens
// the worktree as a project in its own window where the conversation runs; changes and
// diff in the ticket; closing removes the worktree and freezes the change.
const fs = require('fs')
const path = require('path')
const http = require('http')
const { execSync } = require('child_process')
const { run, openProject, assert, mcp, mcpRPC, mcpToken, unfold, WS, OUT, installOfficial, acceptConfirms, inFrames } = require('../common.cjs')

const repo = WS + '/demo'
const env = { ...process.env, GIT_AUTHOR_NAME: 'e2e', GIT_AUTHOR_EMAIL: 'e2e@x', GIT_COMMITTER_NAME: 'e2e', GIT_COMMITTER_EMAIL: 'e2e@x' }
const git = (cmd, cwd = repo) => execSync(`git ${cmd}`, { cwd, env, encoding: 'utf8' }).trim()
git('init -q -b main')
// A .ide file committed before the IDE ignored the folder: offered to untrack at the opening.
fs.mkdirSync(repo + '/.ide', { recursive: true })
fs.writeFileSync(repo + '/.ide/folders.json', JSON.stringify({ folders: { src: 'source' } }))
git('add -A')
git('add -f .ide/folders.json')
git('commit -q -m "initial state"')

async function prepareWorktrees(supervisor, requestCount, kp, openBoard) {
  const tool = 'kanban_prepare_worktree'
  const text = (response) => response.result.content[0].text
  const ok = async (name, args, token) => {
    const response = await mcp(name, args, token)
    assert(!response.result.isError, name + ': ' + text(response))
    return text(response)
  }
  const refused = async (args, reason, token = supervisor) => {
    const response = await mcp(tool, args, token)
    assert(response.result.isError && text(response).includes(reason), 'preparation refused: ' + text(response))
  }
  const listed = async (token) => (await (await mcpRPC('tools/list', {}, token)).json()).result.tools.some((t) => t.name === tool)
  if (!(await listed(supervisor))) {
    // The pinned Kanban release predates the tool. A companion build exercises the full contract.
    await refused({ id: 1 }, 'unavailable')
    return
  }
  const developer = mcpToken('developer')
  assert(!(await listed(developer)), 'Developer does not discover Supervisor worktree preparation')
  await refused({ id: 1 }, 'unavailable', developer)
  await refused({ id: 1, cwd: '.' }, 'must be an absolute path')
  // The earlier development committed the setup log. Leave its command active and
  // remove the tracked log from the base so a new log would show that setup ran.
  git('rm -q setup.log')
  git('commit -qm "Remove the previous setup log"')
  const create = async (title, args = {}) => Number((await ok('kanban_create', { title, ...args })).match(/Ticket #(\d+) created/i)[1])
  const plan = (id) => ok('kanban_set_plan', { id, plan: 'Read the marker', goals: [{ title: 'Read the marker' }], size: 's', complexity: 'medium' })
  const prepare = async (id, cwd = repo) => JSON.parse(await ok(tool, { id, cwd }, supervisor))
  const prerequisite = await create('Prerequisite')
  await refused({ id: prerequisite }, 'the ticket must be')
  const dependent = await create('Dependent', { depends_on: [prerequisite] })
  await plan(dependent)
  await refused({ id: dependent, force: true }, 'waits for')
  const step = await create('Lineage step', { parent: prerequisite })
  await plan(step)
  await refused({ id: step }, 'waits for')
  await plan(prerequisite)
  const first = await prepare(prerequisite)
  await refused({ id: step, cwd: first.cwd }, 'waits for')
  await ok('kanban_move', { id: prerequisite, status: 'to_test', test_summary: 'Read the marker.' }, supervisor)
  await openBoard()
  await kp.click('[data-testid=ticket-card-' + prerequisite + ']')
  await kp.click('[data-testid=ticket-step]')
  await kp.waitForSelector('[data-testid=ticket-step]', { state: 'detached' })
  const lineage = await prepare(step, first.cwd)
  assert(lineage.ticket === step && lineage.cwd === first.cwd && lineage.branch === first.branch && lineage.project === first.project, 'validated step shares the lineage worktree')

  const id = await create('Concurrent')
  await plan(id)
  const results = await Promise.all([repo, first.cwd, repo, first.cwd].map((cwd) => prepare(id, cwd)))
  const worktree = results[0]
  assert(results.every((r) => JSON.stringify(r) === JSON.stringify(worktree)), 'concurrent calls from both backends return the same worktree')
  assert(worktree.cwd === fs.realpathSync(repo + '/.ide/worktrees/' + id + '-concurrent'), 'the tool returns the absolute checkout path')
  assert(worktree.ticket === id && worktree.state === 'in_progress' && worktree.branch === 'ticket/' + id + '-concurrent', 'the tool returns the ticket, state and branch')
  assert(git('branch --show-current', worktree.cwd) === worktree.branch, 'the branch is checked out at cwd')
  assert(git('worktree list --porcelain').split('\n').filter((s) => s === 'branch refs/heads/' + worktree.branch).length === 1, 'Git has one checkout for the ticket')
  await openBoard()
  await kp.click('[data-testid=ticket-card-' + id + ']')
  await kp.waitForSelector('[data-testid=ticket-status]:has-text("In progress")')
  const marker = worktree.cwd + '/uncommitted.txt'
  fs.writeFileSync(marker, 'keep this change')
  assert((await prepare(id, worktree.cwd)).project === worktree.project && fs.readFileSync(marker, 'utf8') === 'keep this change', 'retry reuses the registered worktree and preserves edits')
  git('switch -q --detach', worktree.cwd)
  await refused({ id }, 'is not a worktree of this repository on branch')
  assert(git('branch --show-current', worktree.cwd) === '', 'preparation preserves a detached checkout')
  git('switch -q ' + worktree.branch, worktree.cwd)
  assert(!fs.existsSync(worktree.cwd + '/setup.log'), 'preparation skips the saved setup command')
  assert(requestCount() === 0, 'preparation starts no Assistant turn')
  assert((await ok('agent_list', { cwd: worktree.cwd }, supervisor)).includes('No agent session'), 'preparation starts no ACP session')

  const collision = await create('Collision')
  await plan(collision)
  const dest = repo + '/.ide/worktrees/' + collision + '-collision'
  fs.symlinkSync(first.cwd, dest)
  await refused({ id: collision }, 'invalid ticket worktree directory')
  assert(fs.lstatSync(dest).isSymbolicLink(), 'collision preserves the symbolic link')
  fs.unlinkSync(dest)
  fs.mkdirSync(dest)
  await refused({ id: collision }, 'path already exists')
  assert(fs.readdirSync(dest).length === 0, 'collision preserves even an empty directory')
  fs.rmdirSync(dest)
  git('branch ticket/' + collision + '-collision')
  await refused({ id: collision }, 'already exists')
  assert(!fs.existsSync(dest), 'branch collision creates no worktree')
  git('branch -d ticket/' + collision + '-collision')

  const registry = path.join(process.env.E2E_DATA, 'projects.json')
  fs.renameSync(registry, registry + '.backup')
  fs.mkdirSync(registry)
  try {
    await refused({ id: collision }, 'projects.json')
    assert(fs.existsSync(dest + '/.git'), 'a registration failure preserves the created worktree')
  } finally {
    fs.rmdirSync(registry)
    fs.renameSync(registry + '.backup', registry)
  }
  const recovered = await prepare(collision)
  assert(recovered.cwd === fs.realpathSync(dest) && recovered.state === 'in_progress', 'retry after a registration failure reuses the checkout')
}

const requests = []
const sse = (res, delta) => res.write(`data: ${JSON.stringify({ choices: [{ index: 0, delta, finish_reason: null }] })}\n\n`)
function end(res, reason = 'stop') {
  res.write(`data: ${JSON.stringify({ choices: [{ index: 0, delta: {}, finish_reason: reason }] })}\n\n`)
  res.write(`data: ${JSON.stringify({ choices: [], usage: { prompt_tokens: 200, completion_tokens: 10 } })}\n\n`)
  res.end('data: [DONE]\n\n')
}
const calls = (list) => list.map(([id, name, args], index) => ({ index, id, type: 'function', function: { name, arguments: JSON.stringify(args) } }))
const fake = http.createServer(async (req, res) => {
  if (req.url === '/api/version') return res.writeHead(404).end()
  if (req.url === '/v1/models') return res.end(JSON.stringify({ data: [{ id: 'fake-model', status: { value: 'loaded' } }] }))
  if (req.url.startsWith('/props')) return res.end(JSON.stringify(req.url === '/props' ? { role: 'router' } : { default_generation_settings: { n_ctx: 32768 } }))
  let body = ''
  for await (const c of req) body += c
  const r = JSON.parse(body)
  requests.push(r)
  res.writeHead(200, { 'Content-Type': 'text/event-stream' })
  const msgs = r.messages
  const last = msgs[msgs.length - 1]
  const goal = Number((msgs[0].content.match(/\(id (\d+)\)/) ?? [])[1])
  // The session of a consolidation (#235): one lesson, one commit citing its source.
  if (last.role === 'user' && msgs[0].content.includes('You do the **consolidation**'))
    return (
      sse(res, {
        tool_calls: calls([
          ['c1', 'bash', { command: "printf '# Notes\\n- Exports go to export.txt.\\n' > AGENTS.md && git add AGENTS.md && git commit -q -m '#3 Consolidation: exports go to export.txt (#1)'" }],
          ['c2', 'kanban_move', { status: 'to_test', test_summary: '1. Read `AGENTS.md`. Expected: the rule on exports (#1).' }],
        ]),
      }),
      end(res, 'tool_calls')
    )
  if (last.role === 'user')
    return (
      sse(res, {
        tool_calls: calls([
          ['b1', 'bash', { command: "while [ ! -f setup.log ]; do sleep 0.1; done; printf 'export\\n' > export.txt && git add -A && git commit -q -m '#1 export' && pwd" }],
          ['b3', 'kanban_goal', { action: 'check', id: goal }],
          ['b4', 'kanban_move', { status: 'to_test', test_summary: 'Read `export.txt`.' }],
        ]),
      }),
      end(res, 'tool_calls')
    )
  sse(res, { content: 'Fait.' })
  end(res)
})

run(async ({ page, ctx }) => {
  // The views of the Kanban are frames of the page (#158).
  const kp = inFrames(page)
  // The Kanban is an external official plugin (#158): its release, or E2E_PLUGIN_KANBAN.
  await installOfficial('kanban')
  await new Promise((r) => fake.listen(0, '127.0.0.1', r))
  page.on('dialog', (d) => d.accept())
  acceptConfirms(page)
  try {
    await openProject(page)
    // The dialog offering to untrack the .ide files is accepted (page.on dialog).
    for (let i = 0; i < 20 && git('ls-files .ide'); i++) await page.waitForTimeout(200)
    assert(git('ls-files .ide') === '' && fs.existsSync(repo + '/.ide/folders.json'), '.ide files untracked, kept on disk')
    git('commit -q -m "untrack .ide"')
    await kp.click('.rail-right .rail-btn[title^="Assistant"]')
    await kp.click('.ai-empty button:has-text("Add a model server")')
    await kp.fill('.ai-servers input[name=url]', `127.0.0.1:${fake.address().port}`)
    await kp.click('.ai-servers button:has-text("Add")')
    await kp.waitForSelector('.ai-server-row:has-text("127.0.0.1")')
    await kp.click('.ai-servers :is(.modal-head, .ide-modal-head) button')
    await kp.waitForSelector('[data-testid=model-pill]:has-text("fake-model")')

    // Kanban settings: the setup of a worktree is the project commands flagged setup, edited
    // in the commands modal.
    await kp.click('.rail-left .rail-btn[title^="Kanban"]')
    await kp.click('[data-testid=kanban-open-board]')
    await kp.click('[data-testid=kanban-settings]')
    await kp.waitForSelector('[data-testid=kanban-setup-list]:has-text("No command flagged")')
    await kp.click('[data-testid=kanban-setup-commands]')
    await kp.click('.cmd-modal [data-testid=cmd-new]')
    await kp.fill('[data-testid=cmd-name]', 'Install')
    await kp.selectOption('[data-testid=cmd-flag]', 'setup')
    await kp.click('[data-testid=cmd-command] .ed-content')
    await page.keyboard.type('echo installed > setup.log')
    await kp.click('[data-testid=cmd-save]')
    await kp.waitForSelector('[data-testid=cmd-save]:disabled')
    await kp.click('.cmd-modal :is(.modal-foot, .ide-modal-foot) button:has-text("Cancel")')
    await kp.click('[data-testid=kanban-settings]')
    await kp.waitForSelector('[data-testid=kanban-setup-list]:has-text("in this order: Install.")')
    assert(true, 'the kanban settings list the setup commands')
    await kp.click('[data-testid=kanban-settings-save]')

    await kp.click('[data-testid=kanban-new]')
    await kp.fill('[data-testid=kanban-title]', 'Data export')
    await kp.click('[data-testid=kanban-create]')
    await kp.waitForSelector('[data-testid=ticket-view]')
    await mcp('kanban_set_plan', { id: 1, plan: 'Write export.txt', goals: [{ title: 'export.txt exists' }], size: 's', complexity: 'medium' })
    await kp.waitForSelector('[data-testid=ticket-status]:has-text("To do")')
    await kp.waitForSelector('[data-testid=ticket-goal]')

    const supervisor = mcpToken('supervisor')
    const wt = repo + '/.ide/worktrees/1-data-export'
    const allowed = await mcp('kanban_get', { id: 1 }, supervisor)
    assert(!allowed.result.isError, 'Supervisor reads the authorized ticket')
    const forbiddenMove = await mcp('kanban_move', { id: 1, status: 'done' }, supervisor)
    assert(forbiddenMove.result.isError && forbiddenMove.result.content[0].text.includes('status is not allowed'), 'Supervisor is denied the close action')
    const ambiguousMove = await mcp('kanban_move', { id: 1, status: 'to_test', 'ſtatus': 'done' }, supervisor)
    assert(ambiguousMove.result.isError && ambiguousMove.result.content[0].text.includes('must be ASCII'), 'alternate field spellings cannot override an authorized action')
    const refused = await mcp('kanban_start', { id: 1 }, supervisor)
    assert(refused.result.isError, 'Supervisor cannot start saved worktree setup')
    assert(!fs.existsSync(wt), 'the refused start creates no worktree or setup log')
    const state = await mcp('kanban_get', { id: 1 }, supervisor)
    assert(state.result.content[0].text.includes('To do'), 'the refused start preserves the ticket status')

    // Start: branch + worktree, shown in the same window; Dev session runs the conversation there.
    const pages = ctx.pages().length
    await kp.click('[data-testid=ticket-start]')
    await kp.waitForSelector('[data-testid=worktree-banner]:has-text("Ticket #1")', { timeout: 15000 })
    assert(ctx.pages().length === pages, 'worktree of the ticket shown in the same window')
    assert(fs.existsSync(wt + '/src/main.go'), 'worktree created in .ide/worktrees')
    assert(git('branch --show-current', wt) === 'ticket/1-data-export', 'branch of the ticket')
    // Nothing of .ide shows up: settings, bases and worktrees are ignored.
    const status = git('status --porcelain --untracked-files=all')
    assert(!/\.ide/.test(status), 'the main folder stays clean (.ide ignored): ' + status)
    // The worktree has no .ide of its own: it shows the folder marks of the main project.
    assert(!fs.existsSync(wt + '/.ide'), 'no .ide in the worktree')
    await kp.click('.rail-left .rail-btn[title^="Explorer"]')
    await kp.waitForSelector(`.explorer .tree-row[data-path="${wt}/src"] .file-icon.mark-source`, { timeout: 5000 })
    assert(requests.length === 0, 'Start development starts no conversation')
    await kp.click('.pane .tab:has-text("#1")')
    await kp.click('[data-testid=ticket-dev-session]')
    await kp.waitForSelector('.ai-msg.assistant:not(.live) .md:has-text("Fait.")', { timeout: 20000 })
    const r0 = requests[0]
    const bashOut = (requests[1].messages.find((m) => m.tool_call_id === 'b1') ?? {}).content ?? ''
    assert(bashOut.includes('/.ide/worktrees/1-data-export'), 'the commands run in the worktree')
    assert(r0.messages[0].content.includes('You **develop** this ticket on the branch ticket/1-data-export'), 'development prompt with the branch')
    assert(await kp.isVisible('[data-testid=ai-ticket]:has-text("#1")'), 'conversation linked to the ticket')
    assert(fs.existsSync(wt + '/setup.log'), 'setup command run in the worktree')

    // The ticket view stays open; the explorer goes back to the main folder.
    await kp.click('[data-testid=branch-selector]')
    await kp.click('.pick-item:has-text("main folder")')
    await kp.waitForSelector('[data-testid=branch-selector]:not(:has([data-testid=worktree-banner]))')
    await kp.click('.tab:has-text("#1")')
    await kp.waitForSelector('[data-testid=ticket-status]:has-text("To test")', { timeout: 10000 })
    await kp.waitForSelector('[data-testid=ticket-git] [data-testid=ticket-branch]:has-text("ticket/1-data-export")')
    await kp.waitForSelector('[data-testid=ticket-diff-file]:has-text("export.txt")', { timeout: 10000 })
    const summary = await kp.textContent('[data-testid=ticket-diff-summary]')
    assert(summary.includes('1 commit ahead') && summary.includes('2 files') && !summary.includes('uncommitted'), 'summary of the changes: ' + summary)
    fs.writeFileSync(wt + '/brouillon.txt', 'wip\n')
    await kp.click('[data-testid=ticket-git] >> xpath=ancestor::section[1] >> button[title="Refresh"]')
    await kp.waitForSelector('[data-testid=ticket-diff-summary]:has-text("uncommitted")', { timeout: 5000 })
    assert(await kp.isVisible('[data-testid=ticket-diff-file]:has-text("brouillon.txt") .tk-fst.s-U'), 'untracked file listed, uncommitted changes reported')
    await kp.click('[data-testid=ticket-diff-file]:has-text("export.txt") .tk-file-head')
    await kp.waitForSelector('.tk-patch .add:has-text("+export")')
    assert(true, 'diff of the file shown')
    await kp.click('.tk-section-toggle:has-text("History")')
    assert((await kp.textContent('.tk-events')).includes('Worktree set up') || (await kp.textContent('.tk-events')).includes('Worktree setup finished'), 'setup in the history')
    await page.screenshot({ path: OUT + '/kanban-git.png' })

    // No pull request without a remote; with one (and gh), the branch is pushed and the
    // pull request opened.
    assert(!(await kp.isVisible('.tk-section-toggle:has-text("Pull request")')), 'no pull request section without a remote')
    const origin = path.join(path.dirname(repo), 'origin.git')
    execSync(`git init -q --bare ${origin}`)
    git(`remote add origin ${origin}`)

    // Rebase with a conflict, resolved by hand, then merge into main.
    fs.writeFileSync(repo + '/notes.txt', 'main\n')
    git('commit -q -am "notes sur main"')
    fs.writeFileSync(wt + '/notes.txt', 'ticket\n')
    git('commit -q -am "#1 notes"', wt)
    await kp.click('[data-testid=ticket-rebase]')
    await kp.waitForSelector('[data-testid=ticket-conflicts-worktree]:has-text("notes.txt")', { timeout: 10000 })
    assert(true, 'rebase stopped on a conflict, file listed')
    assert(await kp.isVisible('[data-testid=ticket-resolve]'), 'resolution session offered')
    fs.writeFileSync(wt + '/notes.txt', 'main\nticket\n')
    git('add notes.txt', wt)
    await kp.click('[data-testid=ticket-continue]')
    await kp.waitForSelector('[data-testid=ticket-conflicts-worktree]', { state: 'detached', timeout: 10000 })
    assert(git('log -1 --format=%s', wt) === '#1 notes', 'rebase finished, "#1" message kept')
    await kp.click('[data-testid=ticket-merge]')
    await kp.waitForSelector('[data-testid=ticket-merged]', { timeout: 10000 })
    assert(fs.existsSync(repo + '/export.txt') && fs.readFileSync(repo + '/notes.txt', 'utf8') === 'main\nticket\n', 'branch merged into main')
    assert(git('log -1 --format=%s').startsWith('Merge #1 Data export'), 'merge commit')
    await page.screenshot({ path: OUT + '/kanban-merge.png' })
    await kp.click('[data-testid=ticket-pr]')
    await kp.waitForSelector('[data-testid=ticket-pr-link]:has-text("pull/7")', { timeout: 10000 })
    assert(execSync(`git -C ${origin} branch --list ticket/1-data-export`).toString().trim() !== '', 'branch pushed to origin')
    const ghArgs = fs.readFileSync(repo + '/.git/gh-args', 'utf8')
    assert(ghArgs.includes('--title\n#1 Data export\n') && ghArgs.includes('--base\nmain\n') && ghArgs.includes('export.txt exists'), 'gh pr create with title, base and goals: ' + ghArgs.replace(/\n/g, ' '))

    // Close: worktree removed, the change stays readable.
    await kp.click('[data-testid=ticket-close]')
    await kp.waitForSelector('[data-testid=ticket-status]:has-text("Done")', { timeout: 10000 })
    assert(!fs.existsSync(wt), 'worktree removed when closing')
    assert(git('branch --list ticket/1-data-export') !== '', 'branch kept')
    assert(await kp.isVisible('.tk-section.folded .tk-section-toggle:has-text("Pull request")'), 'a closed ticket keeps its pull request, folded')
    await unfold(page, 'Git and changes')
    await kp.waitForSelector('[data-testid=ticket-diff-file]:has-text("export.txt")', { timeout: 10000 })
    assert(true, 'changes still visible after closing')

    // Consolidation (#235): the Board offers the tickets processed (#1 Done); a New one is
    // added by hand. Start creates the consolidation, starts it and runs its session.
    const openBoard = async () => {
      if (!(await kp.isVisible('[data-testid=kanban-open-board]'))) await kp.click('.rail-left .rail-btn[title^="Kanban"]')
      await kp.click('[data-testid=kanban-open-board]')
    }
    await mcp('kanban_create', { title: 'CSV import' })
    await openBoard()
    await kp.click('[data-testid=kanban-consolidate]')
    await kp.waitForSelector('[data-testid=consolidate-candidate]:has-text("#1 Data export")')
    assert((await kp.locator('[data-testid=consolidate-candidate]').count()) === 1, 'the ticket Done is a candidate, the New one is not')
    await kp.fill('[data-testid=consolidate-add-input]', '#2')
    await kp.click('[data-testid=consolidate-add]')
    await kp.waitForSelector('[data-testid=consolidate-candidate]:has-text("#2 CSV import")')
    await kp.waitForSelector('[data-testid=consolidate-estimate]:has-text("2 ticket(s)")')
    assert(true, 'a ticket added by hand, the estimate counts both')
    const before = requests.length
    await kp.click('[data-testid=consolidate-start]')
    const cwt = repo + '/.ide/worktrees/3-consolidation-' + new Date().toLocaleDateString('sv')
    await kp.waitForSelector('[data-testid=worktree-banner]:has-text("Ticket #3")', { timeout: 15000 })
    await kp.waitForSelector('.ai-msg.assistant:not(.live) .md:has-text("Fait.")', { timeout: 20000 })
    assert(requests[before].messages[0].content.includes('You do the **consolidation** of this ticket'), 'the session has the role consolidation')
    assert(git('log -1 --format=%s', cwt) === '#3 Consolidation: exports go to export.txt (#1)', 'one commit per lesson, citing its source')
    await kp.click('[data-testid=branch-selector]')
    await kp.click('.pick-item:has-text("main folder")')
    await openBoard()
    await kp.click('[data-testid=ticket-card-3]:has([data-testid=card-consolidation])')
    await kp.waitForSelector('[data-testid=ticket-status]:has-text("To test")', { timeout: 10000 })
    await unfold(page, 'Sources')
    assert((await kp.locator('[data-testid=ticket-source]').count()) === 2, 'the ticket lists its sources, its card shows it is a consolidation')
    await openBoard()
    await kp.click('[data-testid=kanban-consolidate]')
    await kp.waitForSelector('[data-testid=consolidate-none]')
    await kp.waitForSelector('[data-testid=consolidate-past]:has-text("#3") [data-testid=consolidate-past-state]:has-text("Proposed")')
    assert(true, 'consolidated tickets no longer offered, the consolidation listed as proposed')
    await page.screenshot({ path: OUT + '/kanban-consolidate.png' })

    // Review (#236): a second lesson, dropped alone (a revert on the branch); the merge,
    // then the rollback of the merge on main.
    await kp.click(':is(.modal-foot, .ide-modal-foot) button:has-text("Cancel")')
    fs.writeFileSync(cwt + '/GLOSSARY.md', 'Export: a CSV file\n')
    git('add GLOSSARY.md', cwt)
    git('commit -q -m "#3 Consolidation: the word export (#2)"', cwt)
    await kp.click('[data-testid=ticket-card-3]')
    await kp.waitForSelector('[data-testid=ticket-lesson]:has-text("the word export")', { timeout: 10000 })
    assert((await kp.locator('[data-testid=ticket-lesson]').count()) === 2, 'the commits of the consolidation, one lesson each')
    await kp.click('[data-testid=ticket-lesson]:has-text("the word export") [data-testid=ticket-lesson-drop]')
    await kp.waitForSelector('[data-testid=ticket-lesson]:has-text("Revert")', { timeout: 10000 })
    assert(!fs.existsSync(cwt + '/GLOSSARY.md') && fs.existsSync(cwt + '/AGENTS.md'), 'the dropped lesson is undone, the other one stays')
    assert(git('log -1 --format=%s', cwt).startsWith('Revert "#3 Consolidation: the word export'), 'the branch keeps the trace of the drop')
    await kp.click('[data-testid=ticket-merge]')
    await kp.waitForSelector('[data-testid=ticket-merged]', { timeout: 10000 })
    assert(fs.readFileSync(repo + '/AGENTS.md', 'utf8').includes('Exports go to export.txt') && !fs.existsSync(repo + '/GLOSSARY.md'), 'the consolidation merged into main without the dropped lesson')
    await kp.click('[data-testid=ticket-close]')
    await kp.waitForSelector('[data-testid=ticket-status]:has-text("Done")', { timeout: 10000 })
    await unfold(page, 'Git and changes')
    await kp.click('[data-testid=ticket-rollback]')
    await kp.waitForSelector('[data-testid=ticket-rolled-back]', { timeout: 10000 })
    assert(!fs.existsSync(repo + '/AGENTS.md'), 'the rollback reverts the merge on main')
    assert(git('log -1 --format=%s').startsWith('Revert "Merge #3 Consolidation'), 'a revert commit on main, never forced')
    assert(!(await kp.isVisible('[data-testid=ticket-rollback]')), 'a consolidation is rolled back once')
    await openBoard()
    await kp.click('.kb-toolbar button:has-text("Done and abandoned")')
    await kp.waitForSelector('[data-testid=ticket-card-3] [data-testid=card-rolled-back]')
    await kp.click('[data-testid=kanban-consolidate]')
    await kp.waitForSelector('[data-testid=consolidate-past]:has-text("#3") [data-testid=consolidate-past-state]:has-text("Rolled back")')
    assert(true, 'the card and the list of the dialog show the rollback')
    await kp.click(':is(.modal-foot, .ide-modal-foot) button:has-text("Cancel")')
    const callsBeforePrepare = requests.length
    await prepareWorktrees(supervisor, () => requests.length - callsBeforePrepare, kp, openBoard)
  } finally {
    fake.close()
  }
})
