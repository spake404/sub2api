// Standalone replacement for the bridge's entry script. Never load it alongside the old script.
import { sessionManager } from '../ui/src/lib/siteSession.js'
sessionManager(window.fetch.bind(window))
  .ready(true, true)
  .then(() => location.reload())
  .catch((error) => {
    const box = document.createElement('p')
    box.textContent = error.message
    const link = document.createElement('a')
    link.href =
      error.status === 401 || error.status === 409
        ? '/login?redirect=' + encodeURIComponent(location.pathname + location.search + location.hash)
        : location.href
    link.textContent =
      error.status === 401 || error.status === 409 ? '返回主站登录' : '重试'
    document.body.replaceChildren(box, link)
  })
