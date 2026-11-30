import { describe, expect, it } from 'vitest'
import { latestGuard } from './latest'

describe('latestGuard', () => {
  it('accepts only the newest request id', () => {
    const g = latestGuard()
    const a = g.next()
    const b = g.next()
    expect(g.isLatest(a)).toBe(false)
    expect(g.isLatest(b)).toBe(true)
  })
  it('an edit (next without request) invalidates in-flight ones', () => {
    const g = latestGuard()
    const a = g.next()
    g.next()
    expect(g.isLatest(a)).toBe(false)
  })
})
