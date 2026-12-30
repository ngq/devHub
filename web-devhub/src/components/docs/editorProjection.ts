import type { MarkdownPatch } from '@/api/documents';

// The same splice is applied in Go. Code points keep edits adjacent to an
// astral character (including changes within a surrogate pair) lossless.
export function projectionPatch(before: string, after: string): MarkdownPatch {
  let left = 0, prefix = 0;
  const n = Math.min(before.length, after.length);
  while (left < n) {
    const cp = before.codePointAt(left)!;
    if (cp !== after.codePointAt(left)) break;
    left += cp > 65535 ? 2 : 1;
    prefix++;
  }
  let i = before.length, j = after.length, suffix = 0;
  while (i > left && j > left) {
    const size = (before.charCodeAt(i - 1) & 0xfc00) === 0xdc00 ? 2 : 1;
    if (j - size < left || before.codePointAt(i - size) !== after.codePointAt(j - size)) break;
    i -= size;
    j -= size;
    suffix++;
  }
  return { prefix, suffix, text: after.slice(left, j) };
}

export function applyProjection(base: string, patch: MarkdownPatch): string {
  let start = 0, end = base.length;
  for (let count = patch.prefix; count; count--) start += base.codePointAt(start)! > 65535 ? 2 : 1;
  for (let count = patch.suffix; count; count--) end -= (base.charCodeAt(end - 1) & 0xfc00) === 0xdc00 ? 2 : 1;
  return base.slice(0, start) + patch.text + base.slice(end);
}
