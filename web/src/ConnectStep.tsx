import { useId, useState, type ReactNode } from 'react'
import { useT } from './lang'
import { readStepMode, writeStepMode, type StepMode } from './prefs'

/** One section of the Connect page: what it covers on the left, its steps on the right. */
export function Source({ id, title, text, covers, children }: {
  id: string
  title: string
  text: ReactNode
  covers?: string[]
  children: ReactNode
}) {
  return (
    <section className="cx-source" aria-labelledby={id}>
      <header>
        <h2 id={id}>{title}</h2>
        <p>{text}</p>
        {covers && covers.length > 0 && (
          <ul className="cx-covers">{covers.map((c) => <li key={c}>{c}</li>)}</ul>
        )}
      </header>
      <div className="cx-body">{children}</div>
    </section>
  )
}

/**
 * A numbered step. With `modeKey` it gets an Automatically | Manually switch
 * whose choice is remembered per step; `head` sits above both panes.
 */
export function Step({ n, title, done = false, modeKey, head, auto, manual, children }: {
  n: number
  title: string
  done?: boolean
  modeKey?: string
  head?: ReactNode
  auto?: ReactNode
  manual?: ReactNode
  children?: ReactNode
}) {
  const { t } = useT()
  const [mode, setMode] = useState<StepMode>(() => (modeKey ? readStepMode(modeKey) : 'auto'))
  const id = useId()
  const pick = (m: StepMode) => {
    setMode(m)
    if (modeKey) writeStepMode(modeKey, m)
  }
  return (
    <div className={done ? 'cx-step done' : 'cx-step'}>
      <span className="cx-num" aria-hidden="true">{done ? '✓' : n}</span>
      <div className="cx-step-main">
        <div className="cx-step-head">
          <h3 id={`${id}t`}>{done && <span className="sr-only">{t.connect.done}</span>}{title}</h3>
          {modeKey && (
            <div className="cx-mode" role="group" aria-label={t.connect.way}>
              <button type="button" aria-pressed={mode === 'auto'} onClick={() => pick('auto')}>{t.connect.auto}</button>
              <button type="button" aria-pressed={mode === 'manual'} onClick={() => pick('manual')}>{t.connect.manual}</button>
            </div>
          )}
        </div>
        {head}
        {modeKey ? (
          // both stay mounted so a half-done Auto pane survives a look at Manual
          <>
            <div className="cx-pane" hidden={mode !== 'auto'}>{auto}</div>
            <div className="cx-pane" hidden={mode !== 'manual'}>{manual}</div>
          </>
        ) : (
          <div className="cx-pane">{children}</div>
        )}
      </div>
    </div>
  )
}
