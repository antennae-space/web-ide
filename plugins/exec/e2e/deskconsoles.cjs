// Consoles on desks (#197, #198): a console belongs to the desk it was opened on and only that desk
// lists it; it moves to another desk from its tab and keeps running; removing a desk lists its
// consoles in the confirmation and ends them. The root Terminals and tasks of the Explorer (#240)
// lists them all, with the tag of their desk; a double click shows one, an ended one is dimmed.
const { run, openProject, assert, OUT } = require('../../../e2e/common.cjs')

const consoleTabs = (page) => page.$$eval('.console-tabs .tab .tab-title', (l) => l.map((e) => e.textContent).filter((x) => x !== 'New tab'))
const showConsole = async (page) => {
  if (!(await page.isVisible('.console-tabs'))) await page.keyboard.press('Alt+F12')
  await page.waitForSelector('.console-tabs')
}
const newTerminal = async (page, title) => {
  await page.click('[data-testid=console-new-tab-button]')
  await page.click('[data-testid=cmd-launcher] [data-testid=cmd-tile]:has-text("New terminal")')
  await page.waitForSelector('.console-tabs .tab.active .tab-title:text-is("Terminal")')
  await page.dblclick('.console-tabs .tab.active')
  await page.fill('.modal input', title)
  await page.keyboard.press('Enter')
  await page.waitForSelector(`.console-tabs .tab .tab-title:text-is("${title}")`)
}
// The root Terminals and tasks of the Explorer (#240): every console of the project, whatever its desk.
const nodeRow = (title) => `.explorer .tree-row.explorer-node[data-path^="node:terminals/"]:has(.tree-name:text-is("${title}"))`
const showExplorer = async (page) => {
  if (!(await page.isVisible('.explorer'))) await page.click('.rail-left .rail-btn[title^="Explorer"]')
  await page.waitForSelector('.explorer .tree-row[data-path="root:terminals"]')
}
const goDesk = async (page, n) => {
  await page.click(`[data-testid=desk-${n}]`)
  await page.waitForFunction((n) => (n === 1 ? !location.pathname.includes('/desk/') : location.pathname.endsWith('/desk/' + n)), n)
  await showConsole(page)
  await page.waitForTimeout(300)
}

run(async ({ page }) => {
  page.on('dialog', (d) => d.accept())
  await openProject(page)
  await showConsole(page)
  await newTerminal(page, 'One')

  // Desk 2: its Console does not list the console of desk 1; a console opened here stays here.
  await page.click('[data-testid=desk-add]')
  await page.waitForFunction(() => location.pathname.endsWith('/desk/2'))
  await showConsole(page)
  await page.waitForTimeout(300)
  assert((await consoleTabs(page)).length === 0, 'desk 2 lists no console of desk 1: ' + (await consoleTabs(page)))
  await newTerminal(page, 'Two')
  await goDesk(page, 1)
  assert((await consoleTabs(page)).join() === 'One', 'desk 1 lists its console only: ' + (await consoleTabs(page)))
  await showExplorer(page)
  await page.waitForSelector(nodeRow('Two'))
  assert(!(await page.$(nodeRow('One') + ' [data-testid=explorer-desk-tag]')), 'a console of the desk shown has no desk tag')
  assert((await page.textContent(nodeRow('Two') + ' [data-testid=explorer-desk-tag]')) === 'Desk 2', 'the Explorer lists the console of desk 2, with its tag')

  // A reload keeps each console on its desk.
  await goDesk(page, 2)
  await page.reload()
  await page.waitForSelector('.menubar')
  await showConsole(page)
  await page.waitForSelector('.console-tabs .tab .tab-title:text-is("Two")')
  assert((await consoleTabs(page)).join() === 'Two', 'desk 2 after a reload: ' + (await consoleTabs(page)))

  // Move to desk 1 from the tab menu: it leaves desk 2 and shows on desk 1, still running.
  await page.click('.console-tabs .tab:has-text("Two")', { button: 'right' })
  await page.click('.ctx-menu >> text=Move to desk 1')
  await page.waitForFunction(() => ![...document.querySelectorAll('.console-tabs .tab-title')].some((e) => e.textContent === 'Two'))
  await goDesk(page, 1)
  await page.waitForSelector('.console-tabs .tab .tab-title:text-is("Two")')
  assert((await consoleTabs(page)).sort().join() === 'One,Two', 'the console moved to desk 1: ' + (await consoleTabs(page)))
  assert(!(await page.$('.console-tabs .tab.exited:has-text("Two")')), 'the moved console still runs')

  // Removing desk 2 lists its console in the confirmation and ends it.
  await goDesk(page, 2)
  await newTerminal(page, 'Doomed')
  await page.click('[data-testid=desk-2]', { button: 'right' })
  await page.click('.ctx-menu >> text=Remove the desk')
  await page.waitForSelector('.modal .confirm-text')
  const text = await page.textContent('.modal .confirm-text')
  assert(text.includes('Console “Doomed”') && !text.includes('“One”'), 'the confirmation lists the consoles of the desk: ' + text)
  await page.screenshot({ path: OUT + '/deskconsoles-remove.png' })
  await page.click('[data-testid=confirm-ok]')
  await page.waitForFunction(() => !location.pathname.includes('/desk/') && !document.querySelector('[data-testid=desk-2]'))
  // A new desk takes number 2 again: the console ended with the old one, nothing comes back.
  await page.click('[data-testid=desk-add]')
  await page.waitForFunction(() => location.pathname.endsWith('/desk/2'))
  await showConsole(page)
  await page.waitForTimeout(500)
  assert((await consoleTabs(page)).length === 0, 'the consoles of the removed desk ended: ' + (await consoleTabs(page)))

  // A desk with nothing running is removed with the plain question (no list).
  await goDesk(page, 1)
  await page.click('[data-testid=desk-2]', { button: 'right' })
  await page.click('.ctx-menu >> text=Remove the desk')
  await page.waitForFunction(() => !document.querySelector('[data-testid=desk-2]'))
  assert(!(await page.$('.modal .confirm-text')), 'no list when nothing ends with the desk')
  assert((await consoleTabs(page)).sort().join() === 'One,Two', 'desk 1 keeps its consoles: ' + (await consoleTabs(page)))

  // A close that fails keeps the desk visible and reports the item (#380). The closer is the test
  // seam of the suite (window.__execCloseFail, a Set of titles) on its own inert terminals.
  await page.evaluate(() => (window.__execCloseFail = new Set(['Fail'])))
  await page.click('[data-testid=desk-add]')
  await goDesk(page, 2)
  await newTerminal(page, 'Ok')
  await newTerminal(page, 'Fail')
  // A manual close that fails keeps the item in the local list: the desk removal still lists it.
  await page.click('.console-tabs .tab:has-text("Fail") .tab-close')
  await page.waitForSelector('.toast-error:has-text("close refused")')
  assert((await consoleTabs(page)).includes('Fail'), 'the failed manual close keeps the tab listed: ' + (await consoleTabs(page)))
  await page.click('[data-testid=desk-2]', { button: 'right' })
  await page.click('.ctx-menu >> text=Remove the desk')
  await page.waitForSelector('.modal .confirm-text')
  const failedText = await page.textContent('.modal .confirm-text')
  assert(failedText.includes('Console “Ok”') && failedText.includes('Console “Fail”'), 'the confirmation lists both consoles: ' + failedText)
  await page.click('[data-testid=confirm-ok]')
  await page.waitForSelector('.toast-error:has-text("did not close: Fail")')
  assert(await page.$('[data-testid=desk-2]'), 'the failed end keeps the desk in the bar')
  const url1 = await page.evaluate(() => location.pathname)
  assert(url1.endsWith('/desk/2'), 'the URL keeps /desk/2 after the failed end: ' + url1)
  await page.screenshot({ path: OUT + '/deskconsoles-failed.png' })
  // The retry: the already-closed Ok is skipped (no RPC, no failure), Fail closes, the desk goes.
  await page.evaluate(() => (delete window.__execCloseFail))
  await page.click('[data-testid=desk-2]', { button: 'right' })
  await page.click('.ctx-menu >> text=Remove the desk')
  await page.waitForSelector('.modal .confirm-text')
  await page.click('[data-testid=confirm-ok]')
  await page.waitForFunction(() => !document.querySelector('[data-testid=desk-2]'))

  // An already-closed console alone: no report, the desk goes (the toast of the first attempt is
  // gone before this check).
  await page.waitForFunction(() => !document.querySelector('.toast-error'))
  await page.click('[data-testid=desk-add]')
  await goDesk(page, 2)
  await newTerminal(page, 'Gone')
  await page.click('.console-tabs .tab:has-text("Gone") .tab-close')
  await page.waitForFunction(() => ![...document.querySelectorAll('.console-tabs .tab-title')].some((e) => e.textContent === 'Gone'))
  await page.click('[data-testid=desk-2]', { button: 'right' })
  await page.click('.ctx-menu >> text=Remove the desk')
  await page.waitForFunction(() => !document.querySelector('[data-testid=desk-2]'))
  assert(!(await page.$('.toast-error:has-text("did not close")')), 'closing an already-closed console reports nothing')

  // In the Explorer: a double click shows the console, one that ended is dimmed with its code.
  await showExplorer(page)
  await page.click('.console-tabs .tab:has-text("One")')
  await page.dblclick(nodeRow('Two'))
  await page.waitForSelector('.console-tabs .tab.active .tab-title:text-is("Two")')
  assert(true, 'a double click on a node shows its console')
  await page.click('.console-tabs .tab:has-text("One")')
  await page.click('.zone-bottomLeft .xterm')
  await page.keyboard.type('exit 3\n')
  await page.waitForSelector(nodeRow('One') + '.dimmed')
  assert((await page.textContent(nodeRow('One') + ' .tree-tag')) === 'code 3', 'an ended console is dimmed, its exit code at the right')
  await page.click(nodeRow('One'), { button: 'right' })
  await page.click('.ctx-menu >> text=Close')
  await page.waitForSelector(nodeRow('One'), { state: 'detached' })
  assert((await consoleTabs(page)).join() === 'Two', 'Close in the menu of a node closes the console')
})
