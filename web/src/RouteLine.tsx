import { useT } from './lang'
import type { RouteModel } from './routeModel'
import { statusLabel } from './status'
import type { HealthState } from './types'

/**
 * One profile drawn as a route: your apps → local ports → server → exit.
 * The porthole at the end carries the status color.
 */
export function RouteLine({ name, model, apps, state, pulse, onPulseEnd, onEdit }: {
  name: string
  /** The start of the route: "your apps" or the Chrome profiles bound to it. */
  apps: { label: string; title: string }
  onEdit: () => void
  model: RouteModel
  state: HealthState
  pulse: boolean
  onPulseEnd: () => void
}) {
  const { t } = useT()
  const { hop } = model
  return (
    <div className={model.broken ? 'route broken' : 'route'} role="group" aria-label={t.route.of(name)}>
      <div className="stop apps">
        <span className="mark" aria-hidden="true" />
        <span className="stop-main" title={apps.title || undefined}>{apps.label}</span>
      </div>
      <span className="rule short" aria-hidden="true" />
      <div className="stop ports">
        <span className="mark" aria-hidden="true"><span className="port-node" /></span>
        <span className="stop-main mono"><span className="sr-only">{t.route.localPorts}</span>{model.ports.join('  ')}</span>
      </div>
      <span className="rule after" aria-hidden="true" />
      <div className="stop hop">
        <span className="mark" aria-hidden="true"><span className="hop-node" /></span>
        <span className="stop-main">
          <span className="sr-only">{t.route.server}</span><span className="hop-name" title={hop.label}>{hop.label}</span>
          {hop.protocol && <span className="proto">{hop.protocol}</span>}
        </span>
        {hop.auto && <span className="stop-sub">{hop.auto}</span>}
      </div>
      <span className="rule after" aria-hidden="true" />
      <div className="stop exit">
        <span className="mark">
          <span className={`porthole ${model.tone}${pulse ? ' pulse' : ''}`} role="img" aria-label={statusLabel(state, t)}
            onAnimationEnd={onPulseEnd} />
        </span>
        <span className={model.exitIsIp ? 'stop-main mono ip' : 'stop-main'}><span className="sr-only">{t.route.exit}</span>{model.exit}</span>
        {model.exitNote && <span className="stop-sub">{model.exitNote}</span>}
        {model.suggestExpected && (
          <span className="stop-sub suggest">
            {t.route.suggest} <button type="button" className="linklike" onClick={onEdit}>{t.profiles.edit}</button>
          </span>
        )}
      </div>
    </div>
  )
}
