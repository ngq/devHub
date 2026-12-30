<template>
  <div class="space flex h-dvh overflow-hidden" @keydown.esc="onEscape">
    <div v-if="navDrawer || panelDrawer" class="scrim" aria-hidden="true" @click="navDrawer ? closeNav() : closePanel()" />
    <FocusScope
      v-show="showNav" as="aside" id="document-directory" aria-label="文档目录"
      :role="navDrawer ? 'dialog' : undefined" :aria-modal="navDrawer || undefined"
      :present="navDrawer" :loop="navDrawer" :trapped="navDrawer" @unmount-auto-focus.prevent
      class="tree flex flex-col shrink-0" :class="{ drawer: navDrawer }"
    >
      <div class="flex items-center gap-2 px-3 h-14 shrink-0">
        <router-link to="/docs" class="flex min-w-0 items-center gap-2 font-semibold text-[15px] flex-1" @click="dismissNav">
          <Library class="accent" :size="18" />文档空间
        </router-link>
        <button ref="navClose" class="icon" title="收起目录" aria-label="收起目录" @click="closeNav"><PanelLeftClose :size="17" /></button>
      </div>
      <div class="px-3 pb-3 flex flex-col gap-2">
        <select
          aria-label="选择工作区"
          class="dh-select w-full"
          :value="space"
          @change="switchSpace(($event.target as HTMLSelectElement).value)"
        >
          <option v-for="w in app.workspaces" :key="w.id" :value="w.id">{{ w.name }}</option>
        </select>
        <PerspectiveSwitcher />
        <label class="dh-input flex items-center gap-2">
          <Search :size="15" class="muted" />
          <input
            v-model="query"
            type="search"
            class="min-w-0 flex-1 outline-none text-[13px]"
            aria-label="搜索标题或正文"
            placeholder="搜索标题或正文"
          />
        </label>
        <div class="flex gap-2">
          <button class="dh-btn dh-btn--primary flex-1" :disabled="!space" @click="startCreate('doc')">
            <Plus :size="16" />新建文档
          </button>
          <button class="dh-btn" title="新建文件夹" :disabled="!space" @click="startCreate('folder')">
            <FolderPlus :size="16" />
          </button>
        </div>
      </div>
      <div class="grid grid-cols-2 gap-1 px-3 pb-4 border-b border-[var(--rule)]">
        <button
          v-for="f in filters"
          :key="f.key"
          class="filter"
          :class="{ active: filter === f.key }"
          :aria-pressed="filter === f.key"
          @click="filter = f.key"
        >
          <component :is="f.icon" :size="15" />{{ f.label }}
        </button>
      </div>
      <div class="flex items-center justify-between px-4 pt-2 pb-1 text-xs muted">
        <span>{{ query.trim() ? '搜索结果' : '文档目录' }}</span>
        <button class="icon" title="刷新列表" @click="refreshList"><RefreshCw :size="12" /></button>
      </div>
      <div
        ref="navViewport"
        class="tree-viewport flex-1 min-h-24 overflow-auto px-2 pb-6 [overflow-anchor:none]"
        @scroll="navScroll = ($event.currentTarget as HTMLElement).scrollTop"
      >
        <span ref="rowMeasure" class="row-measure" aria-hidden="true" />
        <p v-if="!rows.length" role="status" class="p-2 text-sm muted">{{ !space ? '请选择工作区' : query.trim() ? '未找到匹配的文档' : '暂无文档' }}</p>
        <div :style="{ height: `${firstRow * rowHeight}px` }" />
        <template v-for="{ key, item, depth, next } in windowRows" :key="key">
          <button
            v-if="next"
            class="w-full text-xs text-left truncate cursor-pointer text-[var(--accent)]"
            :style="{ height: `${rowHeight}px`, paddingLeft: `${Math.min(depth, 7) * 14 + 8}px` }"
            :disabled="next.loading"
            :title="next.label"
            @click="next.load"
          >
            {{ next.label }}
          </button>
          <div
            v-else-if="item"
            class="tree-row"
            :class="{ active: item.id === doc?.id }"
            :style="{ height: `${rowHeight}px`, paddingLeft: `${Math.min(depth, 7) * 14 + 4}px` }"
          >
            <button
              v-if="item.has_children"
              class="icon"
              :aria-label="expanded.has(item.id) ? '折叠' : '展开'"
              :aria-expanded="expanded.has(item.id)"
              @click="toggle(item.id)"
            >
              <ChevronRight :size="13" :class="{ 'rotate-90': expanded.has(item.id) }" />
            </button>
            <button
              class="flex items-center gap-2 min-w-0 h-full flex-1 text-left cursor-pointer"
              :aria-current="item.id === doc?.id ? 'page' : undefined"
              :disabled="item.trashed"
              :title="item.title"
              @click="item.kind === 'folder' && item.has_children ? toggle(item.id) : open(item)"
            >
              <component
                :is="item.kind === 'folder' ? Folder : item.kind === 'template' ? LayoutTemplate : FileText"
                :size="15"
                class="shrink-0"
              />
              <span class="truncate">{{ item.title }}</span>
              <Star v-if="item.favorite" :size="11" fill="currentColor" class="shrink-0 text-[var(--dot-open)]" />
            </button>
            <button v-if="item.trashed" class="icon" title="恢复到根目录" @click="restore(item)">
              <Undo2 :size="15" />
            </button>
            <button v-else class="icon" :aria-label="`${item.title} 操作`" @click="startManage(item)">
              <Ellipsis :size="15" />
            </button>
          </div>
        </template>
        <div :style="{ height: `${(rows.length - firstRow - windowRows.length) * rowHeight}px` }" />
      </div>
      <router-link to="/" class="flex items-center gap-2 px-5 py-3 text-[13px] muted border-t border-[var(--rule)]"
        ><ArrowLeft :size="14" />需求工作台</router-link
      >
    </FocusScope>

    <div class="flex-1 min-w-0 flex flex-col" :inert="navDrawer">
      <header class="topbar" :inert="panelDrawer">
        <div class="context-bar">
          <template v-if="!focused && (!inlineNav || !navPinned)">
            <button ref="navTrigger" class="icon" title="显示文档目录" aria-label="显示文档目录" aria-controls="document-directory" :aria-expanded="navDrawer" @click="openNav">
              <PanelLeftOpen :size="18" />
            </button>
            <router-link to="/docs" class="icon" :aria-label="doc ? '返回文档空间' : '文档空间'" title="文档空间">
              <ArrowLeft v-if="doc" :size="17" /><Library v-else :size="17" />
            </router-link>
          </template>
          <span v-if="!doc" class="flex-1 font-medium truncate text-sm">{{ spaceName }}</span>
          <span v-else class="save-status" :class="{ warning: /未保存|中断|失败/.test(status) }" role="status">{{ status }}</span>
          <button
            v-if="doc" ref="focusButton" class="dh-btn dh-btn--sm dh-btn--ghost" :aria-pressed="focused"
            :title="focused ? '退出专注模式 (Esc)' : '进入专注模式'" @click="focused = !focused"
          >
            <Minimize v-if="focused" :size="15" /><Maximize v-else :size="15" />{{ focused ? '退出专注' : '专注' }}
          </button>
          <AppearanceButton v-if="!focused" />
        </div>
        <div v-if="doc && !focused" class="actions">
          <button class="icon" :title="doc.favorite ? '取消收藏' : '收藏'" :aria-pressed="doc.favorite" :disabled="busy" @click="favorite(doc)">
            <Star :size="16" :fill="doc.favorite ? 'currentColor' : 'none'" />
          </button>
          <router-link v-if="doc.req_id && !compactHeader" :to="`/reqs/${doc.req_id}/prd`" class="dh-btn dh-btn--sm dh-btn--ghost">
            关联需求<ArrowUpRight :size="13" />
          </router-link>
          <button
            v-for="p in primaryTabs" :key="p.key" class="dh-btn dh-btn--sm dh-btn--ghost"
            :class="{ active: panelVisible && panel === p.key }" :aria-expanded="panelVisible && panel === p.key"
            :disabled="!bridge" :title="p.label" :aria-label="p.label" @click="togglePanel(p.key, $event)"
          >
            <component :is="p.icon" :size="15" /><span v-if="p.key === 'review' || !compactHeader">{{ p.label }}</span>
          </button>
          <button class="dh-btn dh-btn--sm" @click="share = doc"><Users :size="14" />分享</button>
          <button
            v-if="doc.kind === 'doc'" :disabled="!bridge" class="dh-btn dh-btn--sm dh-btn--primary"
            :aria-expanded="panelVisible && panel === 'delivery'" @click="togglePanel('delivery', $event)"
          >
            <Send :size="14" />交付
          </button>
          <button v-else class="dh-btn dh-btn--sm dh-btn--primary" @click="startCreate('doc', undefined, doc)">用此模板新建</button>
          <DropdownMenuRoot v-if="compactHeader" :modal="false">
            <DropdownMenuTrigger as-child>
              <button ref="moreButton" class="icon" title="更多操作" aria-label="更多操作"><Ellipsis :size="17" /></button>
            </DropdownMenuTrigger>
            <DropdownMenuPortal>
              <DropdownMenuContent class="more-menu" align="end" :side-offset="4" @close-auto-focus="onMenuClose">
                <DropdownMenuItem v-for="p in secondaryTabs" :key="p.key" :disabled="!bridge" @select="togglePanel(p.key)">
                  <component :is="p.icon" :size="15" />{{ p.label }}
                </DropdownMenuItem>
                <DropdownMenuItem v-if="doc?.req_id" as-child>
                  <router-link :to="`/reqs/${doc.req_id}/prd`"><ArrowUpRight :size="15" />关联需求</router-link>
                </DropdownMenuItem>
                <DropdownMenuItem @select="manageFromMenu"><Ellipsis :size="15" />文档操作</DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenuPortal>
          </DropdownMenuRoot>
          <button v-else class="icon" title="文档操作" aria-label="文档操作" @click="startManage(doc)"><Ellipsis :size="17" /></button>
        </div>
        <router-link v-else-if="!doc" to="/guide" class="dh-btn dh-btn--sm dh-btn--ghost">
          <BookOpen :size="15" />使用指南
        </router-link>
      </header>
      <div v-if="error" role="alert" class="m-6 dh-alert dh-alert--danger">
        {{ error }} <router-link class="underline" to="/docs">返回文档空间</router-link>
      </div>
      <div v-else-if="loading || (!app.user && app.loadingContext)" class="p-8 muted">正在打开文档…</div>
      <div v-else-if="!app.user" class="p-8 muted">
        无法读取当前账号，暂时不能打开协作文档。
        <button class="dh-btn dh-btn--sm" @click="app.bootstrap()">重试</button>
      </div>
      <div v-else-if="doc" class="flex-1 min-h-0 flex relative">
        <section class="document-column flex flex-col flex-1 min-w-0 min-h-0" :inert="panelDrawer">
          <div v-show="!focused" class="document-title">
            <input
              :key="doc.id"
              :value="doc.title"
              maxlength="180"
              aria-label="文档标题"
              :title="doc.title"
              class="flex-1 min-w-0 truncate"
              :readonly="!editorWritable"
              @change="rename(doc, $event)"
              @keydown.enter="!$event.isComposing && ($event.target as HTMLInputElement).blur()"
            />
            <span class="text-xs muted">v{{ doc.rev }}</span>
            <span v-if="!canEdit || doc.kind === 'template'" class="dh-tag">{{ canEdit ? '编辑模板' : roleNames[doc.role] }}</span>
          </div>
          <CollaborativeEditor
            :key="doc.id + ':' + doc.epoch"
            :focused="focused"
            :doc="doc"
            @ready="bridge = $event"
            @editable="editorWritable = $event"
            @selection="selection = $event"
            @saved="saved"
            @status="status = $event"
            @panel="openPanel"
          />
        </section>
        <FocusScope
          v-if="panel && bridge" v-show="panelVisible" :key="doc.id" as="aside"
          :present="panelDrawer" :loop="panelDrawer" :trapped="panelDrawer" @unmount-auto-focus.prevent
          :role="panelDrawer ? 'dialog' : undefined" :aria-modal="panelDrawer || undefined" aria-labelledby="panel-title"
          class="panel shrink-0 flex flex-col border-l border-[var(--rule)]" :class="{ drawer: panelDrawer }"
        >
          <div class="flex justify-between items-center gap-1 pl-4 pr-2 py-1.5 border-b border-[var(--rule)]">
            <strong id="panel-title" class="text-sm">{{
              panel === 'delivery' ? '需求交付' : tabs.find((t) => t.key === panel)?.label
            }}</strong>
            <button class="icon" aria-label="关闭面板" @click="closePanel"><X :size="16" /></button>
          </div>
          <div :key="panel" class="panel-body overflow-auto flex-1 p-4">
            <component
              :is="panels[panel]"
              :doc="doc"
              :bridge="bridge"
              :selection="selection"
              @refresh="refreshMetadata"
              @locate="revealSelection"
              @restored="saved"
            />
          </div>
        </FocusScope>
      </div>
      <main v-else class="library overflow-auto flex-1">
        <section class="max-w-[1080px] mx-auto p-[var(--page-pad)]">
          <div class="flex items-center justify-between gap-3 mb-6">
            <div class="min-w-0">
              <h1 class="font-semibold text-2xl tracking-tight">{{ space ? '新建文档' : '先创建工作区' }}</h1>
            </div>
            <button v-if="space" class="dh-btn dh-btn--sm" @click="startCreate('template')">
              <Plus :size="14" />自定义模板
            </button>
          </div>
          <router-link v-if="!space" to="/workspace" class="dh-btn dh-btn--primary">创建工作区</router-link>
          <template v-else>
            <div class="starters grid grid-cols-2 lg:grid-cols-4 gap-3 sm:gap-4">
              <button class="starter" @click="startCreate('doc')">
                <FilePlus2 class="accent" :size="21" aria-hidden="true" />
                <b>空白文档</b><small>从头编写或导入文件</small>
              </button>
              <button v-for="(t, i) in docTemplates" :key="t.name" class="starter" @click="startCreate('doc', t)">
                <component :is="templateIcons[i]" class="accent" :size="21" aria-hidden="true" />
                <b>{{ t.name }}</b><small>{{ t.note }}</small>
              </button>
            </div>
            <div class="flex items-center justify-between mt-8 mb-3">
              <h2 class="font-semibold text-lg">
                {{
                  query.trim() ? '搜索结果' : filter === 'all' ? '最近更新' : filters.find((f) => f.key === filter)?.label
                }}
              </h2>
              <button class="icon" title="刷新文档" @click="refreshList"><RefreshCw :size="15" /></button>
            </div>
            <div class="records">
            <div v-if="!home.items.length && home.error" role="alert" class="dh-alert dh-alert--danger">{{ home.error }}</div>
            <div v-else-if="!home.items.length" role="status" class="flex flex-col gap-3 items-center py-10 muted text-sm">
              <Folder :size="32" :stroke-width="1.4" />
              {{ home.loading ? '正在读取文档…' : query.trim() ? '未找到匹配的文档，试试其他关键词' : filter === 'all' ? '暂无文档，选择上方模板开始编写' : '这里还没有文档' }}
            </div>
            <div v-else class="record-head hidden sm:flex gap-3 items-center text-xs muted">
              <span class="flex-1">名称</span><span>类型</span><span>我的权限</span><span>更新时间</span><span class="action-slot" />
            </div>
            <div
              v-for="item in home.items"
              :key="item.id"
              class="record flex gap-3 items-center border-t border-[var(--rule)] text-[13px]"
            >
              <span class="file-icon" :class="item.kind"><component :is="item.kind === 'folder' ? Folder : item.kind === 'template' ? LayoutTemplate : FileText" :size="16" /></span>
              <button
                class="text-left flex-1 min-w-0 truncate cursor-pointer hover:text-[var(--accent)]"
                :title="item.title" :disabled="item.trashed"
                @click="open(item)"
              >
                {{ item.title }}
              </button>
              <span class="type text-xs muted" :class="{ linked: item.req_id }">{{
                item.kind === 'folder'
                  ? '文件夹'
                  : item.kind === 'template'
                    ? '模板'
                    : item.req_id
                      ? '已关联'
                      : '草稿'
              }}</span>
              <span class="text-xs muted hidden sm:inline">{{ roleNames[item.role] }}</span>
              <time class="text-xs muted hidden sm:inline">{{
                new Date(item.updated_at).toLocaleDateString()
              }}</time>
              <button v-if="item.trashed" class="dh-btn dh-btn--sm" @click="restore(item)">恢复</button>
              <button v-else class="icon" title="文档操作" :aria-label="`${item.title} 操作`" @click="startManage(item)">
                <Ellipsis :size="16" />
              </button>
            </div>
            </div>
            <button v-if="home.more" class="dh-btn dh-btn--sm mt-3" :disabled="home.loading" @click="home.load">
              {{ home.error && !home.items.length ? '重试' : home.label }}
            </button>
          </template>
        </section>
      </main>
    </div>

    <DocShare v-if="share" :doc="share" @close="share = undefined" />
    <UiDialog :open="creating" :title="`新建${kindNames[form.kind]}`" @update:open="creating = $event">
      <form class="flex flex-col gap-3" @submit.prevent="create">
        <input
          v-model="form.title"
          class="dh-input"
          placeholder="输入名称"
          aria-label="名称"
          autofocus
          maxlength="180"
          required
        />
        <select v-if="form.kind === 'doc'" v-model="templateKey" class="dh-select" aria-label="起始模板">
          <option value="">空白文档</option>
          <option v-for="t in docTemplates" :key="t.name" :value="t.name">{{ t.name }}</option>
          <option v-for="t in templateChoices" :key="t.id" :value="t.id">
            {{ t.role === 'owner' ? '个人' : '团队' }} · {{ t.title }}
          </option>
        </select>
        <button v-if="templates.more" type="button" class="dh-btn dh-btn--sm" :disabled="templates.loading" @click="templates.load">
          模板 · {{ templates.label }}
        </button>
        <input v-model="parentQuery" type="search" class="dh-input" aria-label="搜索保存位置" placeholder="搜索保存位置" @keydown.enter.prevent />
        <select v-model="form.parent_id" class="dh-select" aria-label="保存位置" @change="rememberParent">
          <option value="">我的根目录</option>
          <option v-for="i in parents" :key="i.id" :value="i.id">{{ i.title }}</option>
        </select>
        <button v-if="locations.more" type="button" class="dh-btn dh-btn--sm" :disabled="locations.loading" @click="locations.load">
          保存位置 · {{ locations.label }}
        </button>
        <p class="muted text-xs">
          {{ form.parent_id ? '新建内容继承上级的分享权限。' : '默认仅自己可见，可以稍后邀请同事。' }}
        </p>
        <button class="dh-btn dh-btn--primary self-end" :disabled="busy || !form.title.trim()">创建</button>
      </form>
    </UiDialog>
    <UiDialog :open="!!manage" :title="manage?.title || '文档操作'" @update:open="manage = undefined">
      <template v-if="manage">
        <form v-if="manage.role === 'owner'" class="flex flex-col gap-3" @submit.prevent="manageDoc">
          <input v-model="name" class="dh-input" aria-label="修改名称" maxlength="180" required />
          <input v-model="parentQuery" type="search" class="dh-input" aria-label="搜索移动位置" placeholder="搜索移动位置" @keydown.enter.prevent />
          <select v-model="parent" class="dh-select" aria-label="移动到" @change="rememberParent">
            <option value="">我的根目录</option>
            <option v-for="i in parents" :key="i.id" :value="i.id">{{ i.title }}</option>
          </select>
          <button v-if="locations.more" type="button" class="dh-btn dh-btn--sm" :disabled="locations.loading" @click="locations.load">
            移动位置 · {{ locations.label }}
          </button>
          <p class="text-xs muted">移动后将继承目标目录的授权，已有的直接授权不变。</p>
          <button class="dh-btn dh-btn--primary" :disabled="busy || !name.trim()">保存名称和位置</button>
        </form>
        <div class="flex flex-wrap gap-2">
          <button
            class="dh-btn dh-btn--sm"
            @click="
              share = manage;
              manage = undefined;
            "
          >
            分享
          </button>
          <button class="dh-btn dh-btn--sm" @click="favorite(manage)">
            {{ manage.favorite ? '取消收藏' : '收藏' }}
          </button>
          <button
            v-if="manage.kind !== 'template' && manage.role === 'owner'"
            class="dh-btn dh-btn--sm"
            @click="startCreate('doc', undefined, undefined, manage.id)"
          >
            新建子文档
          </button>
          <button
            v-if="manage.kind === 'doc'"
            class="dh-btn dh-btn--sm"
            @click="startCreate('template', undefined, manage)"
          >
            另存为模板
          </button>
          <button
            v-if="manage.kind === 'template'"
            class="dh-btn dh-btn--sm"
            @click="startCreate('doc', undefined, manage)"
          >
            用此模板新建
          </button>
          <button
            v-if="manage.role === 'owner'"
            class="dh-btn dh-btn--sm text-[var(--dot-danger)]"
            :disabled="busy"
            @click="trash(manage)"
          >
            移入回收站
          </button>
        </div>
      </template>
    </UiDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, onBeforeUnmount, ref, shallowRef, watch } from 'vue';
import { DropdownMenuContent, DropdownMenuItem, DropdownMenuPortal, DropdownMenuRoot, DropdownMenuTrigger, FocusScope } from 'reka-ui';
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router';
import {
  ArrowLeft,
  ArrowUpRight,
  AtSign,
  BookOpen,
  ChevronRight,
  Clock3,
  Ellipsis,
  FilePlus2,
  FileDiff,
  FileText,
  Folder,
  FolderPlus,
  History,
  LayoutTemplate,
  Library,
  Maximize,
  Minimize,
  MessageSquareText,
  PanelLeftClose,
  PanelLeftOpen,
  Plus,
  RefreshCw,
  Search,
  Send,
  Sparkles,
  Star,
  Trash2,
  Undo2,
  Users,
  X,
} from 'lucide-vue-next';
import {
  docsApi,
  roleNames,
  type CreateDoc,
  type DocBridge,
  type DocDetail,
  type DocSelection,
  type DocSummary,
} from '@/api/documents';
import AppearanceButton from '@/components/AppearanceButton.vue';
import PerspectiveSwitcher from '@/components/PerspectiveSwitcher.vue';
import UiDialog from '@/components/ui/UiDialog.vue';
import DocShare from '@/components/docs/DocShare.vue';
import { useDocumentDirectory, useDocumentPage } from '@/components/docs/documentPages';
import { docTemplates } from '@/components/docs/templates';
import { useAppStore } from '@/stores/app';

const CollaborativeEditor = defineAsyncComponent(() => import('@/components/docs/CollaborativeEditor.vue'));
const panels = {
  review: defineAsyncComponent(() => import('@/components/docs/DocReview.vue')),
  ai: defineAsyncComponent(() => import('@/components/docs/DocAssistant.vue')),
  versions: defineAsyncComponent(() => import('@/components/docs/DocVersions.vue')),
  library: defineAsyncComponent(() => import('@/components/docs/DocLibrary.vue')),
  delivery: defineAsyncComponent(() => import('@/components/docs/DocDelivery.vue')),
};
const tabs = [
  { key: 'library', label: '引用与导入导出', icon: Library },
  { key: 'versions', label: '版本', icon: History },
  { key: 'review', label: '评审', icon: MessageSquareText },
  { key: 'ai', label: 'AI 助手', icon: Sparkles },
] as const;
const secondaryTabs = tabs.slice(0, 2);
const compactTabs = tabs.slice(2);
const templateIcons = [FileText, MessageSquareText, FileDiff];
const filters = [
  { key: 'all', label: '全部', icon: Library },
  { key: 'recent', label: '最近', icon: Clock3 },
  { key: 'star', label: '收藏', icon: Star },
  { key: 'templates', label: '模板', icon: LayoutTemplate },
  { key: 'mentioned', label: '提及', icon: AtSign },
  { key: 'trash', label: '回收站', icon: Trash2 },
] as const;
type Panel = keyof typeof panels;
const router = useRouter();
const route = useRoute();
const app = useAppStore();
const width = ref(innerWidth);
function resize() { width.value = innerWidth; }
window.addEventListener('resize', resize);
onBeforeUnmount(() => window.removeEventListener('resize', resize));
const focused = ref(false);
const focusButton = ref<HTMLButtonElement>();
const navTrigger = ref<HTMLButtonElement>();
const navClose = ref<HTMLButtonElement>();
const moreButton = ref<HTMLButtonElement>();
const navPinned = ref(true);
const navDrawer = ref(false);
const panel = ref<Panel | ''>('');
const panelHidden = ref(false);
let panelTrigger: HTMLElement | undefined;
const filter = ref<(typeof filters)[number]['key']>('all');
const space = computed(
  () => app.workspaces.find((w) => w.id === app.activeWorkspaceId)?.id || app.workspaces[0]?.id || '',
);
const doc = ref<DocDetail>();
const bridge = shallowRef<DocBridge>();
const spaceName = computed(() => app.workspaces.find(w => w.id === space.value)?.name || '文档空间');
const panelVisible = computed(() => !!panel.value && !!bridge.value && !focused.value && !panelHidden.value);
// Keep at least 640px for the editor alongside a 240px tree and a 340px panel.
const panelDrawer = computed(() => panelVisible.value && width.value < 980);
const inlineNav = computed(() => width.value >= (panelVisible.value ? 1220 : 880));
const showNav = computed(() => !focused.value && (inlineNav.value ? navPinned.value : navDrawer.value));
const compactHeader = computed(() => width.value - (inlineNav.value && showNav.value ? 240 : 0) < 900);
const primaryTabs = computed(() => compactHeader.value ? compactTabs : tabs);
watch([inlineNav, panelVisible, panelDrawer], dismissNav);
const editorWritable = ref(false);
const selection = ref<DocSelection>({ blockId: '', text: '', from: 0, to: 0 });
const status = ref('');
const error = ref('');
const loading = ref(false);
const busy = ref(false);
const query = ref('');
const share = ref<DocSummary>();
const manage = ref<DocSummary>();
const name = ref('');
const parent = ref('');
const creating = ref(false);
const templateKey = ref('');
const form = ref<CreateDoc>({ workspace_id: '', title: '', kind: 'doc' });
const kindNames = { doc: '文档', folder: '文件夹', template: '模板' };
const canEdit = computed(() => doc.value?.role === 'owner' || doc.value?.role === 'editor');
const revision = ref(0);
const tree = computed(() => filter.value === 'all' && !query.value.trim());
const root = useDocumentPage(() => {
  if (!app.user) return;
  const tab = filter.value;
  const view = tree.value ? 'tree' : tab === 'recent' || tab === 'star' || tab === 'trash' ? tab : undefined;
  return {
    workspace: space.value,
    params: {
      view,
      q: query.value.trim(),
      kind: tab === 'templates' ? 'template' : undefined,
      mentioned: tab === 'mentioned' ? 1 : undefined,
    },
  };
}, revision);
const { expanded, rows, toggle } = useDocumentDirectory(root);
// The landing page shows recent updates across all depths. Other tabs and
// search share the same page between the sidebar and the main list.
const updates = useDocumentPage(() => {
  if (app.user && tree.value && !route.params.docId) return { workspace: space.value };
}, revision);
const home = computed(() => tree.value ? updates.value : root.value);

const navViewport = ref<HTMLElement>();
const navScroll = ref(0);
const navHeight = ref(innerHeight);
const rowMeasure = ref<HTMLElement>();
const rowHeight = ref(36);
const overscan = 6;
const firstRow = computed(() => Math.max(0, Math.min(rows.value.length, Math.floor(navScroll.value / rowHeight.value)) - overscan));
const windowRows = computed(() => rows.value.slice(firstRow.value, firstRow.value + Math.ceil(navHeight.value / rowHeight.value) + 2 * overscan));
watch(navViewport, (viewport, _, cleanup) => {
  if (!viewport || !rowMeasure.value) return;
  const measure = rowMeasure.value;
  const observer = new ResizeObserver(() => {
    if (!measure.offsetHeight) return;
    navHeight.value = viewport.clientHeight;
    if (rowHeight.value !== measure.offsetHeight) {
      navScroll.value = Math.round(navScroll.value * measure.offsetHeight / rowHeight.value);
      rowHeight.value = measure.offsetHeight;
      nextTick(() => { viewport.scrollTop = navScroll.value; });
    }
  });
  observer.observe(viewport);
  observer.observe(measure);
  cleanup(() => observer.disconnect());
});
watch(root, () => {
  if (navViewport.value) navViewport.value.scrollTop = 0;
  navScroll.value = 0;
});

const parentQuery = ref('');
const selectedParent = ref<Pick<DocSummary, 'id' | 'title'>>();
const selectedTemplate = ref<DocSummary>();
const locations = useDocumentPage(() => {
  if (!creating.value && manage.value?.role !== 'owner') return;
  return {
    workspace: space.value,
    params: { owned: 1, kind: 'parent', q: parentQuery.value.trim() },
    omit: manage.value?.id,
  };
});
const templates = useDocumentPage(() => {
  if (creating.value && form.value.kind === 'doc') return { workspace: space.value, params: { kind: 'template' } };
});
const parents = computed(() => {
  const list = locations.value.items;
  const current = selectedParent.value;
  return current && !list.some((item) => item.id === current.id) ? [current, ...list] : list;
});
const templateChoices = computed(() => {
  const list = templates.value.items;
  const source = selectedTemplate.value;
  return source && !list.some((item) => item.id === source.id) ? [source, ...list] : list;
});
function rememberParent(event: Event) {
  const select = event.target as HTMLSelectElement;
  selectedParent.value = select.value ? { id: select.value, title: select.selectedOptions[0].text } : undefined;
}
function openNav() {
  if (inlineNav.value) navPinned.value = true;
  else navDrawer.value = true;
  nextTick(() => navClose.value?.focus());
}
function dismissNav() {
  navDrawer.value = false;
}
function closeNav() {
  if (inlineNav.value) navPinned.value = false;
  dismissNav();
  nextTick(() => navTrigger.value?.focus());
}
function openPanel(next: Panel, trigger?: HTMLElement) {
  panelTrigger = trigger;
  focused.value = false;
  panelHidden.value = false;
  panel.value = next;
}
function togglePanel(next: Panel, event?: MouseEvent) {
  if (panelVisible.value && panel.value === next) closePanel();
  else openPanel(next, event ? event.currentTarget as HTMLElement : moreButton.value);
}
function closePanel() {
  panel.value = '';
  nextTick(() => (panelTrigger?.isConnected ? panelTrigger : focusButton.value)?.focus());
}
function revealSelection() {
  if (panelDrawer.value) panelHidden.value = true;
}
function manageFromMenu() {
  if (!doc.value) return;
  moreButton.value?.focus();
  startManage(doc.value);
}
function onMenuClose(event: Event) {
  if (panelDrawer.value || manage.value) event.preventDefault();
}
function onEscape(event: KeyboardEvent) {
  if (event.isComposing || event.defaultPrevented) return;
  if (navDrawer.value) closeNav();
  else if (panelDrawer.value) closePanel();
  else if (focused.value) {
    focused.value = false;
    nextTick(() => focusButton.value?.focus());
  }
}
function notify(e: any) {
  app.notify(e.message || '操作失败', 'danger');
}
async function run(action: () => Promise<void>) {
  if (busy.value) return;
  busy.value = true;
  try {
    await action();
  } catch (e) {
    notify(e);
  } finally {
    busy.value = false;
  }
}
function refreshList() {
  revision.value++;
}
watch([space, () => app.user?.id], () => {
  query.value = '';
  filter.value = 'all';
});
watch(
  [() => route.params.docId, () => app.user?.id],
  async ([id, user], _, cleanup) => {
    let stale = false;
    cleanup(() => {
      stale = true;
    });
    dismissNav();
    focused.value = false;
    panelHidden.value = false;
    panelTrigger = undefined;
    doc.value = undefined;
    bridge.value = undefined;
    editorWritable.value = false;
    selection.value = { blockId: '', text: '', from: 0, to: 0 };
    panel.value = '';
    status.value = error.value = '';
    loading.value = false;
    if (!user || !id) return;
    loading.value = true;
    try {
      const current = await docsApi.get(String(id));
      if (stale) return;
      app.setActiveWorkspace(current.workspace_id);
      if (current.kind === 'folder') {
        startManage(current);
        return;
      }
      doc.value = current;
      if (Object.hasOwn(panels, String(route.query.panel))) panel.value = route.query.panel as Panel;
      if (filter.value === 'recent') {
        const recent = root.value.items;
        const index = recent.findIndex((item) => item.id === current.id);
        if (index < 0) refreshList();
        else {
          recent[index].visited_at = current.visited_at;
          if (index > 0) recent.unshift(...recent.splice(index, 1));
        }
      }
    } catch (e: any) {
      if (!stale) error.value = e.message;
    } finally {
      if (!stale) loading.value = false;
    }
  },
  { immediate: true },
);
async function leave() {
  if (!bridge.value?.hasPendingChanges()) return true;
  try {
    await bridge.value.flush();
    return true;
  } catch {
    return window.confirm('服务器尚未确认保存，离开将丢失未保存的修改。仍要离开吗？');
  }
}
onBeforeRouteLeave(leave);
onBeforeRouteUpdate((to, from) => to.params.docId === from.params.docId || leave());
async function switchSpace(id: string) {
  if (route.params.docId && (await router.push('/docs'))) return;
  app.setActiveWorkspace(id);
}
function saved(head: DocDetail) {
  if (!doc.value || head.id !== doc.value.id) return;
  const { favorite, visited_at, file_sources } = doc.value;
  if (head.epoch !== doc.value.epoch) {
    // A restore starts a new CRDT timeline. Dispose of selection, undo history
    // and the previous panels rather than merging their stale transactions.
    bridge.value = undefined;
    panel.value = '';
    editorWritable.value = false;
    selection.value = { blockId: '', text: '', from: 0, to: 0 };
  }
  Object.assign(doc.value, head, { favorite, visited_at, file_sources });
  const row = rows.value.find(({ item }) => item?.id === head.id)?.item;
  if (row) {
    row.title = head.title;
    row.rev = head.rev;
    row.updated_at = head.updated_at;
  }
}
async function refreshMetadata() {
  if (!doc.value) return;
  try {
    const item = await docsApi.get(doc.value.id);
    if (doc.value?.id === item.id) {
      doc.value.req_id = item.req_id;
      doc.value.source_rev = item.source_rev;
      doc.value.published_rev = item.published_rev;
      doc.value.role = item.role;
    }
    refreshList();
  } catch (e) {
    notify(e);
  }
}
function open(item: DocSummary) {
  if (item.trashed) return;
  if (item.kind === 'folder') {
    startManage(item);
    return;
  }
  const mentioned = filter.value === 'mentioned';
  dismissNav();
  if (mentioned && doc.value?.id === item.id) openPanel('review');
  void router.push({ path: `/docs/${item.id}`, query: mentioned ? { panel: 'review', mentioned: '1' } : {} });
}
function startCreate(
  kind: CreateDoc['kind'],
  t?: (typeof docTemplates)[number],
  copy?: DocSummary,
  parent_id = '',
) {
  parentQuery.value = '';
  selectedParent.value = parent_id && manage.value ? { id: parent_id, title: manage.value.title } : undefined;
  selectedTemplate.value = kind === 'doc' ? copy : undefined;
  manage.value = undefined;
  templateKey.value = kind === 'doc' ? copy?.id || t?.name || '' : '';
  form.value = {
    workspace_id: space.value,
    title: copy?.title || t?.name || '',
    kind,
    parent_id,
    copy_id: kind === 'template' ? copy?.id : undefined,
  };
  creating.value = true;
}
function create() {
  return run(async () => {
    const input = { ...form.value };
    if (templateKey.value) {
      const t = docTemplates.find((v) => v.name === templateKey.value);
      if (t) input.markdown = t.markdown;
      else input.copy_id = templateKey.value;
    }
    if (input.copy_id && input.copy_id === doc.value?.id && canEdit.value) await bridge.value?.flush();
    const newDoc = await docsApi.create(input);
    creating.value = false;
    filter.value = 'all';
    query.value = '';
    refreshList();
    if (newDoc.kind !== 'folder') open(newDoc);
  });
}
function startManage(item: DocSummary) {
  manage.value = item;
  name.value = item.title;
  parent.value = item.parent_id || '';
  parentQuery.value = '';
  const loaded = rows.value.find((row) => row.item?.id === item.parent_id)?.item;
  selectedParent.value = item.parent_id ? { id: item.parent_id, title: loaded?.title || '当前位置' } : undefined;
}
async function rename(item: DocSummary, e: Event) {
  const el = e.target as HTMLInputElement;
  const value = el.value.trim();
  if (!value || value === item.title) {
    el.value = item.title;
    return;
  }
  try {
    await docsApi.update(item.id, { action: 'rename', value, previous: item.title });
    item.title = value;
    refreshList();
  } catch (err) {
    el.value = item.title;
    notify(err);
  }
}
function manageDoc() {
  const item = manage.value!;
  return run(async () => {
    if ((item.parent_id || '') !== parent.value) {
      await docsApi.update(item.id, { action: 'move', value: parent.value });
      item.parent_id = parent.value;
    }
    if (name.value.trim() !== item.title) {
      await docsApi.update(item.id, { action: 'rename', value: name.value, previous: item.title });
      item.title = name.value.trim();
    }
    if (doc.value?.id === item.id) {
      doc.value.title = item.title;
      doc.value.parent_id = item.parent_id;
    }
    manage.value = undefined;
    refreshList();
  });
}
function favorite(item: DocSummary) {
  return run(async () => {
    await docsApi.update(item.id, { action: 'favorite', value: String(!item.favorite) });
    item.favorite = !item.favorite;
    if (doc.value?.id === item.id) doc.value.favorite = item.favorite;
    if (filter.value === 'star') {
      refreshList();
      return;
    }
    const visible = rows.value.find((row) => row.item?.id === item.id)?.item;
    if (visible) visible.favorite = item.favorite;
    const update = updates.value.items.find((row) => row.id === item.id);
    if (update) update.favorite = item.favorite;
  });
}
function trash(item: DocSummary) {
  if (!window.confirm(`将「${item.title}」移入回收站？协作者将无法打开这份文档。`)) return;
  return run(async () => {
    if (route.params.docId === item.id && (await router.push('/docs'))) return;
    await docsApi.update(item.id, { action: 'trash' });
    manage.value = undefined;
    refreshList();
  });
}
function restore(item: DocSummary) {
  return run(async () => {
    await docsApi.update(item.id, { action: 'restore' });
    refreshList();
    app.notify('已恢复至根目录');
  });
}
</script>

<style scoped>
.space {
  --hit: var(--control-height);
  background: var(--surface-0);
}
.tree {
  width: 240px;
  overflow-y: auto;
  padding-bottom: env(safe-area-inset-bottom);
  background: var(--surface-1);
  border-right: 1px solid var(--rule);
}
.tree > :not(.tree-viewport) { flex-shrink: 0; }
.tree label:focus-within { border-color: var(--accent); box-shadow: 0 0 0 3px var(--accent-ring); }
.muted, .save-status { color: var(--ink-3); }
.accent, .type.linked { color: var(--accent); }
.icon, .filter, .tree-row {
  display: flex;
  align-items: center;
  color: var(--ink-2);
  border-radius: var(--radius-sm);
  font-size: 13px;
  font-weight: 500;
}
.icon, .filter { cursor: pointer; }
.icon { flex: none; justify-content: center; width: var(--hit); height: var(--hit); }
.filter { gap: 8px; min-height: var(--nav-height); padding: 4px 12px; }
.tree-row { gap: 4px; }
.tree-row .icon { width: min(28px, var(--hit)); height: 100%; }
.tree-row > button > svg:first-child { color: var(--ink-3); }
.row-measure { position: absolute; visibility: hidden; height: var(--nav-height); }
.icon:hover, .filter:hover, .tree-row:hover, .more-menu [data-highlighted] {
  background: var(--surface-2);
  color: var(--ink);
}
.space .active, .tree-row.active > button > svg:first-child {
  background: var(--accent-soft);
  color: var(--accent);
}
.topbar, .context-bar, .actions { display: flex; align-items: center; gap: 4px; }
.topbar { flex: none; flex-wrap: wrap; min-height: calc(var(--hit) + 12px); padding: 4px 12px; border-bottom: 1px solid var(--rule); }
.context-bar { min-width: min(100%, 280px); flex: 1; }
.context-bar:has(+ a) { min-width: 0; }
.actions { flex-wrap: wrap; }
.save-status { flex: 1; min-width: 4em; padding-inline: 4px; font-size: 12px; overflow-wrap: anywhere; }
.save-status.warning { color: var(--dot-danger); font-weight: 500; }
.more-menu {
  z-index: 45;
  min-width: 180px;
  max-height: var(--reka-dropdown-menu-content-available-height);
  overflow-y: auto;
  background: var(--surface-0);
  border: 1px solid var(--rule-strong);
  border-radius: 10px;
  padding: 4px;
  box-shadow: var(--shadow-modal);
}
.more-menu [role="menuitem"] { display: flex; align-items: center; gap: 8px; min-height: var(--nav-height); padding: 4px 12px; border-radius: var(--radius-sm); cursor: pointer; font-size: 13px; }
.more-menu [data-disabled] { opacity: .5; cursor: not-allowed; }
.document-column { container-type: inline-size; }
.document-title { display: flex; flex: none; align-items: center; gap: 12px; width: min(100%, 920px); margin-inline: auto; padding: 20px 40px 12px; }
.document-title input { font-size: 32px; font-weight: 650; line-height: 1.35; letter-spacing: -.02em; border-radius: var(--radius-sm); }
@container (max-width: 620px) {
  .document-title { padding: 12px 16px 8px 28px; gap: 8px; }
  .document-title input { font-size: 24px; }
}
.panel { width: min(340px, 100%); background: var(--surface-0); }
.panel-body { overscroll-behavior: contain; padding-bottom: max(16px, env(safe-area-inset-bottom)); overflow-wrap: anywhere; }
.scrim { position: fixed; inset: 0; z-index: 39; background: rgb(0 0 0 / 35%); }
.drawer { position: fixed; inset-block: 0; z-index: 40; box-shadow: var(--shadow-modal); }
.tree.drawer { left: 0; width: min(300px, 100%); }
.panel.drawer { right: 0; }
.library { background: var(--canvas); }
.starter, .records { background: var(--surface-0); border: 1px solid var(--rule); border-radius: 10px; }
.starter {
  display: flex;
  flex-direction: column;
  align-items: start;
  gap: 4px;
  text-align: left;
  cursor: pointer;
  padding: var(--card-pad);
  border-color: var(--rule-strong);
  transition: border-color 120ms, background-color 120ms;
}
.starter:hover { background: var(--accent-soft); border-color: var(--accent); }
.starter b { font-size: 14px; margin-top: 8px; font-weight: 600; }
.starter small { color: var(--ink-3); font-size: 12px; }
.record-head, .record { padding-inline: 16px; min-height: var(--row-height); }
.record-head { min-height: var(--nav-height); }
.record:hover { background: var(--surface-1); }
.record > button:first-of-type { font-size: 14px; font-weight: 500; min-height: var(--hit); }
.action-slot { width: var(--hit); }
.file-icon { color: var(--ink-3); }
.file-icon.folder { color: var(--accent); }
@media (min-width: 640px) {
  .record-head > span:nth-child(2), .record .type { width: 14%; }
  .record-head > span:nth-child(3), .record .type + span { width: 15%; }
  .record-head > span:nth-child(4), .record time { width: 20%; font-variant-numeric: tabular-nums; }
}
@media (max-width: 767px) {
  .topbar { gap: 0; padding: 4px 8px; }
  .actions { width: 100%; justify-content: space-between; gap: 2px; }
  .actions .dh-btn { padding-inline: 6px; gap: 4px; }
  .starter, .record { padding-inline: 12px; }
  .record { gap: 8px; }
  .document-title input { font-size: 24px; }
}
@media (pointer: coarse) {
  .space { --hit: 44px; }
  .filter, .row-measure, .more-menu [role="menuitem"] { min-height: 44px; }
  .tree-row .icon { width: 44px; }
  .actions .dh-btn { min-width: 44px; }
}
</style>
