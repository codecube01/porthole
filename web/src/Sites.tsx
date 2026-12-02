import { useT } from './lang'

/** The Sites tab (placeholder until the page lands). */
export function Sites() {
  const { t } = useT()
  return (
    <section aria-labelledby="sites-title">
      <div className="page-head">
        <h1 id="sites-title">{t.tabs.Sites}</h1>
      </div>
    </section>
  )
}
