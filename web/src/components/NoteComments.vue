<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AdminDialog from './AdminDialog.vue'
import CommentComposer from './CommentComposer.vue'
import CommentMessage from './CommentMessage.vue'
import { ApiError } from '@/lib/api'
import { commentAnchor, createNoteComment, editNoteComment, listCommentReplies, listNoteComments, maxCommentLength, withdrawNoteComment, type NoteComment } from '@/lib/comments'
import { refreshSession, session } from '@/lib/session'

const props = defineProps<{ noteId: string; articleReady: boolean }>()
const emit = defineEmits<{ count: [number] }>()
const route = useRoute()
const router = useRouter()
const threads = ref<NoteComment[]>([])
const focusThread = ref<NoteComment>()
const displayedThreads = computed(() => {
  const focused = focusThread.value
  return focused && !threads.value.some(thread => thread.id === focused.id) ? [focused, ...threads.value] : threads.value
})
const focusedID = computed(() => /^#comment-([1-9][0-9]{0,18})$/.exec(route.hash)?.[1] ?? '')
const scrollTarget = ref('')
const next = ref('')
const loaded = ref(false)
const loading = ref(true)
const listError = ref('')
const notice = ref('')
const requests = new AbortController()
let listRequest: AbortController | undefined

interface Replies {
  comments: NoteComment[]
  focused?: NoteComment
  next: string
  open: boolean
  loaded: boolean
  loading: boolean
  error: string
}

const replies = reactive<Record<string, Replies>>({})
function repliesFor(id: string) {
  replies[id] ??= { comments: [], next: '', open: false, loaded: false, loading: false, error: '' }
  return replies[id]
}

function mergeComments(first: NoteComment[], second: NoteComment[]) {
  return [...new Map([...first, ...second].map(comment => [comment.id, comment])).values()]
}

function displayedReplies(state?: Replies) {
  if (!state) return []
  if (!state.focused || state.comments.some(comment => comment.id === state.focused?.id)) return state.comments
  return [...state.comments, state.focused]
    .sort((a, b) => a.id.length - b.id.length || a.id.localeCompare(b.id))
}

async function loadReplies(thread: string, more = false) {
  const state = repliesFor(thread)
  if (state.loading) return
  state.open = true
  state.loading = true
  state.error = ''
  try {
    const page = await listCommentReplies(props.noteId, thread, more ? state.next : '', requests.signal)
    state.comments = more ? mergeComments(state.comments, page.comments) : page.comments
    state.next = page.next ?? ''
    state.loaded = true
  } catch (reason) {
    if (!requests.signal.aborted) state.error = reason instanceof Error ? reason.message : '无法加载回复'
  } finally {
    state.loading = false
  }
}

function toggleReplies(thread: string) {
  const state = repliesFor(thread)
  state.open = !state.open
  if (state.open && !state.loaded) void loadReplies(thread)
}

async function scrollToComment() {
  if (!scrollTarget.value || !props.articleReady) return
  await nextTick()
  const element = document.getElementById('comment-' + scrollTarget.value)
  element?.scrollIntoView({ block: 'center' })
  element?.focus({ preventScroll: true })
}

async function load(before = '', focus = focusedID.value, navigate = false) {
  listRequest?.abort()
  const current = new AbortController()
  listRequest = current
  loading.value = true
  listError.value = ''
  try {
    const page = await listNoteComments(props.noteId, before, before ? '' : focus, current.signal)
    if (current.signal.aborted) return
    threads.value = before ? mergeComments(threads.value, page.comments) : page.comments
    next.value = page.next ?? ''
    loaded.value = true
    if (before) return
    emit('count', page.total)
    focusThread.value = page.focusThread
    if (page.focusThread && page.focusReply) {
      const state = repliesFor(page.focusThread.id)
      state.focused = page.focusReply
      state.open = true
      if (!state.loaded) await loadReplies(page.focusThread.id)
    }
    if (navigate && focus && !current.signal.aborted) {
      scrollTarget.value = page.focusThread ? focus : ''
      if (scrollTarget.value) await scrollToComment()
      else notice.value = '所链接的评论已不可用'
    }
  } catch (reason) {
    if (!current.signal.aborted) listError.value = reason instanceof Error ? reason.message : '无法加载评论'
  } finally {
    if (!current.signal.aborted) loading.value = false
  }
}

type Action = 'comment' | 'reply' | 'edit'
interface Draft {
  action: Action
  targetId?: string
  rootId?: string
  author?: string
  body: string
  requestId?: string
}

const draft = ref<Draft>()
const sending = ref(false)
const sendError = ref('')
const loginTarget = ref('')
const loginNext = computed(() => route.path + (loginTarget.value ? commentAnchor(loginTarget.value) : route.hash || '#comments'))
const composerInThread = computed(() => {
  const item = draft.value
  if (!item?.rootId || !displayedThreads.value.some(thread => thread.id === item.rootId)) return false
  if (item.rootId === item.targetId) return true
  const state = replies[item.rootId]
  return state?.open && displayedReplies(state).some(reply => reply.id === item.targetId)
})
const composer = computed(() => ({
  body: draft.value?.body ?? '',
  label: draft.value?.action === 'edit' ? '编辑评论' : draft.value?.action === 'reply' ? '回复 ' + draft.value.author : '发表评论',
  action: draft.value?.action === 'edit' ? '保存修改' : draft.value?.action === 'reply' ? '发布回复' : '发布评论',
  busy: sending.value,
  error: sendError.value,
}))

function storageBase(owner: string) {
  return 'gbwater-comment-drafts:' + encodeURIComponent(owner) + ':' + encodeURIComponent(props.noteId) + ':'
}

function draftKey(item: Draft) {
  return item.action + ':' + (item.targetId ?? 'root')
}

function readDraft(owner: string, key: string): Draft | undefined {
  try {
    const raw = sessionStorage.getItem(storageBase(owner) + key)
    if (!raw) return
    const value: Draft = JSON.parse(raw)
    if (value && typeof value.body === 'string' && ['comment', 'reply', 'edit'].includes(value.action)) return value
  } catch { /* The editor still works when session storage is unavailable. */ }
}

function remember(item: Draft) {
  const owner = session.user?.id
  if (!owner) return
  try {
    const base = storageBase(owner)
    sessionStorage.setItem(base + draftKey(item), JSON.stringify(item))
    sessionStorage.setItem(base + 'active', draftKey(item))
  } catch { /* Preserve the text in the current tab's editor. */ }
}

function openComposer(action: Action, comment?: NoteComment) {
  const owner = session.user?.id
  if (!owner || sending.value) return
  const fallback: Draft = {
    action, targetId: comment?.id, rootId: comment?.threadId || comment?.id,
    author: comment?.author, body: action === 'edit' ? comment?.body ?? '' : '',
  }
  draft.value = readDraft(owner, draftKey(fallback)) ?? fallback
  sendError.value = ''
  remember(draft.value)
}

function changeBody(body: string) {
  if (!draft.value || sending.value || draft.value.body === body) return
  draft.value.body = body
  draft.value.requestId = undefined
  remember(draft.value)
}

function closeComposer() {
  const owner = session.user?.id
  if (owner) {
    try { sessionStorage.removeItem(storageBase(owner) + 'active') } catch { /* The composer can still close. */ }
  }
  draft.value = undefined
  sendError.value = ''
}

async function send() {
  const item = draft.value
  const owner = session.user?.id
  if (!item || !owner || sending.value || !item.body.trim() || Array.from(item.body.trim()).length > maxCommentLength) return
  sending.value = true
  sendError.value = ''
  try {
    let focus = item.targetId ?? ''
    if (item.action === 'edit' && item.targetId) {
      await editNoteComment(item.targetId, item.body, requests.signal)
    } else {
      item.requestId ??= Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join('')
      remember(item)
      const posted = await createNoteComment(props.noteId, item.body, item.requestId, item.targetId, requests.signal)
      focus = posted.id
    }
    try { sessionStorage.removeItem(storageBase(owner) + draftKey(item)) } catch { /* Submission already succeeded. */ }
    closeComposer()
    if (item.rootId) delete replies[item.rootId]
    notice.value = item.action === 'edit' ? '修改已保存' : item.action === 'reply' ? '回复已发布' : '评论已发布'
    await load('', focus)
  } catch (reason) {
    if (requests.signal.aborted) return
    sendError.value = reason instanceof Error ? reason.message : '提交评论失败'
    if (reason instanceof ApiError && reason.status === 401) {
      loginTarget.value = item.targetId ?? ''
      notice.value = '登录已过期，重新登录后可继续编辑'
      await refreshSession()
    }
  } finally {
    sending.value = false
  }
}

const withdrawing = ref<NoteComment>()
const withdrawBusy = ref(false)
const withdrawError = ref('')
function askWithdraw(comment: NoteComment) {
  withdrawing.value = comment
  withdrawError.value = ''
}

async function withdraw() {
  const comment = withdrawing.value
  if (!comment || withdrawBusy.value) return
  withdrawBusy.value = true
  withdrawError.value = ''
  try {
    await withdrawNoteComment(comment.id, requests.signal)
    const thread = comment.threadId || comment.id
    const open = replies[thread]?.open
    delete replies[thread]
    withdrawing.value = undefined
    notice.value = '评论已撤回'
    await load('', thread)
    if (open) await loadReplies(thread)
  } catch (reason) {
    if (!requests.signal.aborted) withdrawError.value = reason instanceof Error ? reason.message : '撤回失败'
  } finally {
    withdrawBusy.value = false
  }
}

async function copyComment(id: string) {
  shareLink.value = ''
  const href = router.resolve({ path: '/', query: { comment: id } }).href
  try {
    await navigator.clipboard.writeText(new URL(href, window.location.origin).href)
    notice.value = '评论链接已复制'
  } catch {
    notice.value = '无法访问剪贴板，可在新标签页打开分享链接后复制地址'
    shareLink.value = href
  }
}
const shareLink = ref('')

watch(() => session.user?.id, (owner, previous) => {
  if (owner !== previous) {
    draft.value = undefined
    for (const id of Object.keys(replies)) delete replies[id]
  }
  if (!owner) return
  try {
    const key = sessionStorage.getItem(storageBase(owner) + 'active')
    if (key) draft.value = readDraft(owner, key)
  } catch { /* A session without storage can still start a new comment. */ }
}, { immediate: true })

watch([focusedID, () => session.user?.id], ([id]) => {
  scrollTarget.value = ''
  if (id) notice.value = ''
  void load('', id || draft.value?.targetId || '', Boolean(id))
}, { immediate: true })
watch(() => props.articleReady, ready => {
  if (ready) void scrollToComment()
})
onBeforeUnmount(() => { listRequest?.abort(); requests.abort() })
</script>

<template>
  <section id="comments" class="note-comments" aria-labelledby="note-comments-heading">
    <div class="comment-section-header">
      <h2 id="note-comments-heading">评论</h2>
      <button v-if="session.user && draft?.action !== 'comment'" class="button button-quiet" type="button" :disabled="sending" @click="openComposer('comment')">写评论</button>
      <RouterLink v-else-if="!session.user && session.ready" :to="{ path: '/login', query: { next: loginNext } }" class="text-link">登录后发表评论</RouterLink>
    </div>
    <CommentComposer v-if="session.user && draft && !composerInThread" v-bind="composer" @change="changeBody" @submit="send" @close="closeComposer" />
    <p v-if="notice" class="form-hint" role="status">
      {{ notice }} <a v-if="shareLink" :href="shareLink" target="_blank" rel="noopener" class="text-link">打开分享链接</a>
    </p>
    <p v-if="!loaded && loading" class="form-hint" role="status">正在加载评论…</p>
    <p v-if="listError" class="error-message" role="alert">
      {{ listError }} <button v-if="!loaded" type="button" class="text-link" @click="load()">重试</button>
    </p>
    <p v-else-if="loaded && !displayedThreads.length" class="form-hint comment-empty">还没有讨论。</p>
    <ol v-if="displayedThreads.length" class="comment-list">
      <li v-for="thread in displayedThreads" :id="'comment-' + thread.id" :key="thread.id" tabindex="-1" class="comment-entry comment-thread"
        :class="{ 'comment-focus': scrollTarget === thread.id }">
        <CommentMessage :comment="thread" :signed-in="!!session.user" :disabled="sending"
          @reply="openComposer('reply', thread)" @edit="openComposer('edit', thread)" @withdraw="askWithdraw(thread)" @copy="copyComment(thread.id)" />
        <CommentComposer v-if="session.user && draft?.targetId === thread.id" v-bind="composer" @change="changeBody" @submit="send" @close="closeComposer" />
        <button v-if="thread.replyCount" type="button" class="text-link comment-toggle"
          :aria-expanded="!!replies[thread.id]?.open" @click="toggleReplies(thread.id)">
          {{ replies[thread.id]?.open ? '收起回复' : '查看 ' + thread.replyCount + ' 条回复' }}
        </button>
        <div v-if="replies[thread.id]?.open" class="comment-replies">
          <ol class="comment-list">
            <li v-for="reply in displayedReplies(replies[thread.id])" :id="'comment-' + reply.id" :key="reply.id" tabindex="-1" class="comment-entry comment-reply"
              :class="{ 'comment-focus': scrollTarget === reply.id }">
              <CommentMessage :comment="reply" :signed-in="!!session.user" :disabled="sending"
                @reply="openComposer('reply', reply)" @edit="openComposer('edit', reply)" @withdraw="askWithdraw(reply)" @copy="copyComment(reply.id)" />
              <CommentComposer v-if="session.user && draft?.targetId === reply.id" v-bind="composer" @change="changeBody" @submit="send" @close="closeComposer" />
            </li>
          </ol>
          <p v-if="replies[thread.id]?.error" class="error-message" role="alert">
            {{ replies[thread.id]?.error }} <button type="button" class="text-link" @click="loadReplies(thread.id, !!replies[thread.id]?.next)">重试</button>
          </p>
          <button v-else-if="replies[thread.id]?.next || replies[thread.id]?.loading" type="button" class="text-link" :disabled="replies[thread.id]?.loading" @click="loadReplies(thread.id, true)">
            {{ replies[thread.id]?.loading ? '加载中…' : '查看更多回复' }}
          </button>
        </div>
      </li>
    </ol>
    <button v-if="next" class="button button-quiet comment-more" type="button" :disabled="loading || sending" @click="load(next)">
      {{ loading ? '加载中…' : '查看更早的讨论' }}
    </button>
    <AdminDialog v-if="withdrawing" title="撤回评论" class="comment-delete-dialog" @close="!withdrawBusy && (withdrawing = undefined)">
      <div class="comment-delete-body">
        <p>撤回后将移除你的正文，其他人的回复会保留。</p>
        <p v-if="withdrawError" class="error-message" role="alert">{{ withdrawError }}</p>
        <div class="comment-form-actions">
          <button type="button" class="button button-quiet" autofocus :disabled="withdrawBusy" @click="withdrawing = undefined">取消</button>
          <button type="button" class="button button-danger" :disabled="withdrawBusy" @click="withdraw">{{ withdrawBusy ? '撤回中…' : '撤回' }}</button>
        </div>
      </div>
    </AdminDialog>
  </section>
</template>
