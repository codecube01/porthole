// Entry of demo.html: the real UI on top of the fake API in demoApi.ts.
// Only served by the Vite dev server (`make demo`); not part of the build.
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import '@fontsource-variable/schibsted-grotesk'
import '@fontsource-variable/jetbrains-mono'
import { App } from '../App'
import { LangProvider } from '../lang'
import '../styles.css'
import { demoFetch } from './demoApi'

window.fetch = demoFetch

// demo.html?lang=en|ru picks the language regardless of the browser's (for screenshots)
const lang = new URLSearchParams(location.search).get('lang')
if (lang === 'en' || lang === 'ru') {
  try { localStorage.setItem('porthole.lang', lang) } catch { /* storage blocked: browser language applies */ }
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <LangProvider>
      <App />
    </LangProvider>
  </StrictMode>,
)
