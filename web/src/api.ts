import type {
  BrowserBinding, BrowserInfo, FolderMark, LaunchPrefs, Meta, OS, Profile, ProfileConns, ProfileInput, SiteRule, SitesView, Snippets, Source, Status,
} from './types'

export class ApiError extends Error {
  status: number
  /** Parsed JSON error body (extra fields such as `profiles` on a 409), if any. */
  body: Record<string, unknown>
  constructor(status: number, message: string, body: Record<string, unknown> = {}) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.body = body
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const init: RequestInit = { method }
  if (body !== undefined) {
    init.headers = { 'Content-Type': 'application/json' }
    init.body = JSON.stringify(body)
  }
  const res = await fetch(path, init)
  const text = await res.text()
  let data: unknown = undefined
  try {
    data = text ? JSON.parse(text) : undefined
  } catch {
    data = undefined
  }
  if (!res.ok) {
    const msg = (data as { error?: unknown } | undefined)?.error
    const body = data && typeof data === 'object' && !Array.isArray(data) ? (data as Record<string, unknown>) : {}
    throw new ApiError(res.status, typeof msg === 'string' && msg ? msg : `HTTP ${res.status}`, body)
  }
  return data as T
}

const enc = encodeURIComponent

export const getProfiles = () => request<Profile[]>('GET', '/api/profiles')
export const saveProfile = (p: ProfileInput, isNew: boolean) =>
  isNew ? request<Profile>('POST', '/api/profiles', p) : request<Profile>('PUT', `/api/profiles/${enc(p.name)}`, p)
export const deleteProfile = (name: string) => request<{ deleted: string }>('DELETE', `/api/profiles/${enc(name)}`)
export const checkProfile = (name: string) => request<Status>('POST', `/api/profiles/${enc(name)}/check`)
export const getConnections = (name: string) => request<ProfileConns>('GET', `/api/profiles/${enc(name)}/connections`)
export const getSnippets = (name: string) => request<Snippets>('GET', `/api/profiles/${enc(name)}/snippets`)
export const getLaunch = (name: string, browser: string, os: OS) =>
  request<{ command: string }>('GET', `/api/profiles/${enc(name)}/launch?browser=${enc(browser)}&os=${enc(os)}`)
export const saveLaunch = (name: string, prefs: LaunchPrefs & { browser: string }) =>
  request<Profile>('PUT', `/api/profiles/${enc(name)}/launch`, prefs)

export const getSources = () => request<Source[]>('GET', '/api/sources')
export const addSource = (raw: string, name?: string, refreshHours?: number) =>
  request<Source>('POST', '/api/sources', { raw, name: name ?? '', refresh_hours: refreshHours ?? 0 })
export const refreshSource = (id: string) => request<Source>('POST', `/api/sources/${enc(id)}/refresh`)
export const deleteSource = (id: string) => request<{ deleted: string }>('DELETE', `/api/sources/${enc(id)}`)

export const getBrowsers = () => request<BrowserBinding[]>('GET', '/api/browsers')
export const deleteBrowser = (label: string) => request<{ deleted: string }>('DELETE', `/api/browsers/${enc(label)}`)
export const getLogs = () => request<{ lines: string[] }>('GET', '/api/logs')
export const getMeta = () => request<Meta>('GET', '/api/meta')
export const getBrowserList = () => request<BrowserInfo[]>('GET', '/api/browsers-list')
export const getFolders = () => request<FolderMark[]>('GET', '/api/folders')
export const forgetTerminalFolder = (path: string) => request<{ deleted: string }>('DELETE', `/api/folders?path=${enc(path)}`)

export const getSites = () => request<SitesView>('GET', '/api/sites')
/** Replaces the whole rule set; domains may be raw input (the server normalizes them). */
export const saveSites = (sites: SiteRule[], def: string) => request<SitesView>('PUT', '/api/sites', { sites, default: def })
