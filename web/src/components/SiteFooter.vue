<script setup lang="ts">
import { watch } from 'vue'
import { useRoute } from 'vue-router'
import { formatViews } from '@/lib/analytics'
import { siteVisits, startSiteVisits } from '@/lib/siteVisits'

const route = useRoute()
watch(() => route.meta.publicVisit, eligible => { if (eligible) startSiteVisits() }, { immediate: true })
</script>

<template>
  <footer class="site-footer">
    <div class="footer-main">
      <div>
        <div class="footer-brand"><span class="brand-mark">秋</span><strong>碧山秋云</strong></div>
        <p>把推导写清楚，把知识留长久。</p>
      </div>
      <div class="footer-links">
        <RouterLink to="/library">全部笔记</RouterLink>
        <RouterLink to="/search">全文搜索</RouterLink>
        <RouterLink to="/about">关于本站</RouterLink>
      </div>
    </div>
    <div class="footer-bottom">
      <span>© 2026 GBwater · 碧山秋云</span>
      <span v-if="route.path === '/' && siteVisits !== undefined">本站访问 {{ formatViews(siteVisits) }} 次</span>
      <span class="beian">
        <a href="https://beian.miit.gov.cn" target="_blank" rel="noopener noreferrer">粤ICP备2022125598号</a>
        <a href="https://www.beian.gov.cn/portal/registerSystemInfo?recordcode=44060602002381" target="_blank" rel="noopener noreferrer">粤公网安备44060602002381号</a>
      </span>
    </div>
  </footer>
</template>
