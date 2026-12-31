// Deleting is not the end, and neither is quitting.
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { expect, test, type Rig } from './rig'

const button = (page: Rig['page'], name: string) => page.getByRole('button', { name, exact: true })

async function draw({ page }: Rig, prompt: string) {
  await page.getByLabel('Your idea').fill(prompt)
  await page.getByRole('button', { name: /^Generate/ }).first().click()
}

test('undo a delete, and use the trash', async ({ rig }) => {
  const { page, shot } = rig
  await rig.options({ CleanChecks: true })
  const tiles = page.locator('.tile')
  await expect(button(page, 'Trash')).toHaveCount(0)
  await draw(rig, 'a red fox')
  await expect(page.getByText('No issues found')).toHaveCount(1, { timeout: 20_000 })
  const remove = async () => {
    await tiles.first().getByRole('button').first().click()
    await page.getByRole('dialog').getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(tiles).toHaveCount(0)
  }
  await remove()
  await button(page, 'Undo').click()
  await expect(tiles).toHaveCount(1)
  await expect(button(page, 'Trash')).toHaveCount(0)
  await remove()
  await page.reload()
  await button(page, 'Trash').click()
  const trash = page.getByRole('dialog', { name: 'Trash' })
  await expect(trash).toContainText('1 item')
  await expect(trash.locator('img')).toHaveJSProperty('complete', true)
  await shot('trash')
  await trash.getByRole('button', { name: /^Restore/ }).click()
  await expect(trash).toContainText('Empty')
  await button(page, 'Close').click()
  await expect(tiles).toHaveCount(1)
  await remove()
  await button(page, 'Trash').click()
  page.once('dialog', (d) => d.dismiss())
  await button(page, 'Empty trash').click()
  await expect(trash).toContainText('1 item')
  page.once('dialog', (d) => d.accept())
  await button(page, 'Empty trash').click()
  await expect(trash.getByRole('listitem')).toHaveCount(0)
})

test('undo works when it was asked for in an open picture', async ({ rig }) => {
  const { page } = rig
  await rig.options({ CleanChecks: true })
  await draw(rig, 'a red fox')
  await expect(page.getByText('No issues found')).toHaveCount(1, { timeout: 20_000 })
  await page.locator('.tile').first().getByRole('button').first().click()
  const viewer = page.getByRole('dialog')
  await viewer.getByRole('button', { name: /^Upscale/ }).first().click()
  await expect(viewer.getByLabel('Versions').getByRole('button')).toHaveCount(2, { timeout: 20_000 })
  await viewer.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(viewer).toHaveCount(0) // the message was in it, and has to move out
  await expect(page.getByText('2 versions')).toHaveCount(0)
  await button(page, 'Undo').click()
  await expect(page.getByText('2 versions')).toBeVisible()
})

test.describe('slow pictures', () => {
  test.use({ step: '60ms' })
  test('pictures that were waiting can go on after a restart', async ({ rig }) => {
    const { page, shot } = rig
    for (let n = 1; n < 4; n++) await button(page, 'More').click()
    const kept = () => { try { return JSON.parse(readFileSync(join(rig.data, 'queue.json'), 'utf8')).map((j: any) => j.view.status) } catch { return ['paused'] } } // not written yet
    await draw(rig, 'a red fox')
    await expect(button(page, 'Jobs (4)')).toBeVisible()
    await expect.poll(kept).toHaveLength(4)
    await rig.restart()
    const note = page.getByText('4 pictures were waiting when Genwell closed.')
    await expect(note).toBeVisible()
    await expect(page.locator('.tile')).toHaveCount(4)
    await shot('waiting')
    await button(page, 'Jobs').click()
    await expect(page.getByRole('dialog').getByText('4 pictures were waiting')).toBeVisible()
    await button(page, 'Close').click()
    await button(page, 'Continue').click()
    await expect(note).toHaveCount(0)
    await expect(page.getByText(/^Step \d+ of/)).toBeVisible()
    await expect.poll(kept).not.toContain('paused')
    await rig.restart()
    await button(page, 'Discard').click()
    await expect(page.locator('.tile')).toHaveCount(0)
    await expect(note).toHaveCount(0)
  })
})
