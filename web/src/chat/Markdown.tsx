import { memo, type ReactNode } from 'react'
import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import { attempt, say } from '../api'

export const copy = (text: string) => attempt(async () => { await navigator.clipboard.writeText(text); say('Copied') })

/** Has the browser save something that exists only in the window. */
export function save(data: Blob, name: string) {
  const a = document.createElement('a')
  a.href = URL.createObjectURL(data)
  a.download = name
  a.click()
  setTimeout(() => URL.revokeObjectURL(a.href), 10_000)
}

const endings: Record<string, string> = {
  python: 'py', javascript: 'js', typescript: 'ts', bash: 'sh', shell: 'sh', sh: 'sh', markdown: 'md', csharp: 'cs', 'c++': 'cpp', rust: 'rs', ruby: 'rb', kotlin: 'kt',
  golang: 'go', yaml: 'yml', powershell: 'ps1', text: 'txt', plaintext: 'txt', perl: 'pl',
}

/** The language and the text of a code block. */
function parts(node: any): [string, string] {
  const code = node?.children?.[0]
  const lang = (code?.properties?.className ?? []).map(String).find((c: string) => c.startsWith('language-'))?.slice(9) ?? ''
  return [lang, (code?.children ?? []).map((c: { value?: string }) => c.value ?? '').join('')]
}

function Code({ node, children }: { node?: unknown; children?: ReactNode }) {
  const [lang, text] = parts(node)
  const known = lang.toLowerCase()
  const ending = endings[known] ?? (/^[a-z0-9]{1,5}$/.test(known) ? known : 'txt')
  return (
    <div className="code">
      <header><small>{lang || 'Text'}</small><span className="grow" />
        <button className="quiet small" onClick={() => copy(text)}>Copy code</button>
        <button className="quiet small" onClick={() => save(new Blob([text], { type: 'text/plain' }), 'code.' + ending)}>Download code</button>
      </header>
      <pre tabIndex={0}>{children}</pre>
    </div>
  )
}

const plugins = [remarkGfm]
const components = {
  a: ({ href, children }: { href?: string; children?: ReactNode }) => (/^(https?|mailto):/i.test(href ?? '') ? <a href={href} target="_blank" rel="noreferrer">{children}</a> : <>{children}</>),
  // Loading a picture would tell its server that this was read.
  img: ({ src, alt }: { src?: unknown; alt?: string }) => (typeof src === 'string' && /^https?:/i.test(src) ? <a href={src} target="_blank" rel="noreferrer">{alt || src}</a> : <>{alt}</>),
  pre: Code,
  table: ({ children }: { children?: ReactNode }) => <div className="table"><table>{children}</table></div>,
}

/** An answer with headings, lists, tables and code. HTML in it is shown as text. */
export const Markdown = memo(function Markdown({ text }: { text: string }) {
  return <div className="md"><ReactMarkdown remarkPlugins={plugins} components={components}>{text}</ReactMarkdown></div>
})
