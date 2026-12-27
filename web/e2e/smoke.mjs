// Starts a release file the way a person would, from a fresh folder and from
// a read-only one, and checks that the window opens, a second start reuses the
// running program, and closing the window quits it.
// Usage: node e2e/smoke.mjs path/to/genwell
import { execFileSync, spawn, spawnSync } from 'node:child_process'
import { chmodSync, copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, realpathSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, join, resolve } from 'node:path'

const win = process.platform === 'win32'
const source = resolve(process.argv[2])
const sleep = (ms) => new Promise((ok) => setTimeout(ok, ms))
async function until(what, seconds, f) {
  for (const end = Date.now() + seconds * 1000; Date.now() < end; await sleep(300)) {
    try { const v = await f(); if (v) return v } catch { /* not yet */ }
  }
  throw new Error('timed out: ' + what)
}

async function call(data, path, body) {
  const { Addr, Token } = JSON.parse(readFileSync(join(data, 'running.json'), 'utf8'))
  const hello = await fetch(`http://${Addr}/?t=${Token}`, { redirect: 'manual' })
  const headers = { cookie: hello.headers.get('set-cookie').split(';')[0], 'Content-Type': 'application/json' }
  return (await fetch(`http://${Addr}/api/${path}`, { headers, method: body ? 'POST' : 'GET', body: body && JSON.stringify(body) })).json()
}
const status = (data) => call(data, 'status')

// Only the browser that uses this test's own profile folder.
function closeWindow(profile) {
  if (win) execFileSync('powershell', ['-NoProfile', '-Command', `Get-CimInstance Win32_Process | Where-Object { $_.CommandLine -like '*${profile}*' -and $_.Name -ne 'powershell.exe' } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }`])
  else spawnSync('pkill', ['-f', '--', '--user-data-dir=' + profile])
}

async function run(readOnly) {
  const root = realpathSync.native(mkdtempSync(join(tmpdir(), 'genwell-smoke-')))
  const folder = join(root, 'usb disk') // spaces are common in real paths
  const config = join(root, 'config')
  mkdirSync(folder)
  mkdirSync(config)
  const exe = join(folder, basename(source))
  copyFileSync(source, exe)
  chmodSync(exe, 0o755)
  if (readOnly) win ? execFileSync('icacls', [folder, '/deny', `${process.env.USERNAME}:(OI)(CI)(WD,AD)`]) : chmodSync(folder, 0o555)
  const env = { ...process.env, XDG_CONFIG_HOME: config, APPDATA: config }
  const data = readOnly ? join(config, 'Genwell') : join(folder, 'genwell-data')

  const app = spawn(exe, [], { env, stdio: 'inherit' })
  let code = null
  app.once('exit', (c) => (code = c))
  try {
    const st = await until('the window to open', 45, async () => { const s = await status(data); return s.windows > 0 && s })
    if (realpathSync.native(st.dataDir) !== realpathSync.native(data)) throw new Error(`data in ${st.dataDir}, expected ${data}`)
    if (readOnly && existsSync(join(folder, 'genwell-data'))) throw new Error('wrote to a read-only folder')
    // One start opens one window, not also a browser tab a little later.
    if (!JSON.parse(readFileSync(join(data, 'running.json'), 'utf8')).Addr.endsWith(':28417')) throw new Error('not on the usual port')
    for (let i = 0; i < 26 && !readOnly; i++) {
      await sleep(1000)
      const { windows } = await status(data)
      if (windows !== 1) throw new Error(`${windows} windows open, expected 1`)
    }
    const again = spawnSync(exe, [], { env, timeout: 15_000 })
    if (again.status !== 0) throw new Error('a second start should hand over and quit')
    if (st.tray) {
      closeWindow(join(data, 'window'))
      await until('the window to close', 25, async () => (await status(data)).windows === 0)
      await sleep(9000) // longer than the grace after which it would quit
      if (code !== null) throw new Error('quit instead of staying in the tray')
      if (spawnSync(exe, [], { env, timeout: 15_000 }).status !== 0) throw new Error('a second start should reopen the window')
      await until('the window to reopen', 45, async () => (await status(data)).windows > 0)
      await call(data, 'options', { quitOnClose: true })
    } else if (win) console.log('warning: no tray icon here, so staying in the tray was NOT tested')
    closeWindow(join(data, 'window'))
    await until('Genwell to quit after its window closed', 25, () => code !== null)
    if (code !== 0) throw new Error('exit code ' + code)
    if (existsSync(join(data, 'running.json'))) throw new Error('running.json left behind')
  } finally {
    if (code === null) app.kill()
  }
  console.log(`ok: ${readOnly ? 'read-only' : 'normal'} folder`)
}

await run(false)
if (process.getuid?.() === 0) console.log('skipped: read-only folder (root can write anywhere)')
else await run(true)
