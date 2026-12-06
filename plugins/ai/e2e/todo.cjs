// A scripted model exercises Todo with a real pod and browser.
const http = require('http')
const { run, start: startBrowser, openProject, assert, dropNotes, phoneShow } = require('../../../e2e/common.cjs')

const requests = []
const text = (m) => m.content ?? ''
const suffix = 'Current conversation Todo (task data, independent of Kanban goals and earlier transcript):\n'
const commands = [
  ['todo_add', { title: 'Review fixture', status: 'in_progress', blocker: 'Wait for fixture', goal: 292 }],
  ['todo_focus', { task_id: 1 }],
  ['todo_update', { task_id: 1, title: 'Verify fixture' }],
  ['todo_list', {}],
]
const model = http.createServer(async (req, res) => {
  if (req.url === '/api/version') return res.writeHead(404).end()
  if (req.url === '/v1/models') return res.end(JSON.stringify({ data: [{ id: 'todo-model', status: { value: 'loaded' } }] }))
  if (req.url.startsWith('/props')) return res.end(JSON.stringify({ chat_template_caps: { supports_tools: true }, default_generation_settings: { n_ctx: 32768 } }))

  let raw = ''
  for await (const chunk of req) raw += chunk
  const body = dropNotes(JSON.parse(raw))
  requests.push(body)
  const { messages } = body
  const user = messages.findLast((m) => m.role === 'user')
  const prompt = text(user).split('\n')[0]
  const step = messages.slice(messages.lastIndexOf(user)).filter((m) => m.role === 'tool').length
  const command = prompt === 'Run Todo fixture' ? commands[step]
    : step === 0 && prompt === 'Filtered Todo fixture' ? ['todo_add', { title: 'Unlisted task' }]
    : step === 0 && prompt === 'Selected Todo fixture' ? ['todo_list', {}]
    : undefined
  const compact = text(messages[0]).startsWith('You summarize a conversation')
  const delta = command
    ? { tool_calls: [{ index: 0, id: `todo-${step}`, type: 'function', function: { name: command[0], arguments: JSON.stringify(command[1]) } }] }
    : { content: compact ? 'Summary of the fixture.' : `Answer to ${prompt}.` }
  res.writeHead(200, { 'Content-Type': 'text/event-stream' })
  res.write(`data: ${JSON.stringify({ choices: [{ index: 0, delta, finish_reason: null }] })}\n\n`)
  res.write(`data: ${JSON.stringify({ choices: [{ index: 0, delta: {}, finish_reason: command ? 'tool_calls' : 'stop' }] })}\n\n`)
  res.write(`data: ${JSON.stringify({ choices: [], usage: { prompt_tokens: 3000, completion_tokens: 10 } })}\n\n`)
  res.end('data: [DONE]\n\n')
})

const box = '.ai-composer .ed-content'
const panel = '[data-testid=assistant-todo]'
const ask = async (page, prompt) => {
  await page.fill(box, prompt)
  await page.keyboard.press('Enter')
  await page.waitForSelector(`.ai-msg.assistant:not(.live) .md:has-text("Answer to ${prompt}.")`)
  await page.waitForSelector('[data-testid=send]')
}

run(async ({ page }) => {
  await new Promise((resolve) => model.listen(0, '127.0.0.1', resolve))
  try {
    await openProject(page)
    await page.click('.rail-right .rail-btn[title^="Assistant"]')
    await page.click('.ai-empty button:has-text("Add a model server")')
    await page.fill('.ai-servers input[name=url]', `127.0.0.1:${model.address().port}`)
    await page.click('.ai-servers button:has-text("Add")')
    await page.waitForSelector('.ai-server-row:has-text("127.0.0.1")')
    await page.click('.ai-servers .modal-head button')
    await page.waitForSelector('[data-testid=model-pill]:has-text("todo-model")')
    const mode = page.locator('[data-testid=ai-mode]')
    for (let i = 0; i < 4 && !(await mode.textContent()).includes('Build'); i++) await mode.click()

    await ask(page, 'Todo baseline')
    const baseline = requests.at(-1)
    assert(!baseline.tools.some((d) => d.function.name.startsWith('todo_')) && !baseline.messages.some((m) => text(m).includes(suffix)), 'Legacy request has no Todo tools or context')
    assert((await page.locator(panel).count()) === 0, 'the inactive conversation has no Todo panel')
    await page.getByRole('button', { name: 'Enable Todo' }).click()
    await page.waitForSelector(`${panel}:has-text("No tasks yet")`)

    const start = requests.length
    await ask(page, 'Run Todo fixture')
    const run = requests.slice(start)
    const last = run.at(-1)
    assert(run.length === 5 && JSON.stringify(run[0].messages[0]) === JSON.stringify(baseline.messages[0]), 'Todo tools run in the same conversation with an unchanged system prompt')
    const names = last.tools.filter((d) => d.function.name.startsWith('todo_')).map((d) => d.function.name)
    assert(names.join() === 'todo_list,todo_add,todo_update,todo_remove,todo_replace,todo_focus', 'the registry offers the six scoped tools')
    const parts = text(last.messages.at(-1)).split(suffix)
    assert(!parts[0].includes('Verify fixture'), 'a Todo read uses the current snapshot without a duplicate list in its tool result')
    const state = JSON.parse(parts[1])
    assert(state.active === 1 && state.tasks[0].title === 'Verify fixture' && state.tasks[0].blocker === 'Wait for fixture', 'the next request uses the current snapshot')

    await page.waitForSelector(`${panel} li[aria-current=step]:has-text("Verify fixture")`)
    assert((await page.textContent(panel)).includes('Goal #292') && (await page.textContent(panel)).includes('Wait for fixture'), 'the independent Todo shows the goal reference and blocker')
    await page.click('[data-testid=ai-stats-toggle]')
    await page.waitForSelector('.st-bar-row .st-bar-label:has-text("Todo")')
    await page.click('[data-testid=ai-view-chat]')

    for (let i = 1; i <= 11; i++) await ask(page, `Padding step ${i}`)
    await page.fill(box, '/compact')
    await page.keyboard.press('Enter')
    await page.waitForSelector('[data-testid=ai-summary]:has-text("Summary of the fixture.")')
    const compaction = requests.at(-1)
    assert(!text(compaction.messages[1]).includes('Verify fixture') && !text(compaction.messages[1]).includes('todo_add'), 'the summary request omits old Todo calls and results')
    await ask(page, 'Check after compaction')
    const resumed = requests.at(-1).messages
    assert(resumed.filter((m) => text(m).includes(suffix)).length === 1 && text(resumed.at(-1)).includes('Verify fixture'), 'one current Todo follows compaction')
    assert(!resumed.some((m) => text(m).includes('Review fixture')), 'the compacted task state is not replayed')

    await page.reload()
    await page.waitForSelector(`${panel} li[aria-current=step]:has-text("Verify fixture")`)
    await page.click('[data-testid=assistant-new]')
    await ask(page, 'Separate conversation')
    assert((await page.locator(panel).count()) === 0, 'another conversation does not display the Todo')
    await page.click('.ai-panel button[title="Conversations of the project"]')
    await page.locator('.ai-side-list').getByText('Todo baseline', { exact: true }).click()
    await page.waitForSelector(`${panel} li:has-text("Verify fixture")`)

    const openHarness = async () => {
      await page.click('.zone[data-tool=assistant] [data-testid=zone-menu]')
      await page.getByText('Harness profiles…', { exact: true }).click()
      await page.locator('[data-testid=harness-playground][aria-busy=false]').waitFor()
    }
    const harness = page.getByRole('dialog', { name: 'Harness profiles' })
    const selectProfile = async (id, name) => {
      await harness.getByTestId('harness-conversation').selectOption(id)
      await harness.getByTestId('harness-active').filter({ hasText: `Active profile: ${name}` }).waitFor()
    }
    await openHarness()
    await selectProfile('local', 'Local')
    await harness.getByTitle('Close (Esc)').click()
    const filteredStart = requests.length
    await ask(page, 'Filtered Todo fixture')
    const [filtered, rejected] = requests.slice(filteredStart)
    assert(!filtered.tools.some((d) => d.function.name.startsWith('todo_')), 'an active Todo cannot append unselected tools to a harness profile')
    assert(rejected.messages.some((m) => m.role === 'tool' && text(m).includes('Tool unavailable in this harness profile.')), 'a call to an unoffered Todo tool is denied')
    const filteredState = JSON.parse(text(rejected.messages.at(-1)).split(suffix)[1])
    assert(filteredState.revision === state.revision && filteredState.tasks.length === 1, 'a filtered tool call leaves the authoritative Todo snapshot intact')

    await openHarness()
    await selectProfile('custom', 'Custom')
    await harness.getByTestId('harness-tool').selectOption('native:todo_list')
    await harness.getByTestId('harness-tool-enabled').check()
    await harness.getByTestId('harness-description').fill('Read the synthetic task list.')
    await harness.getByRole('button', { name: 'Save profile' }).click()
    await harness.locator('[data-testid=harness-playground][aria-busy=false]').waitFor()
    await harness.getByTitle('Close (Esc)').click()
    const selectedStart = requests.length
    await ask(page, 'Selected Todo fixture')
    const [selected, listed] = requests.slice(selectedStart)
    assert(selected.tools.length === 1 && selected.tools[0].function.name === 'todo_list' && selected.tools[0].function.description === 'Read the synthetic task list.', 'the harness inspector can offer exactly one authorized Todo tool with an override')
    assert(listed.messages.some((m) => m.role === 'tool' && text(m).startsWith('Read the current list in the conversation Todo.')), 'a selected Todo tool uses native dispatch')

    const mobile = await startBrowser({ mobile: true, viewport: { width: 390, height: 740 } })
    try {
      const phone = mobile.page
      await openProject(phone)
      if (!(await phone.isVisible('.phone-body .zone[data-tool=assistant]'))) await phoneShow(phone, 'assistant')
      if (!(await phone.isVisible('.ai-side-list'))) await phone.getByTitle('Conversations of the project').tap()
      await phone.locator('.ai-side-list').getByText('Todo baseline', { exact: true }).tap()
      await phone.waitForSelector(`${panel} li[aria-current=step]:has-text("Verify fixture")`)
      const task = await phone.locator(panel).boundingBox()
      const composer = await phone.locator(box).boundingBox()
      assert(task && composer && task.x >= 0 && task.x + task.width <= 390 && composer.y >= task.y + task.height, 'Todo fits above the composer on a phone')
      await phone.locator(`${panel} summary`).tap()
      assert(!(await phone.isVisible(`${panel} li`)) && (await phone.isVisible(box)), 'on a phone the list folds without hiding the composer')
      assert(mobile.errors.length === 0, 'the phone flow has no page errors')
    } finally {
      await mobile.browser.close()
    }
  } finally {
    model.close()
  }
})
