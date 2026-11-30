/** Sequence counter: only the response of the most recent request may be applied. */
export function latestGuard() {
  let seq = 0
  return {
    next: () => ++seq,
    isLatest: (id: number) => id === seq,
  }
}
