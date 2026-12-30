import type { Node as PMNode } from '@tiptap/pm/model'
import type { ComputedRef, InjectionKey, Ref } from 'vue'
import { inject } from 'vue'

export const labels = {
  flow: '业务流程图', sequence: '时序图', state: '状态图', prototype: '原型嵌入', image: '图片标注',
  rules: '业务规则', fields: '字段表', permissions: '权限矩阵', sheet: '电子表格',
  database: '多维表格', board: '在线白板', mind: '思维导图', equation: '数学公式',
}
export type Kind = keyof typeof labels
export type Fields = Record<string, string>
export type Upload = (file: File) => Promise<{ url: string }>
export const context: InjectionKey<{
  data: ComputedRef<Fields>
  kind: ComputedRef<Kind>
  editable: Ref<boolean>
  change: (patch: Fields, expected?: Fields) => void
}> = Symbol('express')
export function useExpress() { return inject(context)! }

export function uid() {
  return Array.from(crypto.getRandomValues(new Uint32Array(3)), n => n.toString(36)).join('')
}

export const isGrid = (kind: Kind) => ['rules', 'fields', 'permissions', 'sheet', 'database'].includes(kind)
export const cell = (row: string, col: string) => `cell:${row}:${col}`
export function ids(data: Fields, prefix: string, includeDeleted = false) {
  const start = prefix + ':'
  return Object.keys(data).filter(k => k.startsWith(start) && (includeDeleted || !data[`deleted:${k}`])).map(k => k.slice(start.length))
}
export function messages(data: Fields, nodes: string[]) {
  const available = new Set(nodes)
  return ids(data, 'edge').flatMap((id, index) => {
    const [from, to] = data[`edge:${id}`].split(':')
    if (!available.has(from) || !available.has(to)) return []
    return [{ id, from, to, text: data[`caption:${id}`] || '', order: Number(data[`order:${id}`]) || index + 1 }]
  }).sort((a, b) => a.order - b.order)
}

// Fields are independently addressable; even empty cells have a stable row/column identity.
export function initial(kind: Kind): Fields {
  const data: Fields = {}
  function grid(headers: string[], rows: string[][]) {
    headers.forEach((text, i) => { data[`col:c${i}`] = text })
    rows.forEach((row, i) => {
      data[`row:r${i}`] = '1'
      row.forEach((v, j) => { if (v) data[cell(`r${i}`, `c${j}`)] = v })
    })
  }
  function graph(nodes: [string, number, number][], edges: [number, number, string][]) {
    nodes.forEach(([text, x, y], i) => {
      data[`node:n${i}`] = text
      data[`pos:n${i}`] = `${x},${y}`
    })
    edges.forEach(([a, b, caption], i) => {
      data[`edge:e${i}`] = `n${a}:n${b}`
      data[`caption:e${i}`] = caption
    })
  }
  switch (kind) {
    case 'equation': data.latex = 'x = \\frac{a}{b}'; break
    case 'rules': grid(['规则编号', '触发条件', '处理逻辑', '异常 / 边界', '验收标准'], [['BR-01'], ['BR-02']]); break
    case 'fields': grid(['字段名称', '类型', '必填', '默认值', '约束 / 说明'], [[], []]); break
    case 'permissions': grid(['资源 / 操作', '管理员', '编辑者', '访客'], [['查看'], ['编辑'], ['删除']]); break
    case 'sheet': grid(['项目', '数量', '单价', '小计'], [['', '', '', '=B1*C1'], ['', '', '', '=B2*C2'], ['', '', '', '=B3*C3'], ['合计', '', '', '=SUM(D1:D3)']]); break
    case 'database': grid(['事项', '状态', '负责人', '工时'], [['需求梳理', '待办'], ['方案评审', '待办']]); break
    case 'flow': graph([['发起申请', 100, 160], ['审批', 330, 160], ['完成', 575, 70], ['退回', 575, 250]], [[0, 1, ''], [1, 2, '通过'], [1, 3, '不通过']]); break
    case 'state': graph([['草稿', 100, 155], ['待审核', 340, 155], ['已发布', 580, 155]], [[0, 1, '提交'], [1, 2, '通过'], [1, 0, '驳回']]); break
    case 'sequence': graph([['用户', 110, 48], ['客户端', 340, 48], ['服务端', 570, 48]], [[0, 1, '提交'], [1, 2, '请求'], [2, 1, '返回结果'], [1, 0, '展示']]); break
    case 'mind': graph([['中心主题', 175, 160], ['分支一', 415, 75], ['分支二', 415, 245]], [[0, 1, ''], [0, 2, '']]); break
  }
  return data
}

type Entry = { offset: number; node: PMNode }
export function readFields(node: PMNode) {
  const data: Fields = Object.create(null)
  const entries = new Map<string, Entry[]>()
  const conflicts = new Map<string, string[]>()
  node.forEach((field, offset) => {
    const name = field.attrs.name
    if (typeof name !== 'string' || !/^[a-z]+(?::[a-z0-9]+){0,2}$/.test(name)) return
    const siblings = entries.get(name) ?? []
    siblings.push({ offset, node: field })
    entries.set(name, siblings)
    field.forEach(version => {
      const v = version.attrs.value
      if (typeof v !== 'string') return
      if (name in data && data[name] !== v) {
        const values = conflicts.get(name) ?? [data[name]]
        if (!values.includes(v)) values.push(v)
        conflicts.set(name, values)
      }
      data[name] = v
    })
  })
  return { data, entries, conflicts }
}
