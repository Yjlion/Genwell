import { useSyncExternalStore } from 'react'

export const apps = [
  { id: 'images', name: 'Images', about: 'Turn an idea into pictures that get checked and fixed.' },
  { id: 'characters', name: 'Characters', about: 'Build someone from a sentence: story, voice and portrait.' },
  { id: 'chat', name: 'Chat', about: 'Talk with your characters, one at a time or in a group.' },
  { id: 'comics', name: 'Comics', about: 'From an idea to finished pages with speech bubbles.' },
] as const
export type AppID = (typeof apps)[number]['id']

/** The address after #: which app, and what is open in it. */
export const go = (app: AppID | 'home', id = '') => { location.hash = app + (id ? '/' + id : '') }

const subscribe = (f: () => void) => { addEventListener('hashchange', f); return () => removeEventListener('hashchange', f) }
export function useRoute(): [string, string] {
  const [app, id = ''] = useSyncExternalStore(subscribe, () => location.hash.slice(1)).split('/')
  return [app, id]
}
