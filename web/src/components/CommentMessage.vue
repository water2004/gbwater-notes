<script setup lang="ts">
import { commentDate, type NoteComment } from '@/lib/comments'

defineProps<{ comment: NoteComment; signedIn: boolean; disabled: boolean }>()
const emit = defineEmits<{
  reply: []
  edit: []
  withdraw: []
  copy: []
}>()
</script>

<template>
  <div class="comment-message">
    <template v-if="comment.status === 'visible'">
      <div class="comment-meta">
        <strong>{{ comment.author }}</strong>
        <span v-if="comment.replyToId" class="comment-reply-to">回复 {{ comment.replyTo || '已移除的评论' }}</span>
        <time :datetime="comment.createdAt">{{ commentDate.format(new Date(comment.createdAt)) }}</time>
        <span v-if="comment.editedAt" class="comment-edited" :title="commentDate.format(new Date(comment.editedAt))">已编辑</span>
      </div>
      <p class="comment-text">{{ comment.body }}</p>
      <div class="comment-actions">
        <button v-if="signedIn" type="button" class="text-link" :disabled="disabled" @click="emit('reply')">回复</button>
        <button v-if="signedIn && comment.own" type="button" class="text-link" :disabled="disabled" @click="emit('edit')">编辑</button>
        <button v-if="signedIn && comment.own" type="button" class="text-link danger" :disabled="disabled" @click="emit('withdraw')">撤回</button>
        <button type="button" class="text-link" @click="emit('copy')">复制链接</button>
      </div>
    </template>
    <p v-else class="comment-placeholder">{{ comment.status === 'hidden' ? '此评论已由管理员隐藏' : '作者已撤回此评论' }}</p>
  </div>
</template>
