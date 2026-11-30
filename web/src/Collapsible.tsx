import { useId, useState, type ReactNode } from 'react'
import { readCollapsed, writeCollapsed } from './prefs'

/**
 * An explanation block with a title that folds it away. The folded state is
 * remembered per browser under `storageKey`. `alwaysOpen` (first run, nothing
 * set up yet) shows it unframed and without the toggle.
 */
export function Collapsible({ title, storageKey, alwaysOpen = false, children }: {
  title: string
  storageKey: string
  alwaysOpen?: boolean
  children: ReactNode
}) {
  const [collapsed, setCollapsed] = useState(() => readCollapsed(storageKey))
  const id = useId()
  const open = alwaysOpen || !collapsed
  const toggle = () => {
    setCollapsed(!collapsed)
    writeCollapsed(storageKey, !collapsed)
  }
  return (
    <section className={alwaysOpen ? 'howto first' : 'howto'} aria-labelledby={`${id}t`}>
      <h2 id={`${id}t`} className="howto-title">
        {alwaysOpen ? title : (
          <button className="howto-toggle" aria-expanded={open} aria-controls={`${id}b`} onClick={toggle}>{title}</button>
        )}
      </h2>
      {open && <div id={`${id}b`} className="howto-body">{children}</div>}
    </section>
  )
}
