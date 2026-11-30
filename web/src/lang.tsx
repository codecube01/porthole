import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { DICTS, detectLang, type Dict, type Lang } from './i18n'

const KEY = 'porthole.lang'

function readStored(): string | null {
  try {
    return globalThis.localStorage?.getItem(KEY) ?? null
  } catch {
    return null
  }
}

function store(lang: Lang) {
  try {
    globalThis.localStorage?.setItem(KEY, lang)
  } catch {
    // not remembered; the switch still works for this visit
  }
}

interface LangCtx { t: Dict; lang: Lang; setLang: (l: Lang) => void }

const Ctx = createContext<LangCtx>({ t: DICTS.en, lang: 'en', setLang: () => undefined })

export function LangProvider({ children }: { children: ReactNode }) {
  const [lang, setLangState] = useState<Lang>(() => detectLang(readStored(), globalThis.navigator?.language))
  useEffect(() => {
    document.documentElement.lang = lang
  }, [lang])
  const setLang = useCallback((l: Lang) => {
    setLangState(l)
    store(l)
  }, [])
  const value = useMemo(() => ({ t: DICTS[lang], lang, setLang }), [lang, setLang])
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>
}

/** The active dictionary plus the language switch. */
export function useT(): LangCtx {
  return useContext(Ctx)
}
