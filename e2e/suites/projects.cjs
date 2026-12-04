// Projects: installable app, generated icon (home page, favicon), icon editor; menu bar with the selector of
// the worktrees, a branch opened in its own worktree and window.
const fs = require('fs')
const { execSync } = require('child_process')
const { setTimeout: delay } = require('timers/promises')
const { run, openProject, open, assert, WS, OUT } = require('../common.cjs')

const favicon = (page) => page.evaluate(() => decodeURIComponent(document.querySelector('link[rel="icon"]').href))

const env = { ...process.env, GIT_AUTHOR_NAME: 'e2e', GIT_AUTHOR_EMAIL: 'e2e@x', GIT_COMMITTER_NAME: 'e2e', GIT_COMMITTER_EMAIL: 'e2e@x' }
const git = (cmd, cwd = WS + '/demo') => execSync(`git ${cmd}`, { cwd, env, encoding: 'utf8' }).trim()

run(async ({ page, ctx }) => {
  await page.waitForSelector('.home-head button[title="Settings"]')
  assert(!(await page.getByTitle('Add ' + WS + '/demo', { exact: true }).count()), 'folders are added through New project')
  assert(!(await page.locator('.home-head [data-testid=pod-version]').count()), 'the header omits the pod version')
  assert(!(await page.textContent('.home-bar')).includes('Projects folder:'), 'the heading omits the projects folder')
  // The sponsor line is a quiet plain link at the bottom: no button, no frame, nothing loaded from GitHub.
  assert((await page.getAttribute('[data-testid=sponsor]', 'href')) === 'https://github.com/sponsors/DrSmithFr', 'home page: the sponsor line links GitHub Sponsors')
  assert(!(await page.$('.home-head [data-testid=sponsor]')), 'home page: no sponsor button in the header')
  assert(!(await page.$('iframe[src*="github.com"]')), 'home page: no GitHub frame')
  // A long projects list has its own scroll, and the side column stays available.
  const paths = Array.from({ length: 22 }, (_, i) => `${WS}/home-project-${i + 1}`)
  for (const path of paths) fs.mkdirSync(path)
  await page.evaluate((paths) => new Promise((resolve, reject) => {
    const ws = new WebSocket(`ws://${location.host}/ws`)
    ws.onopen = () => paths.forEach((path, i) => {
      ws.send(JSON.stringify({ id: i + 1, method: 'projects.create', params: { type: 'local', path, remote: i === 21 ? 'git@github.com:example/demo.git' : '' } }))
    })
    const timer = setTimeout(() => { ws.close(); reject(new Error('Project fixtures timed out')) }, 15000)
    let count = 0
    ws.onmessage = (e) => {
      const m = JSON.parse(e.data)
      if (!m.id) return
      if (m.error || ++count === paths.length) {
        clearTimeout(timer)
        ws.close()
        if (m.error) reject(new Error(JSON.stringify(m.error)))
        else resolve()
      }
    }
  }), paths)
  await page.waitForFunction((count) => document.querySelectorAll('.project-list .project-card').length >= count, paths.length)
  await page.waitForSelector('[data-testid=home-services]')
  assert(await page.locator('.project-list .project-path').evaluateAll((paths) => paths.every((el) => el.textContent && el.clientWidth > 0)), 'each project shows its path')
  assert(await page.getByTestId('service-add').evaluate((el) => el.classList.contains('primary') && !!el.querySelector('svg')), 'Share a service uses the primary add button')
  const originalSize = page.viewportSize()
  await page.setViewportSize({ width: 1800, height: originalSize.height })
  const side = await page.locator('.home-side').boundingBox()
  assert(side.x + side.width === 1800, 'the side panel reaches the right edge on wide screens')
  assert(await page.locator('.project-path').evaluateAll((paths) =>
    paths.every((el) => el.getBoundingClientRect().left === paths[0].getBoundingClientRect().left)
  ), 'all paths start in the same desktop column')
  assert(await page.locator('.project-card').last().evaluate((el) => getComputedStyle(el).borderBottomColor === 'rgba(0, 0, 0, 0)'), 'the last project has a transparent divider')
  const sponsor = page.getByTestId('sponsor-line')
  const sponsorBox = await sponsor.boundingBox()
  assert(sponsorBox.x === 0 && sponsorBox.y + sponsorBox.height === originalSize.height, 'the sponsor footer is at the bottom left')
  const projectsPanel = page.locator('.home-projects')
  await projectsPanel.evaluate((el) => { el.scrollTop = el.scrollHeight })
  assert(await projectsPanel.evaluate((el) => el.scrollTop > 0), 'projects scroll with a long list')
  assert((await sponsor.boundingBox()).y === sponsorBox.y, 'the footer stays visible while projects scroll')
  const scrolledSide = await page.locator('.home-side').boundingBox()
  assert(side.y === scrolledSide.y && await page.isVisible('[data-testid=service-add]'), 'the side column stays in place while projects scroll')
  await projectsPanel.evaluate((el) => { el.scrollTop = 0 })
  assert(!(await page.getByRole('searchbox').count()), 'home lists projects without a search field')
  const fixture = page.locator('.project-card').filter({ hasText: 'home-project-22' })
  const github = fixture.getByRole('link', { name: 'Open on GitHub' })
  await github.waitFor()
  assert(await github.getAttribute('href') === 'https://github.com/example/demo' && await github.getAttribute('target') === '_blank', 'GitHub opens the repository in a new tab')
  const other = page.locator('.project-card').filter({ hasText: 'home-project-21' })
  const rightEdge = async (row) => row.locator('.project-open').evaluate((el) => el.getBoundingClientRect().right)
  assert(await rightEdge(other) === await rightEdge(fixture), 'project content ends at the same column with and without GitHub')
  await fixture.getByTestId('project-actions').click()
  await page.getByRole('menuitem', { name: 'Pin', exact: true }).click()
  assert((await page.locator('.project-card').first().textContent()).includes('home-project-22'), 'pinned project leads the list')
  await page.reload()
  await page.locator('.project-card').first().getByText('home-project-22', { exact: true }).waitFor()
  await page.locator('.project-card').first().getByTestId('project-actions').click()
  await page.getByRole('menuitem', { name: 'Unpin', exact: true }).click()

  // On a narrow screen the tabs reach the pod controls and services without project scrolling.
  const desktop = originalSize
  await page.setViewportSize({ width: 320, height: 700 })
  const projectTab = page.getByRole('tab', { name: 'Projects' })
  const podTab = page.getByRole('tab', { name: 'Pods' })
  const serviceTab = page.getByRole('tab', { name: 'Services' })
  assert(await sponsor.isHidden(), 'the sponsor footer is hidden on phones')
  await projectTab.focus()
  await page.keyboard.press('ArrowRight')
  await page.keyboard.press('Enter')
  assert(await podTab.getAttribute('aria-selected') === 'true' && await page.locator('#home-pods').isVisible(), 'keyboard navigation opens the Pods tab')
  assert(!await projectsPanel.isVisible(), 'the project list does not occupy the Pods tab')
  await serviceTab.click()
  assert(await serviceTab.getAttribute('aria-selected') === 'true' && await page.isVisible('[data-testid=service-add]'), 'the Services tab provides direct access')
  assert(await page.locator('.home').evaluate((el) => el.scrollWidth <= el.clientWidth), 'a narrow screen fits without horizontal scrolling')
  await projectTab.click()
  assert(await projectsPanel.isVisible(), 'Projects tab brings back the list')
  assert(await fixture.locator('.project-title').evaluate((el) =>
    el.querySelector('.project-path').getBoundingClientRect().top >= el.firstElementChild.getBoundingClientRect().bottom
  ), 'the path appears below the name on narrow screens')
  await page.setViewportSize(desktop)

  // Installable app (PWA): Chromium sees no error but the incognito context of the tests.
  const cdp = await ctx.newCDPSession(page)
  const { installabilityErrors } = await cdp.send('Page.getInstallabilityErrors')
  const errors = installabilityErrors.map((e) => e.errorId).filter((id) => id !== 'in-incognito')
  assert(errors.length === 0, 'installable app: ' + errors.join(', '))
  // The opening shows its steps (#211), and the status bar counts the modules of the plugins still
  // loading: what the page showed is recorded as it changes.
  await page.evaluate(() => {
    window.__seen = []
    const note = (s) => window.__seen.at(-1) !== s && window.__seen.push(s)
    new MutationObserver(() => {
      const now = document.querySelector('[data-testid=loading-steps] li.now')
      if (now) note('step:' + now.textContent)
      const ext = document.querySelector('[data-testid=status-extensions]')
      if (ext) note('ext:' + ext.textContent.trim())
    }).observe(document.body, { subtree: true, childList: true, characterData: true, attributes: true })
  })
  await openProject(page)
  const seen = await page.evaluate(() => window.__seen)
  assert(seen.includes('step:Opening the project'), 'the opening shows its step: ' + seen.join(' | '))
  assert(seen.some((s) => /^ext:Extensions \d+\/\d+$/.test(s)), 'the status bar counts the extensions still loading: ' + seen.join(' | '))
  await page.waitForFunction(() => !document.querySelector('[data-testid=status-extensions]'))

  // The shape of the desk is kept on the device (#212): a reload draws it at once, dimmed, with the
  // titles of its tabs, under the steps of the opening, until the project is ready.
  await open(page, 'main.go')
  await page.waitForTimeout(1500)
  await page.addInitScript(() => {
    window.__preview = []
    new MutationObserver(() => {
      const p = document.querySelector('[data-testid=shell-preview]')
      if (p && window.__preview.at(-1) !== p.textContent) window.__preview.push(p.textContent)
    }).observe(document, { subtree: true, childList: true, characterData: true })
  })
  await page.reload()
  await page.waitForSelector('.app .menubar')
  const preview = await page.evaluate(() => window.__preview)
  assert(preview.some((p) => p.includes('main.go') && p.includes('Explorer')), 'a reload draws the shape of the desk at once, with its tabs and its tool: ' + preview.join(' | '))
  assert(!(await page.$('[data-testid=shell-preview]')), 'the real IDE replaces the shape of the desk')
  // A project without an icon gets one generated: initials of its name, saved in .ide.
  await page.waitForFunction(() => decodeURIComponent(document.querySelector('link[rel="icon"]').href).includes('>DE</text>'), null, { timeout: 5000 }).catch(() => {})
  assert((await favicon(page)).includes('>DE</text>'), 'favicon: generated icon with the initials')
  const deadline = Date.now() + 5000
  while (!fs.existsSync(WS + '/demo/.ide/icon.svg') && Date.now() < deadline) await page.waitForTimeout(100)
  assert(fs.existsSync(WS + '/demo/.ide/icon.svg') && JSON.parse(fs.readFileSync(WS + '/demo/.ide/icon.json', 'utf8')).text === 'DE', 'icon saved in .ide')

  // Home page: the card shows it; the editor changes it.
  await page.click('.menubar button[title^="Projects"]')
  await page.waitForSelector('.project-card [data-testid=project-icon]')
  assert((await favicon(page)).includes('<path'), 'home page: favicon of the application')
  const demoRow = page.locator('.project-card:has-text("demo")').first()
  assert(await demoRow.locator('.project-title').getAttribute('title') === WS + '/demo', 'the title exposes the full project path')
  assert(!(await demoRow.getByTestId('project-pod').count()), 'local projects do not show a pod badge')
  await demoRow.getByTestId('project-actions').click()
  await page.getByRole('menuitem', { name: 'Change the icon', exact: true }).click()
  await page.click('[data-testid=icon-kind-glyph]')
  await page.fill('[data-testid=icon-search]', 'rock')
  await page.click('.ie-glyph[data-glyph=rocket]')
  await page.click('.ie-shape[data-shape=hexagon]')
  await page.click('[data-testid=icon-gradient]')
  await page.click('.ie-angle[data-angle="135"]')
  assert((await page.getAttribute('[data-testid=icon-preview]', 'src')).includes('linearGradient'), 'preview with the gradient')
  await page.screenshot({ path: OUT + '/icon-editor.png' })
  await page.click('[data-testid=icon-save]')
  await page.waitForFunction(() => decodeURIComponent(document.querySelector('.project-card [data-testid=project-icon]').src).includes('linearGradient'), null, { timeout: 5000 })
  const spec = JSON.parse(fs.readFileSync(WS + '/demo/.ide/icon.json', 'utf8'))
  assert(spec.kind === 'glyph' && spec.glyph === 'rocket' && spec.shape === 'hexagon' && spec.color2 && spec.angle === 135, 'icon description saved: ' + JSON.stringify(spec))
  assert(fs.readFileSync(WS + '/demo/.ide/icon.svg', 'utf8').includes('<polygon'), 'icon image saved')
  await page.screenshot({ path: OUT + '/home-icons.png' })

  // The project window uses the new icon.
  await openProject(page)
  await page.waitForFunction(() => decodeURIComponent(document.querySelector('link[rel="icon"]').href).includes('linearGradient'), null, { timeout: 5000 }).catch(() => {})
  assert((await favicon(page)).includes('linearGradient'), 'favicon follows the icon')

  // Menu bar: home, the grid button, project (icon, title, branch), pod status, settings — no menu button.
  const order = await page.$$eval('.menubar > *', (els) => els.map((e) => e.className.split(' ')[0] + (e.title ? ':' + e.title.split(' ')[0] : '')))
  assert(
    order[0] === 'icon-btn:Projects' && order[1] === 'icon-btn:Menus' && order[2] === 'mb-project' && order[order.length - 2].startsWith('pod-status') && order[order.length - 1] === 'icon-btn:Settings',
    'menu bar order: ' + order.join(', '),
  )
  assert(!(await page.$('.menubar .menu-btn')) && (await page.isVisible('[data-testid=menus-toggle]')), 'the menus are behind the grid button')
  await page.click('[data-testid=menus-toggle]')
  await page.waitForSelector('.menubar .menus')
  assert((await page.getAttribute('[data-testid=menus-toggle]', 'aria-pressed')) === 'true' && !(await page.$('.mb-project')), 'the menus replace the project block')
  assert((await page.$eval('.menubar > *', (e) => e.className)) === 'icon-btn', 'the home button stays')
  await page.click('[data-testid=menus-toggle]')
  await page.waitForSelector('.menubar .menus', { state: 'detached' })
  assert(await page.isVisible('.mb-project'), 'a second click brings the compact bar back')
  assert((await page.textContent('.mb-title')).includes('demo') && (await page.isVisible('[data-testid=menubar-icon] img')), 'icon and title of the project')
  // The new project is a repository: commit it, add a branch, leave a change uncommitted.
  git('add -A')
  git('commit -q -m init')
  git('branch feature')
  fs.writeFileSync(WS + '/demo/wip.txt', 'not committed\n')
  await page.waitForFunction(() => document.querySelector('[data-testid=branch-selector]')?.textContent.includes('main'), null, { timeout: 5000 }).catch(() => {})
  assert((await page.textContent('[data-testid=branch-selector]')).includes('main'), 'current branch in the menu bar')
  assert((await page.title()) === 'demo · main', 'window title: ' + (await page.title()))

  // The setup commands of the project run in the new worktrees.
  fs.mkdirSync(WS + '/demo/.ide', { recursive: true })
  fs.writeFileSync(WS + '/demo/.ide/commands.json', JSON.stringify({ commands: [{ id: 'inst', name: 'Install', command: 'echo installed > setup.log', flag: 'setup' }] }))

  // Open the branch "feature": a worktree shown in the same window, the main folder untouched.
  fs.writeFileSync(WS + '/demo/main.txt', 'main\n')
  await page.click('[data-testid=branch-selector]')
  await page.waitForSelector('.pick-item:has-text("main folder")')
  assert(await page.isVisible('.pick-item:has-text("main folder"):has-text("shown")'), 'selector: main folder, shown')
  await page.click('.pick-item:has-text("Open a branch")')
  await page.waitForSelector('.pick-item:has-text("feature")')
  const pages = ctx.pages().length
  await page.click('.pick-item:has-text("feature")')
  await page.waitForFunction(() => document.querySelector('[data-testid=branch-selector]')?.textContent.includes('feature'), null, { timeout: 8000 }).catch(() => {})
  assert((await page.textContent('[data-testid=branch-selector]')).includes('feature') && (await page.textContent('.mb-title')).includes('demo'), 'worktree shown: project title and its branch')
  assert(ctx.pages().length === pages && !page.url().includes('-w'), 'same window, no reload')
  assert(git('branch --show-current', WS + '/demo/.ide/worktrees/b-feature') === 'feature' && git('branch --show-current') === 'main', 'branch checked out in a worktree, main folder on main')
  assert(fs.readFileSync(WS + '/demo/wip.txt', 'utf8') === 'not committed\n', 'uncommitted change kept')
  await page.waitForFunction(() => decodeURIComponent(document.querySelector('link[rel="icon"]').href).includes('r="12"'), null, { timeout: 5000 }).catch(() => {})
  assert((await favicon(page)).includes('linearGradient') && (await favicon(page)).includes('r="12"'), 'worktree favicon: icon of the project with a dot')
  const wt = WS + '/demo/.ide/worktrees/b-feature'
  const deadline2 = Date.now() + 8000
  while (!fs.existsSync(wt + '/setup.log') && Date.now() < deadline2) await page.waitForTimeout(100)
  assert(fs.existsSync(wt + '/setup.log'), 'setup command run in the new worktree')
  await page.waitForSelector('.console-tabs .tab:has-text("Worktree setup") [data-testid=worktree-chip]:has-text("feature")', { timeout: 5000 })
  assert(true, 'the setup console carries the chip of the worktree')

  // The launcher of the new tab: the chip of the worktree shown, and its commands run at its root.
  fs.writeFileSync(WS + '/demo/.ide/commands.json', JSON.stringify({ commands: [{ id: 'inst', name: 'Install', command: 'echo installed > setup.log', flag: 'setup' }, { id: 'where', name: 'Where', command: 'pwd > where.log', flag: 'other' }] }))
  await page.keyboard.press('Control+Shift+N')
  await page.waitForSelector('[data-testid=console-new-tab] [data-testid=worktree-chip]:has-text("feature")', { timeout: 5000 })
  await page.waitForSelector('[data-testid=cmd-launcher]')
  assert((await page.textContent('[data-testid=console-new-tab]')).includes('feature'), 'the new tab carries the chip of the worktree shown')
  await page.click('[data-testid=cmd-tile]:has-text("Where")')
  await page.waitForSelector('.console-tabs .tab [data-testid=worktree-chip]:has-text("feature")', { timeout: 8000 })
  const deadlineW = Date.now() + 8000
  while (!fs.existsSync(wt + '/where.log') && Date.now() < deadlineW) await page.waitForTimeout(100)
  assert(fs.existsSync(wt + '/where.log') && !fs.existsSync(WS + '/demo/where.log'), 'the command ran at the root of the worktree: ' + (fs.existsSync(wt + '/where.log') ? fs.readFileSync(wt + '/where.log', 'utf8').trim() : 'no file') + ' / ' + fs.existsSync(WS + '/demo/where.log'))

  // The explorer shows the worktree; its files open with a chip, and stay open in the main folder.
  fs.writeFileSync(wt + '/feature.txt', 'feature\n')
  if (!(await page.isVisible('.explorer'))) await page.click('.rail-left .rail-btn[title^="Explorer"]')
  await page.waitForSelector(`.explorer .tree-row[data-path="${wt}/feature.txt"]`, { timeout: 5000 })
  await page.dblclick(`.explorer .tree-row[data-path="${wt}/feature.txt"]`)
  await page.waitForSelector('.tab:has-text("feature.txt") [data-testid=worktree-chip]:has-text("feature")')
  assert(true, 'file of the worktree: chip with its branch')
  await page.screenshot({ path: OUT + '/worktree-window.png' })
  await page.click('[data-testid=branch-selector]')
  await page.waitForSelector('.pick-item:has-text("feature"):has-text("shown")')
  await page.screenshot({ path: OUT + '/branch-selector.png' })
  await page.click('.pick-item:has-text("main folder")')
  await page.waitForSelector(`.explorer .tree-row[data-path="${WS}/demo/main.txt"]`, { timeout: 5000 })
  await page.dblclick(`.explorer .tree-row[data-path="${WS}/demo/main.txt"]`)
  await page.waitForSelector('.tab.active:has-text("main.txt")')
  assert(!(await page.isVisible('.tab:has-text("main.txt") [data-testid=worktree-chip]')) && (await page.isVisible('.tab:has-text("feature.txt") [data-testid=worktree-chip]')), 'both files open, chip only on the worktree one')
  assert((await page.textContent('[data-testid=branch-selector]')).includes('main') && ctx.pages().length === pages, 'back on the main folder in the same window')
  // Back on the main folder: the new tab has no chip and its commands run there.
  await page.keyboard.press('Control+Shift+N')
  await page.waitForSelector('[data-testid=cmd-launcher]', { timeout: 5000 })
  assert(!(await page.isVisible('[data-testid=console-new-tab] [data-testid=worktree-chip]')), 'no chip on the new tab of the main folder')
  await page.click('[data-testid=cmd-tile]:has-text("Where")')
  const deadlineM = Date.now() + 8000
  while (!fs.existsSync(WS + '/demo/where.log') && Date.now() < deadlineM) await page.waitForTimeout(100)
  assert(fs.existsSync(WS + '/demo/where.log'), 'the command ran at the root of the project')
  // An edit saved in the worktree file goes to the worktree.
  await page.click('.tab:has-text("feature.txt")')
  await page.click('.pane.active .ed-content')
  await page.keyboard.press('Control+End')
  await page.keyboard.type('edited')
  await page.keyboard.press('Control+s')
  const deadline3 = Date.now() + 5000
  while (!fs.readFileSync(wt + '/feature.txt', 'utf8').includes('edited') && Date.now() < deadline3) await page.waitForTimeout(100)
  assert(fs.readFileSync(wt + '/feature.txt', 'utf8').includes('edited'), 'file of the worktree saved in the worktree')

  // A reload keeps the worktree shown and its tabs.
  await page.click('[data-testid=branch-selector]')
  await page.click('.pick-item:has-text("feature")')
  await page.waitForFunction(() => document.querySelector('[data-testid=branch-selector]')?.textContent.includes('feature'), null, { timeout: 5000 })
  await page.waitForTimeout(600) // the session is saved after 400 ms
  await page.click('[data-testid=menus-toggle]')
  await page.waitForSelector('.menubar .menus')
  await page.reload()
  await page.waitForFunction(() => document.querySelector('[data-testid=branch-selector]')?.textContent.includes('feature'), null, { timeout: 8000 }).catch(() => {})
  assert((await page.textContent('[data-testid=branch-selector]')).includes('feature'), 'worktree shown again after a reload')
  assert(!(await page.$('.menubar .menu-btn')) && (await page.isVisible('.mb-project')), 'a reload shows the compact bar')
  await page.waitForSelector('.tab:has-text("feature.txt") [data-testid=worktree-chip]', { timeout: 5000 })
  assert(await page.isVisible('.tab:has-text("main.txt")'), 'tabs of both worktrees restored')

  // Two attached worktrees: a reload restores both, in the order of the session.
  git('branch second')
  await page.click('[data-testid=branch-selector]')
  await page.waitForSelector('.pick-item:has-text("Open a branch")')
  await page.click('.pick-item:has-text("Open a branch")')
  await page.waitForSelector('.pick-item:has-text("second")')
  await page.click('.pick-item:has-text("second")')
  await page.waitForFunction(() => document.querySelector('[data-testid=branch-selector]')?.textContent.includes('second'), null, { timeout: 8000 })
  const wt2 = WS + '/demo/.ide/worktrees/b-second'
  fs.writeFileSync(wt2 + '/second.txt', 'second\n')
  if (!(await page.isVisible('.explorer'))) await page.click('.rail-left .rail-btn[title^="Explorer"]')
  await page.waitForSelector(`.explorer .tree-row[data-path="${wt2}/second.txt"]`, { timeout: 5000 })
  await page.dblclick(`.explorer .tree-row[data-path="${wt2}/second.txt"]`)
  await page.waitForSelector('.tab:has-text("second.txt") [data-testid=worktree-chip]')
  const projectId = decodeURIComponent(new URL(page.url()).pathname.split('/project/')[1].split('/')[0])
  const projects = JSON.parse(fs.readFileSync(`${process.env.E2E_DATA}/projects.json`, 'utf8'))
  const idOf = (p) => projects.find((x) => x.path === p)?.id
  const featureId = idOf(wt)
  const secondId = idOf(wt2)
  assert(featureId && secondId, 'both worktrees registered')
  const stateFile = `${process.env.E2E_DATA}/desks/${projectId}.json`
  // #205 restores the worktrees in session order. The page and the pod both defer the save.
  const waitForAttached = async (ids, description) => {
    const expected = JSON.stringify(ids)
    const deadline = Date.now() + 15000
    let actual
    do {
      actual = JSON.stringify(JSON.parse(fs.readFileSync(stateFile, 'utf8')).attached)
      if (actual === expected) {
        assert(true, `${description}: ${actual}`)
        return
      }
      await delay(100)
    } while (Date.now() < deadline)
    throw new Error(`${description}: expected ${expected}, found ${actual} in ${stateFile}`)
  }
  await waitForAttached([featureId, secondId], 'both worktrees attached in the session order')

  await page.reload()
  await page.waitForSelector('.menubar', { timeout: 10000 })
  await page.waitForFunction(() => document.querySelector('[data-testid=branch-selector]')?.textContent.includes('second'), null, { timeout: 8000 }).catch(() => {})
  assert((await page.textContent('[data-testid=branch-selector]')).includes('second'), 'the second worktree is shown again')
  await page.waitForSelector('.tab:has-text("second.txt") [data-testid=worktree-chip]', { timeout: 8000 })
  assert(await page.isVisible('.tab:has-text("feature.txt")') && await page.isVisible('.tab:has-text("main.txt")'), 'tabs of the three worktrees restored')
  await waitForAttached([featureId, secondId], 'the session order is kept after the reload')

  // A worktree removed between two opens is dropped, without blocking the opening: the window
  // is closed while the pod removes it, so no project.closed event reaches an open window.
  const projectUrl = page.url()
  await page.close()
  const admin = await ctx.newPage()
  const homeUrl = new URL(projectUrl)
  homeUrl.pathname = '/'
  await admin.goto(homeUrl.href)
  await admin.waitForSelector('.home .home-bar')
  const removed = await admin.evaluate(async ({ homeId, worktree }) => {
    return new Promise((resolve) => {
      const ws = new WebSocket(`ws://${location.host}/ws`)
      const timer = setTimeout(() => { ws.close(); resolve({ error: 'timeout' }) }, 8000)
      ws.onopen = () => ws.send(JSON.stringify({ id: 1, method: 'project.open', params: { id: homeId, desk: 1 } }))
      ws.onmessage = (e) => {
        const m = JSON.parse(e.data)
        if (m.error && m.id) { clearTimeout(timer); ws.close(); resolve(m); return }
        if (m.id === 1) ws.send(JSON.stringify({ id: 2, method: 'worktrees.remove', params: { path: worktree, force: true } }))
        else if (m.id === 2) { clearTimeout(timer); ws.close(); resolve(m) }
      }
      ws.onerror = () => { clearTimeout(timer); resolve({ error: 'websocket' }) }
    })
  }, { homeId: projectId, worktree: wt2 })
  assert(removed.result !== undefined, 'the worktree is removed by the pod: ' + JSON.stringify(removed).slice(0, 300))
  await admin.close()
  page = await ctx.newPage()
  await page.goto(projectUrl)
  await page.waitForSelector('.menubar', { timeout: 10000 })
  await waitForAttached([featureId], 'only the gone worktree is dropped')
  assert(await page.isVisible('.tab:has-text("feature.txt")'), 'the remaining worktree stays restored')
  assert((await page.textContent('[data-testid=branch-selector]')).includes('main'), 'the window is back on the main folder')
  // The remaining worktree is shown again, as the rest of the suite expects.
  await page.click('[data-testid=branch-selector]')
  await page.waitForSelector('.pick-item:has-text("feature")')
  await page.click('.pick-item:has-text("feature")')
  await page.waitForFunction(() => document.querySelector('[data-testid=branch-selector]')?.textContent.includes('feature'), null, { timeout: 8000 })
  await page.waitForTimeout(600)

  // A worktree may still open in its own window.
  await page.click('[data-testid=branch-selector]')
  await page.click('.pick-item:has-text("Open in a new window")')
  await page.waitForSelector('.pick-item:has-text("feature")')
  const [win] = await Promise.all([ctx.waitForEvent('page'), page.click('.pick-item:has-text("feature")')])
  await win.waitForSelector('.menubar')
  await win.waitForFunction(() => document.querySelector('[data-testid=branch-selector]')?.textContent.includes('feature'), null, { timeout: 8000 }).catch(() => {})
  assert((await win.textContent('[data-testid=branch-selector]')).includes('feature') && win.url().includes('-w'), 'worktree in its own window')
  await win.close()

  // Remove the worktree shown (uncommitted changes: confirmed): the window goes back to the
  // main folder and closes its tabs, the branch is kept.
  page.on('dialog', (d) => d.accept())
  await page.click('[data-testid=branch-selector]')
  await page.click('.pick-item:has-text("Remove a worktree")')
  await page.waitForSelector('.pick-item:has-text("feature")')
  await page.click('.pick-item:has-text("feature")')
  await page.waitForFunction(() => document.querySelector('[data-testid=branch-selector]')?.textContent.includes('main'), null, { timeout: 8000 }).catch(() => {})
  assert(!fs.existsSync(wt) && git('branch --list feature') !== '', 'worktree removed, branch kept')
  assert((await page.textContent('[data-testid=branch-selector]')).includes('main') && ctx.pages().length === pages, 'the window is back on the main folder')
  await page.waitForSelector('.tab:has-text("feature.txt")', { state: 'detached', timeout: 5000 })
  assert(await page.isVisible('.tab:has-text("main.txt")'), 'tabs of the worktree closed, the others kept')
})
