// Tests of the home screen, Characters, Roleplay and Comics.
import type { Page } from '@playwright/test'
import { copyFileSync, readFileSync, readdirSync } from 'node:fs'
import { join } from 'node:path'
import { expect, test, type Rig } from './rig'

// A microphone that beeps, and nobody has to allow it.
test.use({ launchOptions: { executablePath: process.env.CHROMIUM || undefined, args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream'] } })

const button = (p: Page, name: string | RegExp) => p.getByRole('button', { name, exact: typeof name === 'string' })
const nav = (p: Page, name: string) => p.getByRole('navigation', { name: 'Apps' }).getByRole('link', { name })
const thumbs = (p: Page) => p.getByRole('group', { name: 'Avatars' }).locator('img')

async function build(rig: Rig, name?: string) {
  const { page } = rig
  await nav(page, 'Characters').click()
  await button(page, 'New character').click()
  if (name) await page.getByLabel('Name', { exact: true }).fill(name)
  await page.getByLabel('Describe them in a sentence').fill('A smuggler with a strict code')
  await button(page, 'Fill in the rest').click()
  await expect(page.getByLabel('Looks', { exact: true })).toHaveValue(/red coat/)
}

test.describe('home', () => {
  test.use({ app: '' })
  test('leads to every app, and the last one opens next time', async ({ rig }) => {
    const { page, shot } = rig
    await expect(page.getByRole('heading', { name: 'What would you like to make?' })).toBeVisible()
    await shot('home')
    for (const [app, sign] of [['Images', 'Your pictures appear here'], ['Chat', 'What can I help with?'], ['Characters', 'Nobody here yet'], ['Roleplay', 'Who would you like to talk to?'], ['Comics', 'No comics yet']]) {
      await button(page, 'Genwell home').click()
      await page.getByRole('main').getByRole('link', { name: new RegExp('^' + app) }).click()
      await expect(page.getByText(sign)).toBeVisible()
    }
    await expect.poll(() => JSON.parse(readFileSync(join(rig.data, 'settings.json'), 'utf8')).app).toBe('comics')
    await page.goto(page.url().split('#')[0])
    await expect(page.getByText('No comics yet')).toBeVisible()
  })
})

test('the form in Images survives a visit to another app', async ({ rig }) => {
  const { page } = rig
  await page.getByLabel('Your idea').fill('A red fox')
  await page.getByRole('tab', { name: 'Sequence' }).click()
  await button(page, 'Plan 4 pictures').click()
  await page.getByLabel('Prompt 2').fill('He raises a patched sail')
  await nav(page, 'Comics').click()
  await nav(page, 'Images').click()
  await expect(page.getByLabel('Your idea')).toHaveValue('A red fox')
  await expect(page.getByLabel('Prompt 2')).toHaveValue('He raises a patched sail')
})

test('build a character, draw them, keep everything', async ({ rig }) => {
  const { page, shot } = rig
  await build(rig, 'Captain Eve')
  await expect(page.getByLabel('Name', { exact: true })).toHaveValue('Captain Eve') // only empty fields are filled
  await page.getByLabel('Personality', { exact: true }).fill('Mine')
  await button(page, 'Rewrite personality').click()
  await expect(page.getByLabel('Personality', { exact: true })).toHaveValue(/Dry, quick/)
  await button(page, 'Undo').click()
  await expect(page.getByLabel('Personality', { exact: true })).toHaveValue('Mine')
  await button(page, 'Anime').click()
  await button(page, 'Draw 4 portraits').click()
  await expect(thumbs(page)).toHaveCount(4, { timeout: 20_000 })
  expect((await rig.requests()).images[0].prompt).toMatch(/Anime[^]*red coat/)
  await button(page, 'Use picture 3').click()
  await expect(button(page, 'Use picture 3')).toHaveAttribute('aria-pressed', 'true')
  await page.reload()
  await expect(page.getByLabel('Personality', { exact: true })).toHaveValue('Mine')
  await expect(button(page, 'Use picture 3')).toHaveAttribute('aria-pressed', 'true')
  await button(page, 'Open the avatar').click()
  await expect(button(page, 'In use')).toBeDisabled()
  await button(page, 'Close').click()
  await page.getByRole('link', { name: 'All characters' }).click()
  await expect(page.getByRole('link', { name: /Captain Eve/ })).toBeVisible()
  await shot('extra/shelf')
  await nav(page, 'Images').click() // avatars stay out of the gallery
  await expect(page.locator('.tile')).toHaveCount(0)
  await button(page, 'From all apps').click()
  await expect(page.locator('.tile')).toHaveCount(4)
})

test('delete portraits', async ({ rig }) => {
  const { page, shot } = rig
  await build(rig)
  await button(page, 'Draw 4 portraits').click()
  await expect(thumbs(page)).toHaveCount(4, { timeout: 20_000 })
  await button(page, 'Use picture 2').click()
  await shot('extra/portraits')
  page.once('dialog', (d) => d.dismiss())
  await button(page, 'Delete picture 2').click()
  await expect(thumbs(page)).toHaveCount(4)
  page.on('dialog', (d) => d.accept())
  await button(page, 'Delete picture 2').click()
  await expect(thumbs(page)).toHaveCount(3)
  await expect(button(page, 'Use picture 2')).toHaveCount(0)
  await expect(page.getByRole('group', { name: 'Avatars' }).locator('[aria-pressed=true]')).toHaveCount(1) // another one takes its place
  for (const n of [1, 3, 4]) await button(page, `Delete picture ${n}`).click()
  await expect(page.getByText('Their portrait appears here.')).toBeVisible()
  await page.reload()
  await expect(page.getByText('Their portrait appears here.')).toBeVisible()
})

test('roleplay: dictate, read aloud, download', async ({ rig }) => {
  const { page, shot } = rig
  await build(rig)
  const choice = page.getByRole('combobox', { name: /^Voice/ })
  const voice = (await choice.locator('option').nth(1).textContent())!
  await choice.selectOption(voice)
  await button(page, 'Chat with Mira').click()
  await expect(page.getByText("You're late, You.")).toBeVisible()
  await button(page, 'Dictate').click()
  await expect(page.getByText(/Recording 0:01/)).toBeVisible()
  await shot('extra/roleplay-recording')
  await button(page, 'Write it down').click()
  await expect(page.getByLabel('Your message')).toHaveValue('When is high tide today?')
  await button(page, 'Read aloud').click()
  await expect(page.locator('audio')).toHaveCount(1)
  const tts = async () => (await rig.requests()).extras.filter((e) => e.path.endsWith('/tts'))
  expect((await tts())[0].voice).toBe(voice)

  // Off until it is switched on, then every new reply is read.
  await button(page, 'Send').click()
  const reply = (n: number) => expect(page.getByText(`Answer ${n}.`)).toBeVisible()
  await reply(1)
  await expect(button(page, 'Regenerate')).toBeVisible() // it is finished
  expect(await tts()).toHaveLength(1)
  await button(page, 'Chat settings').click()
  await page.getByLabel('Read replies aloud').check()
  await shot('extra/roleplay-voice')
  await button(page, 'Close').click()
  await button(page, 'Regenerate').click()
  await reply(2)
  await expect.poll(async () => (await tts()).length).toBe(2)
  await page.getByLabel('Your message').fill('And then?')
  await button(page, 'Send').click()
  await reply(3)
  await expect.poll(async () => (await tts()).length).toBe(3)
  await expect(page.locator('audio')).toHaveCount(3)
  await shot('extra/roleplay-aloud')

  const saved = page.waitForEvent('download')
  await page.getByRole('link', { name: 'Download chat' }).click()
  const file = await saved
  expect(file.suggestedFilename()).toMatch(/\.md$/)
  const text = readFileSync(await file.path(), 'utf8')
  for (const x of ['Mira', "You're late", 'When is high tide today?', 'And then?']) expect(text).toContain(x)

  // The microphone and the voice go away with the models.
  await rig.options({ NoVoice: true })
  await expect(button(page, 'Dictate')).toHaveCount(0, { timeout: 15_000 })
})

test('a character gets a voice that suits them', async ({ rig }) => {
  const { page, shot } = rig
  await build(rig)
  const choice = page.getByRole('combobox', { name: /^Voice/ })
  await expect(choice.locator('option').first()).toHaveText('Match automatically')
  const last = (await choice.locator('option').last().textContent())!
  await button(page, 'Chat with Mira').click()
  const tts = async () => (await rig.requests()).extras.filter((e) => e.path.endsWith('/tts'))
  await button(page, 'Read aloud').click()
  await expect.poll(async () => (await tts()).length).toBe(1)
  expect((await tts())[0].voice).toBe(last) // the stand-in always chooses the last one
  await nav(page, 'Characters').click()
  await page.getByRole('link', { name: /Mira/ }).click()
  await expect(choice.locator('option').first()).toHaveText(`Match automatically (${last})`)
  await choice.scrollIntoViewIfNeeded()
  await shot('extra/voice-matched')
})

test('an online service speaks and listens', async ({ rig }) => {
  const { page, shot } = rig
  await rig.options({ NoVoice: true })
  await build(rig)
  await button(page, 'Chat with Mira').click()
  await expect(page.getByLabel('Your message')).toBeVisible()
  await expect(button(page, 'Dictate')).toHaveCount(0, { timeout: 15_000 })
  await page.getByTitle('Connection').click()
  await page.getByLabel('Speech with').selectOption('NanoGPT')
  await page.getByLabel('NanoGPT API key').fill('test-key')
  await button(page, 'Use NanoGPT').click()
  await expect(page.getByText('costs money')).toBeVisible()
  await shot('extra/speech-consent')
  await button(page, 'Agree and use NanoGPT').click()
  await expect(page.getByLabel('Voice model')).toHaveValue('Kokoro-82m')
  await expect(page.getByLabel('Dictation model')).toHaveValue('Whisper-Large-V3')
  await shot('extra/speech-on')
  await button(page, 'Close').click()
  await button(page, 'Dictate').click()
  await expect(page.getByText(/Recording 0:01/)).toBeVisible()
  await button(page, 'Write it down').click()
  await expect(page.getByLabel('Your message')).toHaveValue('The lamp is lit.')
  await button(page, 'Read aloud').click()
  const player = page.locator('audio')
  await expect.poll(() => player.evaluate((a) => (a as HTMLAudioElement).duration)).toBeGreaterThan(0)
  const saved = page.waitForEvent('download')
  await page.getByRole('link', { name: 'Download sound' }).click()
  expect((await saved).suggestedFilename()).toBe('answer.mp3')
  await page.getByTitle('Connection').click()
  await page.getByLabel('Dictation model').selectOption('No dictation')
  await button(page, 'Close').click()
  await expect(button(page, 'Dictate')).toHaveCount(0)
})

test('an untouched character does not stay behind', async ({ rig }) => {
  const { page } = rig
  await nav(page, 'Characters').click()
  await button(page, 'New character').click()
  await expect(page.getByLabel('Describe them in a sentence')).toBeVisible()
  await page.getByRole('link', { name: 'All characters' }).click()
  await expect(page.getByText('Nobody here yet')).toBeVisible()
})

test('character cards go out and come back', async ({ rig }) => {
  const { page } = rig
  await build(rig)
  await button(page, 'Draw 4 portraits').click()
  await expect(thumbs(page)).toHaveCount(4, { timeout: 20_000 })
  const saved = page.waitForEvent('download')
  await button(page, 'Export card').click()
  const file = await saved
  expect(file.suggestedFilename()).toBe('mira.png')
  const path = await file.path()
  page.on('dialog', (d) => d.accept())
  await button(page, 'Delete').click()
  await expect(page.getByText('Nobody here yet')).toBeVisible()
  await page.getByLabel('Character cards').setInputFiles({ name: 'mira.png', mimeType: 'image/png', buffer: readFileSync(path) })
  await expect(page.getByLabel('Name', { exact: true })).toHaveValue('Mira')
  await expect(page.getByLabel('Looks', { exact: true })).toHaveValue(/red coat/)
  await expect(thumbs(page)).toHaveCount(1)
  await page.getByRole('link', { name: 'All characters' }).click()
  await page.getByLabel('Character cards').setInputFiles({ name: 'x.json', mimeType: 'application/json', buffer: Buffer.from('{"a":1}') })
  await expect(page.getByRole('alert')).toContainText('no character in this file')
})

test('roleplay: answer, rewrite, edit, delete', async ({ rig }) => {
  const { page, shot } = rig
  await build(rig)
  await button(page, 'Comic book').click()
  await button(page, 'Draw 4 portraits').click()
  await expect(thumbs(page)).toHaveCount(4, { timeout: 20_000 })
  await button(page, 'Use picture 2').click()
  await expect(button(page, 'Use picture 2')).toHaveAttribute('aria-pressed', 'true')
  await shot('characters')
  await button(page, 'Chat with Mira').click()
  await expect(page.getByText("You're late, You.")).toBeVisible()
  await button(page, 'About you').click()
  await page.getByLabel('Your name').fill('Ann')
  await button(page, 'Save').click()
  await expect(page.getByRole('dialog')).toHaveCount(0) // it closes once saved, and until then keys go to it
  const box = page.getByLabel('Your message')
  await box.fill('Can we leave tonight?')
  await box.press('Enter')
  const answer = page.getByRole('article', { name: 'Mira' }).last()
  await expect(answer).toContainText('Answer 1.')
  await expect(answer.locator('em')).toHaveText('leans closer')
  await button(page, 'Regenerate').click()
  await expect(answer).toContainText('Answer 2.')
  await expect(answer).toContainText('2 of 2')
  await button(page, 'Previous version').click()
  await expect(answer).toContainText('Answer 1.')
  await answer.getByRole('button', { name: 'Edit' }).click()
  await page.getByLabel('Edit message').fill('*nods* Tonight.')
  await button(page, 'Save').click()
  await expect(answer).toContainText('nods Tonight.')
  await rig.options({ Say: '*glances at the shutters* It is why nobody will follow us. Bring a coat, and nothing you would miss.' })
  await box.fill('What about the storm?')
  await button(page, 'Send').click()
  await expect(page.getByText('nobody will follow us')).toBeVisible()
  const sent = (await rig.requests()).chats.filter((c) => c.stream).at(-1)
  expect(JSON.stringify(sent.messages)).toContain('*nods* Tonight.')
  expect(sent.messages[0].content).toContain('for Ann')
  await button(page, 'Draw this scene').click()
  await expect(page.getByRole('img', { name: 'The scene' })).toBeVisible({ timeout: 20_000 })
  await page.getByRole('button', { name: 'Regenerate' }).waitFor() // still there after a picture
  await shot('roleplay')
  await page.reload()
  await expect(page.getByText('What about the storm?').first()).toBeVisible()
  page.on('dialog', (d) => d.accept())
  await button(page, 'Remove picture').click()
  await expect(page.getByRole('img', { name: 'The scene' })).toHaveCount(0)
  await page.getByRole('article', { name: 'Ann' }).last().getByRole('button', { name: 'Delete' }).click()
  await expect(page.getByRole('article', { name: 'Ann' })).toHaveCount(1)
  await button(page, 'Chat settings').click()
  await page.getByLabel('Situation').fill('A cellar under the harbour')
  await page.getByLabel('What they remember').fill('Ann owes Mira money.')
  await button(page, 'Save memory').click()
  await expect(button(page, 'Save memory')).toHaveCount(0)
  await shot('extra/roleplay-settings')
  await button(page, 'Close').click()
  await expect(page.getByText('A cellar under the harbour')).toBeVisible()
})

test.describe('slow answers', () => {
  test.use({ step: '60ms' })
  test('stop one, and it keeps what was written', async ({ rig }) => {
    const { page, shot } = rig
    await build(rig)
    await button(page, 'Chat with Mira').click()
    await page.getByLabel('Your message').fill('Tell me all of it')
    await button(page, 'Send').click()
    const answer = page.getByRole('article', { name: 'Mira' }).last()
    await expect(answer).toContainText('Answer 1. You')
    await shot('extra/streaming')
    await button(page, 'Stop').click()
    await expect(button(page, 'Regenerate')).toBeVisible()
    await expect(answer).toContainText('Answer 1. You')
    await expect(answer).not.toContainText('every word of it')
  })
})

test('a group takes turns, or waits to be asked', async ({ rig }) => {
  const { page, shot } = rig
  await build(rig)
  await build(rig, 'Tom')
  await nav(page, 'Roleplay').click()
  await button(page, 'New chat').first().click()
  await expect(page.getByText('Choose somebody to read about them.')).toBeVisible()
  await page.getByLabel('Mira').check()
  const bio = page.getByRole('region', { name: 'About Mira' })
  await expect(bio).toContainText('a smuggler with a strict code')
  await expect(bio).toContainText("You're late, You. Sit down.") // the placeholder is filled in
  await shot('extra/bio')
  await page.getByLabel('Tom').check()
  await expect(page.getByRole('region', { name: 'About Tom' })).toBeVisible()
  await expect(bio).toHaveCount(0)
  await button(page, 'Start with 2 characters').click()
  await page.getByLabel('Your message').fill('Hello, both of you')
  await button(page, 'Send').click()
  await expect(page.getByText('Answer 1.')).toBeVisible()
  await expect(page.getByText('Answer 2.')).toBeVisible()
  await expect(page.getByRole('article', { name: 'Tom' })).toHaveCount(1)
  await button(page, 'Chat settings').click()
  await page.getByLabel('Take turns').uncheck()
  await button(page, 'Close').click()
  await page.getByLabel('Your message').fill('Tom, and you?')
  await button(page, 'Send').click()
  await expect(page.getByRole('log').getByText('Tom, and you?')).toBeVisible()
  await button(page, 'Tom').click()
  await expect(page.getByText('Answer 3.')).toBeVisible()
  await expect(page.getByRole('article', { name: 'Tom' })).toHaveCount(2)
  await shot('extra/group')
})

test('a comic, from an idea to a file', async ({ rig }) => {
  test.setTimeout(90_000)
  const { page, shot, data } = rig
  await rig.options({ CleanChecks: true })
  await build(rig)
  await nav(page, 'Comics').click()
  await button(page, 'New comic').click()
  await page.getByLabel('What is it about?').fill('Two old friends race a storm')
  await page.getByLabel('Add a character').selectOption({ label: 'Mira' })
  await page.getByLabel('Pages', { exact: true }).fill('2')
  await button(page, 'Write the script').click()
  await expect(page.getByRole('heading', { name: 'Page 3' })).toBeVisible() // with the cover
  await expect(page.getByLabel('Title', { exact: true })).toHaveValue('The Quiet Harbour')
  await expect(page.locator('.member')).toHaveCount(2) // Tom was invented
  await page.getByLabel('Scene, page 2 panel 1').fill('Mira unties a small boat')
  await shot('script')
  await page.getByRole('tab', { name: 'Pages' }).click()
  await button(page, 'Page 2').click()
  await button(page, 'Draw everything (10)').click()
  await expect(button(page, 'Draw everything')).toBeDisabled()
  await expect.poll(async () => (await rig.requests()).images.length, { timeout: 40_000 }).toBe(10)
  await expect(page.locator('.cell .progress')).toHaveCount(0)
  const drawn = (await rig.requests()).images
  expect(drawn.some((i) => /Mira unties a small boat/.test(i.prompt) && /red coat/.test(i.prompt))).toBe(true)
  await button(page, 'Panel 2').click()
  await expect(page.getByRole('heading', { name: 'Panel 2' })).toBeVisible()

  // Lettering follows the pointer and the keys.
  const grip = page.getByRole('button', { name: /^Move “The tide/ })
  const from = (await grip.boundingBox())!
  await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2)
  await page.mouse.down()
  await page.mouse.move(from.x + from.width / 2 - 20, from.y + from.height / 2 + 40, { steps: 4 })
  await page.mouse.up()
  const to = (await grip.boundingBox())!
  expect(Math.round(to.y - from.y)).toBeGreaterThan(30)
  await grip.press('ArrowDown')
  await expect.poll(async () => (await grip.boundingBox())!.y).toBeGreaterThan(to.y + 1)
  await page.getByLabel('Text').fill('Hold on tight!')
  await expect(page.getByRole('button', { name: 'Move “Hold on tight!”' })).toBeVisible()
  await shot('comics')

  // Each panel is a picture like any other, with versions.
  await button(page, 'Draw again').click()
  await expect.poll(async () => (await rig.requests()).images.length).toBe(11)
  await button(page, 'Open the picture').click()
  await expect(button(page, 'Version 2')).toBeVisible()
  const shown = () => page.locator('canvas[data-pictures]').getAttribute('data-pictures')
  const newer = await shown()
  await button(page, 'Original').click()
  await button(page, 'Use this version').click()
  await expect(button(page, 'In use')).toBeVisible()
  expect(await shown()).not.toBe(newer)
  await button(page, 'Close').click()

  // A smaller layout hides panels without losing them.
  await button(page, 'Layout 2a, 2 panels').click()
  await expect(page.getByText('2 more on this page')).toBeVisible()
  await button(page, 'Layout 4b, 4 panels').click()
  await expect(page.getByText('more on this page')).toHaveCount(0)
  await expect(button(page, 'Draw everything')).toBeDisabled()

  await page.reload()
  await button(page, 'Page 2').click()
  await expect(page.getByRole('button', { name: 'Move “Hold on tight!”' })).toBeVisible()
  await button(page, 'Export').click()
  for (const [name, ext] of [['PDF', '.pdf'], ['CBZ', '.cbz'], ['PNG pages', '']]) {
    await page.getByRole('radio', { name }).check()
    await page.getByRole('dialog').getByRole('button', { name: 'Export' }).click()
    await expect(page.getByText(/^Saved as/)).toBeVisible({ timeout: 20_000 })
    await expect.poll(() => readdirSync(join(data, 'exports')).some((f) => (ext ? f.endsWith(ext) : !f.includes('.')))).toBe(true)
  }
  const files = readdirSync(join(data, 'exports'))
  const folder = files.find((f) => !f.includes('.'))!
  expect(readdirSync(join(data, 'exports', folder))).toEqual(['page-01.png', 'page-02.png', 'page-03.png'])
  expect(readFileSync(join(data, 'exports', files.find((f) => f.endsWith('.pdf'))!)).subarray(0, 5).toString()).toBe('%PDF-')
  if (process.env.SHOTS) for (const n of [1, 2]) await page.context().newPage().then(async (p) => {
    await p.setViewportSize({ width: 660, height: 1024 })
    await p.setContent(`<style>*{margin:0}</style><img width=660 src="data:image/png;base64,${readFileSync(join(data, 'exports', folder, `page-0${n}.png`)).toString('base64')}">`)
    await p.screenshot({ path: join(process.env.SHOTS!, `extra/export-${n}.png`) })
    await p.close()
  })
})

test('a magazine looks like one, on the screen and in the file', async ({ rig }) => {
  test.setTimeout(90_000)
  const { page, shot, data } = rig
  await rig.options({ CleanChecks: true })
  await nav(page, 'Comics').click()
  await button(page, 'New comic').click()
  await page.getByLabel('What is it about?').fill('Two old friends race a storm')
  await button(page, 'Magazine').click()
  await page.getByLabel('Pages', { exact: true }).fill('1')
  await button(page, 'Write the script').click()
  await expect(page.getByRole('heading', { name: 'Page 2' })).toBeVisible()
  await page.getByRole('tab', { name: 'Pages' }).click()
  await expect(page.getByLabel('Page look')).toHaveValue('magazine')
  await button(page, /^Draw everything/).click()
  await expect(button(page, 'Draw everything')).toBeDisabled()
  await expect.poll(async () => (await rig.requests()).images.length, { timeout: 40_000 }).toBe(5)
  const drawn = (await rig.requests()).images
  for (const i of drawn) expect(i.prompt).toContain('editorial photo')
  expect(drawn.some((i) => /comic/i.test(i.prompt))).toBe(false)
  await shot('extra/magazine-cover')
  await button(page, 'Page 2').click()
  await expect(page.locator('.cell .progress')).toHaveCount(0)
  await shot('extra/magazine-page')
  const save = async () => {
    await button(page, 'Export').click()
    await page.getByRole('radio', { name: 'PNG pages' }).check()
    await page.getByRole('dialog').getByRole('button', { name: 'Export' }).click()
    await expect(page.getByText(/^Saved as/)).toBeVisible({ timeout: 20_000 })
    await page.keyboard.press('Escape')
    await expect(page.getByRole('dialog')).toHaveCount(0)
    return readdirSync(join(data, 'exports')).map((f) => join(data, 'exports', f))
  }
  const magazine = (await save())[0]
  if (process.env.SHOTS) for (const n of [1, 2]) copyFileSync(join(magazine, `page-0${n}.png`), join(process.env.SHOTS, `extra/magazine-export-${n}.png`))
  // The look can be changed by itself, and changes the file too.
  await page.getByLabel('Page look').selectOption('comic')
  await page.reload()
  await expect(page.getByLabel('Page look')).toHaveValue('comic')
  const comic = (await save()).find((f) => f !== magazine)!
  expect(readFileSync(join(comic, 'page-02.png')).equals(readFileSync(join(magazine, 'page-02.png')))).toBe(false)
})

test('without a text model, everything can be done by hand', async ({ rig }) => {
  const { page } = rig
  await rig.options({ NoText: true })
  await nav(page, 'Roleplay').click()
  await expect(page.getByText('Chatting needs a text model')).toBeVisible({ timeout: 10_000 })
  await nav(page, 'Comics').click()
  await button(page, 'New comic').click()
  await page.getByLabel('What is it about?').fill('x')
  await expect(button(page, 'Write the script')).toBeDisabled()
  await button(page, 'Add an empty page').click()
  await button(page, 'Panel 1').click()
  await page.getByLabel('What the picture shows').fill('A lighthouse in fog')
  await button(page, 'Draw this panel').click()
  await expect.poll(async () => (await rig.requests()).images?.[0]?.prompt ?? '').toContain('A lighthouse in fog')
})

test('narrow windows and the dark theme', async ({ rig }) => {
  const { page, shot } = rig
  await build(rig)
  await button(page, 'Chat with Mira').click()
  await page.emulateMedia({ colorScheme: 'dark' })
  await shot('extra/dark-roleplay')
  await page.setViewportSize({ width: 600, height: 800 })
  await expect(page.getByLabel('Your message')).toBeInViewport()
  await shot('extra/narrow-roleplay')
  for (const app of ['Characters', 'Comics', 'Images']) {
    await nav(page, app).click()
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(600)
  }
  await button(page, 'Genwell home').click()
  await shot('extra/narrow-home')
})

test('a lorebook is written, changed and used', async ({ rig }) => {
  const { page, shot } = rig
  await build(rig)
  await button(page, 'Write lorebook').click()
  await expect(page.getByText('The ship of Mira\'s father')).toBeVisible()
  await button(page, 'Edit entry Harbour master').click()
  await page.getByLabel('What is true about it').fill('He is a ghost.')
  await shot('extra/lorebook')
  await button(page, 'Save entry').click()
  await expect(page.getByText('He is a ghost.')).toBeVisible()
  await button(page, 'Add an entry').click()
  await expect(button(page, 'Save entry')).toBeDisabled()
  await page.getByLabel('Name of the entry').fill('Lighthouse')
  await page.getByLabel('What is true about it').fill('It went dark.')
  await page.getByLabel('Words that bring it up').fill('light, lighthouse')
  await button(page, 'Save entry').click()
  page.once('dialog', (d) => d.accept())
  await button(page, 'Edit entry The Grey Gull').click()
  await button(page, 'Delete entry').click()
  await expect(page.getByText('The ship of Mira\'s father')).toHaveCount(0)
  await button(page, 'Chat with Mira').click()
  await page.getByLabel('Your message').fill('Is that the lighthouse?')
  await button(page, 'Send').click()
  await expect(button(page, 'Regenerate')).toBeVisible()
  expect(JSON.stringify((await rig.requests()).chats.at(-1))).toContain('Lighthouse: It went dark.')

  await button(page, 'Chat settings').click()
  await expect(page.getByLabel('Write it automatically')).toBeChecked()
  await button(page, 'Update now').click()
  await expect(page.getByText('1 entry added or changed')).toBeVisible() // her own about the harbour master stays
  const list = page.getByRole('list', { name: 'Lorebook entries' })
  await expect(list).toContainText('The Grey Gull')
  await list.scrollIntoViewIfNeeded()
  await shot('extra/chat-lorebook')
  page.once('dialog', (d) => d.accept())
  await button(page, 'Edit entry The Grey Gull').click()
  await button(page, 'Delete entry').click()
  await expect(list).toHaveCount(0)
  await page.getByLabel('Write it automatically').click()
  await expect(page.getByLabel('Write it automatically')).not.toBeChecked()
  await page.getByLabel('Write it automatically').click()
  await expect(page.getByLabel('Write it automatically')).toBeChecked()
})
