// Tests of servers of one's own, search, backups and costs. rig.ts starts the program.
import { readFileSync, statSync } from 'node:fs'
import { expect, test, type Rig } from './rig'

const button = (page: Rig['page'], name: string) => page.getByRole('button', { name, exact: true })
const nav = (page: Rig['page'], name: string) => page.getByRole('navigation', { name: 'Apps' }).getByRole('link', { name })
const box = (page: Rig['page']) => page.getByLabel('Your message')
async function ask({ page }: Rig, text: string) {
  await box(page).fill(text)
  await expect(button(page, 'Send')).toBeEnabled() // the last message may still be on its way
  await box(page).press('Enter')
  await expect(page.getByText(text, { exact: true }).first()).toBeVisible()
  await expect(button(page, 'Regenerate')).toBeVisible()
}

test('a server of your own writes, alone or beside koboldcpp', async ({ rig }) => {
  const { page, shot } = rig
  await page.getByTitle('Connection').click()
  await page.getByRole('tab', { name: 'Writing' }).click()
  await page.getByLabel('Improve and check with').selectOption('Your own server (Ollama, LM Studio)')
  await page.getByLabel('Address of your server').fill('http://192.0.2.1:9/v1')
  await button(page, 'Use your own server').click()
  await expect(page.getByText('This server is not on this computer')).toBeVisible()
  await page.getByLabel('Address of your server').fill(rig.fake + '/own/v1')
  await button(page, 'Use your own server').click()
  await expect(page.getByRole('combobox', { name: 'Text model', exact: true })).toHaveValue('gemma-own:12b')
  await expect(page.getByText('charges')).toHaveCount(0)
  await page.getByLabel('Address of your server').scrollIntoViewIfNeeded()
  await shot('own-server')
  await button(page, 'Close').click()
  await expect(page.getByLabel('Check pictures')).toBeDisabled() // this model is blind

  await nav(page, 'Chat').click()
  await ask(rig, 'Hello there')
  expect((await rig.requests()).cloud!.map((c) => c.path)).toEqual(['own/v1/chat/completions'])
  await page.getByTitle('Connection').click()
  await page.getByRole('tab', { name: 'Writing' }).click()
  await page.getByLabel('Improve and check with').selectOption('The same as drawing')
  await page.getByRole('tab', { name: 'Drawing' }).click()
  await page.getByLabel('Draw with').selectOption('Nothing, only write with my own server')
  await button(page, 'Use your own server').click()
  await expect(page.getByRole('combobox', { name: 'Text model', exact: true })).toHaveValue('gemma-own:12b')
  await button(page, 'Close').click()
  await expect(page.getByTitle('Connection')).toContainText('gemma-own:12b')
  await ask(rig, 'Still there?')
  await nav(page, 'Images').click()
  await expect(page.getByText('Your own server only writes')).toBeVisible()
  await shot('extra/own-alone')
})

test('search finds a message and shows it', async ({ rig }) => {
  const { page, shot } = rig
  await nav(page, 'Chat').click()
  await ask(rig, 'Where is the lighthouse keeper?')
  for (const t of ['One', 'Two', 'Three', 'Four']) await ask(rig, t)
  await page.getByRole('link', { name: 'New chat' }).first().click()
  await expect(page.getByText('What can I help with?')).toBeVisible() // before that, the box is the old chat's
  await ask(rig, 'Something else')
  const field = page.getByLabel('Search in chats')
  await field.fill('nowhere at all')
  await expect(page.getByText('No chat has all of these words')).toBeVisible()
  await field.fill('KEEPER lighthouse')
  const found = page.getByRole('navigation', { name: 'Found' }).getByRole('link')
  await expect(found).toHaveCount(3) // the title, the question and the answer
  await expect(found.last().locator('mark')).toHaveCount(2)
  await found.last().click()
  await expect(page.getByRole('article', { name: 'You' }).first()).toBeInViewport()
  await expect(page.getByRole('article', { name: 'You' }).last()).not.toBeInViewport()
  await shot('search')
  await field.fill('')
  await expect(page.getByRole('navigation', { name: 'Chats' }).getByRole('link')).toHaveCount(2)
})

test('a backup brings back what was lost, and changes nothing else', async ({ rig }) => {
  const { page, shot } = rig
  await nav(page, 'Chat').click()
  await ask(rig, 'Keep this')
  await page.getByTitle('Connection').click()
  await page.getByRole('tab', { name: 'General' }).click()
  const saved = page.waitForEvent('download')
  await page.getByRole('link', { name: 'Save a backup' }).click()
  const file = await saved
  expect(file.suggestedFilename()).toMatch(/^genwell-backup-\d{4}-\d\d-\d\d\.zip$/)
  const path = await file.path()
  expect(statSync(path).size).toBeGreaterThan(300)
  const restore = () => page.getByLabel('Backup file').setInputFiles({ name: 'b.zip', mimeType: 'application/zip', buffer: readFileSync(path) })
  await restore()
  await expect(page.getByText('Nothing new was in it. 1 were here already')).toBeVisible()
  await button(page, 'Close').click()
  await button(page, 'Chat settings').click()
  page.on('dialog', (d) => d.accept())
  await button(page, 'Delete chat').click()
  await expect(page.getByRole('navigation', { name: 'Chats' }).getByRole('link')).toHaveCount(0)
  await page.getByTitle('Connection').click()
  await page.getByRole('tab', { name: 'General' }).click()
  await restore()
  await expect(page.getByText('Added 1 chat.')).toBeVisible()
  await shot('extra/restored')
  await page.getByLabel('Backup file').setInputFiles({ name: 'b.zip', mimeType: 'application/zip', buffer: Buffer.from('no') })
  await expect(page.getByRole('alert')).toContainText('not a backup made by Genwell')
  await button(page, 'Close').click()
  await page.getByRole('navigation', { name: 'Chats' }).getByRole('link').click()
  await expect(page.getByText('Keep this', { exact: true }).last()).toBeVisible()
})

test('costs are counted, and a limit holds pictures back', async ({ rig }) => {
  const { page, shot } = rig
  await rig.cloud({ Cost: 0.3 })
  await page.getByTitle('Connection').click()
  await page.getByLabel('Draw with').selectOption('OpenRouter')
  await page.getByLabel('OpenRouter API key').fill('test-key')
  await button(page, 'Use OpenRouter').click()
  await button(page, 'Agree and use OpenRouter').click()
  await expect(page.getByLabel('Image model')).toBeVisible()
  await page.getByRole('tab', { name: 'General' }).click()
  await page.getByLabel('Daily limit in dollars').fill('0,5')
  await page.getByLabel('Daily limit in dollars').press('Enter')
  await expect(page.getByLabel('Daily limit in dollars')).toHaveValue('0.5')
  await button(page, 'Close').click()
  await page.getByLabel('Your idea').fill('A harbour')
  await button(page, 'Generate 4 pictures').or(button(page, 'Generate')).first().click()
  for (let i = 0; i < 2; i++) {
    await expect(button(page, 'Generate')).toBeEnabled()
    await button(page, 'Generate').click()
  }
  await expect(page.getByText("Today's limit of $0.50 is reached")).toBeVisible({ timeout: 15_000 })
  await shot('extra/limit')
  expect((await rig.requests()).cloud!.length).toBe(2)
  await button(page, 'Change the limit').click()
  await expect(page.getByText('Today $0.60 for 2 requests')).toBeVisible()
  await page.getByLabel('Daily limit in dollars').scrollIntoViewIfNeeded()
  await shot('costs')
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.setViewportSize({ width: 400, height: 800 })
  await page.getByLabel('Daily limit in dollars').scrollIntoViewIfNeeded()
  await shot('extra/narrow-costs')
  expect(await page.locator('.dialog').evaluate((d) => d.scrollWidth - d.clientWidth)).toBe(0)
  await page.getByLabel('Daily limit in dollars').fill('')
  await page.getByLabel('Daily limit in dollars').press('Enter')
  await expect.poll(async () => (await rig.requests()).cloud!.length).toBe(3)
})

test('words typed while a message is on its way stay in the box', async ({ rig }) => {
  const { page } = rig
  // Holds back the program's answer until more was typed.
  const during = async (path: string, text: string) => {
    let go = () => {}
    const typed = new Promise<void>((ok) => { go = ok })
    await page.route('**/api/chats/*/' + path, async (r) => { const answer = await r.fetch(); await typed; await r.fulfill({ response: answer }) }, { times: 1 })
    const sent = page.waitForRequest('**/api/chats/*/' + path)
    await box(page).fill(text)
    await box(page).press('Enter')
    await sent
    await box(page).press('Control+End')
    await box(page).pressSequentially(' And more')
    go()
    await expect(box(page)).toHaveValue('And more')
    await expect(page.getByText(text, { exact: true }).first()).toBeVisible()
    await expect(button(page, 'Send')).toBeEnabled()
  }
  await nav(page, 'Chat').click()
  await during('ask', 'A first question') // which also opens the new chat
  await during('ask', 'A second one')
  await nav(page, 'Characters').click()
  await button(page, 'New character').click()
  await page.getByLabel('Name', { exact: true }).fill('Ann')
  await button(page, 'Chat with Ann').click()
  await during('say', 'Good morning')
})
