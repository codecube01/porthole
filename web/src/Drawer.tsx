import { useEffect, useId, useRef, type ReactNode } from 'react'
import { useT } from './lang'

const FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'

/**
 * A side panel for forms and instructions: right-hand drawer on wide
 * screens, full-screen sheet on narrow ones. Escape and the backdrop close
 * it; focus stays inside while open and returns to the opener afterwards.
 */
export function Drawer({ title, intro, onClose, children, footer }: {
  title: string
  intro?: ReactNode
  onClose: () => void
  children: ReactNode
  footer?: ReactNode
}) {
  const { t } = useT()
  const panel = useRef<HTMLDivElement>(null)
  const close = useRef(onClose)
  close.current = onClose
  const titleId = useId()

  useEffect(() => {
    const opener = document.activeElement as HTMLElement | null
    const el = panel.current
    // an autoFocus field has already taken focus during commit
    if (el && !el.contains(document.activeElement)) el.focus()
    const prevOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'

    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault()
        close.current()
        return
      }
      if (e.key !== 'Tab' || !el) return
      const items = Array.from(el.querySelectorAll<HTMLElement>(FOCUSABLE)).filter((n) => n.offsetParent !== null)
      if (!items.length) return
      const first = items[0]
      const last = items[items.length - 1]
      if (e.shiftKey && (document.activeElement === first || document.activeElement === el)) {
        e.preventDefault()
        last.focus()
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault()
        first.focus()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => {
      window.removeEventListener('keydown', onKey)
      document.body.style.overflow = prevOverflow
      if (opener && document.contains(opener)) opener.focus()
    }
  }, [])

  return (
    <div className="backdrop" onMouseDown={(e) => e.target === e.currentTarget && close.current()}>
      <div ref={panel} className="drawer" role="dialog" aria-modal="true" aria-labelledby={titleId} tabIndex={-1}>
        <header className="drawer-head">
          <h2 id={titleId}>{title}</h2>
          <button type="button" className="btn quiet" onClick={() => close.current()}>{t.common.close}</button>
        </header>
        <div className="drawer-body">
          {intro && <p className="drawer-intro">{intro}</p>}
          {children}
        </div>
        {footer && <footer className="drawer-foot">{footer}</footer>}
      </div>
    </div>
  )
}
