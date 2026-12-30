import { describe, expect, it } from 'vitest';
import { initial, cell } from '@/components/docs/expressData';
import { sheet, summary } from '@/components/docs/expressSheet';

describe('电子表格跨行引用', () => {
  it('保持源地址，删除后不能把引用转向下一行', () => {
    const data = initial('sheet');
    Object.assign(data, {
      [cell('r0','c1')]: '12', [cell('r0','c2')]: '4.5',
      [cell('r1','c1')]: '6', [cell('r1','c2')]: '3', [cell('r2','c0')]: '=D1+D2',
    });
    const calc = () => sheet(data, true);
    expect(calc().display('r3','c3')).toBe('72');
    data['deleted:row:r0'] = '1';
    expect(calc().display('r2','c0')).toBe('#REF!');
    delete data['deleted:row:r0'];
    expect(calc().display('r2','c0')).toBe('72');
    expect(summary(['54','18','非法'])).toContain('平均 36');
  });
  it('报告循环引用和除零错误而非展示过期合计', () => {
    const data = initial('sheet');
    data[cell('r0','c1')] = '=D4';
    expect(sheet(data,true).display('r3','c3')).toBe('#CYCLE!');
    data[cell('r0','c1')] = '=1/0';
    expect(sheet(data,true).display('r3','c3')).toBe('#DIV/0!');
  });
});
