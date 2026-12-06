// Exercise harness profiles through the Assistant's Tool menu using a synthetic model.
const fs = require('fs')
const http = require('http')
const { run, start, openProject, phoneShow, assert, WS } = require('../../../e2e/common.cjs')

const requests = []
const fake = http.createServer(async (req, res) => {
  if (req.url === '/v1/models') return res.end(JSON.stringify({ data: [{ id: 'fixture-model' }] }))
  if (req.url !== '/v1/chat/completions') return res.writeHead(404).end()
  let body = ''
  for await (const part of req) body += part
  const r = JSON.parse(body)
  requests.push(r)
  const latest = [...r.messages].reverse().find((m) => m.role === 'user')?.content
  const guards = typeof latest === 'string' && latest.includes('Exercise profile guards') && r.messages.at(-1).role === 'user'
  const call = (index, id, name, args) => ({ index, id, type: 'function', function: { name, arguments: JSON.stringify(args) } })
  const delta = guards ? { tool_calls: [
    call(0, 'write', 'write_file', { path: 'profile-denied.txt', content: 'fixture' }),
    call(1, 'secret', 'read_file', { path: '.env' }),
    call(2, 'read', 'read_file', { path: 'profile-readable.txt' }),
  ] } : { content: 'Fixture answer.' }
  res.writeHead(200, { 'Content-Type': 'text/event-stream' })
  res.write(`data: ${JSON.stringify({ choices: [{ index: 0, delta, finish_reason: null }] })}\n\n`)
  res.end(`data: ${JSON.stringify({ choices: [{ index: 0, delta: {}, finish_reason: guards ? 'tool_calls' : 'stop' }] })}\n\ndata: [DONE]\n\n`)
})

const editor = (page) => page.getByTestId('harness-playground')
const select = (page, field, value) => editor(page).getByTestId(`harness-${field}`).selectOption(value)
const active = (page, name) => editor(page).getByTestId('harness-active').filter({ hasText: `Active profile: ${name}` }).waitFor()
const ready = (page) => page.locator('[data-testid=harness-playground][aria-busy=false]').waitFor()
const close = (page) => page.getByRole('dialog', { name: 'Harness profiles' }).getByTitle('Close (Esc)').click()
async function openHarness(page, mobile = false) {
  const menu = page.locator('.zone[data-tool=assistant] [data-testid=zone-menu]')
  if (mobile) await menu.tap()
  else await menu.click()
  const entry = page.getByText('Harness profiles…', { exact: true })
  if (mobile) await entry.tap()
  else await entry.click()
  await editor(page).getByTestId('harness-edit').waitFor()
  await ready(page)
}

async function send(page, text, count) {
  await page.fill('.ai-composer .ed-content', text)
  await page.locator('.ai-composer button.ai-send').click()
  if (count) {
    await page.waitForFunction((n) => document.querySelectorAll('.ai-msg.assistant:not(.live) .md').length === n, count)
    await page.locator('.ai-composer button.ai-send').waitFor()
  }
}

run(async ({ page }) => {
  await new Promise((resolve) => fake.listen(0, '127.0.0.1', resolve))
  try {
    await openProject(page)
    fs.writeFileSync(WS + '/demo/.env', 'SYNTHETIC=true\n')
    fs.writeFileSync(WS + '/demo/profile-readable.txt', 'synthetic ordinary output '.repeat(15))
    await page.click('.rail-right .rail-btn[data-id=assistant]')
    await page.click('.ai-empty button:has-text("Add a model server")')
    await page.fill('.ai-servers input[name=url]', `127.0.0.1:${fake.address().port}`)
    await page.click('.ai-servers button:has-text("Add")')
    await page.waitForSelector('.ai-server-row:has-text("127.0.0.1")')
    await page.click('.ai-servers .modal-head button')
    await page.waitForSelector('[data-testid=model-pill]:has-text("fixture-model")')
    await openHarness(page)
    await active(page, 'Legacy')
    await select(page, 'tool', 'native:read_file')
    await editor(page).getByText('Canonical definition').click()
    assert((await editor(page).locator('pre').textContent()).includes('"parameters"'), 'the Legacy inspector shows the canonical definition')
    assert(await editor(page).getByRole('button', { name: 'Save profile' }).count() === 0, 'Legacy is read-only')
    await close(page)
    await send(page, 'Default Legacy fixture', 1)
    assert(requests[0].tools.some((d) => d.function.name === 'bash'), 'Legacy exposes the original Build tools')

    await openHarness(page)
    await select(page, 'model', 'local')
    await active(page, 'Local')
    await select(page, 'conversation', 'legacy')
    await active(page, 'Legacy')
    await close(page)
    await send(page, 'Explicit Legacy fixture', 2)
    assert(JSON.stringify(requests[1].tools) === JSON.stringify(requests[0].tools) && requests[1].messages[0].content === requests[0].messages[0].content, 'a Legacy conversation override preserves the original catalog and prompt')
    assert(requests[1].max_tokens === undefined, 'Legacy keeps the existing output limit')

    await openHarness(page)
    await select(page, 'conversation', 'custom')
    await active(page, 'Custom')
    await select(page, 'tool', 'native:read_file')
    await editor(page).getByTestId('harness-tool-enabled').check()
    await editor(page).getByTestId('harness-description').fill('Read a synthetic fixture.')
    await editor(page).getByRole('button', { name: 'Profile JSON', exact: true }).click()
    const json = editor(page).getByTestId('harness-json')
    const profile = JSON.parse(await json.inputValue())
    Object.assign(profile, { prompt: 'Synthetic harness instructions.', maxOutputTokens: 2048, toolOutputChars: 80 })
    await json.fill(JSON.stringify(profile))
    await editor(page).getByRole('button', { name: 'Save profile' }).click()
    await ready(page)
    const downloading = page.waitForEvent('download')
    await editor(page).getByRole('button', { name: 'Export JSON' }).click()
    const downloaded = await downloading
    assert(downloaded.suggestedFilename() === 'custom.harness.json', 'export downloads the selected profile')
    const exported = fs.readFileSync(await downloaded.path())
    assert(JSON.parse(exported).maxOutputTokens === 2048, 'the export keeps saved edits')

    await editor(page).getByRole('button', { name: 'Reset profile' }).click()
    await ready(page)
    assert(JSON.parse(await json.inputValue()).enabledTools.length === 0, 'reset restores the empty Custom preset')
    const input = editor(page).getByTestId('harness-import')
    await input.setInputFiles({ name: 'bad.json', mimeType: 'application/json', buffer: Buffer.from('{"version":2,"enabledTools":[]}') })
    await editor(page).getByRole('alert').filter({ hasText: 'Unsupported harness profile version' }).waitFor()
    assert(JSON.parse(await json.inputValue()).enabledTools.length === 0, 'an invalid import preserves the saved profile')
    await input.setInputFiles({ name: 'custom.harness.json', mimeType: 'application/json', buffer: exported })
    await ready(page)
    assert(JSON.parse(await json.inputValue()).prompt === profile.prompt, 'a valid import restores the saved edits')
    await close(page)

    await send(page, 'Exercise profile guards')
    const approval = page.getByTestId('ai-approval').filter({ hasText: 'read_file' })
    await approval.waitFor()
    await approval.getByRole('button', { name: 'Refuse' }).click()
    await page.waitForFunction(() => document.querySelectorAll('.ai-msg.assistant:not(.live) .md').length === 3)
    const custom = requests.at(-2)
    assert(custom.tools.length === 1 && custom.tools[0].function.name === 'read_file' && custom.tools[0].function.description === 'Read a synthetic fixture.', 'the profile changes the offered tools and their model-facing description')
    assert(custom.max_tokens === 2048 && custom.messages[0].content.endsWith('Synthetic harness instructions.'), 'the request applies the profile prompt and token limit')
    const results = requests.at(-1).messages.filter((m) => m.role === 'tool')
    assert(results.find((m) => m.tool_call_id === 'read')?.content.endsWith('[Tool output truncated]'), 'the request limits model-facing tool output')
    assert(results.find((m) => m.tool_call_id === 'write')?.content.includes('Tool unavailable') && !fs.existsSync(WS + '/demo/profile-denied.txt'), 'an unoffered write is refused without creating a file')
    assert(!results.find((m) => m.tool_call_id === 'secret')?.content.includes('SYNTHETIC='), 'refusing the secret read keeps its content out of the request')

    await page.reload()
    await page.waitForSelector('.ai-msg.assistant:not(.live) .md')
    await openHarness(page)
    await active(page, 'Custom')
    assert(await editor(page).getByTestId('harness-model').inputValue() === 'local', 'model and conversation selections persist independently across a reload')
    await select(page, 'conversation', '')
    await active(page, 'Local')
    await close(page)
    await send(page, 'Inherited model profile fixture', 4)
    assert(requests.at(-1).max_tokens === 4096 && requests.at(-1).tools.map((d) => d.function.name).join(',') === 'list_dir,read_file', 'clearing the conversation override applies the model profile')

    const mobile = await start({ mobile: true, viewport: { width: 375, height: 812 } })
    try {
      await openProject(mobile.page)
      if (!(await mobile.page.locator('.phone-body .zone[data-tool=assistant]').isVisible())) await phoneShow(mobile.page, 'assistant')
      await mobile.page.getByTestId('assistant-new').tap()
      await mobile.page.locator('.ai-panel .ai-empty').waitFor()
      await openHarness(mobile.page, true)
      await active(mobile.page, 'Local')
      await select(mobile.page, 'conversation', 'pi')
      await active(mobile.page, 'Pi')
      await select(mobile.page, 'tool', 'native:read_file')
      await editor(mobile.page).getByTestId('harness-description').fill('Phone fixture description.')
      await editor(mobile.page).getByRole('button', { name: 'Save profile' }).tap()
      await ready(mobile.page)
      const downloadingOnPhone = mobile.page.waitForEvent('download')
      await editor(mobile.page).getByRole('button', { name: 'Export JSON' }).tap()
      const phoneFile = await downloadingOnPhone
      assert(phoneFile.suggestedFilename() === 'pi.harness.json', 'the phone exports an edited profile')
      await editor(mobile.page).getByRole('button', { name: 'Reset profile' }).tap()
      await ready(mobile.page)
      assert(await editor(mobile.page).getByTestId('harness-description').inputValue() === '', 'the phone resets the description override')
      await editor(mobile.page).getByTestId('harness-import').setInputFiles(await phoneFile.path())
      await ready(mobile.page)
      assert(await editor(mobile.page).getByTestId('harness-description').inputValue() === 'Phone fixture description.', 'the phone imports the saved override')
      const fits = await editor(mobile.page).evaluate((element) => {
        const box = element.closest('.modal').getBoundingClientRect()
        return box.left >= 0 && box.right <= innerWidth && element.scrollWidth <= element.clientWidth
      })
      assert(fits, 'the profile editor fits a 375-pixel touch viewport')
      await close(mobile.page)
      await send(mobile.page, 'Phone profile fixture', 1)
      assert(requests.at(-1).tools.some((d) => d.function.description === 'Phone fixture description.'), 'a touch user can select and edit the profile of a new conversation')
      assert(mobile.errors.length === 0, 'the phone flow has no page errors')
    } finally {
      await mobile.browser.close()
    }
  } finally {
    fake.close()
  }
})
