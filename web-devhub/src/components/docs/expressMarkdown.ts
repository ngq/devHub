import type { Node as PMNode } from '@tiptap/pm/model'
import { cell, ids, isGrid, labels, messages, readFields, type Kind } from './expressData'
import { columnName, sheet } from './expressSheet'
import { documentFile, documentFileUrl, inlinePicture, type DocumentScope } from './documentAssets'

export function safeUrl(value: string, page = false) {
  if (!value || value.length > 4096 || /[\s\\]/.test(value)) return ''
  if (page && /^\/docs\/[\w-]+(?:#[\w-]+)?$/.test(value)) return value
  if (!/^https:\/\//i.test(value) || !URL.canParse(value)) return ''
  const url = new URL(value)
  if (url.username || url.password || !url.hostname.includes('.') || /^\d+(?:\.\d+){3}$/.test(url.hostname) || /\.(?:localhost|local)\.?$/.test(url.hostname)) return ''
  return url.href
}

// User text in the Markdown projection must not become markup or break a table row.
function plain(value: string) {
  return (value || '').replace(/[\r\n]+/g, ' ').replace(/[\\`*_[\]<>|~]/g, '\\$&')
}
export function expressText(node: PMNode, scope: DocumentScope = {}, includeImage = true) {
  const kind = node.attrs.kind as Kind
  const { data, conflicts } = readFields(node)
  const heading = labels[kind] || '内容块'
  const lines = [`**${heading}${data.title ? ' · ' + plain(data.title) : ''}**`, '']
  if (kind === 'equation') {
    lines.push('$$', data.latex || '', '$$')
  } else if (isGrid(kind)) {
    const { rows, cols, rowIndex, colIndex, display } = sheet(data, kind === 'sheet')
    const headers = cols.map(col => (kind === 'sheet' ? columnName(colIndex.get(col)!) + ' · ' : '') + plain(data[`col:${col}`]))
    if (kind === 'sheet') headers.unshift('行')
    if (kind === 'database') headers.push('关联记录')
    lines.push(`| ${headers.join(' | ')} |`, `| ${headers.map(() => '---').join(' | ')} |`)
    rows.forEach(row => {
      const cells = cols.map(col => {
        const value = data[cell(row, col)]
        const result = plain(display(row, col))
        return kind === 'sheet' && value?.startsWith('=') ? `${result}（${plain(value)}）` : result
      })
      if (kind === 'sheet') cells.unshift(String(rowIndex.get(row)! + 1))
      if (kind === 'database') {
        const target = data[`relation:${row}`]
        cells.push(!target ? '' : data[`deleted:row:${target}`] ? '关联已移除' : plain(data[cell(target, cols[0])]) || '未命名记录')
      }
      lines.push(`| ${cells.join(' | ')} |`)
    })
  } else if (kind === 'prototype' || kind === 'image') {
    const url = safeUrl(data.url)
    if (documentFile(data.url)) {
      if (includeImage) lines.push(`![${plain(data.title || heading)}](${documentFileUrl(data.url, scope.docId, scope.fileSources)})`, '')
    } else if (inlinePicture.test(data.url)) {
      if (includeImage) lines.push('- 文档内嵌图片')
    } else lines.push(url ? `- 地址：${plain(url)}` : '- 未设置有效地址')
    const page = safeUrl(data.page, true)
    if (page) lines.push(`- 关联页面：${plain(page)}`)
    ids(data, 'pin').forEach((id, i) => lines.push(`- 标注 ${i + 1}（左、上距离 %：${plain(data[`pos:${id}`])}）：${plain(data[`pin:${id}`])}`))
  } else {
    const nodes = ids(data, 'node')
    const name = (id: string) => plain(data[`node:${id}`]) || '未命名'
    if (kind === 'board') {
      lines.push(`- 画布：${plain(data.width) || '680'} × ${plain(data.height) || '320'}（左上角为原点）`)
      for (const id of nodes) lines.push(`- 便签（${plain(data[`pos:${id}`])}）：${name(id)}`)
    } else if (nodes.length) lines.push(`- ${kind === 'sequence' ? '参与者' : '节点'}：${nodes.map(name).join('、')}`)
    messages(data, nodes).forEach((e, i) => lines.push(`- ${i + 1}. ${name(e.from)} → ${name(e.to)}${e.text ? '：' + plain(e.text) : ''}`))
    const strokes = ids(data, 'ink')
    if (strokes.length) lines.push(`- 手绘笔迹：${strokes.length} 笔，以下为路径采样；完整轨迹见白板`)
    strokes.forEach((id, i) => {
      const points = data[`ink:${id}`].split(' ')
      const count = Math.min(12, points.length)
      const sample = Array.from({ length: count }, (_, j) => points[Math.round(j * (points.length - 1) / Math.max(1, count - 1))])
      lines.push(`  - 笔迹 ${i + 1}（${plain(data[`color:${id}`])}）：${plain(sample.join(' → '))}`)
    })
  }
  for (const [key, choices] of conflicts) {
    const versions = choices.map(v => {
      if (key === 'url' && documentFile(v)) return `![图片版本](${documentFileUrl(v, scope.docId, scope.fileSources)})`
      return inlinePicture.test(v) ? '内嵌图片' : plain(v)
    })
    lines.push(`\n协作冲突（${plain(key)}）：${versions.join(' / ')}`)
  }
  return lines.join('\n')
}
