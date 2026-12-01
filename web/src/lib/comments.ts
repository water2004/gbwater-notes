import { api } from './api'

export const maxCommentLength = 2000
export type CommentStatus = 'visible' | 'hidden' | 'withdrawn'

export interface NoteComment {
  id: string
  threadId?: string
  replyToId?: string
  author: string
  replyTo?: string
  body: string
  createdAt: string
  editedAt?: string
  status: CommentStatus
  own?: boolean
  replyCount?: number
}

export interface AdminComment extends NoteComment {
  note: { id: string; title: string; slug: string; draft: boolean }
  reason?: string
}

export interface CommentFilter {
  noteId: string
  title: string
  author: string
  state: CommentStatus | ''
  from: string
  to: string
}

export interface CommentPage<T> {
  comments: T[]
  next?: string
}

export interface CommentDiscussion extends CommentPage<NoteComment> {
  total: number
  focusThread?: NoteComment
  focusReply?: NoteComment
}

export function listNoteComments(noteId: string, before: string, focus: string, signal: AbortSignal) {
  const query = new URLSearchParams({ noteId, before, focus })
  return api<CommentDiscussion>(`/public/comments?${query}`, { signal })
}

export function listCommentReplies(noteId: string, threadId: string, after: string, signal: AbortSignal) {
  const query = new URLSearchParams({ noteId, after })
  return api<CommentPage<NoteComment>>(`/public/comments/${encodeURIComponent(threadId)}/replies?${query}`, { signal })
}

export function createNoteComment(noteId: string, body: string, requestId: string, replyTo: string | undefined, signal: AbortSignal) {
  return api<NoteComment>('/me/comments', { method: 'POST', json: { noteId, body, requestId, replyTo }, signal })
}

export function editNoteComment(id: string, body: string, signal: AbortSignal) {
  return api<{ ok: boolean }>(`/me/comments/${encodeURIComponent(id)}`, { method: 'PATCH', json: { body }, signal })
}

export function withdrawNoteComment(id: string, signal: AbortSignal) {
  return api<{ ok: boolean }>(`/me/comments/${encodeURIComponent(id)}`, { method: 'DELETE', signal })
}

export function listAdminComments(filter: CommentFilter, before: string, signal: AbortSignal) {
  const query = new URLSearchParams({ ...filter, before })
  return api<CommentPage<AdminComment>>(`/admin/comments?${query}`, { signal })
}

export function moderateAdminComment(id: string, hidden: boolean, reason: string, signal: AbortSignal) {
  return api<{ ok: boolean }>(`/admin/comments/${encodeURIComponent(id)}`, { method: 'PATCH', json: { hidden, reason }, signal })
}

export function commentAnchor(id: string) { return `#comment-${id}` }

export function locateComment(id: string, signal: AbortSignal) {
  return api<{ noteId: string }>(`/public/comments/${encodeURIComponent(id)}`, { signal })
}

export const commentDate = new Intl.DateTimeFormat('zh-CN', {
  year: 'numeric', month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
})
