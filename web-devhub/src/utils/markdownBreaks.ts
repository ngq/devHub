import type MarkdownIt from 'markdown-it';

// Keep Markdown's general HTML support disabled. Recognise only a plain break
// token, never attributes or arbitrary tags. Inline parsing respects code spans,
// fenced blocks, and escaped text. Tiptap invokes setup on each parse.
export function enableLineBreaks(md: MarkdownIt) {
  md.inline.ruler.at('html_inline', (state, silent) => {
    if (state.src[state.pos] !== '<') return false;
    const br = /^<br[ \t]*\/?\s*>/i.exec(state.src.slice(state.pos, state.posMax));
    if (!br) return false;
    if (!silent) state.push('hardbreak', 'br', 0);
    state.pos += br[0].length;
    return true;
  });
}
