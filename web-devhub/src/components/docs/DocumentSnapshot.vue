<template>
  <p v-if="error" role="alert" class="text-[var(--dot-danger)]">{{ error }}</p>
  <EditorContent v-else-if="editor" :editor="editor" class="document-content" />
</template>
<script setup lang="ts">
import { onBeforeUnmount, shallowRef, ref } from 'vue';
import { Editor, EditorContent } from '@tiptap/vue-3';
import { getSchema } from '@tiptap/core';
import { yXmlFragmentToProseMirrorRootNode } from '@tiptap/y-tiptap';
import * as Y from 'yjs';
import type { DocDetail } from '@/api/documents';
import { contentExtensions, initializeDocument } from './editorContent';
import { ReadOnlyGuard } from './editorBlocks';
import './documentContent.css';

// Mounted with a version key. There is deliberately no collaboration
// provider, polling, awareness, or write route in an immutable preview.
const props = defineProps<{ doc: DocDetail }>();
const editor = shallowRef<Editor>();
const error = ref('');
const snapshot = new Y.Doc();
try {
  const extensions = [...contentExtensions(props.doc.id, props.doc.file_sources), ReadOnlyGuard];
  initializeDocument(props.doc, snapshot);
  const root = yXmlFragmentToProseMirrorRootNode(snapshot.getXmlFragment('default'), getSchema(extensions));
  root.check();
  editor.value = new Editor({
    extensions, content: root.toJSON(), editable: false,
    editorProps: { attributes: { 'aria-label': '历史版本正文', 'aria-readonly': 'true' } },
  });
} catch (e) {
  error.value = e instanceof Error ? e.message : '版本正文无法显示';
} finally {
  snapshot.destroy();
}
onBeforeUnmount(() => editor.value?.destroy());
</script>
