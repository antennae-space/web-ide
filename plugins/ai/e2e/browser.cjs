// Assistant Build: the scoped Playwright MCP source (mcp:playwright) for project browser
// validation. A synthetic model drives the calls against the official pinned server and a
// disposable local fixture app: navigation, the accessibility snapshot ref, a text
// assertion, a blocked origin, and the Plan and MCP grant conversations that never see
// the tools.
const http = require('http')
const { run, start, openProject, assert, WS, mcpRPC, mcpToken } = require('../../../e2e/common.cjs')

const requests = []
const fake = http.createServer(async (req, res) => {
  if (req.url === '/v1/models') return res.end(JSON.stringify({ data: [{ id: 'fixture-model', status: { value: 'loaded' }, caps: { tools: true } }] }))
  if (req.url !== '/v1/chat/completions') return res.writeHead(404).end()
  let body = ''
  for await (const part of req) body += part
  const r = JSON.parse(body)
  requests.push(r)
  const messages = r.messages
  const last = messages[messages.length - 1]
  const latest = typeof last.content === 'string' ? last.content : ''
  const lastTool = [...messages].reverse().find((m) => m.role === 'tool')?.content
  const toolText = typeof lastTool === 'string' ? lastTool : JSON.stringify(lastTool ?? '')
  const call = (id, name, args) => ({ id, type: 'function', function: { name, arguments: JSON.stringify(args) } })
  const end = (delta) => {
    res.writeHead(200, { 'Content-Type': 'text/event-stream' })
    res.write(`data: ${JSON.stringify({ choices: [{ index: 0, delta, finish_reason: delta.tool_calls ? 'tool_calls' : 'stop' }] })}\n\n`)
    res.end('data: [DONE]\n\n')
  }
  const ask = latest
  if (last.role === 'user') {
    if (latest.startsWith('Open the disposable test app')) {
      return end({ tool_calls: [call('n1', 'browser_navigate', { url: ORIGIN })] })
    }
    if (latest.startsWith('Plan check')) return end({ content: 'plan answer' })
    return end({ content: 'done' })
  }
  if (toolText.includes('Page URL') && !toolText.includes('[ref=e')) {
    return end({ tool_calls: [call('n2', 'browser_snapshot', {})] })
  }
  if (toolText.includes('[ref=e') && !toolText.includes('### Result')) {
    return end({ tool_calls: [call('n3', 'browser_verify_text_visible', { text: 'Hello fixture' })] })
  }
  if (toolText.includes('### Result') && !toolText.includes('allowlist')) {
    return end({ tool_calls: [call('n4', 'browser_navigate', { url: 'http://blocked.example/' })] })
  }
  return end({ content: 'done' })
})

let ORIGIN = ''

const editor = (page) => page.locator('[data-testid=harness-playground]')
const active = (page, name) => editor(page).getByTestId('harness-active').filter({ hasText: `Active profile: ${name}` }).waitFor()
const ready = (page) => page.locator('[data-testid=harness-playground][aria-busy=false]').waitFor()
const close = (page) => page.getByRole('dialog', { name: 'Harness profiles' }).getByTitle('Close (Esc)').click()

async function openHarness(page) {
  await page.locator('.zone[data-tool=assistant] [data-testid=zone-menu]').click()
  await page.getByText('Harness profiles…', { exact: true }).click()
  await editor(page).getByTestId('harness-edit').waitFor()
  await ready(page)
}

async function send(page, text) {
  await page.fill('.ai-composer .ed-content', text)
  await page.locator('.ai-composer button.ai-send').click()
}

async function waitAssistant(page, part, timeout = 180000) {
  await page.waitForFunction((s) => [...document.querySelectorAll('.ai-msg.assistant:not(.live) .md')].some((m) => m.textContent.includes(s)), part, { timeout })
}

run(async ({ page }) => {
  await new Promise((resolve) => fake.listen(0, '127.0.0.1', resolve))
  const fixture = http.createServer((req, res) => {
    res.writeHead(200, { 'Content-Type': 'text/html' })
    res.end('<!doctype html><html><head><title>Fixture</title></head><body><h1>Hello fixture</h1><button data-testid="greet">Greet</button></body></html>')
  })
  await new Promise((resolve) => fixture.listen(0, '127.0.0.1', resolve))
  ORIGIN = `http://127.0.0.1:${fixture.address().port}`

  try {
    await openProject(page)
    await page.click('.rail-right .rail-btn[data-id=assistant]')
    await page.click('.ai-empty button:has-text("Add a model server")')
    await page.fill('.ai-servers input[name=url]', `127.0.0.1:${fake.address().port}`)
    await page.click('.ai-servers button:has-text("Add")')
    await page.waitForSelector('[data-testid=model-pill]:has-text("fixture-model")')
    await page.click('.ai-servers .modal-head button')

    // Settings > AI > Browser testing: the per-project allowlist of the fixture origin.
    await page.click('[data-testid=assistant-settings]')
    await page.getByRole('tab', { name: 'Browser testing' }).click()
    const form = page.locator('[data-testid=browser-settings]')
    await form.waitFor()
    await form.locator('textarea[name=browserOrigins]').fill(ORIGIN)
    await form.getByTestId('browser-save').click()
    await page.waitForSelector('.toast:has-text("Browser testing allowlist saved")')
    await page.getByRole('dialog', { name: 'Assistant settings' }).getByTitle('Close (Esc)').click()
    await page.locator('[data-testid=assistant-settings]').waitFor()

    // Harness profile: the custom profile with the browserMCP experiment, on the model.
    await openHarness(page)
    await editor(page).getByTestId('harness-conversation').selectOption('custom')
    await active(page, 'Custom')
    await editor(page).getByRole('button', { name: 'Profile JSON', exact: true }).click()
    const json = editor(page).getByTestId('harness-json')
    await json.fill(JSON.stringify({
      version: 1,
      enabledTools: ['native:read_file', 'mcp:playwright:browser_navigate', 'mcp:playwright:browser_snapshot', 'mcp:playwright:browser_verify_text_visible'],
      experimental: { browserMCP: true },
    }))
    await editor(page).getByRole('button', { name: 'Save profile' }).click()
    await ready(page)
    await close(page)

    // Build: open the disposable app, read the accessibility ref, verify a text, deny a
    // blocked origin. The tool texts are read from the transcript the pod sent back to
    // the model.
    await send(page, 'Open the disposable test app')
    await waitAssistant(page, 'done')

    const toolTexts = (r) => r.messages.filter((m) => m.role === 'tool').map((m) => (typeof m.content === 'string' ? m.content : JSON.stringify(m.content)))
    const lastUser = (r) => [...r.messages].reverse().find((m) => m.role === 'user')?.content ?? ''
    const isBuild = (r) => lastUser(r).startsWith('Open the disposable test app')
    const isPlan = (r) => lastUser(r).startsWith('Plan check')
    const buildReq = requests.find(isBuild)
    const names = buildReq.tools.map((d) => d.function.name)
    assert(names.includes('browser_navigate') && names.includes('browser_snapshot') && names.includes('browser_verify_text_visible'), 'the Build catalog carries the source tools')
    assert(!names.includes('browser_run_code_unsafe'), 'browser_run_code_unsafe never enters the catalog')
    assert(names.includes('read_file'), 'the native tools stay in the Build catalog')
    const all = requests.flatMap(toolTexts)
    assert(all.some((t) => t.includes('Page URL') && t.includes('127.0.0.1')), 'navigate answered with the page url')
    assert(all.some((t) => t.includes('[ref=e')), 'the accessibility snapshot carries a ref')
    assert(all.some((t) => t.includes('### Result') && t.includes('Done')), 'the text assertion passed')
    assert(all.some((t) => t.includes('not in the browser test allowlist')), 'the blocked origin was denied before the server')

    // Plan mode: the source is not offered.
    await page.click('.ai-composer .ed-content')
    await page.keyboard.press('Shift+Tab')
    await page.keyboard.press('Shift+Tab')
    await page.keyboard.press('Shift+Tab')
    await page.waitForSelector('[data-testid=ai-mode].plan')
    await send(page, 'Plan check for the browser source')
    await waitAssistant(page, 'plan answer')
    const planReq = requests.find(isPlan)
    assert(!planReq.tools.some((d) => d.function.name.startsWith('browser_')), 'the Plan catalog does not see the source: ' + planReq.tools.map((d) => d.function.name).filter((n) => n.startsWith('browser_')).join(','))

    // MCP grants: the endpoint never lists the source.
    for (const token of [mcpToken('developer'), mcpToken('supervisor')]) {
      const r = await (await mcpRPC('tools/list', {}, token)).json()
      assert(!r.result.tools.some((t) => t.name.startsWith('browser_')), 'the MCP grant tools/list does not see the source')
    }
  } finally {
    fixture.close()
    fake.close()
  }
})
