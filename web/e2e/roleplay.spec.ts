// Tests of what Roleplay can do besides talking. rig.ts starts the program.
import { readFileSync } from 'node:fs'
import { expect, test, type Rig } from './rig'

const button = (page: Rig['page'], name: string) => page.getByRole('button', { name, exact: true })
const nav = (page: Rig['page'], name: string) => page.getByRole('navigation', { name: 'Apps' }).getByRole('link', { name })
const box = (page: Rig['page']) => page.getByLabel('Your message')

async function ann({ page }: Rig, more?: () => Promise<void>) {
  await nav(page, 'Characters').click()
  await button(page, 'New character').click()
  await page.getByLabel('Name', { exact: true }).fill('Mira')
  await page.getByLabel('First message', { exact: true }).fill("You're late, {{user}}.")
  await more?.()
}
async function say({ page }: Rig, text: string) {
  const all = page.getByRole('log').getByRole('article')
  await expect(all.first()).toBeVisible() // the greeting, once the chat is loaded
  const before = await all.count()
  await box(page).fill(text)
  await box(page).press('Enter')
  await expect(all).toHaveCount(before + 2)
  await expect(all.last().getByRole('button', { name: 'Regenerate' })).toBeVisible()
}
const sent = async (rig: Rig) => JSON.stringify((await rig.requests()).chats.filter((c) => c.stream).at(-1).messages)

test('a lorebook is written, used, shown and exported', async ({ rig }) => {
  const { page, shot } = rig
  await ann(rig, async () => {
    await button(page, 'Add an entry').click()
    await page.getByLabel('Title').fill('The lighthouse')
    await page.getByLabel('Keywords').fill('lighthouse\n/old (?=tower)/')
    await page.getByLabel('What is true').fill('The lighthouse has been dark since the wreck.')
    await expect(page.getByText('Genwell cannot use this pattern')).toBeVisible()
    await shot('lorebook')
  })
  await button(page, 'Chat with Mira').click()
  await say(rig, 'Look at the storm.')
  expect(await sent(rig)).not.toContain('wreck')
  await expect(page.getByText('Lore used')).toHaveCount(0)
  await say(rig, 'Is that a Lighthouse?')
  expect(await sent(rig)).toContain('dark since the wreck')
  await expect(page.getByText('Lore used: The lighthouse')).toBeVisible()
  await shot('extra/lore-used')
  await nav(page, 'Characters').click()
  await page.getByRole('link', { name: /Mira/ }).click()
  await expect(page.getByRole('heading', { name: 'Lorebook (1)' })).toBeVisible()
  const saved = page.waitForEvent('download')
  await button(page, 'Export as JSON').click()
  const card = JSON.parse(readFileSync(await (await saved).path(), 'utf8'))
  expect(card.data.character_book.entries[0]).toMatchObject({ keys: ['lighthouse', '/old (?=tower)/'], name: 'The lighthouse' })
})

test('branch a chat, and be someone else', async ({ rig }) => {
  const { page, shot } = rig
  await ann(rig)
  await nav(page, 'Roleplay').click()
  await button(page, 'About you').click()
  await page.getByLabel('Your name').fill('Sam')
  await button(page, 'Add another').click()
  await page.getByLabel('Your name').fill('Captain Vane')
  await page.getByLabel('Who you are').last().fill('Wanted in three ports')
  await shot('extra/personas')
  await button(page, 'Save').click()
  await button(page, 'New chat').first().click()
  await page.getByRole('dialog').getByLabel('Mira').check()
  await page.getByLabel('You are').selectOption('Captain Vane')
  await button(page, 'Start').click()
  await expect(page.getByText("You're late, Captain Vane.")).toBeVisible()
  await say(rig, 'One')
  expect(await sent(rig)).toContain('Wanted in three ports')
  await say(rig, 'Two')
  const chats = page.getByRole('navigation', { name: 'Chats' }).getByRole('link')
  await expect(chats).toHaveCount(1)
  await page.getByRole('article', { name: 'Mira' }).nth(1).getByRole('button', { name: 'Branch' }).click()
  await expect(chats).toHaveCount(2)
  await expect(page.getByRole('heading', { name: 'Mira (branch)' })).toBeVisible()
  await expect(page.getByRole('article', { name: 'Captain Vane' })).toHaveCount(1)
  await say(rig, 'Three')
  await page.reload()
  await expect(page.getByRole('article', { name: 'Captain Vane' })).toHaveCount(2)
  await chats.nth(1).click()
  await expect(page.getByText('Two', { exact: true })).toBeVisible()
  await expect(page.getByText('Three', { exact: true })).toHaveCount(0)
})

test('how replies are written', async ({ rig }) => {
  const { page, shot } = rig
  await ann(rig)
  await button(page, 'Chat with Mira').click()
  await say(rig, 'Hello')
  await button(page, 'Chat settings').click()
  await page.getByLabel('How to go on').fill('Someone is listening at the door')
  await button(page, 'Short').click()
  await button(page, 'Creative').click()
  await shot('chat-settings')
  await page.setViewportSize({ width: 400, height: 800 })
  await page.emulateMedia({ colorScheme: 'dark' })
  await shot('extra/narrow-chat-settings')
  expect(await page.locator('.dialog').evaluate((d) => d.scrollWidth - d.clientWidth)).toBe(0)
  await button(page, 'Close').click()
  await say(rig, 'And now?')
  const body = (await rig.requests()).chats.filter((c) => c.stream).at(-1)
  expect(body).toMatchObject({ max_tokens: 250, temperature: 1.1 })
  expect(body.messages.at(-1).content).toContain('listening at the door')
  await expect(page.getByText('listening at the door')).toHaveCount(0) // unless Mira says so
})

test.describe('slow pictures', () => {
  test.use({ step: '400ms' }) // so that a picture takes far longer than a reply
  test('an online reply does not wait for a picture', async ({ rig }) => {
    const { page } = rig
    await page.getByTitle('Connection').click()
    await page.getByRole('tab', { name: 'Writing' }).click()
    await page.getByLabel('Improve and check with').selectOption('Qwen')
    await page.getByLabel('Qwen API key').fill('test-key')
    await button(page, 'Use Qwen').click()
    await button(page, 'Agree and use Qwen').click()
    await expect(page.getByRole('combobox', { name: /^Text model/ })).toHaveValue('qwen3.8-flash')
    await button(page, 'Close').click()
    await page.getByLabel('Your idea').fill('A harbour')
    await button(page, 'Generate').click()
    await expect(page.locator('.progress').first()).toBeVisible()
    await nav(page, 'Chat').click()
    await box(page).fill('What is a tide?')
    await box(page).press('Enter')
    await expect(page.getByRole('article', { name: 'Answer' })).toContainText('As you wish', { timeout: 5000 })
    await expect(button(page, 'Regenerate')).toBeVisible()
    await expect(page.getByText('Waiting for the current picture')).toHaveCount(0)
    await nav(page, 'Images').click()
    await expect(page.locator('.progress').first()).toBeVisible() // still drawing
  })
})
