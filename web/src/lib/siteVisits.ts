import { shallowRef } from 'vue'

export const siteVisits = shallowRef<number>()
let started = false

export function startSiteVisits() {
  if (!import.meta.env.PROD || started) return
  started = true

  const target = document.createElement('span')
  target.id = 'busuanzi_value_site_pv'
  target.hidden = true
  document.body.append(target)

  const script = document.createElement('script')
  script.src = 'https://busuanzi.ibruce.info/busuanzi/2.3/busuanzi.pure.mini.js'
  script.async = true
  const observer = new MutationObserver(() => {
    const text = target.textContent?.trim()
    const count = Number(text)
    if (text && Number.isSafeInteger(count) && count >= 0) {
      siteVisits.value = count
      finish()
    }
  })
  const timeout = window.setTimeout(finish, 10_000)
  function finish() {
    window.clearTimeout(timeout)
    observer.disconnect()
    target.remove()
    script.remove()
  }
  observer.observe(target, { childList: true, characterData: true, subtree: true })
  script.addEventListener('error', finish, { once: true })
  document.head.append(script)
}
