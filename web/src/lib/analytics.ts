import { ref, watch } from 'vue'
import { api } from '@/lib/api'

export interface PopularNote {
  id: string
  slug: string
  title: string
  category: string
  categoryTitle: string
  course: string
  courseSlug: string
  views: number
  recentViews: number
}

const attempted = new Set<string>()

export async function getPopularNotes(limit = 6) {
  const response = await api<{ notes: PopularNote[] }>(`/public/popular-notes?limit=${limit}`, { cache: 'no-cache' })
  return response.notes
}

async function trackNoteView(noteId: string) {
  if (!noteId || attempted.has(noteId)) return
  const key = `gbwater-note-view:${noteId}`
  try {
    if (sessionStorage.getItem(key)) return
  } catch (_) { /* A memory guard still prevents duplicate mounts. */ }
  attempted.add(noteId)
  try { sessionStorage.setItem(key, '1') } catch (_) { /* Storage can be unavailable in private contexts. */ }
  try {
    await api('/public/note-view', { method: 'POST', json: { id: noteId }, keepalive: true })
  } catch {
    attempted.delete(noteId)
    try { sessionStorage.removeItem(key) } catch (_) { /* Nothing else to clean up. */ }
  }
}

export const formatViews = new Intl.NumberFormat('zh-CN').format

export function useNoteViews(noteID: () => string | undefined, record = false) {
  const views = ref<number>()
  watch(noteID, async (id, _, onCleanup) => {
    views.value = undefined
    if (!id) return
    const request = new AbortController()
    onCleanup(() => request.abort())
    if (record) await trackNoteView(id)
    if (request.signal.aborted) return
    try {
      const result = await api<{ views: number }>(`/public/note-view?${new URLSearchParams({ id })}`, { signal: request.signal })
      if (!request.signal.aborted) views.value = result.views
    } catch { /* The count is optional on public pages. */ }
  }, { immediate: true })
  return views
}
