import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, deleteBrowser, getProfiles, saveProfile } from './api'

function mockFetch(status: number, body: unknown) {
  const f = vi.fn(async () => new Response(JSON.stringify(body), { status }))
  vi.stubGlobal('fetch', f)
  return f
}

afterEach(() => vi.unstubAllGlobals())

describe('api', () => {
  it('throws ApiError with the server message on non-2xx', async () => {
    mockFetch(400, { error: 'port 1080 used by office' })
    const err = await getProfiles().catch((e) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect(err.status).toBe(400)
    expect(err.message).toBe('port 1080 used by office')
  })

  it('returns the parsed body on 200', async () => {
    mockFetch(200, [{ name: 'office' }])
    expect(await getProfiles()).toEqual([{ name: 'office' }])
  })

  it('sends JSON content type with a body, POST for new and PUT for existing', async () => {
    const f = mockFetch(200, { name: 'office' })
    const p = { name: 'office', ports: [1080], mode: 'node', nodes: [], expected_ip: [], no_proxy: [] }
    await saveProfile(p, true)
    await saveProfile(p, false)
    const calls = f.mock.calls as unknown as [string, RequestInit][]
    expect(calls[0][0]).toBe('/api/profiles')
    expect(calls[0][1].method).toBe('POST')
    expect(new Headers(calls[0][1].headers).get('Content-Type')).toBe('application/json')
    expect(calls[1][0]).toBe('/api/profiles/office')
    expect(calls[1][1].method).toBe('PUT')
  })

  it('falls back to a generic message when the error body is not JSON', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response('boom', { status: 502 })))
    const err = await getProfiles().catch((e) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect(err.message).toBe('HTTP 502')
  })

  it('deletes a browser binding by its encoded label', async () => {
    const f = mockFetch(200, { deleted: 'work chrome' })
    expect(await deleteBrowser('work chrome')).toEqual({ deleted: 'work chrome' })
    const calls = f.mock.calls as unknown as [string, RequestInit][]
    expect(calls[0][0]).toBe('/api/browsers/work%20chrome')
    expect(calls[0][1].method).toBe('DELETE')
  })

  it('keeps the parsed error body (e.g. profiles on a 409)', async () => {
    mockFetch(409, { error: 'source is used by profiles', profiles: ['office'] })
    const err = await getProfiles().catch((e) => e)
    expect(err.status).toBe(409)
    expect(err.body.profiles).toEqual(['office'])
  })
})
