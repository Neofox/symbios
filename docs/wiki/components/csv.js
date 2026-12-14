// Parses a committed evidence CSV at build time. Numeric cells become numbers.
export function rows(raw) {
  const [header, ...lines] = raw.trim().split(/\r?\n/)
  const fields = header.split(',')
  return lines.map(line => {
    const cells = line.split(',')
    return Object.fromEntries(fields.map((f, i) => {
      const n = Number(cells[i])
      return [f, cells[i] !== '' && Number.isFinite(n) ? n : cells[i]]
    }))
  })
}

export const groupBy = (list, key) => list.reduce((m, r) => {
  const k = typeof key === 'function' ? key(r) : r[key]
  if (!m.has(k)) m.set(k, [])
  m.get(k).push(r)
  return m
}, new Map())

export const fmt = (n, digits = 0) => n.toLocaleString('en-US', { maximumFractionDigits: digits, minimumFractionDigits: digits })

// The latest law in a file whose first column records it.
export const latest = (list, key = 'law') => Math.max(...list.map(r => r[key]))
