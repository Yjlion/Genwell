// Drives the real Genwell program against the stand-in koboldcpp.
// Build both first: see .github/workflows/build.yml.
// This file starts them; the tests are in the .spec.ts files.
import { test as base, expect, type Page } from '@playwright/test'
import { spawn, type ChildProcess } from 'node:child_process'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'

const exe = process.platform === 'win32' ? '.exe' : ''
const bin = resolve('..', 'dist', 'genwell-test' + exe)
const fakeBin = resolve('..', 'dist', 'fakekobold' + exe)
const shots = process.env.SHOTS

export type Rig = { page: Page; data: string; fake: string; restart: () => Promise<void>; options: (o: object) => Promise<void>; cloud: (o: object) => Promise<void>; requests: () => Promise<{ images: any[]; chats: any[]; cloud: { path: string; body: any }[] | null; extras: any[] }>; shot: (name: string) => Promise<void> }

const freePort = () => new Promise<number>((ok) => {
  const s = createServer().listen(0, '127.0.0.1', () => { const { port } = s.address() as { port: number }; s.close(() => ok(port)) })
})
const firstLine = (p: ChildProcess) => new Promise<string>((ok, no) => {
  p.stdout!.once('data', (d) => ok(String(d).trim()))
  p.once('exit', (c) => no(new Error('exited with ' + c)))
})

export { expect }
export const test = base.extend<{ model: string; step: string; app: string; rig: Rig }>({
  app: ['images', { option: true }], // which one is open at the start
  model: ['juggernautXL_v9', { option: true }],
  step: ['8ms', { option: true }],
  rig: async ({ page, model, step, app: opened }, use) => {
    const port = await freePort()
    const fake = `http://127.0.0.1:${port}`
    const kobold = spawn(fakeBin, ['-addr', `127.0.0.1:${port}`, '-model', model, '-step', step])
    const data = mkdtempSync(join(tmpdir(), 'genwell-'))
    writeFileSync(join(data, 'settings.json'), JSON.stringify({ url: fake, autoCheck: true, app: opened }))
    const begin = () => spawn(bin, ['-no-window', '-data', data], { env: { ...process.env, GENWELL_TEST_CLOUD: fake + '/cloud' } })
    const stop = (p: ChildProcess) => new Promise((ok) => { p.once('exit', ok); p.kill() })
    let app = begin()
    const errors: string[] = []
    page.on('pageerror', (e) => errors.push(String(e)))
    page.on('console', (m) => m.type() === 'error' && !/status of 422/.test(m.text()) && errors.push(m.text() + ' ' + m.location().url))
    await page.goto(await firstLine(app))
    await expect(page.getByRole('button', { name: 'Connection' }).or(page.getByTitle('Connection'))).toContainText(model, { timeout: 15_000 })
    await use({
      page, data, fake,
      restart: async () => {
        await page.goto('about:blank')
        await stop(app)
        app = begin()
        await page.goto(await firstLine(app))
      },
      options: async (o) => { await fetch(fake + '/_test/options', { method: 'POST', body: JSON.stringify(o) }) },
      cloud: async (o) => { await fetch(fake + '/_test/cloud', { method: 'POST', body: JSON.stringify(o) }) },
      requests: async () => { const r = await (await fetch(fake + '/_test/requests')).json(); return { ...r, images: r.images ?? [], chats: r.chats ?? [] } },
      shot: async (name) => { if (shots) await page.screenshot({ path: join(shots, name + '.png') }) },
    })
    const seen = [...errors] // stopping the program below causes network errors
    await Promise.all([app, kobold].map(stop))
    rmSync(data, { recursive: true, force: true })
    expect(seen).toEqual([])
  },
})

