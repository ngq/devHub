import { cell, ids, type Fields } from './expressData'

export function columnName(i: number) {
  let label = ''
  for (let n = i + 1; n > 0; n = Math.floor((n - 1) / 26)) label = String.fromCharCode(65 + (n - 1) % 26) + label
  return label
}

const numeric = /^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:e[+-]?\d+)?$/i
export function numberValue(text: string) {
  return numeric.test(text.trim()) && Number.isFinite(+text) ? +text : undefined
}
export const formatNumber = (n: number) => String(Number(n.toPrecision(14)))
export function summary(values: string[]) {
  let count = 0, sum = 0, min = Infinity, max = -Infinity
  for (const v of values) {
    const n = numberValue(v)
    if (n === undefined) continue
    count++
    sum += n
    min = Math.min(min, n)
    max = Math.max(max, n)
  }
  return count ? `计数 ${count} · 合计 ${formatNumber(sum)} · 平均 ${formatNumber(sum / count)} · 最小 ${min} · 最大 ${max}` : '暂无数值'
}

class FormulaError extends Error {}
function fail(message: string): never { throw new FormulaError(message) }
type Scalar = string | number
const refPattern = /^\$?([A-Z]+)\$?([1-9]\d*)$/
function asNumber(v: Scalar) {
  if (typeof v === 'number') return v
  if (!v.trim()) return 0
  return numberValue(v) ?? fail('#VALUE!')
}
function checked(n: number) { return Number.isFinite(n) ? n : fail('#NUM!') }

// A small expression grammar, never JavaScript. A range is legal only as a function
// argument. Each address resolves against source order, never a filtered/sorted view.
function evaluate(text: string, reference: (address: string) => Scalar, range: (a: string, b: string) => Scalar[]): Scalar {
  if (text.length > 2048) fail('#LIMIT!')
  const tokens = text.toUpperCase().match(/\$?[A-Z]+\$?\d+|[A-Z]+|(?:\d+(?:\.\d*)?|\.\d+)(?:E[+-]?\d+)?|\S/g) ?? []
  if (tokens.length > 256) fail('#LIMIT!')
  let pos = 0
  function accept(token: string) {
    if (tokens[pos] !== token) return false
    pos++
    return true
  }
  function call(name: string) {
    const args: Scalar[] = []
    do {
      if (tokens[pos + 1] === ':') {
        const start = tokens[pos]
        pos += 2
        for (const value of range(start, tokens[pos++])) args.push(value)
      } else args.push(expression())
    } while (accept(','))
    if (!accept(')')) fail('#ERROR!')
    if (name === 'ROUND') {
      if (args.length > 2) fail('#ERROR!')
      const digits = asNumber(args[1] ?? 0)
      if (!Number.isInteger(digits) || Math.abs(digits) > 14) fail('#NUM!')
      const scale = 10 ** digits
      return checked(Math.round(asNumber(args[0]) * scale) / scale)
    }
    let count = 0, sum = 0, min = Infinity, max = -Infinity
    for (const arg of args) {
      const value = typeof arg === 'number' ? arg : numberValue(arg)
      if (value === undefined) continue
      sum += value
      count++
      min = Math.min(min, value)
      max = Math.max(max, value)
    }
    switch (name) {
      case 'SUM': return checked(sum)
      case 'COUNT': return count
      case 'AVERAGE': case 'AVG': return count ? checked(sum / count) : fail('#DIV/0!')
      case 'MIN': return count ? min : 0
      case 'MAX': return count ? max : 0
      default: return fail('#NAME?')
    }
  }
  function primary(): Scalar {
    if (accept('(')) {
      const v = expression()
      if (!accept(')')) fail('#ERROR!')
      return v
    }
    const token = tokens[pos++]
    if (!token) fail('#ERROR!')
    if (refPattern.test(token)) return reference(token)
    if (/^[A-Z]+$/.test(token) && accept('(')) return call(token)
    if (numeric.test(token)) return checked(+token)
    return fail('#ERROR!')
  }
  function factor(): Scalar {
    if (accept('-')) return -asNumber(factor())
    if (accept('+')) return asNumber(factor())
    const v = primary()
    return accept('^') ? checked(asNumber(v) ** asNumber(factor())) : v
  }
  function product(): Scalar {
    let v = factor()
    while (tokens[pos] === '*' || tokens[pos] === '/') {
      const op = tokens[pos++]
      const rhs = asNumber(factor())
      if (op === '/' && rhs === 0) fail('#DIV/0!')
      v = checked(op === '*' ? asNumber(v) * rhs : asNumber(v) / rhs)
    }
    return v
  }
  function expression(): Scalar {
    let v = product()
    while (tokens[pos] === '+' || tokens[pos] === '-') {
      const op = tokens[pos++]
      const rhs = asNumber(product())
      v = checked(asNumber(v) + (op === '+' ? rhs : -rhs))
    }
    return v
  }
  const result = expression()
  if (pos !== tokens.length) fail('#ERROR!')
  return result
}

export function sheet(data: Fields, formulas: boolean) {
  // Keep removed addresses reserved so restoring a row or removing a column cannot
  // retarget formulas to another record. A removed reference shows #REF!.
  const allRows = ids(data, 'row', true), allCols = ids(data, 'col', true)
  const rowIndex = new Map<string, number>(), colIndex = new Map<string, number>()
  allRows.forEach((id, i) => { if (!data[`deleted:row:${id}`]) rowIndex.set(id, i) })
  allCols.forEach((id, i) => { if (!data[`deleted:col:${id}`]) colIndex.set(id, i) })
  const rows = [...rowIndex.keys()], cols = [...colIndex.keys()]
  const memo = new Map<string, Scalar | FormulaError>()
  const active = new Set<string>()
  let operations = 0
  function coordinates(address: string) {
    const m = refPattern.exec(address) ?? fail('#REF!')
    let col = 0
    for (const ch of m[1]) col = col * 26 + ch.charCodeAt(0) - 64
    if (!colIndex.has(allCols[col - 1]) || !rowIndex.has(allRows[+m[2] - 1])) fail('#REF!')
    return { c: col - 1, r: +m[2] - 1 }
  }
  function reference(address: string): Scalar {
    const { c, r } = coordinates(address)
    return read(cell(allRows[r], allCols[c]))
  }
  function range(start: string, end: string) {
    const a = coordinates(start), b = coordinates(end)
    const values: Scalar[] = []
    for (let r = Math.min(a.r, b.r); r <= Math.max(a.r, b.r); r++) {
      if (!rowIndex.has(allRows[r])) continue
      for (let c = Math.min(a.c, b.c); c <= Math.max(a.c, b.c); c++) {
        if (colIndex.has(allCols[c])) values.push(read(cell(allRows[r], allCols[c])))
      }
    }
    return values
  }
  function read(key: string): Scalar {
    if (++operations > 100000 || active.size >= 48) fail('#LIMIT!')
    const cached = memo.get(key)
    if (cached instanceof FormulaError) throw cached
    if (cached !== undefined) return cached
    const value = data[key] || ''
    if (!formulas || !value.startsWith('=')) return value
    if (active.has(key)) fail('#CYCLE!')
    active.add(key)
    try {
      const result = evaluate(value.slice(1), reference, range)
      memo.set(key, result)
      return result
    } catch (error) {
      // A depth/work limit belongs to the root query, not the intermediate cell.
      if (error instanceof RangeError) fail('#LIMIT!')
      if (error instanceof FormulaError && error.message !== '#LIMIT!') memo.set(key, error)
      throw error
    } finally { active.delete(key) }
  }
  function display(row: string, col: string) {
    operations = 0
    try {
      const value = read(cell(row, col))
      return typeof value === 'number' ? formatNumber(value) : value
    } catch (error) {
      if (error instanceof FormulaError) return error.message
      throw error
    }
  }
  return { rows, cols, rowIndex, colIndex, display }
}
