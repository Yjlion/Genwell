import { useEffect } from 'react'
import { attempt, post } from './api'
import type { Theme } from './types'

const key = 'genwell-theme'

/** Picks a rule at the top of style.css. Setting color-scheme from here would not do, because the build replaces light-dark(). */
const show = (t: Theme) => { document.documentElement.dataset.theme = t }

// As last time, until the program has told its settings. Otherwise the window would flash.
try { show((localStorage.getItem(key) ?? '') as Theme) } catch { /* like the system */ }

export function useTheme(theme?: Theme) {
  useEffect(() => {
    if (theme === undefined) return
    show(theme)
    try { localStorage.setItem(key, theme) } catch { /* it may flash next time */ }
  }, [theme])
}

export const setTheme = (theme: Theme) => attempt(() => post('options', { theme }))

/** Switches to the other one of what is on screen now. */
export const otherTheme = (now: Theme) => setTheme((now || (matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark')) === 'light' ? 'dark' : 'light')
