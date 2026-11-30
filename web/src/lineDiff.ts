// A line diff for the "what will change" preview before a settings file is
// written. Files are small; a plain LCS table is enough.

export type DiffLine = { kind: 'same' | 'add' | 'del'; text: string }
export type DiffView = DiffLine | { kind: 'skip'; count: number }

/** Above this many table cells, show the whole old file removed and the new one added. */
const MAX_CELLS = 4_000_000

function lines(text: string): string[] {
  if (text === '') return []
  const out = text.split(/\r?\n/)
  if (out[out.length - 1] === '') out.pop() // a final newline is not an extra empty line
  return out
}

export function lineDiff(before: string, after: string): DiffLine[] {
  const a = lines(before)
  const b = lines(after)
  const n = a.length
  const m = b.length
  if (n * m > MAX_CELLS) {
    return [...a.map((text) => ({ kind: 'del' as const, text })), ...b.map((text) => ({ kind: 'add' as const, text }))]
  }
  // lcs[i][j] = LCS length of a[i:] and b[j:]
  const lcs: Uint32Array[] = Array.from({ length: n + 1 }, () => new Uint32Array(m + 1))
  for (let i = n - 1; i >= 0; i--) {
    for (let j = m - 1; j >= 0; j--) {
      lcs[i][j] = a[i] === b[j] ? lcs[i + 1][j + 1] + 1 : Math.max(lcs[i + 1][j], lcs[i][j + 1])
    }
  }
  const out: DiffLine[] = []
  let i = 0
  let j = 0
  while (i < n && j < m) {
    if (a[i] === b[j]) {
      out.push({ kind: 'same', text: a[i] })
      i++
      j++
    } else if (lcs[i + 1][j] >= lcs[i][j + 1]) {
      out.push({ kind: 'del', text: a[i++] })
    } else {
      out.push({ kind: 'add', text: b[j++] })
    }
  }
  while (i < n) out.push({ kind: 'del', text: a[i++] })
  while (j < m) out.push({ kind: 'add', text: b[j++] })
  return out
}

/** Keeps `context` unchanged lines around each change; longer unchanged runs fold into a skip. */
export function withContext(diff: DiffLine[], context = 2): DiffView[] {
  const near = diff.map(() => false)
  diff.forEach((d, i) => {
    if (d.kind === 'same') return
    for (let k = Math.max(0, i - context); k <= Math.min(diff.length - 1, i + context); k++) near[k] = true
  })
  const out: DiffView[] = []
  let skipped = 0
  diff.forEach((d, i) => {
    if (d.kind !== 'same' || near[i]) {
      if (skipped) out.push({ kind: 'skip', count: skipped })
      skipped = 0
      out.push(d)
    } else {
      skipped++
    }
  })
  if (skipped) out.push({ kind: 'skip', count: skipped })
  return out
}
