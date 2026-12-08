import { createApp } from 'vue'
import App from './App.vue'
import router from './router'
import './styles.css'

const app = createApp(App)
app.use(router)
router.isReady().then(() => {
  const root = document.querySelector('#app')
  app.mount(root)
  root.hidden = false
})

if ('serviceWorker' in navigator) {
  const hadController = Boolean(navigator.serviceWorker.controller)
  let refreshedAfterUpdate = false
  if (hadController) navigator.serviceWorker.addEventListener('controllerchange', () => {
    if (refreshedAfterUpdate) return
    refreshedAfterUpdate = true
    window.location.reload()
  })
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('/service-worker.js', {updateViaCache: 'none'}).then(registration => registration.update()).catch(error => {
      console.warn('[pwa] service worker registration failed', error)
    })
  })
}
