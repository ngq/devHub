import { Table } from '@tiptap/extension-table';
import HardBreak from '@tiptap/extension-hard-break';
import type { Node } from '@tiptap/pm/model';
import { TableMap } from '@tiptap/pm/tables';
import { enableLineBreaks } from '@/utils/markdownBreaks';

interface MarkdownState {
  out: string;
  inTable: boolean;
  write(value: string): void;
  closeBlock(node: Node): void;
  ensureNewLine(): void;
  render(node: Node, parent: Node, index: number): void;
  renderInline(node: Node): void;
  text(value: string): void;
}

export const DocumentBreak = HardBreak.extend({
  addStorage() {
    return {
      markdown: {
        parse: { setup: enableLineBreaks },
        serialize(state: MarkdownState) {
          state.write(state.inTable ? '<br>' : '\\\n');
        },
      },
    };
  },
});

// The stock serializer drops an entire table when an image or a second
// paragraph makes a cell multi-block. Keep both viewers on the same format.
export const DocumentTable = Table.extend({
  addStorage() {
    return {
      markdown: {
        serialize(state: MarkdownState, table: Node) {
          const { width, height, map } = TableMap.get(table);
          state.inTable = true;
          for (let row = 0; row < height; row++) {
            state.write('| ');
            for (let col = 0; col < width; col++) {
              if (col) state.write(' | ');
              const i = row * width + col;
              if ((row && map[i - width] === map[i]) || (col && map[i - 1] === map[i])) continue;
              const parent = table.nodeAt(map[i]);
              if (!parent) continue;
              const start = state.out.length;
              parent.forEach((block, _pos, index) => {
                if (index && block.isTextblock && parent.child(index - 1).isTextblock) state.write('<br>');
                if (block.isTextblock) state.renderInline(block);
                else if (block.type.name === 'image' || block.type.name === 'expressBlock')
                  state.render(block, parent, index);
                else state.text(block.textBetween(0, block.content.size, ' '));
              });
              const cell = state.out.slice(start);
              if (/[|\n]/.test(cell)) {
                state.out = state.out.slice(0, start) + cell.replace(/(?<!\\)\|/g, '\\|').replace(/\n/g, ' ');
              }
            }
            state.write(' |');
            state.ensureNewLine();
            if (!row) {
              state.write(`|${' --- |'.repeat(width)}`);
              state.ensureNewLine();
            }
          }
          state.inTable = false;
          state.closeBlock(table);
        },
      },
    };
  },
});
