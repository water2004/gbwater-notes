<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useHead } from '@unhead/vue'
import AppIcon from '@/components/AppIcon.vue'
import { api } from '@/lib/api'
import { buildStateLabel, useAdminPublish } from '@/lib/adminPublish'
import { adminEditorPath, type AdminNote } from '@/lib/adminNotes'

interface Overview {
  notes: number
  courses: number
  published: number
  drafts: number
  users: number
  recentNotes: AdminNote[]
}

const overview = ref<Overview>()
const { status } = useAdminPublish()
const requests = new AbortController()
const loading = ref(true)
const error = ref('')
useHead({ title: '工作台 · 碧山秋云' })

const recentNotes = computed(() => overview.value?.recentNotes ?? [])

async function load() {
  loading.value = true
  error.value = ''
  try {
    overview.value = await api<Overview>('/admin/overview', { signal: requests.signal })
  } catch (reason) {
    if (!requests.signal.aborted) error.value = reason instanceof Error ? reason.message : '读取工作台失败'
  } finally {
    loading.value = false
  }
}
function formatDate(value: string) { return new Date(value).toLocaleString('zh-CN', { hour12: false }) }
onMounted(load)
onBeforeUnmount(() => requests.abort())
</script>

<template>
  <div class="workbench-home">
    <header class="admin-page-header">
      <div><h1>工作台</h1><p>接着写笔记，或检查发布状态。</p></div>
      <RouterLink to="/admin/editor" class="button button-primary"><AppIcon name="plus" :size="17" />新建笔记</RouterLink>
    </header>
    <p v-if="error" class="error-message" role="alert">{{ error }} <button type="button" class="text-link" @click="load">重新读取</button></p>
    <div class="workbench-start">
      <section class="admin-panel workbench-recent">
        <div class="panel-heading"><h2>继续编辑</h2><RouterLink to="/admin/notes" class="text-link">全部笔记 <AppIcon name="arrowRight" :size="14" /></RouterLink></div>
        <p v-if="loading" class="form-hint">正在读取最近笔记…</p>
        <p v-else-if="!recentNotes.length && !error" class="form-hint">保存一篇笔记后，就可以在这里继续编辑。</p>
        <RouterLink v-for="note in recentNotes" :key="note.id" :to="adminEditorPath(note.id)" class="revision-row">
          <span><strong>{{ note.title }}</strong><small>{{ note.categoryTitle || note.category }} / {{ note.course }}{{ note.draft ? ' · 草稿' : '' }}</small></span>
          <span class="revision-action">{{ formatDate(note.modified) }} <AppIcon name="chevronRight" :size="15" /></span>
        </RouterLink>
      </section>
      <div class="workbench-shortcuts">
        <section class="admin-panel workbench-counts">
          <h2>笔记</h2>
          <RouterLink to="/admin/notes"><span>全部</span><strong>{{ overview?.notes ?? '—' }}</strong></RouterLink>
          <RouterLink :to="{ path: '/admin/notes', query: { status: 'draft' } }"><span>草稿</span><strong>{{ overview?.drafts ?? '—' }}</strong></RouterLink>
          <RouterLink :to="{ path: '/admin/notes', query: { status: 'published' } }"><span>设为公开</span><strong>{{ overview?.published ?? '—' }}</strong></RouterLink>
        </section>
        <RouterLink to="/admin/publish" class="workbench-publish-link">
          <AppIcon name="build" :size="18" />
          <span><strong>发布</strong><small>{{ status ? buildStateLabel[status.state] : '查看构建状态' }}</small></span>
          <AppIcon name="arrowRight" :size="16" />
        </RouterLink>
        <RouterLink to="/admin/reading-stats" class="workbench-publish-link">
          <AppIcon name="chart" :size="18" />
          <span><strong>阅读统计</strong><small>查看趋势和笔记排行</small></span>
          <AppIcon name="arrowRight" :size="16" />
        </RouterLink>
      </div>
    </div>
  </div>
</template>
