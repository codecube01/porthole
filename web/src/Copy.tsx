import { useEffect, useRef, useState, type RefObject } from 'react'
import { useT } from './lang'

/** Copy to the clipboard; when that fails, select the text so Cmd+C works. */
function useCopy(text: string) {
  const [state, setState] = useState<'idle' | 'done' | 'failed'>('idle')
  const el = useRef<HTMLElement>(null)
  const timer = useRef<ReturnType<typeof setTimeout>>()
  useEffect(() => () => clearTimeout(timer.current), [])
  useEffect(() => setState('idle'), [text])
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text)
      setState('done')
      clearTimeout(timer.current)
      timer.current = setTimeout(() => setState('idle'), 1500)
    } catch {
      setState('failed')
      if (el.current) {
        const range = document.createRange()
        range.selectNodeContents(el.current)
        const sel = window.getSelection()
        sel?.removeAllRanges()
        sel?.addRange(range)
      }
    }
  }
  return { state, copy, el }
}

function CopyButton({ state, onClick, disabled, label }: { state: string; onClick: () => void; disabled?: boolean; label?: string }) {
  const { t } = useT()
  return (
    <button type="button" className="btn" onClick={onClick} disabled={disabled} aria-label={label}>
      {state === 'done' ? t.common.copied : t.common.copy}
    </button>
  )
}

/** One command on a line with a Copy button. `muted` greys out an example that can't be copied yet. */
export function CopyLine({ text, muted, label }: { text: string; muted?: boolean; label?: string }) {
  const { t } = useT()
  const { state, copy, el } = useCopy(text)
  return (
    <>
      <div className={muted ? 'cx-cmd muted' : 'cx-cmd'}>
        <code ref={el as RefObject<HTMLElement>}>{text}</code>
        <CopyButton state={state} onClick={copy} disabled={muted || !text} label={label} />
      </div>
      {state === 'failed' && <p className="error" role="alert">{t.common.copyFailed}</p>}
    </>
  )
}

/** A multi-line snippet with a Copy button. */
export function CopySnippet({ text, label }: { text: string; label?: string }) {
  const { t } = useT()
  const { state, copy, el } = useCopy(text)
  return (
    <div className="cx-snippet">
      <pre ref={el as RefObject<HTMLPreElement>}>{text}</pre>
      <CopyButton state={state} onClick={copy} disabled={!text} label={label} />
      {state === 'failed' && <p className="error" role="alert">{t.common.copyFailed}</p>}
    </div>
  )
}
