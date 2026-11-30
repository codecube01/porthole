import type { ReactNode } from 'react'
import { useT } from './lang'

/** The block at the end of a page: what is done, what to do next, and a button to go there. */
export function Next({ done, text, action, onAction }: { done?: ReactNode; text: ReactNode; action?: string; onAction?: () => void }) {
  const { t } = useT()
  return (
    <div className="next-step">
      <p>{done && <>{done} </>}<strong>{t.next.label}</strong> {text}</p>
      {action && onAction && <button type="button" className="btn primary" onClick={onAction}>{action}</button>}
    </div>
  )
}
