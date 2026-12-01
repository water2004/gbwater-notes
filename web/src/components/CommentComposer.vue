<script setup lang="ts">
import { computed, onMounted, ref, useId } from 'vue'
import { maxCommentLength } from '@/lib/comments'

const props = defineProps<{ body: string; label: string; action: string; busy: boolean; error: string }>()
const emit = defineEmits<{ change: [string]; submit: []; close: [] }>()
const text = ref<HTMLTextAreaElement>()
const field = useId()
const length = computed(() => Array.from(props.body.trim()).length)
onMounted(() => text.value?.focus({ preventScroll: true }))
</script>

<template>
  <form class="comment-form" @submit.prevent="emit('submit')">
    <label :for="field">{{ label }}</label>
    <textarea ref="text" :id="field" :value="body" rows="3" :maxlength="maxCommentLength * 2" required
      :readonly="busy" placeholder="写下你的看法…" :aria-describedby="`${field}-length`"
      @input="emit('change', ($event.currentTarget as HTMLTextAreaElement).value)" />
    <p v-if="error" class="error-message" role="alert">{{ error }}</p>
    <div class="comment-form-actions">
      <small :id="`${field}-length`" :class="{ 'error-message': length > maxCommentLength }">{{ length }} / {{ maxCommentLength }}</small>
      <button type="button" class="button button-quiet" :disabled="busy" @click="emit('close')">收起</button>
      <button type="submit" class="button button-primary" :disabled="busy || length === 0 || length > maxCommentLength">
        {{ busy ? '提交中…' : action }}
      </button>
    </div>
  </form>
</template>
