// Tests of Chat: the regular one, without characters.
import type { Page } from '@playwright/test'
import { readFileSync } from 'node:fs'
import { expect, test } from './rig'

// A microphone that beeps, and nobody has to allow it.
test.use({ app: 'chat', launchOptions: { executablePath: process.env.CHROMIUM || undefined, args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream'] } })

const button = (p: Page, name: string | RegExp) => p.getByRole('button', { name, exact: typeof name === 'string' })
const box = (p: Page) => p.getByLabel('Your message')
const answer = (p: Page) => p.getByRole('article', { name: 'Answer' }).last()
const attach = (p: Page, ...files: { name: string; mimeType: string; buffer: Buffer }[]) => p.getByLabel('Files to attach').setInputFiles(files)
const idle = (p: Page) => expect(button(p, 'Regenerate')).toBeVisible()

async function ask(p: Page, text: string) {
  await box(p).fill(text)
  await box(p).press('Enter')
  await expect(p.getByRole('article', { name: 'You' }).getByText(text)).toBeVisible()
  await idle(p)
}

function wav() {
  const b = Buffer.alloc(44 + 16000)
  b.write('RIFF'); b.writeUInt32LE(36 + 16000, 4); b.write('WAVEfmt ', 8)
  b.writeUInt32LE(16, 16); b.writeUInt16LE(1, 20); b.writeUInt16LE(1, 22); b.writeUInt32LE(8000, 24); b.writeUInt32LE(16000, 28); b.writeUInt16LE(2, 32); b.writeUInt16LE(16, 34)
  b.write('data', 36); b.writeUInt32LE(16000, 40)
  for (let i = 0; i < 8000; i++) b.writeInt16LE(Math.round(4000 * Math.sin(i / 5)), 44 + i * 2)
  return b
}

function pdf(text: string) {
  const stream = `BT /F1 24 Tf 40 100 Td (${text}) Tj ET`
  const parts = ['<</Type/Catalog/Pages 2 0 R>>', '<</Type/Pages/Kids[3 0 R]/Count 1>>', '<</Type/Page/Parent 2 0 R/MediaBox[0 0 400 200]/Contents 4 0 R/Resources<</Font<</F1 5 0 R>>>>>>',
    `<</Length ${stream.length}>>stream\n${stream}\nendstream`, '<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>']
  let out = '%PDF-1.4\n'
  const at = parts.map((p, i) => { const n = out.length; out += `${i + 1} 0 obj${p}endobj\n`; return n })
  const start = out.length
  out += `xref\n0 6\n0000000000 65535 f \n${at.map((n) => String(n).padStart(10, '0') + ' 00000 n \n').join('')}trailer<</Size 6/Root 1 0 R>>\nstartxref\n${start}\n%%EOF`
  return Buffer.from(out)
}

test('ask, regenerate, ask again, save and delete', async ({ rig }) => {
  const { page, shot } = rig
  await expect(button(page, 'Send')).toBeDisabled()
  await ask(page, 'When can we sail?')
  await expect(page).toHaveURL(/#chat\/\w+/)
  await expect(answer(page).getByRole('heading', { name: 'Two ways to do it' })).toBeVisible()
  await expect(answer(page).getByRole('cell', { name: '06:12' })).toBeVisible()
  await expect(answer(page).getByRole('link', { name: 'the tide tables' })).toHaveAttribute('target', '_blank')
  const code = page.waitForEvent('download')
  await button(page, 'Download code').click()
  expect((await code).suggestedFilename()).toBe('code.py')
  expect(readFileSync(await (await code).path(), 'utf8')).toContain('cast off')
  await button(page, 'Regenerate').click()
  await expect(answer(page)).toContainText('2 of 2')
  await expect(answer(page)).toContainText('answer 2')
  await button(page, 'Previous version').click()
  await expect(answer(page)).toContainText('answer 1')
  await ask(page, 'And back?')
  page.on('dialog', (d) => d.accept())
  await page.getByRole('article', { name: 'You' }).first().getByRole('button', { name: 'Edit' }).click()
  await page.getByLabel('Edit message').fill('When can we row?')
  await button(page, 'Save and ask again').click()
  await expect(page.getByText('And back?')).toHaveCount(0)
  await expect(answer(page)).toContainText('to "When can we row?"')
  await idle(page)

  await button(page, 'Chat settings').click()
  await page.getByLabel('Title').fill('Plans')
  await page.getByLabel('Instructions').fill('Talk like a sailor.')
  await page.getByLabel('Voice for reading aloud').selectOption('cheery')
  await shot('extra/chat-settings')
  await button(page, 'Close').click()
  await expect(page.getByRole('navigation', { name: 'Chats' })).toContainText('Plans')
  await ask(page, 'One more thing')
  expect((await rig.requests()).chats.at(-1).messages[0].content).toContain('Talk like a sailor.')
  const all = page.waitForEvent('download')
  await page.getByRole('link', { name: 'Download chat' }).click()
  expect((await all).suggestedFilename()).toBe('plans.md')
  expect(readFileSync(await (await all).path(), 'utf8')).toContain('## You\n\nWhen can we row?')

  // What is not sent yet stays with its chat.
  await box(page).fill('Half a thought')
  await page.getByRole('link', { name: 'New chat' }).click()
  await expect(box(page)).toHaveValue('')
  await page.getByRole('link', { name: /Plans/ }).click()
  await expect(box(page)).toHaveValue('Half a thought')
  await page.reload()
  await expect(page.getByText('One more thing').first()).toBeVisible()
  await button(page, 'Chat settings').click()
  await button(page, 'Delete chat').click()
  await expect(page.getByRole('navigation', { name: 'Chats' }).getByRole('link')).toHaveCount(0)
  await expect(page.getByText('What can I help with?')).toBeVisible()
})

test('attach a picture, text and a PDF, then draw', async ({ rig }) => {
  const { page, shot } = rig
  const png = Buffer.from(await page.evaluate(() => {
    const c = Object.assign(document.createElement('canvas'), { width: 640, height: 420 })
    const x = c.getContext('2d')!
    x.fillStyle = '#7fb2d9'; x.fillRect(0, 0, 640, 420); x.fillStyle = '#28536b'; x.fillRect(0, 260, 640, 160)
    x.fillStyle = '#c8553d'; x.beginPath(); x.moveTo(320, 80); x.lineTo(420, 260); x.lineTo(320, 260); x.fill()
    return c.toDataURL('image/png').split(',')[1]
  }), 'base64')
  await attach(page, { name: 'boat.png', mimeType: 'image/png', buffer: png }, { name: 'log.csv', mimeType: 'text/csv', buffer: Buffer.from('day,miles\n1,40') },
    { name: 'chart.pdf', mimeType: 'application/pdf', buffer: pdf('Mind the northern reef') })
  await expect(page.getByRole('list', { name: 'Attached' }).getByRole('listitem')).toHaveCount(3)
  await expect(button(page, 'Remove chart.pdf')).toBeEnabled()
  await shot('extra/chat-attached')
  await ask(page, 'What do these say?')
  const sent = JSON.stringify((await rig.requests()).chats.at(-1).messages)
  for (const want of ['data:image/jpeg;base64', 'day,miles', 'Mind the northern reef']) expect(sent).toContain(want)
  await expect(page.getByRole('img', { name: 'boat.png' })).toBeVisible()
  await page.getByRole('log').evaluate((l) => l.scrollTo(0, 0))
  await shot('chat')
  const file = page.waitForEvent('download')
  await page.getByRole('link', { name: /chart\.pdf/ }).click()
  expect((await file).suggestedFilename()).toBe('chart.pdf')
  await button(page, 'Open boat.png').click()
  await expect(page.getByRole('dialog', { name: 'boat.png' })).toBeVisible()
  await button(page, 'Close').click()

  await button(page, 'Draw').click()
  await page.getByLabel('Shape').selectOption('landscape')
  await box(page).fill('A harbour at dawn')
  await box(page).press('Enter')
  await expect(page.getByRole('img', { name: 'The drawn picture' })).toBeVisible({ timeout: 20_000 })
  await expect(button(page, 'Draw')).toHaveAttribute('aria-pressed', 'false')
  const pic = page.waitForEvent('download')
  await page.getByRole('link', { name: 'Download picture' }).click()
  expect((await pic).suggestedFilename()).toBe('A harbour at dawn.png')
  await shot('extra/chat-drawn')

  // Change a picture instead.
  await attach(page, { name: 'boat.png', mimeType: 'image/png', buffer: png })
  await expect(button(page, 'Remove boat.png')).toBeEnabled()
  await button(page, 'Draw').click()
  await box(page).fill('Make it night')
  await button(page, 'Send').click()
  await expect(page.getByRole('img', { name: 'The drawn picture' })).toHaveCount(2, { timeout: 20_000 })
  await button(page, 'Jobs').click()
  await expect(page.getByLabel('Completed')).toContainText('New version, Chat')
  await button(page, 'Close').click()

  await attach(page, { name: 'x.exe', mimeType: 'application/octet-stream', buffer: Buffer.from('MZ\0\0') })
  await expect(button(page, 'Remove x.exe')).toBeEnabled()
  await box(page).fill('Run it')
  await button(page, 'Send').click()
  await expect(page.getByRole('alert')).toContainText('cannot be read')
  await expect(box(page)).toHaveValue('Run it') // nothing is lost
  await attach(page, { name: 'empty.pdf', mimeType: 'application/pdf', buffer: pdf('') })
  await expect(page.getByRole('alert')).toContainText('no text that can be read')
})

test('listen, dictate, read aloud and search the web', async ({ rig }) => {
  const { page, shot } = rig
  await attach(page, { name: 'memo.wav', mimeType: 'audio/wav', buffer: wav() })
  await expect(button(page, 'Remove memo.wav')).toBeEnabled()
  await button(page, 'Search the web').click()
  await button(page, 'Send').click()
  await idle(page)
  await expect(page.getByText('“When is high tide today?”')).toBeVisible()
  await expect(answer(page).getByLabel('Sources')).toContainText('Searched the web for “tide times harbour today”')
  await expect(answer(page).getByLabel('Sources').getByRole('link', { name: 'Tide tables' })).toHaveAttribute('href', 'https://tides.example/today')
  await expect(answer(page).getByLabel('Sources').getByRole('listitem')).toHaveCount(2)
  await expect(button(page, 'Search the web')).toHaveAttribute('aria-pressed', 'true') // until it is switched off
  await button(page, 'Search the web').click()

  await button(page, 'Dictate').click()
  await expect(page.getByText(/Recording 0:01/)).toBeVisible()
  await shot('extra/chat-recording')
  await button(page, 'Write it down').click()
  await expect(box(page)).toHaveValue('When is high tide today?')
  await button(page, 'Record').click()
  await expect(page.getByText(/Recording 0:01/)).toBeVisible()
  await button(page, 'Attach recording').click()
  await expect(page.getByRole('list', { name: 'Attached' })).toContainText('Recording')
  await button(page, /^Remove Recording/).click()
  await button(page, 'Dictate').click()
  await button(page, 'Cancel').click()
  await expect(button(page, 'Dictate')).toBeEnabled()

  await button(page, 'Read aloud').click()
  const player = page.getByLabel('Read aloud')
  await expect(player).toBeVisible()
  await expect.poll(() => player.evaluate((a) => (a as HTMLAudioElement).duration)).toBeGreaterThan(0.3)
  const sound = page.waitForEvent('download')
  await page.getByRole('link', { name: 'Download sound' }).click()
  expect((await sound).suggestedFilename()).toBe('answer.wav')
  await shot('extra/chat-sound')
  const paths = (await rig.requests()).extras.map((e) => e.path)
  expect(new Set(paths)).toEqual(new Set(['/api/extra/transcribe', '/api/extra/websearch', '/api/extra/tts']))
})

test('what koboldcpp cannot do is off, and says why', async ({ rig }) => {
  const { page } = rig
  await rig.options({ NoVision: true, NoVoice: true, NoSearch: true })
  await expect(button(page, 'Search the web')).toBeDisabled({ timeout: 10_000 })
  await expect(button(page, 'Dictate')).toBeDisabled()
  await expect(button(page, 'Record')).toHaveAttribute('title', /speech-to-text/)
  await attach(page, { name: 'memo.wav', mimeType: 'audio/wav', buffer: wav() })
  await box(page).fill('What is this?')
  await expect(page.getByText('Nothing here can listen to sound.')).toBeVisible()
  await expect(button(page, 'Send')).toBeDisabled()
  await button(page, 'Remove memo.wav').click()
  await button(page, 'Send').click()
  await idle(page)
  await expect(button(page, 'Read aloud')).toBeDisabled()
  await rig.options({ NoText: true })
  await expect(page.getByText('Chatting needs a text model')).toBeVisible({ timeout: 10_000 })
})

test.describe('slow answers', () => {
  test.use({ step: '40ms' })
  test('stop, try again, and look at it in the dark and on a phone', async ({ rig }) => {
    const { page, shot } = rig
    await box(page).fill('Tell me everything')
    await box(page).press('Enter')
    await expect(answer(page)).toContainText('Two ways')
    await button(page, 'Stop').click()
    await idle(page)
    await expect(answer(page)).not.toContainText('tide tables')
    await answer(page).getByRole('button', { name: 'Delete' }).evaluate((b) => { window.confirm = () => true; (b as HTMLElement).click() })
    await button(page, 'Try again').click()
    await expect(answer(page)).toContainText('tide tables', { timeout: 20_000 })
    await idle(page)
    await page.emulateMedia({ colorScheme: 'dark' })
    await shot('extra/dark-chat')
    await page.setViewportSize({ width: 400, height: 800 })
    await expect(button(page, 'Send')).toBeInViewport()
    await shot('extra/narrow-chat')
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(400)
  })
})
