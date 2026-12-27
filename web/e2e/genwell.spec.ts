// Drives the real Genwell program against the stand-in koboldcpp.
// Build both first: see .github/workflows/build.yml.
import { test as base, expect, type Page } from '@playwright/test'
import { spawn, type ChildProcess } from 'node:child_process'
import { existsSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'

const exe = process.platform === 'win32' ? '.exe' : ''
const bin = resolve('..', 'dist', 'genwell-test' + exe)
const fakeBin = resolve('..', 'dist', 'fakekobold' + exe)
const shots = process.env.SHOTS

type Rig = { page: Page; data: string; fake: string; options: (o: object) => Promise<void>; requests: () => Promise<{ images: any[]; chats: any[]; cloud: { path: string; body: any }[] | null }>; shot: (name: string) => Promise<void> }

const freePort = () => new Promise<number>((ok) => {
  const s = createServer().listen(0, '127.0.0.1', () => { const { port } = s.address() as { port: number }; s.close(() => ok(port)) })
})
const firstLine = (p: ChildProcess) => new Promise<string>((ok, no) => {
  p.stdout!.once('data', (d) => ok(String(d).trim()))
  p.once('exit', (c) => no(new Error('exited with ' + c)))
})

const test = base.extend<{ model: string; step: string; rig: Rig }>({
  model: ['juggernautXL_v9', { option: true }],
  step: ['8ms', { option: true }],
  rig: async ({ page, model, step }, use) => {
    const port = await freePort()
    const fake = `http://127.0.0.1:${port}`
    const kobold = spawn(fakeBin, ['-addr', `127.0.0.1:${port}`, '-model', model, '-step', step])
    const data = mkdtempSync(join(tmpdir(), 'genwell-'))
    writeFileSync(join(data, 'settings.json'), JSON.stringify({ url: fake, autoCheck: true }))
    const app = spawn(bin, ['-no-window', '-data', data], { env: { ...process.env, GENWELL_TEST_CLOUD: fake + '/cloud' } })
    const errors: string[] = []
    page.on('pageerror', (e) => errors.push(String(e)))
    page.on('console', (m) => m.type() === 'error' && !/status of 422/.test(m.text()) && errors.push(m.text()))
    await page.goto(await firstLine(app))
    await expect(page.getByRole('button', { name: 'Connection' }).or(page.getByTitle('Connection'))).toContainText(model, { timeout: 15_000 })
    await use({
      page, data, fake,
      options: async (o) => { await fetch(fake + '/_test/options', { method: 'POST', body: JSON.stringify(o) }) },
      requests: async () => (await fetch(fake + '/_test/requests')).json(),
      shot: async (name) => { if (shots) await page.screenshot({ path: join(shots, name + '.png') }) },
    })
    const seen = [...errors] // stopping the program below causes network errors
    await Promise.all([app, kobold].map((p) => new Promise((ok) => { p.once('exit', ok); p.kill() })))
    rmSync(data, { recursive: true, force: true })
    expect(seen).toEqual([])
  },
})

const idea = (p: Page) => p.getByLabel('Your idea')

test('improve, generate, find a problem, fix it, compare', async ({ rig }) => {
  const { page, shot, data } = rig
  await shot('extra/empty')
  await idea(page).fill('A red fox asleep in the snow')
  await page.getByRole('button', { name: 'Improve my prompt' }).click()
  await expect(page.getByLabel('Improved prompt')).toHaveValue(/golden evening light/)
  await page.getByRole('button', { name: 'Landscape' }).click()
  await shot('improve')
  await page.getByRole('button', { name: 'Generate', exact: true }).click()
  await expect(page.getByText('1 issue')).toBeVisible({ timeout: 20_000 })
  await page.getByRole('button', { name: /^Open (?!folder)/ }).first().click()
  await expect(page.getByText('The left hand has six fingers.')).toBeVisible()
  await expect(page.getByLabel('What the area should show')).toHaveValue(/five fingers/)
  await shot('problem')
  await page.getByRole('button', { name: 'Adjust the area' }).click()
  await expect(page.getByRole('button', { name: 'Redo this area' })).toBeEnabled()
  await shot('paint')
  await page.getByRole('button', { name: 'Paint an area to redo' }).click()
  await page.getByRole('button', { name: 'Fix', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Version 2' })).toHaveAttribute('aria-pressed', 'true', { timeout: 20_000 })
  await expect(page.getByLabel('Versions').locator('..').getByText('No issues found')).toBeVisible()
  await page.getByRole('button', { name: 'Before and after' }).click()
  await shot('before-after')
  await page.keyboard.press('Escape')
  await expect(page.getByText('2 versions')).toBeVisible()
  const day = readdirSync(join(data, 'images'))[0]
  expect(readdirSync(join(data, 'images', day)).filter((f) => f.endsWith('.png'))).toHaveLength(2)
  expect((await rig.requests()).images[1].mask).toBeTruthy()
})

test('an improved prompt is only used for its own idea', async ({ rig }) => {
  const { page } = rig
  const generate = async (n: number) => {
    await page.getByRole('button', { name: 'Generate', exact: true }).click()
    await expect.poll(async () => (await rig.requests()).images.length).toBe(n)
    return (await rig.requests()).images[n - 1]
  }
  await rig.options({ CleanChecks: true })
  await idea(page).fill('A red fox')
  await page.getByRole('button', { name: 'Improve my prompt' }).click()
  await expect(page.getByLabel('Improved prompt')).toHaveValue(/golden/)
  expect(await generate(1)).toMatchObject({ prompt: expect.stringContaining('golden'), negative_prompt: expect.stringContaining('crowd') })
  await page.getByRole('tab', { name: 'My own words' }).click()
  expect((await generate(2)).negative_prompt).not.toContain('crowd')
  await page.getByRole('tab', { name: 'Improved' }).click()
  await idea(page).fill('A blue whale')
  expect(await generate(3)).toMatchObject({ prompt: 'A blue whale', negative_prompt: expect.not.stringContaining('crowd') })
  await page.getByRole('button', { name: 'Use it anyway' }).click()
  expect((await generate(4)).prompt).toContain('A red fox, golden')
  // What the person typed survives another rewrite.
  await page.getByText('Keep out of the picture').click()
  await page.getByLabel('Negative prompt').fill('boats')
  await page.getByRole('button', { name: 'Improve again' }).click()
  await expect(page.getByLabel('Improved prompt')).toHaveValue(/blue whale, golden/)
  expect((await generate(5)).negative_prompt).toBe('boats')
})

test('start over, and undo it', async ({ rig }) => {
  const { page, shot } = rig
  const startOver = page.getByRole('button', { name: 'Start over' })
  await expect(startOver).toBeDisabled()
  await idea(page).fill('A red fox')
  await page.getByRole('button', { name: 'Improve my prompt' }).click()
  await expect(page.getByLabel('Improved prompt')).toHaveValue(/golden/)
  await page.getByRole('button', { name: 'Portrait' }).click()
  await page.getByLabel('Pictures', { exact: true }).fill('3')
  await page.getByText('Keep out of the picture').click()
  await page.getByLabel('Negative prompt').fill('boats')
  await startOver.click()
  await expect(idea(page)).toHaveValue('')
  await expect(idea(page)).toBeFocused()
  await expect(page.getByLabel('Improved prompt')).toHaveCount(0)
  await expect(page.getByLabel('Negative prompt')).not.toHaveValue('boats')
  await shot('extra/start-over')
  await page.getByRole('button', { name: 'Undo' }).click()
  await expect(idea(page)).toHaveValue('A red fox')
  await expect(page.getByLabel('Improved prompt')).toHaveValue(/golden/)
  await expect(page.getByLabel('Negative prompt')).toHaveValue('boats')
  await startOver.click()
  await page.reload()
  await expect(idea(page)).toHaveValue('')
  await expect(page.getByRole('button', { name: 'Portrait' })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByLabel('Pictures', { exact: true })).toHaveValue('3')
  // Planned pictures go and come back too.
  await page.getByRole('tab', { name: 'Sequence' }).click()
  await idea(page).fill('A fox travels')
  await page.getByRole('button', { name: /^Plan \d pictures/ }).click()
  await expect(page.getByText('Planned scenes')).toBeVisible()
  await startOver.click()
  await expect(page.getByText('Planned scenes')).toHaveCount(0)
  await page.getByRole('button', { name: 'Undo' }).click()
  await expect(page.getByText('Planned scenes')).toBeVisible()
  await startOver.click()
  await idea(page).fill('Something new')
  await expect(page.getByRole('button', { name: 'Undo' })).toHaveCount(0)
})

test('use a picture again', async ({ rig }) => {
  const { page } = rig
  await rig.options({ CleanChecks: true })
  await idea(page).fill('A red fox')
  await page.getByRole('button', { name: 'Improve my prompt' }).click()
  await expect(page.getByLabel('Improved prompt')).toHaveValue(/golden/)
  await page.getByRole('button', { name: 'Landscape' }).click()
  await page.getByRole('button', { name: 'Generate', exact: true }).click()
  await expect(page.getByText('No issues found')).toBeVisible({ timeout: 20_000 })
  await idea(page).fill('Something else')
  await page.getByRole('button', { name: 'Square' }).click()
  await page.getByRole('button', { name: /^Open (?!folder)/ }).click()
  await page.getByRole('button', { name: 'Use again' }).click()
  await expect(idea(page)).toHaveValue('A red fox')
  await page.getByRole('button', { name: 'Generate', exact: true }).click()
  await expect(page.getByText('No issues found')).toHaveCount(2, { timeout: 20_000 })
  const [a, b] = (await rig.requests()).images
  expect({ ...b, genkey: '' }).toEqual({ ...a, genkey: '' })
  await page.getByRole('button', { name: 'Clear' }).click()
  await page.getByRole('button', { name: 'Generate', exact: true }).click()
  await expect.poll(async () => (await rig.requests()).images.length).toBe(3)
  expect((await rig.requests()).images[2].seed).not.toBe(a.seed)
})

test('search, favourites and deleting several', async ({ rig }) => {
  const { page, shot, data } = rig
  await rig.options({ CleanChecks: true })
  const tiles = page.getByRole('button', { name: /^Open (?!folder)/ })
  for (const [n, text] of ['A red fox', 'A blue whale', 'A green parrot'].entries()) {
    await idea(page).fill(text)
    await page.getByRole('button', { name: 'Generate', exact: true }).click()
    await expect(page.getByText('No issues found')).toHaveCount(n + 1, { timeout: 20_000 })
  }
  await page.getByRole('button', { name: 'Open A blue whale' }).click()
  await page.getByRole('button', { name: 'Favourite', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Favourite', exact: true })).toHaveAttribute('aria-pressed', 'true')
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: 'Favourites', exact: true }).click()
  await expect(tiles).toHaveCount(1)
  // Taking the star off does not close the open picture, and Next still works.
  await tiles.click()
  await page.getByRole('button', { name: 'Favourite', exact: true }).click()
  await expect(page.getByRole('dialog', { name: 'A blue whale' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByText('No pictures match')).toBeVisible()
  await page.getByRole('button', { name: 'Show everything' }).click()
  await page.getByLabel('Search pictures').fill('fox red')
  await expect(tiles).toHaveCount(1)
  await page.getByLabel('Search pictures').fill('')
  await page.getByRole('button', { name: 'Select', exact: true }).click()
  await page.getByRole('checkbox', { name: 'Select A red fox' }).click()
  await page.getByRole('checkbox', { name: 'Select A green parrot' }).click()
  await page.getByRole('button', { name: 'Add to favourites' }).click()
  await expect(page.getByRole('img', { name: 'Favourite' })).toHaveCount(2)
  await shot('select')
  let asked = ''
  page.once('dialog', (d) => { asked = d.message(); d.accept() })
  await page.getByRole('button', { name: 'Delete selected' }).click()
  await expect(tiles).toHaveCount(1)
  expect(asked).toContain('Delete 2 pictures?')
  const day = readdirSync(join(data, 'images'))[0]
  expect(readdirSync(join(data, 'images', day))).toHaveLength(2)
})

test('change a photo of your own', async ({ rig }) => {
  const { page, shot } = rig
  await rig.options({ CleanChecks: true })
  // A JPEG stored sideways, as phones do: 800 x 600 with "turn it" in its EXIF data.
  const jpeg = Buffer.from(await page.evaluate(() => {
    const c = document.createElement('canvas')
    c.width = 800
    c.height = 600
    const g = c.getContext('2d')!
    g.fillStyle = '#3a6ea5'
    g.fillRect(0, 0, 800, 600)
    g.fillStyle = '#e8c170'
    g.fillRect(0, 0, 300, 600)
    return c.toDataURL('image/jpeg').split(',')[1]
  }), 'base64')
  const exif = Buffer.from('ffe1002245786966000049492a00080000000100120103000100000006000000' + '00000000', 'hex')
  await page.getByLabel('Picture files').setInputFiles({ name: 'Harbour.jpg', mimeType: 'image/jpeg', buffer: Buffer.concat([jpeg.subarray(0, 2), exif, jpeg.subarray(2)]) })
  const viewer = page.getByRole('dialog', { name: 'Harbour' })
  await expect(viewer).toBeVisible()
  const img = viewer.getByRole('img', { name: 'Harbour' })
  await expect.poll(() => img.evaluate((i: HTMLImageElement) => [i.naturalWidth, i.naturalHeight])).toEqual([600, 800])
  await expect(viewer.getByRole('button', { name: 'More like this' })).toHaveCount(0)
  await expect(viewer.getByText('Not checked yet')).toBeVisible()
  await shot('own')
  await viewer.getByRole('button', { name: 'Paint an area to redo' }).click()
  await viewer.getByLabel('What should this area show?').fill('a gull')
  await viewer.locator('canvas').click()
  await viewer.getByRole('button', { name: 'Redo this area' }).click()
  await expect(viewer.getByRole('button', { name: 'Version 2' })).toHaveAttribute('aria-pressed', 'true', { timeout: 20_000 })
  await viewer.getByLabel('Change something').fill('Make it night')
  await viewer.getByRole('button', { name: 'Change', exact: true }).click()
  await expect(viewer.getByRole('button', { name: 'Version 3' })).toHaveAttribute('aria-pressed', 'true', { timeout: 20_000 })
  const last = (await rig.requests()).images.at(-1)
  expect(last.prompt).toContain('stone pier')
  expect(last.init_images).toHaveLength(1)
  expect(last.height).toBeGreaterThan(last.width)
  await page.keyboard.press('Escape')
  // Dropping works too, and nonsense is explained.
  await page.evaluate(() => {
    const d = new DataTransfer()
    d.items.add(new File(['hello'], 'notes.txt'))
    document.body.dispatchEvent(new DragEvent('drop', { dataTransfer: d, bubbles: true, cancelable: true }))
  })
  await expect(page.getByText('notes.txt could not be read')).toBeVisible()
})

test('paint an area by hand', async ({ rig }) => {
  const { page } = rig
  await rig.options({ CleanChecks: true })
  await idea(page).fill('A garden')
  await page.getByRole('button', { name: 'Generate', exact: true }).click()
  await page.getByRole('button', { name: /^Open (?!folder)/ }).first().click()
  await page.getByRole('button', { name: 'Paint an area to redo' }).click()
  await page.getByLabel('What should this area show?').fill('a stone lantern')
  await expect(page.getByRole('button', { name: 'Redo this area' })).toBeDisabled()
  const c = (await page.locator('canvas').boundingBox())!
  await page.mouse.move(c.x + c.width * 0.6, c.y + c.height * 0.6)
  await page.mouse.down()
  await page.mouse.move(c.x + c.width * 0.7, c.y + c.height * 0.65, { steps: 4 })
  await page.mouse.up()
  await page.getByRole('button', { name: 'Redo this area' }).click()
  await expect(page.getByRole('button', { name: 'Version 2' })).toBeVisible({ timeout: 20_000 })
  const last = (await rig.requests()).images.at(-1)
  expect(last.prompt).toBe('a stone lantern')
  expect(last.init_images).toHaveLength(1)
})

test('plan a sequence, change it, generate it', async ({ rig }) => {
  const { page, shot } = rig
  await rig.options({ CleanChecks: true })
  await page.getByRole('tab', { name: 'Sequence' }).click()
  await idea(page).fill('An old lighthouse keeper sails out in a storm')
  await page.getByRole('button', { name: 'Plan 4 pictures' }).click()
  await expect(page.getByLabel('Title 1')).toHaveValue('Dawn at the harbour')
  await page.getByLabel('Prompt 2').fill('He raises a patched sail')
  await page.getByRole('button', { name: 'Remove picture 4' }).click()
  await shot('plan')
  await page.getByRole('button', { name: 'Generate 3 pictures' }).click()
  await expect(page.getByText('No issues found')).toHaveCount(3, { timeout: 20_000 })
  await shot('gallery')
  const { images } = await rig.requests()
  expect(images[1].prompt).toBe('He raises a patched sail')
  expect(images[0].seed).toBe(images[2].seed)
})

test('plan and generate in one go', async ({ rig }) => {
  const { page, shot } = rig
  await rig.options({ CleanChecks: true })
  await page.getByRole('tab', { name: 'Sequence' }).click()
  await idea(page).fill('An old lighthouse keeper')
  await page.getByLabel('Generate right away').click()
  await shot('extra/right-away')
  await page.getByRole('button', { name: 'Plan and generate 4 pictures' }).click()
  await expect(page.getByText('No issues found')).toHaveCount(4, { timeout: 25_000 })
  await expect(page.getByText('Planned scenes')).toHaveCount(0)
  await page.reload()
  await page.getByRole('tab', { name: 'Variations' }).click()
  await expect(page.getByLabel('Generate right away')).toBeChecked()
  // Without that, the plan comes first again.
  await page.getByLabel('Generate right away').click()
  await page.getByRole('button', { name: 'Plan 4 pictures' }).waitFor()
})

test('the form survives closing the window', async ({ rig }) => {
  const { page } = rig
  await idea(page).fill('A red fox')
  await page.getByRole('button', { name: 'Improve my prompt' }).click()
  await page.getByLabel('Improved prompt').fill('A red fox, edited by me')
  await page.getByText('Keep out of the picture').click()
  await page.getByLabel('Negative prompt').fill('boats')
  await page.getByRole('tab', { name: 'Sequence' }).click()
  await page.getByRole('button', { name: 'Plan 4 pictures' }).click()
  await page.getByLabel('Prompt 2').fill('He raises a patched sail')
  await page.reload() // at once, before the timer
  await expect(page.getByLabel('Prompt 2')).toHaveValue('He raises a patched sail')
  await page.getByRole('button', { name: 'Discard' }).click()
  await page.getByRole('tab', { name: 'Single' }).click()
  await expect(page.getByLabel('Improved prompt')).toHaveValue('A red fox, edited by me')
  await page.getByRole('button', { name: 'Generate', exact: true }).click()
  await expect.poll(async () => (await rig.requests()).images[0]).toMatchObject({ prompt: 'A red fox, edited by me', negative_prompt: 'boats' })
  await expect.poll(() => readFileSync(join(rig.data, 'draft.json'), 'utf8')).toContain('"plan":null')
  await page.reload()
  await expect(idea(page)).toHaveValue('A red fox')
  await expect(page.getByText('Planned scenes')).toHaveCount(0)
})

test('choose LoRAs', async ({ rig }) => {
  const { page, shot } = rig
  await rig.options({ CleanChecks: true })
  await idea(page).fill('A red fox')
  await page.getByText('LoRAs', { exact: true }).click()
  await page.getByLabel('Add a LoRA').selectOption('watercolour')
  await page.getByLabel('Strength of watercolour').fill('0.7')
  await shot('extra/loras')
  await page.getByRole('button', { name: 'Generate', exact: true }).click()
  await expect(page.getByText('No issues found')).toBeVisible({ timeout: 20_000 })
  await page.getByRole('button', { name: 'Remove watercolour' }).click()
  await page.getByRole('button', { name: /^Open (?!folder)/ }).click()
  await page.getByRole('button', { name: 'Use again' }).click()
  await expect(idea(page)).toHaveValue('A red fox')
  await expect(page.getByLabel('Strength of watercolour')).toHaveValue('0.7')
  // Sets use them as well, and changes after planning count.
  await page.getByRole('tab', { name: 'Sequence' }).click()
  await page.getByRole('button', { name: 'Plan 4 pictures' }).click()
  await expect(page.getByLabel('Prompt 1')).toBeVisible()
  await page.getByLabel('Add a LoRA').selectOption('film_grain')
  await page.getByRole('button', { name: 'Generate 4 pictures' }).click()
  await expect.poll(async () => (await rig.requests()).images.length).toBeGreaterThan(1)
  const { images } = await rig.requests()
  expect(images[0].prompt).toBe('A red fox <lora:watercolour:0.7>')
  expect(images[1].prompt).toContain('<lora:watercolour:0.7> <lora:film_grain:1>')
})

test('change models', async ({ rig }) => {
  const { page, shot } = rig
  await rig.options({ Configs: { 'flux.kcpps': 'flux1-dev-Q8' }, AdminPassword: 'boss', LoadTime: 1.5e9 })
  await page.getByTitle('Connection').click()
  await page.getByLabel('Admin password').fill('no')
  await page.getByRole('button', { name: 'Show', exact: true }).click()
  await expect(page.getByText('was not accepted')).toBeVisible()
  await page.getByLabel('Admin password').fill('boss')
  await page.getByRole('button', { name: 'Show', exact: true }).click()
  await page.getByLabel('Change models', { exact: true }).selectOption({ label: 'flux' })
  await shot('extra/models')
  await page.getByRole('button', { name: 'Load', exact: true }).click()
  await expect(page.getByTitle('Connection')).toContainText('Loading models')
  await expect(page.getByTitle('Connection')).toContainText('flux1-dev-Q8', { timeout: 20_000 })
  await expect(page.getByRole('button', { name: 'Flux dev settings' })).toBeVisible()
})

test('upscale', async ({ rig }) => {
  const { page, shot } = rig
  await rig.options({ CleanChecks: true, Upscaler: true })
  await idea(page).fill('A red fox')
  await page.getByRole('button', { name: 'Generate', exact: true }).click()
  await page.getByRole('button', { name: /^Open (?!folder)/ }).first().click()
  await page.getByRole('button', { name: 'Upscale 2×' }).click({ timeout: 15_000 })
  await expect(page.getByRole('button', { name: 'Version 2' })).toHaveAttribute('aria-pressed', 'true', { timeout: 25_000 })
  await page.getByText('How it was made').click()
  await expect(page.getByText('2048 × 2048')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Upscale 4×' })).toBeDisabled()
  await shot('extra/upscale')
})

test('plan variations', async ({ rig }) => {
  const { page } = rig
  await page.getByRole('tab', { name: 'Variations' }).click()
  await idea(page).fill('A cottage')
  await page.getByRole('button', { name: 'lighting' }).click()
  await page.getByRole('button', { name: 'Plan 4 pictures' }).click()
  await expect(page.getByLabel('Prompt 4')).toBeVisible()
  expect(JSON.stringify((await rig.requests()).chats[0])).toContain('Vary: lighting.')
})

test.describe('slow pictures', () => {
  test.use({ step: '90ms' })
  test('preview, stop, and failure with retry', async ({ rig }) => {
    const { page, shot } = rig
    await rig.options({ CleanChecks: true })
    await idea(page).fill('A harbour')
    await page.getByLabel('Pictures', { exact: true }).fill('4')
    await page.getByRole('button', { name: 'Generate 4 pictures' }).click()
    await expect(page.getByText(/Step [5-9] of 28/)).toBeVisible()
    await shot('extra/progress')
    await page.getByRole('button', { name: /Stop everything/ }).click()
    await expect(page.getByText('Your pictures appear here')).toBeVisible()
    await rig.options({ FailImages: true, StepTime: 1e6 })
    await page.getByLabel('Pictures', { exact: true }).fill('1')
    await page.getByRole('button', { name: 'Generate', exact: true }).click()
    await expect(page.getByText(/video memory/)).toBeVisible({ timeout: 15_000 })
    await shot('extra/failed')
    await rig.options({ FailImages: false })
    await page.getByRole('button', { name: 'Try again' }).click()
    await expect(page.getByText('No issues found')).toBeVisible({ timeout: 15_000 })
  })
})

test('missing text model and changed settings', async ({ rig }) => {
  const { page, shot } = rig
  await rig.options({ NoText: true })
  await expect(page.getByText('Improving and planning need a text model')).toBeVisible({ timeout: 15_000 })
  await page.getByTitle('Connection').click()
  await expect(page.getByText('matching mmproj file')).toBeVisible()
  await shot('extra/connect')
  await page.getByRole('button', { name: 'Close' }).click()
  await page.getByRole('button', { name: 'SDXL settings' }).click()
  await page.getByLabel('Steps').fill('12')
  await page.getByLabel('Steps').press('Enter')
  await expect(page.getByRole('button', { name: 'Back to automatic' })).toBeVisible()
  await shot('settings')
  await page.keyboard.press('Escape')
  await idea(page).fill('A lake')
  await page.getByRole('button', { name: 'Generate', exact: true }).click()
  await expect(page.getByRole('button', { name: /^Open (?!folder)/ })).toBeVisible({ timeout: 15_000 })
  expect((await rig.requests()).images[0].steps).toBe(12)
})

test('AI Horde asks before sending anything', async ({ rig }) => {
  const { page, shot } = rig
  await page.getByTitle('Connection').click()
  await page.getByLabel('Address').fill('https://lite.koboldai.net/')
  await page.getByRole('button', { name: 'Connect', exact: true }).click()
  await expect(page.getByText('not private')).toBeVisible()
  await shot('extra/horde')
  await page.getByRole('button', { name: 'Cancel' }).click()
  await page.getByRole('button', { name: 'Close' }).click()
  await expect(page.getByTitle('Connection')).toContainText('juggernaut')
})

test('a paid service draws, edits, checks and hands back', async ({ rig }) => {
  const { page, shot, data } = rig
  const paid = async () => (await rig.requests()).cloud ?? []
  await page.getByTitle('Connection').click()
  await page.getByLabel('Draw with').selectOption('OpenAI')
  await expect(page.getByRole('button', { name: 'Use OpenAI' })).toBeDisabled()
  await page.getByLabel('OpenAI API key').fill('wrong')
  await page.getByRole('button', { name: 'Use OpenAI' }).click()
  await expect(page.getByText('costs money')).toBeVisible()
  await shot('extra/paid')
  await page.getByRole('button', { name: 'Agree and use OpenAI' }).click()
  await expect(page.getByText('did not accept the API key')).toBeVisible()
  await page.getByLabel('OpenAI API key').fill('test-key')
  await page.getByRole('button', { name: 'Agree and use OpenAI' }).click()
  await expect(page.getByLabel('Image model')).toHaveValue('gpt-image-2.6-flare')
  await page.getByLabel('Image model').selectOption('gpt-image-2.6-sunburst')
  await expect(page.getByTitle('Connection')).toContainText('sunburst')
  await shot('extra/paid-on')
  await page.getByRole('button', { name: 'Close' }).click()
  expect(readFileSync(join(data, 'settings.json'), 'utf8')).not.toContain('test-key')
  await expect(page.getByLabel('Check pictures')).not.toBeChecked()

  await page.getByRole('button', { name: 'OpenAI settings' }).click()
  await expect(page.getByLabel('Size')).toBeVisible()
  await expect(page.getByLabel('Steps')).toHaveCount(0)
  await page.keyboard.press('Escape')

  await idea(page).fill('A red fox')
  await page.getByRole('button', { name: 'Improve my prompt' }).click()
  await expect(page.getByLabel('Improved prompt')).toHaveValue(/golden/)
  await expect(page.getByText('1 picture, charged by OpenAI')).toBeVisible()
  await page.getByRole('button', { name: 'Generate', exact: true }).click()
  await page.getByRole('button', { name: /^Open (?!folder)/ }).first().click({ timeout: 15_000 })
  await expect(page.getByRole('button', { name: /Upscale/ })).toHaveCount(0)
  await page.getByText('How it was made').click()
  await expect(page.getByText('1024 × 1024')).toBeVisible()
  expect((await paid()).map((r) => r.path)).toEqual(['openai/v1/responses', 'openai/v1/images/generations'])
  await page.getByRole('button', { name: 'Check', exact: true }).click()
  await expect(page.getByText('The left hand has six fingers.')).toBeVisible()
  await page.getByRole('button', { name: 'Fix', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Version 2' })).toHaveAttribute('aria-pressed', 'true', { timeout: 15_000 })
  expect((await paid()).at(-1)!.path).toBe('openai/v1/images/edits')
  await page.keyboard.press('Escape')

  await page.getByTitle('Connection').click()
  await page.getByLabel('Draw with').selectOption('koboldcpp or AI Horde')
  await expect(page.getByLabel('Address')).toHaveValue(rig.fake)
  await page.getByRole('button', { name: 'Connect', exact: true }).click()
  await expect(page.getByTitle('Connection')).toContainText('juggernaut')
})

test('a paid service only improves and checks', async ({ rig }) => {
  const { page, shot } = rig
  await rig.options({ NoText: true })
  await expect(page.getByText('Improving and planning need a text model')).toBeVisible({ timeout: 15_000 })
  await page.getByTitle('Connection').click()
  await page.getByLabel('Improve and check with').selectOption('Qwen')
  await page.getByLabel('Region').selectOption('United States')
  await page.getByLabel('Qwen API key').fill('test-key')
  await page.getByRole('button', { name: 'Use Qwen' }).click()
  await page.getByRole('button', { name: 'Agree and use Qwen' }).click()
  await expect(page.getByLabel('Text and vision model')).toHaveValue('qwen3.8-flash')
  await shot('extra/paid-thinker')
  await page.getByRole('button', { name: 'Close' }).click()
  await idea(page).fill('A red fox')
  await page.getByRole('button', { name: 'Improve my prompt' }).click()
  await expect(page.getByLabel('Improved prompt')).toHaveValue(/golden/)
  await expect(page.getByText('charged by')).toHaveCount(0)
  await page.getByRole('button', { name: 'Generate', exact: true }).click()
  await expect(page.getByRole('button', { name: /^Open (?!folder)/ })).toBeVisible({ timeout: 15_000 })
  const seen = await rig.requests()
  expect([seen.images.length, seen.chats?.length ?? 0, seen.cloud!.length]).toEqual([1, 0, 1])
  await page.getByTitle('Connection').click()
  await page.getByLabel('Improve and check with').selectOption('The same as drawing')
  await page.getByRole('button', { name: 'Close' }).click()
  await expect(page.getByText('Improving and planning need a text model')).toBeVisible()
})

test.describe('unknown model', () => {
  test.use({ model: 'mysteryModel_v3' })
  test('asks once what it is', async ({ rig }) => {
    const { page, shot } = rig
    await shot('extra/ask')
    await page.getByLabel('Kind of model').selectOption('flux-dev')
    await page.getByRole('button', { name: 'Save' }).click()
    await expect(page.getByRole('button', { name: 'Flux dev settings' })).toBeVisible()
    await expect(page.getByText('Keep out of the picture')).toHaveCount(0)
    expect(existsSync(join(rig.data, 'settings.json'))).toBe(true)
  })
})
