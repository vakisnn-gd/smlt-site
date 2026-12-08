<script setup>
import { computed, defineAsyncComponent, nextTick, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from './api'
import { setRoughFlags } from './data'
import AppHeader from './components/AppHeader.vue'
import LeaderboardView from './components/LeaderboardView.vue'
const ToolsView = defineAsyncComponent(() => import('./components/ToolsView.vue'))
const EventsView = defineAsyncComponent(() => import('./components/EventsView.vue'))
const ChatsView = defineAsyncComponent(() => import('./components/ChatsView.vue'))
const AboutView = defineAsyncComponent(() => import('./components/AboutView.vue'))
const GachaView = defineAsyncComponent(() => import('./components/GachaView.vue'))
const LoginModal = defineAsyncComponent(() => import('./components/LoginModal.vue'))
const PlayerModal = defineAsyncComponent(() => import('./components/PlayerModal.vue'))

const players = ref([])
const changes = ref([])
const changesOffset = ref(0)
const changesHasMore = ref(false)
const loadingMoreChanges = ref(false)
const changesPageSize = 20
const events = ref([])
const loading = ref(false)
const error = ref('')
const lang = ref(location.pathname === '/en' || location.pathname.startsWith('/en/') ? 'en' : 'ru')
const roughMode = ref(localStorage.getItem('smlt-style') === 'rough')
const themeMode = ref(localStorage.getItem('smlt-theme') === 'light' ? 'light' : 'dark')
const canInstall = ref(false)
let installPrompt = null
setRoughFlags(roughMode.value)
const isAdmin = ref(false)
const showLogin = ref(false)
const editingPlayer = ref(null)
const showPlayerModal = ref(false)
const notice = ref('')
const showEasterEgg = ref(false)
const showArchiveNotice = ref(localStorage.getItem('smlt-archive-notice-seen') !== '1')
const archiveNoticeDialog = ref(null)
const mainContent = ref(null)
const route = useRoute()
const router = useRouter()
const loaded = ref({leaderboard: false, events: false})

const view = computed(() => route.meta.view || 'leaderboard')
const playerId = computed(() => String(route.name).endsWith('player') ? String(route.params.id) : '')

function routeName(name, language = lang.value) {
  return language === 'en' ? `en-${name}` : name
}

function applyStyle() {
  document.documentElement.dataset.style = roughMode.value ? 'rough' : 'classic'
  document.documentElement.dataset.theme = themeMode.value
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', themeMode.value === 'light' ? '#f3f6fa' : '#0b0d10')
}

async function dismissArchiveNotice() {
  archiveNoticeDialog.value?.close()
  showArchiveNotice.value = false
  localStorage.setItem('smlt-archive-notice-seen', '1')
  await nextTick()
  mainContent.value?.focus({preventScroll: true})
}

applyStyle()

function toggleStyle() {
  roughMode.value = !roughMode.value
  localStorage.setItem('smlt-style', roughMode.value ? 'rough' : 'classic')
  setRoughFlags(roughMode.value)
  applyStyle()
}

function toggleTheme() {
  themeMode.value = themeMode.value === 'light' ? 'dark' : 'light'
  localStorage.setItem('smlt-theme', themeMode.value)
  applyStyle()
}

async function installApp() {
  if (!installPrompt) return
  installPrompt.prompt()
  await installPrompt.userChoice
  installPrompt = null
  canInstall.value = false
}

function updatePageMeta() {
  const titles = {
    leaderboard: lang.value === 'en' ? 'SMLT Leaderboard' : 'SMLT — рейтинг',
    gacha: lang.value === 'en' ? 'SMLT Gacha' : 'SMLT — гача',
    events: lang.value === 'en' ? 'SMLT Events' : 'SMLT — ивенты',
    chats: lang.value === 'en' ? 'SMLT Chats' : 'SMLT — чаты',
    tools: lang.value === 'en' ? 'SMLT Tools' : 'SMLT — инструменты',
    about: lang.value === 'en' ? 'About SMLT' : 'О SMLT',
  }
  const descriptions = {
    leaderboard: lang.value === 'en' ? 'SMLT community leaderboard and player achievements.' : 'Рейтинг и достижения игроков сообщества SMLT.',
    gacha: lang.value === 'en' ? 'Random extreme demon levels and your card collection.' : 'Случайные сложные демоны и личная коллекция карточек.',
    events: lang.value === 'en' ? 'SMLT events and collaborations.' : 'Ивенты и коллабы сообщества SMLT.',
    chats: lang.value === 'en' ? 'SMLT community chat rooms.' : 'Комнаты чата сообщества SMLT.',
    tools: lang.value === 'en' ? 'SMLT tools for comparing and exploring players.' : 'Инструменты SMLT для сравнения и изучения игроков.',
    about: lang.value === 'en' ? 'Information about the SMLT community, contacts and projects.' : 'Информация о сообществе SMLT, контакты и проекты.',
  }
  const selectedPlayer = playerId.value && players.value.find(player => String(player.gdlId || player.id) === playerId.value)
  document.title = selectedPlayer ? `${selectedPlayer.name} — SMLT` : titles[view.value]
  const description = document.querySelector('meta[name="description"]')
  if (description) description.setAttribute('content', descriptions[view.value])
  const canonicalUrl = `https://smlt.lol${route.path}`
  const canonical = document.querySelector('link[rel="canonical"]')
  if (canonical) canonical.setAttribute('href', canonicalUrl)
  const ogTitle = document.querySelector('meta[property="og:title"]')
  const ogDescription = document.querySelector('meta[property="og:description"]')
  const ogUrl = document.querySelector('meta[property="og:url"]')
  if (ogTitle) ogTitle.setAttribute('content', document.title)
  if (ogDescription) ogDescription.setAttribute('content', descriptions[view.value])
  if (ogUrl) ogUrl.setAttribute('content', canonicalUrl)
  const alternatePath = route.path.replace(/^\/en(?=\/|$)/, '') || '/'
  const ruUrl = `https://smlt.lol${alternatePath}`
  const enUrl = `https://smlt.lol/en${alternatePath === '/' ? '' : alternatePath}`
  document.querySelector('link[hreflang="ru"]')?.setAttribute('href', ruUrl)
  document.querySelector('link[hreflang="en"]')?.setAttribute('href', enUrl)
  document.querySelector('link[hreflang="x-default"]')?.setAttribute('href', ruUrl)
}

function navigate(next) {
  router.push({name: routeName(next)})
}

function toggleLanguage() {
  const next = lang.value === 'ru' ? 'en' : 'ru'
  localStorage.setItem('smlt-lang', next)
  const target = playerId.value ? 'player' : view.value
  router.push({name: routeName(target, next), params: playerId.value ? {id: playerId.value} : {}})
}

let leaderboardRequest = 0

async function loadLeaderboard(force = false) {
  if (!force && (loaded.value.leaderboard || loading.value)) return
  const request = ++leaderboardRequest
  loading.value = true
  error.value = ''
  changesHasMore.value = false

  // Activity is optional and must not delay the ranking.
  api.changes(0).then(result => {
    if (request !== leaderboardRequest) return
    changes.value = result.changes || []
    changesOffset.value = changes.value.length
    changesHasMore.value = result.hasMore === true
  }).catch(() => {})

  try {
    const result = await api.players()
    if (request !== leaderboardRequest) return
    players.value = result.players || []
    loaded.value.leaderboard = true
  } catch (err) {
    if (request === leaderboardRequest) error.value = err.message
  } finally {
    if (request === leaderboardRequest) loading.value = false
  }
}

async function loadMoreChanges() {
  if (loadingMoreChanges.value || !changesHasMore.value) return
  loadingMoreChanges.value = true
  const request = leaderboardRequest
  try {
    const result = await api.changes(changesOffset.value)
    if (request !== leaderboardRequest) return
    const page = result.changes || []
    const known = new Set(changes.value.map(change => (change.eventType || 'rank') + '-' + change.id))
    changes.value = [...changes.value, ...page.filter(change => !known.has((change.eventType || 'rank') + '-' + change.id))]
    changesOffset.value += page.length
    changesHasMore.value = result.hasMore === true
  } catch (err) {
    notice.value = err.message
  } finally {
    loadingMoreChanges.value = false
  }
}

async function loadEvents(force = false) {
  if (loaded.value.events && !force) return true
  try {
    const eventData = await api.events()
    events.value = eventData.events || []
    loaded.value.events = true
    return true
  } catch (err) {
    notice.value = err.message
    return false
  }
}

function loadRouteData() {
  if (view.value === 'leaderboard') loadLeaderboard()
  if (view.value === 'tools') loadLeaderboard()
  if (view.value === 'events') loadEvents()
}

async function checkSession() {
  try {
    const session = await api.session()
    isAdmin.value = session.authenticated === true
  } catch {
    isAdmin.value = false
  }
}

function openAdd() {
  editingPlayer.value = null
  showPlayerModal.value = true
}

function openEdit(player) {
  editingPlayer.value = player
  showPlayerModal.value = true
}

async function removePlayer(player) {
  const message = lang.value === 'en' ? `Delete ${player.name}?` : `Удалить игрока ${player.name}?`
  if (!confirm(message)) return
  try {
    await api.deletePlayer(player.name)
    notice.value = lang.value === 'en' ? 'Player deleted' : 'Игрок удалён'
    await loadLeaderboard(true)
  } catch (err) {
    notice.value = err.message
    if (err.status === 401) isAdmin.value = false
  }
}

async function removeChange(change) {
  if (!change?.eventType) return
  const message = lang.value === 'en' ? 'Delete this history entry?' : 'Удалить эту запись из истории?'
  if (!confirm(message)) return
  try {
    await api.deletePlayerEvent(change.id)
    notice.value = lang.value === 'en' ? 'History entry deleted' : 'Запись удалена из истории'
    await loadLeaderboard(true)
  } catch (err) {
    notice.value = err.message
    if (err.status === 401) isAdmin.value = false
  }
}

async function savedPlayer() {
  showPlayerModal.value = false
  notice.value = lang.value === 'en' ? 'Leaderboard updated' : 'Рейтинг обновлён'
  await loadLeaderboard(true)
}

async function logout() {
  try {
    await api.logout()
    isAdmin.value = false
  } catch {
    notice.value = lang.value === 'en' ? 'Could not sign out. Please try again.' : 'Не удалось выйти. Попробуйте ещё раз.'
  }
}

async function reloadEvents() {
  if (await loadEvents(true)) {
    notice.value = lang.value === 'en' ? 'Events updated' : 'Ивенты обновлены'
  }
}

onMounted(() => {
  archiveNoticeDialog.value?.showModal()
  lang.value = route.meta.lang || 'ru'
  applyStyle()
  document.documentElement.lang = lang.value
  updatePageMeta()
  loadRouteData()
  checkSession()

  window.addEventListener('beforeinstallprompt', event => {
    event.preventDefault()
    installPrompt = event
    canInstall.value = true
  })
  window.addEventListener('appinstalled', () => {
    installPrompt = null
    canInstall.value = false
  })
})

watch(() => route.fullPath, () => {
  lang.value = route.meta.lang || 'ru'
  document.documentElement.lang = lang.value
  loadRouteData()
  updatePageMeta()
})
watch(players, updatePageMeta)
</script>

<template>
  <div class="app-shell">
    <a v-if="!showArchiveNotice" class="skip-link" href="#main-content">{{ lang === 'en' ? 'Skip to content' : 'Перейти к содержимому' }}</a>
    <dialog v-if="showArchiveNotice" ref="archiveNoticeDialog" class="modal archive-notice" aria-labelledby="archive-notice-title" :aria-describedby="lang === 'en' ? 'archive-notice-message-en' : 'archive-notice-message-ru'" @cancel.prevent="dismissArchiveNotice">
      <button autofocus class="modal-close" :aria-label="lang === 'en' ? 'Close archive notice' : 'Закрыть уведомление'" @click="dismissArchiveNotice">×</button>
      <p class="eyebrow">{{ lang === 'en' ? 'COMMUNITY ARCHIVE' : 'АРХИВ СООБЩЕСТВА' }}</p>
      <h2 id="archive-notice-title">{{ lang === 'en' ? 'SMLT is no longer active' : 'SMLT больше нет' }}</h2>
      <p v-if="lang === 'en'" id="archive-notice-message-en" class="archive-notice-message">The site has been archived.</p>
      <p v-else id="archive-notice-message-ru" class="archive-notice-message">Сайт находится в архиве.</p>
      <button class="primary-button archive-notice-button" @click="dismissArchiveNotice">{{ lang === 'en' ? 'View the archive' : 'Открыть архив' }}</button>
    </dialog>
    <AppHeader :view="view" :lang="lang" :is-admin="isAdmin" :rough-mode="roughMode" @navigate="navigate" @language="toggleLanguage" @easter-egg="showEasterEgg = true" @login="showLogin = true" @add="openAdd" @logout="logout" />
    <main id="main-content" ref="mainContent" tabindex="-1">
      <LeaderboardView v-if="view === 'leaderboard'" :players="players" :changes="changes" :has-more-changes="changesHasMore" :loading-more-changes="loadingMoreChanges" :loading="loading" :error="error" :lang="lang" :is-admin="isAdmin" :player-id="playerId" @edit="openEdit" @delete="removePlayer" @delete-change="removeChange" @load-more-changes="loadMoreChanges" @retry="loadLeaderboard(true)" @open-player="id => router.push({name: routeName('player'), params: {id}})" @close-player="router.push({name: routeName('leaderboard')})" />
      <EventsView v-else-if="view === 'events'" :lang="lang" :events="events" :is-admin="isAdmin" @changed="reloadEvents" />
      <ChatsView v-else-if="view === 'chats'" :lang="lang" />
      <GachaView v-else-if="view === 'gacha'" :lang="lang" />
      <ToolsView v-else-if="view === 'tools'" :players="players" :lang="lang" :theme-mode="themeMode" :rough-mode="roughMode" :can-install="canInstall" @theme="toggleTheme" @style="toggleStyle" @install="installApp" @open-player="id => router.push({name: routeName('player'), params: {id}})" />
      <AboutView v-else :lang="lang" :is-admin="isAdmin" @leaderboard="navigate('leaderboard')" @events="navigate('events')" @login="showLogin = true" @logout="logout" />
    </main>
    <transition name="toast"><button v-if="notice" type="button" class="toast" role="status" aria-live="polite" @click="notice = ''">{{ notice }}</button></transition>
    <div v-if="showEasterEgg" class="easter-backdrop">
      <section class="easter-card" role="dialog" aria-modal="true" :aria-label="lang === 'en' ? 'SMLT easter egg' : 'Пасхалка SMLT'" @keydown.esc="showEasterEgg = false">
        <button class="modal-close" :aria-label="lang === 'en' ? 'Close' : 'Закрыть'" @click="showEasterEgg = false">×</button>
        <div class="easter-mark" aria-hidden="true">⚡</div>
        <p class="eyebrow">{{ lang === 'en' ? 'SMLT SECRET MODE' : 'СЕКРЕТНЫЙ РЕЖИМ SMLT' }}</p>
        <h2>{{ lang === 'en' ? 'YOU ARE THE SMLT ADMIN' : 'ВЫ АДМИН SMLT' }}</h2>
        <p>{{ lang === 'en' ? 'Just kidding… or are you?' : 'Шутка… наверное :)' }}</p>
        <button class="primary-button" @click="showEasterEgg = false">{{ lang === 'en' ? 'I knew it' : 'Я так и знал' }}</button>
      </section>
    </div>
    <LoginModal v-if="showLogin" :lang="lang" @close="showLogin = false" @authenticated="showLogin = false; isAdmin = true" />
    <PlayerModal v-if="showPlayerModal" :lang="lang" :player="editingPlayer" @close="showPlayerModal = false" @saved="savedPlayer" @unauthorized="isAdmin = false" />
  </div>
</template>
