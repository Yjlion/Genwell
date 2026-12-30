// Tests of undo, reading direction and strips in Comics, and of collections and larger pictures in Images.
import { copyFileSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { expect, test, type Rig } from './rig'

const button = (page: Rig['page'], name: string | RegExp) => page.getByRole('button', { name, exact: true })
const nav = (page: Rig['page'], name: string) => page.getByRole('navigation', { name: 'Apps' }).getByRole('link', { name })
const shotDir = process.env.SHOTS

async function drawnComic(rig: Rig, before = async () => {}) {
  const { page } = rig
  await rig.options({ CleanChecks: true, StepTime: 1_000_000 })
  await nav(page, 'Comics').click()
  await button(page, 'New comic').click()
  await page.getByLabel('What is it about?').fill('Two old friends race a storm')
  await page.getByLabel('Pages', { exact: true }).fill('1')
  await page.getByLabel('Panels on each page').selectOption('4')
  await before()
  await button(page, 'Write the script').click()
  await expect(page.getByRole('heading', { name: 'Page 2' })).toBeVisible()
  await page.getByRole('tab', { name: 'Pages' }).click()
  await button(page, 'Page 2').click()
  await button(page, 'Draw everything (5)').click()
  await expect(button(page, 'Draw everything')).toBeDisabled()
  await expect.poll(async () => (await rig.requests()).images.length, { timeout: 30_000 }).toBe(5)
  await expect(page.locator('.cell .progress')).toHaveCount(0)
}

test('undo and redo in a comic, with its pictures', async ({ rig }) => {
  test.setTimeout(60_000)
  const { page, shot } = rig
  await drawnComic(rig)
  const undo = button(page, 'Undo').first(), redo = button(page, 'Redo')
  const pictures = async () => (await page.locator('canvas[data-pictures]').getAttribute('data-pictures'))!.split(' ').filter(Boolean).length

  // A whole drag is one step, and so is typing.
  const grip = page.getByRole('button', { name: /^Move “The tide/ })
  const y = async () => Math.round((await grip.boundingBox())!.y)
  const from = (await grip.boundingBox())!, start = await y()
  await page.mouse.move(from.x + 10, from.y + 10)
  await page.mouse.down()
  await page.mouse.move(from.x + 10, from.y + 50, { steps: 8 })
  await page.mouse.up()
  await expect.poll(y).toBeGreaterThan(start + 25)
  const dragged = await y()
  await button(page, 'Panel 2').click()
  const scene = page.getByLabel('What the picture shows')
  const was = await scene.inputValue()
  await scene.press('Control+End')
  await scene.pressSequentially(' At night.')
  await undo.click()
  await expect(scene).toHaveValue(was)
  expect(await y()).toBe(dragged)
  await undo.click()
  await expect.poll(y).toBe(start)
  await page.keyboard.press('Control+Shift+Z')
  await expect.poll(y).toBe(dragged)
  await page.keyboard.press('Control+y')
  await expect(scene).toHaveValue(was + ' At night.')
  await expect(redo).toBeDisabled()

  // A deleted page returns with its pictures, from wherever one is, and can go again.
  await button(page, 'Delete page').click()
  await expect(button(page, 'Page 2')).toHaveCount(0)
  await expect(button(page, 'Trash')).toBeVisible()
  await shot('extra/comic-undo')
  await undo.click()
  await expect(button(page, 'Page 2')).toHaveAttribute('aria-pressed', 'true')
  await expect.poll(pictures).toBe(4)
  await expect(button(page, 'Trash')).toHaveCount(0)
  await redo.click()
  await expect(button(page, 'Page 2')).toHaveCount(0)
  await expect(button(page, 'Trash')).toBeVisible()
  await undo.click()
  await expect.poll(pictures).toBe(4)

  // A new script is one step.
  page.once('dialog', (d) => d.accept())
  await page.getByRole('tab', { name: 'Story' }).click()
  await button(page, 'Write a new script').click()
  await expect(button(page, 'Write a new script')).toBeVisible()
  await page.getByRole('tab', { name: 'Pages' }).click()
  await expect(button(page, 'Draw everything (5)')).toBeVisible()
  await undo.click()
  await expect(button(page, 'Draw everything')).toBeDisabled()
  await button(page, 'Page 2').click()
  await expect.poll(pictures).toBe(4)
  await expect(button(page, 'Trash')).toHaveCount(0)

  // What was undone is what was saved.
  await undo.click() // the text again
  await page.waitForTimeout(900)
  await page.reload()
  await button(page, 'Page 2').click()
  await button(page, 'Panel 2').click()
  await expect(scene).toHaveValue(was)
  await expect(undo).toBeDisabled()
})

test('a comic from right to left, and as a strip', async ({ rig }) => {
  test.setTimeout(60_000)
  const { page, shot, data } = rig
  await drawnComic(rig, () => page.getByLabel('Read from right to left').check())
  const [one, two] = [(await button(page, 'Panel 1').boundingBox())!, (await button(page, 'Panel 2').boundingBox())!]
  expect(one.x).toBeGreaterThan(two.x) // or they are in the same row but mirrored
  expect((await rig.requests()).chats.some((c) => JSON.stringify(c).includes('right to left'))).toBe(true)
  await page.getByRole('tab', { name: 'Story' }).click()
  await shot('right-to-left')
  await button(page, 'Export').click()
  const save = async (name: string) => {
    await page.getByRole('radio', { name }).check()
    await page.getByRole('dialog').getByRole('button', { name: 'Export' }).click()
    await expect(page.getByText(/^Saved as/)).toBeVisible({ timeout: 20_000 })
  }
  await save('PDF')
  const exports = join(data, 'exports')
  expect(readFileSync(join(exports, readdirSync(exports)[0])).toString('latin1')).toContain('/Direction /R2L')
  await save('Webtoon')
  const folder = join(exports, readdirSync(exports).find((f) => !f.includes('.'))!)
  const files = readdirSync(folder)
  expect(files[0]).toBe('001.jpg')
  expect(files.length).toBeGreaterThan(2)
  const sizes = await page.evaluate((list) => Promise.all(list.map(async (b) => { const i = new Image(); i.src = 'data:image/jpeg;base64,' + b; await i.decode(); return [i.width, i.height] })), files.map((f) => readFileSync(join(folder, f)).toString('base64')))
  expect(sizes.slice(0, -1).every(([w, h]) => w === 800 && h === 1280)).toBe(true)
  expect(sizes.at(-1)![1]).toBeLessThanOrEqual(1280)
  if (shotDir) files.slice(0, 4).forEach((f, n) => copyFileSync(join(folder, f), join(shotDir, `extra/strip-${n + 1}.jpg`)))
})

test('collections', async ({ rig }) => {
  const { page, shot } = rig
  await rig.options({ CleanChecks: true })
  const tiles = page.locator('.tile')
  for (const [n, idea] of ['a red fox', 'a blue boat'].entries()) {
    await page.getByLabel('Your idea').fill(idea)
    await page.getByRole('button', { name: /^Generate/ }).first().click()
    await expect(page.getByText('No issues found')).toHaveCount(n + 1, { timeout: 20_000 })
  }
  await button(page, 'Select').click()
  await tiles.last().getByRole('checkbox').click()
  page.once('dialog', (d) => d.accept('Animals'))
  await page.getByLabel('Add to a collection').selectOption('New collection…')
  await expect(page.getByText('Added to Animals')).toBeVisible()
  await button(page, 'Done').click()
  await page.getByLabel('Collection', { exact: true }).selectOption('Animals')
  await expect(tiles).toHaveCount(1)
  await shot('collections')
  // A new version belongs to it too.
  await tiles.first().getByRole('button').first().click()
  const viewer = page.getByRole('dialog')
  await expect(button(page, 'Take out of Animals')).toBeVisible()
  await viewer.getByRole('button', { name: /^Upscale/ }).first().click()
  await expect(viewer.getByLabel('Versions').getByRole('button')).toHaveCount(2, { timeout: 20_000 })
  await expect(button(page, 'Take out of Animals')).toBeVisible()
  await button(page, 'Close').click()
  page.once('dialog', (d) => d.accept('Foxes'))
  await button(page, 'Rename').click()
  await expect(page.getByLabel('Collection', { exact: true }).locator('option:checked')).toHaveText('Foxes')
  page.once('dialog', (d) => d.accept())
  await button(page, 'Delete collection').click()
  await expect(page.getByLabel('Collection', { exact: true })).toHaveCount(0)
  await expect(tiles).toHaveCount(2)
})

test('extend a picture', async ({ rig }) => {
  const { page, shot } = rig
  await rig.options({ CleanChecks: true })
  await page.getByLabel('Your idea').fill('a red fox')
  await page.getByRole('button', { name: /^Generate/ }).first().click()
  await expect(page.getByText('No issues found')).toHaveCount(1, { timeout: 20_000 })
  await page.locator('.tile').first().getByRole('button').first().click()
  const viewer = page.getByRole('dialog')
  await button(page, 'Extend').first().click()
  await button(page, 'Left').click() // leaves the right
  await button(page, 'Top').click()
  await page.getByLabel('What should be there?').fill('a snowy forest')
  await shot('extend')
  await viewer.locator('.paintbar').getByRole('button', { name: 'Extend' }).click()
  await expect(viewer.getByLabel('Versions').getByRole('button')).toHaveCount(2, { timeout: 20_000 })
  await expect(page.getByText('Extended: a snowy forest')).toBeVisible()
  await button(page, 'Before and after').click()
  const [frame, before] = [(await page.locator('.compare').boundingBox())!, (await page.getByAltText('Before').boundingBox())!]
  expect(before.width / frame.width).toBeCloseTo(0.8, 1)
  expect(before.y + before.height).toBeCloseTo(frame.y + frame.height, 0)
  await shot('extra/extend-compare')
  await page.setViewportSize({ width: 400, height: 800 })
  await page.emulateMedia({ colorScheme: 'dark' })
  await button(page, 'Extend').first().click()
  await shot('extra/narrow-extend')
})
