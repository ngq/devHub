import { expect, it, vi, afterEach } from 'vitest';
import { createPinia } from 'pinia';
import { mount, enableAutoUnmount, flushPromises } from '@vue/test-utils';
import { createMemoryHistory, createRouter } from 'vue-router';
import { Editor } from '@tiptap/core';
import { contentExtensions, projectMarkdown } from '@/components/docs/editorContent';
import { renderMarkdown, rewriteMarkdownAssetUrls } from '@/utils/markdown';
import { devhubApi } from '@/api/devhub';
import ArtifactView from '@/views/ArtifactView.vue';

const markdown =
  '| 业务 | 参考图 |\n|---|---|\n| 退款<br>申请 | 上图<br/>![原型](图片和附件/image%2010.png)<br />下图 |';
const image = '/api/v1/devhub/reqs/req_a/assets/' + encodeURIComponent('图片和附件') + '/image%2010.png';
enableAutoUnmount(afterEach);

it('产物评审使用当前需求附件目录，点击可查看原图', async () => {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/reqs/:reqId/artifacts', component: ArtifactView }],
  });
  await router.push('/reqs/req_a/artifacts');
  const artifact = { id: 'art', kind: 'req_spec', title: '需求规格', status: 'draft', version: 'v1' };
  vi.spyOn(devhubApi, 'listArtifacts').mockResolvedValue({ items: [artifact] });
  vi.spyOn(devhubApi, 'getArtifact').mockResolvedValue({
    artifact,
    blocks: [{ id: 'raw', anchor: 'raw_prd', content_md: markdown }],
  });
  vi.spyOn(devhubApi, 'listReviews').mockResolvedValue({ reviews: [] });
  vi.spyOn(devhubApi, 'listDeps').mockResolvedValue({ stale: [] });
  const view = mount(ArtifactView, { global: { plugins: [createPinia(), router] } });
  // jsdom does not implement Element.scrollTo.
  const reader = view.get<HTMLElement>('.artifact-reader').element;
  reader.scrollTo = (x?: number | ScrollToOptions, y?: number) => {
    if (typeof x === 'number') reader.scrollLeft = x;
    if (y !== undefined) reader.scrollTop = y;
  };
  await flushPromises();
  const img = view.get('.artifact-block td img');
  expect(img.attributes('src')).toBe(image);
  expect(view.findAll('td br')).toHaveLength(3);
  await img.trigger('click');
  expect(document.querySelector<HTMLImageElement>('.cursor-zoom-out img')?.getAttribute('src')).toContain(image);
});

it('只接受无属性的 br，保留代码与转义文本，不开启任意 HTML', () => {
  const body = document.createElement('div');
  body.innerHTML = renderMarkdown('a<BR />b<br data-x="1"> <b>文字</b> `<br>` \\<br>\n\n```html\n<br>\n```');
  expect(body.querySelectorAll('br')).toHaveLength(1);
  expect(body.querySelector('b')).toBeNull();
  expect(body.querySelector('p code')?.textContent).toBe('<br>');
  expect(body.querySelector('pre')?.textContent).toContain('<br>');
  expect(body.textContent).toContain('<br data-x="1">');
});

it('用编辑器往返表格时仍能查看两个图片和单元格换行', () => {
  const content = rewriteMarkdownAssetUrls(markdown.replace('上图', '![附件](图片和附件/image%202.png)'), 'req_a');
  const editor = new Editor({ element: null, extensions: contentExtensions('document'), content });
  try {
    const projection = projectMarkdown(editor);
    const root = document.createElement('div');
    root.innerHTML = renderMarkdown(projection, 'req_a');
    expect(root.querySelectorAll('tbody td img')).toHaveLength(2);
    expect(root.querySelector('td img[alt="原型"]')?.getAttribute('src')).toBe(image);
    expect(root.querySelector('tbody td br')).not.toBeNull();
    expect(root.textContent).not.toContain('[table]');
    expect(root.textContent).not.toContain('<br>');
  } finally {
    editor.destroy();
  }
});
