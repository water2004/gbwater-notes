<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useHead } from '@unhead/vue'
import AppIcon from '@/components/AppIcon.vue'
import { formatViews } from '@/lib/analytics'
import { api } from '@/lib/api'
import { notePath } from '@/lib/content'

interface Course {
  category: string
  categoryTitle: string
  course: string
  courseSlug: string
}
interface RankedNote extends Course {
  id: string
  slug: string
  title: string
  views: number
}
interface Period { from: string; to: string }
interface ReadingStats extends Period {
  today: string
  views: number
  notes: RankedNote[]
  courses: Course[]
  daily: { date: string; views: number }[]
}

const presets = [1, 7, 30, 90]
const period = ref<number | Period>(30)
const customOpen = ref(false)
const dates = ref<Period>({ from: '', to: '' })
const category = ref('')
const course = ref('')
const result = ref<ReadingStats>()
const pending = ref(false)
const error = ref('')
let request: AbortController | undefined
const page = ref(1)
const pageSize = 12
const pageCount = computed(() => Math.ceil((result.value?.notes.length ?? 0) / pageSize))
const pageNotes = computed(() => result.value?.notes.slice((page.value - 1) * pageSize, page.value * pageSize) ?? [])
const categories = computed(() => new Map(result.value?.courses.map(item => [item.category, item.categoryTitle || item.category]) ?? []))
const courseKey = (item: Course) => `${item.category}/${item.courseSlug}`
const courses = computed(() => new Map((result.value?.courses ?? [])
  .filter(item => !category.value || item.category === category.value)
  .map(item => [courseKey(item), item])))

const day = 86400000
const dateKey = (time: number) => new Date(time).toISOString().slice(0, 10)
const shortDate = (date: string) => date.slice(5).replace('-', '/')
const periodLabel = (period: Period) => period.from === period.to ? period.from : `${period.from} 至 ${period.to}`
const buckets = computed(() => {
  if (!result.value) return []
  const start = Date.parse(result.value.from)
  const duration = (Date.parse(result.value.to) - start) / day + 1
  const step = duration <= 14 ? 1 : Math.ceil(duration / 16)
  const groups = Array.from({ length: Math.ceil(duration / step) }, (_, index) => ({
    from: dateKey(start + index * step * day),
    to: dateKey(start + Math.min((index + 1) * step, duration) * day - day),
    views: 0,
  }))
  for (const item of result.value.daily) {
    const group = groups[Math.floor((Date.parse(item.date) - start) / day / step)]
    if (group) group.views += item.views
  }
  return groups
})
const peak = computed(() => Math.max(1, ...buckets.value.map(item => item.views)))

useHead({ title: '阅读统计 · 碧山秋云' })

async function load() {
  request?.abort()
  const next = new AbortController()
  request = next
  pending.value = true
  error.value = ''
  const selected = courses.value.get(course.value)
  const query = new URLSearchParams({ category: category.value || selected?.category || '', course: selected?.courseSlug || '' })
  if (typeof period.value === 'number') query.set('days', String(period.value))
  else {
    query.set('from', period.value.from)
    query.set('to', period.value.to)
  }
  try {
    const stats = await api<ReadingStats>(`/admin/reading-stats?${query}`, { signal: next.signal })
    if (!next.signal.aborted) {
      result.value = stats
      page.value = 1
    }
  } catch (reason) {
    if (!next.signal.aborted) error.value = reason instanceof Error ? reason.message : '读取阅读统计失败'
  } finally {
    if (!next.signal.aborted) pending.value = false
  }
}

function choosePreset(days: number) {
  customOpen.value = false
  period.value = days
}
function chooseCustom() {
  if (customOpen.value) {
    customOpen.value = false
    return
  }
  if (result.value) dates.value = { from: result.value.from, to: result.value.to }
  customOpen.value = true
}
function applyDates(selection: Period) {
  period.value = { from: selection.from, to: selection.to }
  customOpen.value = false
}

watch([period, category, course], load, { immediate: true })
onBeforeUnmount(() => request?.abort())
</script>

<template>
  <div class="reading-stats">
    <header class="admin-page-header"><div><h1>阅读统计</h1><p>查看日期范围内各篇笔记的阅读次数。</p></div></header>

    <section class="admin-panel stats-controls" aria-label="筛选阅读统计">
      <div class="stats-filters">
        <div class="stats-periods" role="group" aria-label="日期范围">
          <button v-for="days in presets" :key="days" type="button" class="button button-quiet" :aria-pressed="period === days && !customOpen" @click="choosePreset(days)">
            {{ days === 1 ? '今天' : `近 ${days} 天` }}
          </button>
          <button type="button" class="button button-quiet" :aria-pressed="typeof period !== 'number' || customOpen"
            :aria-expanded="customOpen" aria-controls="stats-dates" @click="chooseCustom"><AppIcon name="clock" :size="15" />自选日期</button>
        </div>
        <div class="stats-scopes">
          <label><span>学科</span>
            <select v-model="category" @change="course = ''">
              <option value="">全部学科</option>
              <option v-for="[id, title] in categories" :key="id" :value="id">{{ title }}</option>
            </select>
          </label>
          <label><span>课程</span>
            <select v-model="course">
              <option value="">全部课程</option>
              <option v-for="[key, item] in courses" :key="key" :value="key">{{ item.course }}{{ category ? '' : ` · ${item.categoryTitle || item.category}` }}</option>
            </select>
          </label>
        </div>
      </div>
      <form v-if="customOpen" id="stats-dates" class="stats-dates" @submit.prevent="applyDates(dates)">
        <label><span>起始日期</span><input v-model="dates.from" type="date" :max="dates.to || result?.today" required></label>
        <label><span>结束日期</span><input v-model="dates.to" type="date" :min="dates.from" :max="result?.today" required></label>
        <button type="submit" class="button button-primary">应用日期</button>
      </form>
    </section>

    <p v-if="error" class="error-message" role="alert">{{ error }} <button type="button" class="text-link" @click="load">重新读取</button></p>
    <p v-if="pending && !result" class="search-status" role="status"><span class="loading-spinner" />正在读取统计…</p>
    <div v-if="result && !error" class="stats-results" :aria-busy="pending">
      <section class="admin-panel stats-trend">
        <div class="stats-heading">
          <div><h2>阅读趋势</h2><p>{{ periodLabel(result) }}</p></div>
          <div class="stats-numbers">
            <div><strong>{{ formatViews(result.views) }}</strong><span>区间阅读</span></div>
            <div><strong>{{ formatViews(result.notes.length) }}</strong><span>有阅读的笔记</span></div>
          </div>
        </div>
        <div v-if="result.views > 0" class="stats-bars" :style="{ '--bar-count': buckets.length }" aria-label="阅读趋势，选择柱形查看该时间段">
          <button v-for="bucket in buckets" :key="bucket.from" type="button" class="stats-bar"
            :title="`${periodLabel(bucket)}，${formatViews(bucket.views)} 次阅读`"
            :aria-label="`${periodLabel(bucket)}，${formatViews(bucket.views)} 次阅读，查看此段`"
            :disabled="pending"
            @click="applyDates(bucket)">
            <span class="stats-bar-track"><i :style="{ '--height': `${bucket.views / peak * 100}%` }" /></span>
            <span class="stats-bar-date">{{ shortDate(bucket.from) }}</span>
          </button>
        </div>
        <p v-else class="form-hint stats-empty">所选范围内暂无阅读记录。</p>
      </section>
      <section v-if="pageNotes.length" class="admin-panel stats-rank">
        <div class="stats-heading"><div><h2>笔记排行</h2><p>按所选区间的阅读次数排序</p></div><span>{{ result.notes.length }} 篇</span></div>
        <ol :start="(page - 1) * pageSize + 1">
          <li v-for="(note, offset) in pageNotes" :key="note.id">
            <RouterLink :to="notePath(note)" target="_blank" rel="noopener">
              <span class="stats-rank-index">{{ (page - 1) * pageSize + offset + 1 }}</span>
              <span class="stats-rank-note"><strong>{{ note.title }}</strong><small>{{ note.categoryTitle || note.category }} · {{ note.course }}</small></span>
              <strong class="stats-count">{{ formatViews(note.views) }} <small>次</small></strong>
              <AppIcon name="external" :size="14" />
            </RouterLink>
          </li>
        </ol>
        <div v-if="pageCount > 1" class="stats-pagination">
          <button type="button" class="button button-quiet" :disabled="page <= 1" @click="page--">上一页</button>
          <span>第 {{ page }} / {{ pageCount }} 页</span>
          <button type="button" class="button button-quiet" :disabled="page >= pageCount" @click="page++">下一页</button>
        </div>
      </section>
    </div>
  </div>
</template>
