<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useTemplateRef } from 'vue'
import { useHead } from '@unhead/vue'
import AppIcon from '@/components/AppIcon.vue'
import AdminDialog from '@/components/AdminDialog.vue'
import { adminEditorPath } from '@/lib/adminNotes'
import { commentAnchor, commentDate, listAdminComments, moderateAdminComment, type AdminComment, type CommentFilter, type CommentStatus } from '@/lib/comments'
import { notePath } from '@/lib/content'

const labels: Record<CommentStatus, string> = { visible: '可见', hidden: '已隐藏', withdrawn: '已撤回' }
const states: { value: CommentFilter['state']; label: string }[] = [
  { value: '', label: '全部' },
  { value: 'visible', label: labels.visible },
  { value: 'hidden', label: labels.hidden },
  { value: 'withdrawn', label: labels.withdrawn },
]
const emptyFields = { title: '', author: '', from: '', to: '' }
const emptyFilter: CommentFilter = { ...emptyFields, noteId: '', state: '' }
const fields = ref({ ...emptyFields })
const filter = ref({ ...emptyFilter })
const selectedNoteTitle = ref('')
const showFilters = ref(false)
const titleInput = useTemplateRef<HTMLInputElement>('titleInput')
const noteScopeButton = useTemplateRef<HTMLButtonElement>('noteScopeButton')
const moreFiltersButton = useTemplateRef<HTMLButtonElement>('moreFiltersButton')
const detailsApplied = computed(() => Boolean(filter.value.author || filter.value.from || filter.value.to))
const dateRange = computed(() => {
  const { from, to } = filter.value
  if (from && to) return from === to ? from : `${from} 至 ${to}`
  return from ? `${from} 起` : to ? `截至 ${to}` : ''
})
const invalidRange = computed(() => Boolean(fields.value.from && fields.value.to && fields.value.from > fields.value.to))
const filtered = computed(() => Boolean(filter.value.state || filter.value.title || filter.value.noteId || detailsApplied.value))
const comments = ref<AdminComment[]>([])
const cursor = ref('')
const loading = ref(true)
const error = ref('')
const notice = ref('')
let listRequest: AbortController | undefined
const mutations = new AbortController()

const selected = ref<AdminComment>()
const hiding = computed(() => selected.value?.status !== 'hidden')
const reason = ref('')
const moderationError = ref('')
const saving = ref(false)

useHead({ title: '评论管理 · 碧山秋云' })

async function load(before = '') {
  listRequest?.abort()
  const current = new AbortController()
  listRequest = current
  loading.value = true
  error.value = ''
  try {
    const page = await listAdminComments(filter.value, before, current.signal)
    if (!current.signal.aborted) {
      comments.value = before ? [...comments.value, ...page.comments] : page.comments
      cursor.value = page.next ?? ''
    }
  } catch (cause) {
    if (!current.signal.aborted) error.value = cause instanceof Error ? cause.message : '读取评论失败'
  } finally {
    if (!current.signal.aborted) loading.value = false
  }
}

function refreshList() {
  comments.value = []
  cursor.value = ''
  notice.value = ''
  void load()
}

function applyTitle() {
  filter.value.title = fields.value.title.trim()
  refreshList()
}

function applyDetails() {
  if (invalidRange.value) return
  const { author, from, to } = fields.value
  filter.value = { ...filter.value, author: author.trim(), from, to }
  showFilters.value = false
  refreshList()
  void nextTick(() => moreFiltersButton.value?.focus())
}

function setState(state: CommentFilter['state']) {
  if (filter.value.state === state) return
  filter.value.state = state
  refreshList()
}

function onlyNote(note: AdminComment['note']) {
  fields.value.title = ''
  filter.value = { ...filter.value, title: '', noteId: note.id }
  selectedNoteTitle.value = note.title
  refreshList()
  void nextTick(() => noteScopeButton.value?.focus())
}

function clearNote() {
  selectedNoteTitle.value = ''
  filter.value.noteId = ''
  refreshList()
  void nextTick(() => titleInput.value?.focus())
}

function clearFilters() {
  fields.value = { ...emptyFields }
  filter.value = { ...emptyFilter }
  selectedNoteTitle.value = ''
  refreshList()
  void nextTick(() => titleInput.value?.focus())
}

function askModeration(comment: AdminComment) {
  selected.value = comment
  moderationError.value = ''
  reason.value = ''
}

async function confirmModeration() {
  const target = selected.value
  const hidden = hiding.value
  if (!target || saving.value || (hidden && !reason.value.trim())) return
  saving.value = true
  moderationError.value = ''
  try {
    await moderateAdminComment(target.id, hidden, reason.value.trim(), mutations.signal)
    const updated: AdminComment = { ...target, status: hidden ? 'hidden' : 'visible', reason: hidden ? reason.value.trim() : undefined }
    comments.value = comments.value.map(comment => comment.id === target.id ? updated : comment)
      .filter(comment => !filter.value.state || comment.status === filter.value.state)
    notice.value = hidden ? '评论已隐藏' : '评论已恢复'
    selected.value = undefined
    if (!comments.value.length && cursor.value) void load(cursor.value)
  } catch (cause) {
    if (!mutations.signal.aborted) moderationError.value = cause instanceof Error ? cause.message : '处理评论失败'
  } finally {
    saving.value = false
  }
}

onMounted(() => { void load() })
onBeforeUnmount(() => { listRequest?.abort(); mutations.abort() })
</script>

<template>
  <div class="admin-comments-page">
    <header class="admin-page-header"><h1>评论管理</h1></header>
    <section class="admin-panel admin-comments-panel" aria-label="评论列表">
      <div class="admin-comment-search">
        <div class="admin-comment-toolbar">
          <div class="segmented-control admin-comment-states" role="group" aria-label="评论状态">
            <button v-for="state in states" :key="state.value" type="button" :aria-pressed="filter.state === state.value"
              @click="setState(state.value)">{{ state.label }}</button>
          </div>
          <div v-if="filter.noteId" class="admin-comment-note-scope">
            <span>仅看「{{ selectedNoteTitle }}」</span>
            <button ref="noteScopeButton" type="button" class="icon-button icon-button-compact" aria-label="取消限定文章" title="取消限定文章" @click="clearNote">
              <AppIcon name="close" :size="16" />
            </button>
          </div>
          <form v-else class="admin-comment-query" @submit.prevent="applyTitle">
            <label class="admin-filter-search">
              <AppIcon name="search" :size="16" />
              <input ref="titleInput" v-model="fields.title" name="title" type="search" maxlength="120" placeholder="文章标题" aria-label="文章标题">
            </label>
            <button type="submit" class="button button-quiet">搜索</button>
          </form>
          <button ref="moreFiltersButton" type="button" class="button button-quiet admin-comment-more-filters" aria-controls="admin-comment-details"
            :aria-expanded="showFilters" @click="showFilters = !showFilters">
            更多筛选 <AppIcon name="chevronDown" :size="15" />
          </button>
        </div>
        <form v-show="showFilters" id="admin-comment-details" class="admin-comment-details" @submit.prevent="applyDetails">
          <label class="form-field comment-author-filter">
            <span>作者</span>
            <input v-model="fields.author" name="author" type="search" maxlength="120" placeholder="按用户名查找">
          </label>
          <label class="form-field">
            <span>起始日期</span>
            <input v-model="fields.from" name="from" type="date" :aria-invalid="invalidRange || undefined" :aria-describedby="invalidRange ? 'admin-comment-date-error' : undefined">
          </label>
          <label class="form-field">
            <span>结束日期</span>
            <input v-model="fields.to" name="to" type="date" :aria-invalid="invalidRange || undefined" :aria-describedby="invalidRange ? 'admin-comment-date-error' : undefined">
          </label>
          <button type="submit" class="button button-primary" :disabled="invalidRange">应用筛选</button>
          <p v-if="invalidRange" id="admin-comment-date-error" class="form-hint form-hint-error">起始日期不能晚于结束日期。</p>
        </form>
      </div>
      <div v-if="filter.title || detailsApplied" class="admin-comment-filter">
        <span v-if="filter.title">文章 · {{ filter.title }}</span>
        <span v-if="filter.author">作者 · {{ filter.author }}</span>
        <span v-if="dateRange">日期 · {{ dateRange }}</span>
        <button type="button" class="text-link" @click="clearFilters">清除筛选</button>
      </div>
      <p v-if="notice" class="admin-comment-feedback" role="status">{{ notice }}</p>
      <div class="admin-comment-results" :aria-busy="loading">
        <p v-if="loading && !comments.length" class="admin-comment-placeholder" role="status">正在加载评论…</p>
        <div v-else-if="!error && !comments.length" class="admin-comment-placeholder" role="status">
          <AppIcon name="message" :size="25" />
          <p>{{ filtered ? '没有符合条件的评论' : '还没有评论' }}</p>
        </div>
        <ol v-if="comments.length" class="admin-comment-list">
          <li v-for="comment in comments" :key="comment.id" class="admin-comment">
            <div class="admin-comment-heading">
              <div class="admin-comment-identity">
                <strong>{{ comment.author }}</strong>
                <time :datetime="comment.createdAt">{{ commentDate.format(new Date(comment.createdAt)) }}</time>
                <span v-if="comment.status !== 'visible'" class="admin-comment-status" :class="comment.status">{{ labels[comment.status] }}</span>
              </div>
              <button v-if="comment.status !== 'withdrawn'" type="button"
                :class="['button button-compact admin-comment-moderate', comment.status === 'visible' ? 'button-quiet' : 'button-primary']"
                :disabled="loading" @click="askModeration(comment)">{{ comment.status === 'hidden' ? '恢复' : '隐藏' }}</button>
            </div>
            <p v-if="comment.replyToId" class="admin-comment-reply">回复 {{ comment.replyTo || '已移除的评论' }}</p>
            <p v-if="comment.body" class="comment-text">{{ comment.body }}</p>
            <p v-if="comment.reason" class="admin-comment-reason"><strong>隐藏原因</strong> {{ comment.reason }}</p>
            <div class="admin-comment-source">
              <RouterLink v-if="comment.note.draft" :to="adminEditorPath(comment.note.id)" class="text-link">
                <AppIcon name="file" :size="14" /><span>{{ comment.note.title }} · 草稿</span>
              </RouterLink>
              <RouterLink v-else :to="notePath(comment.note) + commentAnchor(comment.status === 'visible' ? comment.id : (comment.threadId ?? comment.id))"
                target="_blank" rel="noopener" class="text-link" title="打开文章中的讨论">
                <AppIcon name="file" :size="14" /><span>{{ comment.note.title }}</span><AppIcon name="external" :size="12" />
              </RouterLink>
              <button v-if="filter.noteId !== comment.note.id" type="button" class="text-link admin-comment-source-filter"
                @click="onlyNote(comment.note)">只看这篇</button>
            </div>
          </li>
        </ol>
        <div v-if="error || cursor" class="admin-comment-footer">
          <p v-if="error" class="error-message" role="alert">
            {{ error }} <button v-if="!cursor" type="button" class="text-link" @click="load()">重试</button>
          </p>
          <button v-if="cursor" type="button" class="button button-quiet" :disabled="loading" @click="load(cursor)">
            {{ loading ? '加载中…' : '查看更早的评论' }}
          </button>
        </div>
      </div>
    </section>
    <AdminDialog v-if="selected" :title="hiding ? '隐藏评论' : '恢复评论'" class="comment-moderation-dialog" @close="!saving && (selected = undefined)">
      <form class="comment-moderation-form" @submit.prevent="confirmModeration">
        <p class="comment-text">{{ selected.body }}</p>
        <label v-if="hiding" class="form-field">
          <span>隐藏原因</span>
          <textarea v-model="reason" rows="3" maxlength="300" required placeholder="供管理员查看" :readonly="saving" />
        </label>
        <p v-else>恢复后，这条评论会随公开笔记显示。</p>
        <p v-if="moderationError" class="error-message" role="alert">{{ moderationError }}</p>
        <div class="comment-form-actions">
          <button class="button button-quiet" type="button" autofocus :disabled="saving" @click="selected = undefined">取消</button>
          <button :class="['button', hiding ? 'button-danger' : 'button-primary']" type="submit"
            :disabled="saving || (hiding && !reason.trim())">{{ saving ? '处理中…' : hiding ? '隐藏评论' : '恢复评论' }}</button>
        </div>
      </form>
    </AdminDialog>
  </div>
</template>
