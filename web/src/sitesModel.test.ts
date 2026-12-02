import { describe, expect, it } from 'vitest'
import { groupByTunnel } from './sitesModel'

describe('groupByTunnel', () => {
  it('groups rules by tunnel in first-appearance order, domains in row order', () => {
    expect(groupByTunnel([
      { domain: 'acme.example', profile: 'client-acme' },
      { domain: 'github.com', profile: 'work' },
      { domain: 'acme-cdn.example', profile: 'client-acme' },
    ])).toEqual([
      { profile: 'client-acme', domains: ['acme.example', 'acme-cdn.example'] },
      { profile: 'work', domains: ['github.com'] },
    ])
    expect(groupByTunnel([])).toEqual([])
  })
})
