<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'

const props = defineProps({lang: {type: String, default: 'ru'}})
const apiOrigin = 'https://chat.smlt.lol'
const levels = ref([])
const account = ref(null)
const bank = ref({packs: 0, max_packs: 10, cards_per_pack: 5, seconds_until_next: 0})
const cards = ref([])
const favoriteIds = ref([])
const reveal = ref([])
const loading = ref(true)
const opening = ref(false)
const error = ref('')
const search = ref('')
const rarityFilter = ref('all')
const secondsLeft = ref(0)
let timer
let refreshingState = false
const isEnglish = computed(() => props.lang === 'en')
const totalCards = computed(() => cards.value.reduce((sum, card) => sum + Number(card.copies || 0), 0))
const uniqueLevels = computed(() => new Set(cards.value.map(card => card.level.id)).size)
const holoCards = computed(() => new Set(cards.value.filter(card => card.holo).map(card => card.level.id)).size)
const favoriteCards = computed(() => {
  const ids = new Set(favoriteIds.value)
  const byLevel = new Map()
  for (const card of cards.value) if (ids.has(card.level.id) && !byLevel.has(card.level.id)) byLevel.set(card.level.id, card)
  return [...byLevel.values()]
})
const packsOpened = computed(() => Math.floor(totalCards.value / Math.max(1, bank.value.cards_per_pack || 5)))
const completion = computed(() => levels.value.length ? Math.min(100, uniqueLevels.value / levels.value.length * 100) : 0)
const timeLabel = computed(() => {
  const seconds = Math.max(0, secondsLeft.value)
  return `${String(Math.floor(seconds / 60)).padStart(2, '0')}:${String(seconds % 60).padStart(2, '0')}`
})
const rarityOrder = {apex: 7, mythic: 6, legendary: 5, epic: 4, rare: 3, uncommon: 2, common: 1}
const rarityNames = computed(() => isEnglish.value
  ? {apex: 'Apex', mythic: 'Mythic', legendary: 'Legendary', epic: 'Epic', rare: 'Rare', uncommon: 'Uncommon', common: 'Common'}
  : {apex: 'Вершина', mythic: 'Мифическая', legendary: 'Легендарная', epic: 'Эпическая', rare: 'Редкая', uncommon: 'Необычная', common: 'Обычная'})
const recentCards = computed(() => [...cards.value].sort((a, b) => Number(b.id) - Number(a.id)).slice(0, 7))
const rarestCards = computed(() => [...cards.value].sort((a, b) => (rarityOrder[b.rarity] || 0) - (rarityOrder[a.rarity] || 0) || Number(a.level.placement) - Number(b.level.placement)).slice(0, 7))
const featuredLevels = computed(() => [...levels.value].sort((a, b) => Number(a.placement) - Number(b.placement)).slice(0, 7))
const filteredCards = computed(() => {
  const term = search.value.trim().toLocaleLowerCase()
  return cards.value.filter(card => (rarityFilter.value === 'all' || card.rarity === rarityFilter.value)
    && (!term || `${card.level.name} ${card.level.holder || ''} ${card.level.placement}`.toLocaleLowerCase().includes(term)))
})
const bestPull = computed(() => [...reveal.value].sort((a, b) => (rarityOrder[b.rarity] || 0) - (rarityOrder[a.rarity] || 0))[0] || null)
const newCards = computed(() => reveal.value.filter(card => card.isNew).length)

async function request(path, options = {}) {
  const response = await fetch(apiOrigin + path, {credentials: 'include', cache: 'no-store', ...options,
    headers: options.body ? {'Content-Type': 'application/json', ...(options.headers || {})} : options.headers})
  const data = await response.json().catch(() => ({}))
  if (!response.ok) {
    const issue = new Error(data.error || `HTTP ${response.status}`)
    issue.status = response.status
    issue.data = data
    throw issue
  }
  return data
}

function applyState(state) {
  account.value = state.account
  bank.value = state.bank
  cards.value = state.cards || []
  favoriteIds.value = state.favorite_ids || []
  secondsLeft.value = state.bank?.seconds_until_next || 0
}

async function refreshState() {
  if (!account.value || refreshingState) return
  refreshingState = true
  try { applyState(await request('/api/gacha/state')) }
  finally { refreshingState = false }
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [catalog, session] = await Promise.all([
      request('/api/gacha/catalog'),
      request('/api/auth/me').catch(() => ({authenticated: false})),
    ])
    levels.value = catalog.levels || []
    account.value = session.authenticated ? session.account : null
    if (account.value) applyState(await request('/api/gacha/state'))
  } catch (issue) {
    if (issue.status === 401) account.value = null
    else error.value = issue.message
  } finally { loading.value = false }
}

function cardKey(card) { return `${card.level.id}:${card.rarity}:${Boolean(card.holo)}` }
async function openPacks(requestedCount = 1) {
  if (!account.value || !bank.value.packs || opening.value) return
  opening.value = true
  error.value = ''
  reveal.value = []
  const before = new Set(cards.value.map(card => card.level.id))
  const opened = []
  let latestBank = bank.value
  const count = Math.min(Math.max(1, requestedCount), bank.value.packs)
  try {
    for (let index = 0; index < count; index += 1) {
      const result = await request('/api/gacha/open', {method: 'POST', body: JSON.stringify({})})
      latestBank = result.bank
      opened.push(...(result.pack || []).map(card => { const id = card.level.id; const isNew = !before.has(id); before.add(id); return {...card, isNew} }))
      bank.value = latestBank
      reveal.value = [...opened]
      if (index + 1 < count) await new Promise(resolve => setTimeout(resolve, 220))
    }
  } catch (issue) {
    if (issue.status === 409 && issue.data.bank) latestBank = issue.data.bank
    if (issue.status === 401) account.value = null
    error.value = issue.message
  } finally {
    bank.value = latestBank
    try { applyState(await request('/api/gacha/state')) }
    catch (issue) { if (issue.status === 401) account.value = null }
    opening.value = false
  }
  if (opened.length) reveal.value = opened
}

async function toggleFavorite(levelId) {
  if (!account.value || opening.value) return
  const previous = favoriteIds.value
  const wasFavorite = previous.includes(levelId)
  favoriteIds.value = wasFavorite ? previous.filter(id => id !== levelId) : [...previous, levelId]
  try {
    const result = await request('/api/gacha/favorites', {method: 'POST', body: JSON.stringify({level_id: levelId, favorite: !wasFavorite})})
    favoriteIds.value = result.favorite_ids || favoriteIds.value
  } catch (issue) {
    favoriteIds.value = previous
    error.value = issue.message
  }
}

function signIn() { location.href = 'https://max.smlt.lol/?return=gacha' }
function cardTitle(card) { return card.level?.name || (isEnglish.value ? 'Unknown level' : 'Неизвестный уровень') }
function cardHref(card) {
  const videoId = youtubeId(card)
  if (videoId) return `https://www.youtube.com/watch?v=${videoId}`
  const value = String(card.level?.verification_url || '').trim()
  if (/^https:\/\//i.test(value)) return value
  if (/^(?:youtube\.com|www\.youtube\.com|youtu\.be)\//i.test(value)) return `https://${value}`
  return 'https://demonlist.org/'
}
function youtubeId(card) {
  const value = String(card.level?.verification_url || '').trim()
  const plainId = value.match(/^([\w-]{11})(?:\?.*)?$/)
  if (plainId) return plainId[1]
  try {
    const url = new URL(value.includes('://') ? value : `https://${value}`)
    const host = url.hostname.toLowerCase().replace(/^www\./, '')
    if (!['youtube.com', 'm.youtube.com', 'youtu.be'].includes(host)) return ''
    const id = host === 'youtu.be' ? url.pathname.split('/').filter(Boolean)[0] : url.searchParams.get('v') || url.pathname.match(/^\/(?:embed|shorts|live)\/([\w-]{11})/)?.[1]
    return /^[\w-]{11}$/.test(id || '') ? id : ''
  } catch { return '' }
}
function thumbnailUrl(card) { const id = youtubeId(card); return id ? `https://img.youtube.com/vi/${id}/mqdefault.jpg` : '' }
function hideBrokenThumbnail(event) { event.currentTarget.hidden = true }
function showCollection() { document.getElementById('gacha-collection')?.scrollIntoView({behavior: 'smooth', block: 'start'}) }
function clearReveal() { reveal.value = []; error.value = '' }

onMounted(() => {
  load()
  timer = setInterval(() => {
    if (secondsLeft.value > 0) secondsLeft.value -= 1
    else if (account.value && bank.value.packs < bank.value.max_packs) refreshState().catch(() => {})
  }, 1000)
})
onUnmounted(() => clearInterval(timer))
</script>

<template>
  <main class="gacha-page">
    <section class="gacha-stage">
      <header class="stage-header"><div><p class="eyebrow">SMLT × DEMON GACHA</p><h1>{{ isEnglish ? 'Demon Gacha' : 'Демон-гача' }}</h1></div></header>
      <div class="stage-layout">
        <div class="pack-summary">
          <p class="side-label">{{ isEnglish ? 'PACKS AVAILABLE' : 'ПАКОВ ДОСТУПНО' }}</p>
          <div class="available-count"><strong>{{ account ? bank.packs : '—' }}</strong><span>/ {{ bank.max_packs || 10 }}</span></div>
          <p class="pack-explainer">{{ isEnglish ? 'One pack every 10 minutes, up to 10 stored. Five level cards inside.' : 'Один пак каждые 10 минут, в запасе — до 10. Внутри пять карточек.' }}</p>
        </div>

        <div class="pack-action">
          <div class="pack-stack" :class="{opening}">
            <span v-for="layer in Math.min(4, Math.max(0, bank.packs - 1))" :key="layer" class="booster-layer" :style="{'--layer': layer}"></span>
            <div class="booster">
              <div class="booster-tear"><span>{{ isEnglish ? 'TEAR HERE' : 'ОТКРОЙ ЗДЕСЬ' }}</span><i></i></div>
              <div class="booster-emblem"><span>◆</span></div>
              <strong class="booster-title">DEMON<br>GACHA</strong>
              <div class="booster-ribbon">{{ isEnglish ? '5 LEVEL CARDS' : '5 КАРТОЧЕК' }}</div>
              <div class="booster-mark">SMLT</div>
            </div>
          </div>
          <div class="open-actions">
            <button v-if="account" class="button primary open-button" :disabled="opening || bank.packs < 1" @click="openPacks(1)">
              <span v-if="opening" class="button-spinner"></span><span>{{ opening ? (isEnglish ? 'Opening…' : 'Открываем…') : (isEnglish ? 'Open pack' : 'Открыть пак') }}</span><b>×5</b>
            </button>
            <button v-if="account && bank.packs > 1" class="button secondary open-all-button" :disabled="opening" @click="openPacks(bank.packs)">{{ isEnglish ? `Open all (${bank.packs})` : `Открыть все (${bank.packs})` }}</button>
            <button v-if="!account" class="button primary open-button" @click="signIn">{{ isEnglish ? 'Sign in with SMLT Max' : 'Войти через SMLT Max' }} <span>↗</span></button>
          </div>
        </div>

        <aside class="timer-side">
          <div class="timer-dial" :style="{'--timer-progress': `${Math.min(100, Math.max(0, 100 - secondsLeft / 600 * 100))}%`}" aria-live="polite">
            <div class="timer-inner"><span>{{ isEnglish ? 'NEXT PACK' : 'СЛЕДУЮЩИЙ ПАК' }}</span><strong>{{ account ? (bank.packs >= bank.max_packs ? 'MAX' : timeLabel) : '10:00' }}</strong></div>
          </div>
          <p class="timer-caption">{{ account ? (bank.packs >= bank.max_packs ? (isEnglish ? 'Pack storage is full' : 'Запас паков заполнен') : (isEnglish ? 'Packs keep accumulating while you are away' : 'Паки копятся, даже когда ты офлайн')) : (isEnglish ? 'Sign in to start collecting' : 'Войди, чтобы начать собирать') }}</p>
        </aside>
      </div>
    </section>

    <div v-if="loading" class="notice" role="status">{{ isEnglish ? 'Loading the list…' : 'Загружаю список…' }}</div>
    <div v-else-if="error && !levels.length" class="notice error-notice" role="alert"><p>{{ error }}</p><button class="button primary" @click="load">{{ isEnglish ? 'Try again' : 'Повторить' }}</button></div>
    <template v-else>
      <section v-if="reveal.length" class="reveal-section" aria-live="polite">
        <div class="reveal-heading"><div><p class="eyebrow">{{ isEnglish ? 'FRESH FROM THE PACK' : 'СВЕЖИЕ КАРТОЧКИ' }}</p><h2>{{ isEnglish ? 'Pack opened!' : 'Пак открыт!' }}</h2></div><div class="pull-summary"><span v-if="bestPull">{{ isEnglish ? 'Best pull:' : 'Лучшая карточка:' }} <b :class="`text-${bestPull.rarity}`">{{ rarityNames[bestPull.rarity] }}</b> #{{ bestPull.level.placement }} {{ cardTitle(bestPull) }}</span><span>{{ isEnglish ? `${reveal.length} cards · ${newCards} new` : `${reveal.length} карточек · новых: ${newCards}` }}</span></div></div>
        <p class="duplicate-note">{{ newCards ? (isEnglish ? 'Every card is saved to your collection.' : 'Все карточки сохранены в коллекцию.') : (isEnglish ? 'No new levels this time, only duplicates.' : 'Новых уровней в этот раз нет — только повторы.') }}</p>
        <div class="card-grid reveal-grid"><article v-for="(card, index) in reveal" :key="card.id || `${card.level.id}-${index}`" class="demon-card" :class="[`rarity-${card.rarity}`, {holo: card.holo}]" :style="{'--card-order': index}">
          <div class="card-top"><strong>#{{ card.level.placement }}</strong><span class="rarity-label">{{ rarityNames[card.rarity] || rarityNames.common }}</span></div>
          <div class="card-art"><img v-if="thumbnailUrl(card)" :src="thumbnailUrl(card)" :alt="cardTitle(card)" loading="lazy" decoding="async" @error="hideBrokenThumbnail"><span v-if="card.holo" class="holo-label">✦ HOLO</span><span v-if="!card.isNew" class="copy-badge">{{ isEnglish ? 'DUPLICATE' : 'ПОВТОР' }}</span><span v-else class="new-badge">{{ isEnglish ? 'NEW' : 'НОВАЯ' }}</span></div>
          <div class="card-info"><a :href="cardHref(card)" target="_blank" rel="noopener noreferrer" class="card-title">{{ cardTitle(card) }} <span>↗</span></a><p>{{ isEnglish ? 'By' : 'Автор:' }} {{ card.level.holder || '—' }}</p></div>
        </article></div>
        <div class="result-actions"><button v-if="bank.packs > 0" class="button primary" :disabled="opening" @click="openPacks(1)">{{ isEnglish ? `Open another (${bank.packs} left)` : `Открыть ещё пак (${bank.packs})` }}</button><button v-if="bank.packs > 1" class="button secondary" :disabled="opening" @click="openPacks(bank.packs)">{{ isEnglish ? `Open all (${bank.packs})` : `Открыть все (${bank.packs})` }}</button><button class="button secondary" @click="showCollection">{{ isEnglish ? 'View collection' : 'К коллекции' }}</button><button class="button secondary" @click="clearReveal">{{ isEnglish ? 'Continue' : 'Продолжить' }}</button></div>
      </section>

      <section v-if="account" id="gacha-collection" class="progress-section">
        <div class="section-heading"><h2>{{ isEnglish ? 'Collection progress' : 'Прогресс коллекции' }}</h2><button class="text-link" @click="showCollection">{{ isEnglish ? 'Open collection' : 'Открыть коллекцию' }} →</button></div>
        <div class="progress-track" role="progressbar" :aria-valuenow="Math.round(completion)" aria-valuemin="0" aria-valuemax="100"><span :style="{width: `${completion}%`}"></span></div>
        <div class="progress-stats">
          <div class="progress-stat"><strong>{{ completion.toFixed(2) }}%</strong><span>{{ isEnglish ? `Completion (${uniqueLevels.toLocaleString()} / ${levels.length.toLocaleString()})` : `Собрано уровней (${uniqueLevels.toLocaleString()} / ${levels.length.toLocaleString()})` }}</span></div>
          <div class="progress-stat"><strong>{{ totalCards.toLocaleString() }}</strong><span>{{ isEnglish ? 'Cards owned' : 'Карточек собрано' }}</span></div>
          <div class="progress-stat"><strong>{{ levels.length ? (holoCards / levels.length * 100).toFixed(2) : '0.00' }}%</strong><span>{{ isEnglish ? `Holo (${holoCards.toLocaleString()} / ${levels.length.toLocaleString()})` : `Холо (${holoCards.toLocaleString()} / ${levels.length.toLocaleString()})` }}</span></div>
          <div class="progress-stat"><strong>{{ packsOpened.toLocaleString() }}</strong><span>{{ isEnglish ? 'Packs opened' : 'Паков открыто' }}</span></div>
        </div>
      </section>

      <section v-if="account && recentCards.length" class="showcase-section"><h2>{{ isEnglish ? 'Recently collected' : 'Недавно собранные' }}</h2><div class="card-rail">
        <article v-for="card in recentCards" :key="`recent-${card.id}-${card.rarity}-${card.holo}`" class="demon-card" :class="[`rarity-${card.rarity}`, {holo: card.holo}]"><div class="card-top"><strong>#{{ card.level.placement }}</strong><span class="rarity-label">{{ rarityNames[card.rarity] || rarityNames.common }}</span></div><div class="card-art"><img v-if="thumbnailUrl(card)" :src="thumbnailUrl(card)" :alt="cardTitle(card)" loading="lazy" decoding="async" @error="hideBrokenThumbnail"><span v-if="card.holo" class="holo-label">✦ HOLO</span><span v-if="card.copies > 1" class="copy-badge">×{{ card.copies }}</span></div><div class="card-info"><a :href="cardHref(card)" target="_blank" rel="noopener noreferrer" class="card-title">{{ cardTitle(card) }} ↗</a><p>{{ isEnglish ? 'By' : 'Автор:' }} {{ card.level.holder || '—' }}</p></div></article>
      </div></section>

      <section v-if="account && favoriteCards.length" class="showcase-section"><h2>{{ isEnglish ? 'Favorite cards' : 'Избранные карточки' }}</h2><div class="card-rail"><article v-for="card in favoriteCards" :key="`favorite-${card.id}-${card.rarity}-${card.holo}`" class="demon-card" :class="[`rarity-${card.rarity}`, {holo: card.holo}]"><div class="card-top"><strong>#{{ card.level.placement }}</strong><span class="rarity-label">{{ rarityNames[card.rarity] || rarityNames.common }}</span></div><div class="card-art"><img v-if="thumbnailUrl(card)" :src="thumbnailUrl(card)" :alt="cardTitle(card)" loading="lazy" decoding="async" @error="hideBrokenThumbnail"><span v-if="card.holo" class="holo-label">✦ HOLO</span><span v-if="card.copies > 1" class="copy-badge">×{{ card.copies }}</span></div><div class="card-info"><a :href="cardHref(card)" target="_blank" rel="noopener noreferrer" class="card-title">{{ cardTitle(card) }} ↗</a><p>{{ isEnglish ? 'By' : 'Автор:' }} {{ card.level.holder || '—' }}</p></div></article></div></section>

      <section v-if="account && rarestCards.length" class="showcase-section"><h2>{{ isEnglish ? 'Your rarest cards' : 'Самые редкие карточки' }}</h2><div class="card-rail">
        <article v-for="card in rarestCards" :key="`rare-${card.id}-${card.rarity}-${card.holo}`" class="demon-card" :class="[`rarity-${card.rarity}`, {holo: card.holo}]"><div class="card-top"><strong>#{{ card.level.placement }}</strong><span class="rarity-label">{{ rarityNames[card.rarity] || rarityNames.common }}</span></div><div class="card-art"><img v-if="thumbnailUrl(card)" :src="thumbnailUrl(card)" :alt="cardTitle(card)" loading="lazy" decoding="async" @error="hideBrokenThumbnail"><span v-if="card.holo" class="holo-label">✦ HOLO</span><span v-if="card.copies > 1" class="copy-badge">×{{ card.copies }}</span></div><div class="card-info"><a :href="cardHref(card)" target="_blank" rel="noopener noreferrer" class="card-title">{{ cardTitle(card) }} ↗</a><p>{{ isEnglish ? 'By' : 'Автор:' }} {{ card.level.holder || '—' }}</p></div></article>
      </div></section>

      <section class="showcase-section"><h2>{{ isEnglish ? 'Featured: the hardest demons' : 'Самые сложные уровни' }}</h2><div class="card-rail">
        <article v-for="card in featuredLevels" :key="`featured-${card.id}`" class="demon-card" :class="`rarity-${card.placement === 1 ? 'apex' : card.placement <= 10 ? 'mythic' : card.placement <= 35 ? 'legendary' : 'common'}`"><div class="card-top"><strong>#{{ card.placement }}</strong><span class="rarity-label">{{ card.placement === 1 ? rarityNames.apex : card.placement <= 10 ? rarityNames.mythic : card.placement <= 35 ? rarityNames.legendary : rarityNames.common }}</span></div><div class="card-art"><img v-if="thumbnailUrl({level: card})" :src="thumbnailUrl({level: card})" :alt="card.name" loading="lazy" decoding="async" @error="hideBrokenThumbnail"></div><div class="card-info"><a :href="cardHref({level: card})" target="_blank" rel="noopener noreferrer" class="card-title">{{ card.name }} ↗</a><p>{{ isEnglish ? 'By' : 'Автор:' }} {{ card.holder || '—' }}</p></div></article>
      </div></section>

      <section v-if="account" class="collection-section">
        <div class="section-heading collection-heading"><h2>{{ isEnglish ? 'Your collection' : 'Твоя коллекция' }} <span class="owned-count">{{ totalCards.toLocaleString() }}</span></h2><div class="collection-controls"><label class="search-box"><span class="sr-only">{{ isEnglish ? 'Search cards' : 'Поиск карточек' }}</span><input v-model="search" type="search" :placeholder="isEnglish ? 'Search levels…' : 'Найти уровень…'"></label><select v-model="rarityFilter" :aria-label="isEnglish ? 'Filter by rarity' : 'Фильтр по редкости'"><option value="all">{{ isEnglish ? 'All rarities' : 'Все редкости' }}</option><option v-for="(label, key) in rarityNames" :key="key" :value="key">{{ label }}</option></select></div></div>
        <div v-if="!cards.length" class="empty-state"><span class="empty-icon">▧</span><p>{{ isEnglish ? 'Your collection is waiting for its first pack.' : 'Коллекция ждёт первый пак.' }}</p><span>{{ isEnglish ? 'Open a pack to get five cards.' : 'Открой пак, чтобы получить пять карточек.' }}</span></div>
        <div v-else-if="!filteredCards.length" class="empty-state"><p>{{ isEnglish ? 'No cards match this search.' : 'По этому запросу карточек нет.' }}</p></div>
        <div v-else class="card-grid collection-grid"><article v-for="card in filteredCards" :key="`${card.id}-${card.rarity}-${card.holo}`" class="demon-card collection-card" :class="[`rarity-${card.rarity}`, {holo: card.holo}]">
          <div class="card-top"><strong>#{{ card.level.placement }}</strong><span class="rarity-label">{{ rarityNames[card.rarity] || rarityNames.common }}</span></div><div class="card-art"><img v-if="thumbnailUrl(card)" :src="thumbnailUrl(card)" :alt="cardTitle(card)" loading="lazy" decoding="async" @error="hideBrokenThumbnail"><span v-if="card.holo" class="holo-label">✦ HOLO</span><span v-if="card.copies > 1" class="copy-badge">×{{ card.copies }}</span></div>
          <div class="card-info"><a :href="cardHref(card)" target="_blank" rel="noopener noreferrer" class="card-title">{{ cardTitle(card) }} ↗</a><p>{{ isEnglish ? 'By' : 'Автор:' }} {{ card.level.holder || '—' }}</p><div class="card-footer"><span>{{ card.holo ? (isEnglish ? 'HOLO CARD' : 'ХОЛО') : `×${card.copies}` }}</span><button class="favorite-button" :class="{favorite: favoriteIds.includes(card.level.id)}" :aria-label="favoriteIds.includes(card.level.id) ? (isEnglish ? 'Remove from favorites' : 'Убрать из избранного') : (isEnglish ? 'Add to favorites' : 'В избранное')" :aria-pressed="favoriteIds.includes(card.level.id)" @click="toggleFavorite(card.level.id)">★</button></div></div>
        </article></div>
      </section>
      <p v-if="error" class="inline-error" role="alert">{{ error }}</p>
      <footer class="source-line">{{ isEnglish ? 'Level cards and rankings from' : 'Карточки и позиции из' }} <a href="https://demonlist.org/" target="_blank" rel="noopener noreferrer">Global Demonlist</a><span>·</span>{{ levels.length.toLocaleString() }} {{ isEnglish ? 'levels' : 'уровней' }}</footer>
    </template>
  </main>
</template>

<style scoped>
.gacha-page{--ink:#f4f3fa;--muted:#a5b4ca;--line:#283747;width:min(1440px,calc(100% - 40px));margin:auto;padding:28px 0 70px;color:var(--ink)}
.gacha-stage{position:relative;min-height:470px;margin-bottom:28px;padding:26px 36px;overflow:hidden;border:1px solid #30445b;border-radius:20px;background:linear-gradient(125deg,#101d2c,#10243a 60%,#111d2a)}.stage-header,.stage-layout{position:relative;z-index:1}.stage-header{display:flex;align-items:flex-start;justify-content:space-between;gap:20px}.eyebrow{margin:0 0 7px;color:#a6a0d8;font-size:.7rem;font-weight:850;letter-spacing:.15em}.stage-header h1{margin:0;font-size:clamp(1.7rem,3vw,2.4rem);line-height:1;letter-spacing:-.04em}.stage-layout{display:grid;grid-template-columns:minmax(190px,1fr) minmax(270px,1.15fr) minmax(190px,1fr);align-items:center;gap:26px;min-height:370px;margin-top:8px}.side-label{margin:0;color:#a9bdd3;font-size:.85rem;font-weight:700;letter-spacing:.07em}.available-count{display:flex;align-items:baseline;gap:8px;margin:6px 0 12px}.available-count strong{font-size:clamp(3.2rem,6vw,5.3rem);line-height:1;font-weight:850;letter-spacing:-.06em}.available-count span{color:#93a9c2;font-size:1.55rem}.pack-explainer{max-width:290px;margin:0;color:#a8b8cb;font-size:.98rem;line-height:1.55}.pack-action{display:grid;justify-items:center;align-self:center}.pack-stack{position:relative;isolation:isolate;width:200px;height:292px;margin:5px 0 20px;transition:transform .35s}.pack-stack.opening{transform:rotate(3deg) scale(1.04)}.booster-layer,.booster{position:absolute;inset:0;border:1px solid #d5c9e880;border-radius:9px;background:linear-gradient(140deg,#513678,#a84f9d 45%,#e69479);box-shadow:0 16px 35px #0007,inset 0 0 0 5px #271b389c}.booster-layer{z-index:-1;transform:translate(calc(var(--layer)*-12px),calc(var(--layer)*-5px)) rotate(calc(var(--layer)*-3deg));filter:brightness(.72)}.booster{display:flex;flex-direction:column;align-items:center;padding:14px 15px;overflow:hidden;background:radial-gradient(ellipse at 50% 43%,#ffb1e286,transparent 58%),repeating-conic-gradient(from 6deg at 50% 47%,#d89bf021 0 8deg,transparent 8deg 18deg),linear-gradient(145deg,#7043a6,#bc4e9f 60%,#e88d72);box-shadow:0 16px 35px #0007,inset 0 0 0 5px #271b389c,inset 0 0 0 8px #f4d18c4f}.booster:before,.booster:after{content:"";position:absolute;left:0;right:0;height:12px;background:repeating-linear-gradient(90deg,#d9d3dc 0 2px,#51485f 2px 5px);opacity:.85}.booster:before{top:0}.booster:after{bottom:0}.booster-tear{display:flex;align-items:center;justify-content:space-between;width:100%;padding:5px 3px 8px;border-bottom:1px dashed #fff8;color:#311d43;font-size:.48rem;font-weight:900;letter-spacing:.1em}.booster-tear i{width:30px;border-top:1px solid #3c254e99}.booster-emblem{display:grid;place-items:center;width:78px;height:78px;margin-top:24px;border:1px solid #ffe6c4;border-radius:50%;background:radial-gradient(circle at 35% 30%,#ffdb825c,#46225e);color:#ffe49a;font-size:2.5rem;box-shadow:0 0 20px #21132b88}.booster-title{margin-top:12px;color:#fff4fb;font-size:1.65rem;line-height:.92;letter-spacing:.06em;text-align:center;-webkit-text-stroke:.5px #51345f;text-shadow:0 3px 0 #392146,0 5px 10px #32123d}.booster-ribbon{position:relative;margin-top:14px;padding:7px 18px;color:#36213e;background:linear-gradient(90deg,transparent,#f3d16fe8 12%,#f3d16fe8 88%,transparent);font-size:.57rem;font-weight:950;letter-spacing:.11em}.booster-mark{margin-top:auto;color:#fff9;font-size:.48rem;font-weight:850;letter-spacing:.2em}.open-actions{display:flex;justify-content:center;flex-wrap:wrap;gap:10px;width:100%}.button{display:flex;align-items:center;justify-content:center;gap:9px;min-height:48px;padding:0 19px;border:1px solid transparent;border-radius:12px;font:inherit;font-weight:800;cursor:pointer;transition:filter .15s,transform .15s}.button.primary{color:#071b2b;background:linear-gradient(110deg,#63a8fa,#a1f2f5);box-shadow:0 8px 26px #53a9e33b}.button.secondary{color:#f4f3fa;border-color:#354962;background:#ffffff0b}.button:hover:not(:disabled){filter:brightness(1.08);transform:translateY(-1px)}.button:disabled{opacity:.52;cursor:not-allowed}.open-button{min-width:190px}.open-button b{padding:3px 7px;border-radius:6px;background:#1a466454;font-size:.75rem}.button-spinner{width:14px;height:14px;border:2px solid #174265;border-right-color:transparent;border-radius:50%;animation:spin .65s linear infinite}.timer-side{display:grid;justify-items:center;gap:16px;align-self:center}.timer-dial{display:grid;place-items:center;width:174px;height:174px;border-radius:50%;background:conic-gradient(#74d8f6 var(--timer-progress),#36506a 0);box-shadow:0 0 25px #49b5ed1c}.timer-inner{display:grid;place-content:center;justify-items:center;gap:7px;width:150px;height:150px;border:1px solid #ffffff0b;border-radius:50%;background:linear-gradient(145deg,#10263bf5,#111e2dfb)}.timer-inner span{color:#a7bad0;font-size:.73rem;letter-spacing:.06em}.timer-inner strong{font-size:1.95rem;font-variant-numeric:tabular-nums;letter-spacing:-.04em}.timer-caption{max-width:225px;margin:0;color:#a9b8cb;font-size:.82rem;text-align:center;line-height:1.45}
.progress-section,.collection-section{padding:22px 24px;margin-top:22px;border:1px solid #283747;border-radius:16px;background:linear-gradient(145deg,#111d2c,#111a27)}.section-heading{display:flex;align-items:center;justify-content:space-between;gap:16px;margin-bottom:15px}.section-heading h2,.showcase-section h2{margin:0;font-size:1.35rem;letter-spacing:-.025em}.text-link{padding:4px;border:0;background:none;color:#80d2f3;font:inherit;text-decoration:underline;text-underline-offset:3px;cursor:pointer}.progress-track{height:9px;margin:0 0 15px;overflow:hidden;border-radius:99px;background:#ffffff12}.progress-track span{display:block;height:100%;border-radius:inherit;background:linear-gradient(90deg,#629eff,#78e1ed);transition:width .5s}.progress-stats{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:10px}.progress-stat{display:grid;gap:7px;min-width:0;padding:16px;border:1px solid #33475d;border-radius:13px;background:linear-gradient(145deg,#1c2b3d,#172638)}.progress-stat strong{font-size:clamp(1.15rem,2vw,1.65rem);font-variant-numeric:tabular-nums}.progress-stat span{color:#9eafc6;font-size:.77rem;line-height:1.35}
.showcase-section{margin:30px 0}.showcase-section h2{margin:0 0 14px}.card-rail{display:grid;grid-auto-columns:minmax(175px,1fr);grid-auto-flow:column;gap:12px;overflow-x:auto;padding:2px 2px 12px;scroll-snap-type:x mandatory;scrollbar-color:#50647a44 transparent;scrollbar-width:thin}.card-rail>.demon-card{scroll-snap-align:start}.card-grid{display:grid;grid-template-columns:repeat(7,minmax(0,1fr));gap:12px}.demon-card{--accent:#a7a0b7;position:relative;min-width:0;overflow:hidden;border:2px solid color-mix(in srgb,var(--accent) 70%,#27394b);border-radius:12px;background:linear-gradient(155deg,color-mix(in srgb,var(--accent) 12%,#171d26),#10161f 65%);box-shadow:0 6px 12px #0003;animation:card-in .35s both;animation-delay:calc(var(--card-order,0)*75ms)}.demon-card.holo{border-color:#e3daf5;background:linear-gradient(145deg,#74e2df99,#d892ef94 33%,#f1cb648c 60%,#8c72ddaa),#171820;box-shadow:inset 0 0 18px #fff5,0 0 15px #cea7ff38}.card-top{display:flex;align-items:center;justify-content:space-between;gap:5px;padding:9px 9px 0}.card-top strong{color:#f4efff;font-size:1.15rem;letter-spacing:-.04em}.rarity-label{max-width:70%;padding:4px 7px;border-radius:5px;color:#161519;background:var(--accent);font-size:.54rem;font-weight:950;letter-spacing:.045em;text-align:center;text-transform:uppercase;white-space:nowrap}.card-art{position:relative;display:grid;place-items:center;aspect-ratio:1.58;margin:8px 8px 0;overflow:hidden;border:1px solid color-mix(in srgb,var(--accent) 50%,#263240);border-radius:7px;background:repeating-linear-gradient(45deg,#161b24 0 8px,#1b2028 8px 16px)}.card-art img{position:absolute;inset:0;width:100%;height:100%;object-fit:cover}.copy-badge,.new-badge,.holo-label{position:absolute;z-index:2;bottom:7px;padding:4px 8px;border-radius:99px;color:#17151b;background:linear-gradient(100deg,#ff776e,#ffc633);font-size:.7rem;font-weight:950;box-shadow:0 2px 7px #0006}.copy-badge{left:7px}.new-badge{right:7px;background:#8ce5a4}.holo-label{left:7px;bottom:auto;top:7px;color:#39204c;background:#f8e6ff}.card-info{padding:9px 9px 10px}.card-title{display:flex;align-items:center;justify-content:space-between;gap:4px;color:#f0edf5;font-size:.79rem;font-weight:850;line-height:1.22;text-decoration:none}.card-title:hover{color:var(--accent)}.card-info>p{margin:5px 0 2px;overflow:hidden;color:#a7b3c3;font-size:.65rem;text-overflow:ellipsis;white-space:nowrap}.card-footer{display:flex;align-items:center;justify-content:space-between;min-height:28px;margin-top:8px;padding-top:6px;border-top:1px solid #ffffff12;color:#8896a8;font-size:.56rem;font-weight:800;letter-spacing:.06em}.favorite-button{display:grid;place-items:center;width:29px;height:29px;border:1px solid #76621b;border-radius:50%;color:#657083;background:#0c111a;font-size:1.12rem;cursor:pointer}.favorite-button.favorite{color:#ffcf39;box-shadow:0 0 12px #ffcf3940}.favorite-button:hover{transform:scale(1.08)}
.rarity-apex{--accent:#ffe084}.rarity-mythic{--accent:#ef506b}.rarity-legendary{--accent:#e7ad24}.rarity-epic{--accent:#ae7cff}.rarity-rare{--accent:#68cfe7}.rarity-uncommon{--accent:#2fbb69}.rarity-common{--accent:#92969f}.text-apex{color:#ffe084}.text-mythic{color:#ef506b}.text-legendary{color:#e7ad24}.text-epic{color:#ae7cff}.text-rare{color:#68cfe7}.text-uncommon{color:#2fbb69}.text-common{color:#b6b8bf}.reveal-section{padding:24px;margin:22px 0;border:1px solid #403455;border-radius:16px;background:linear-gradient(150deg,#1a1628,#151923)}.reveal-heading{display:flex;justify-content:space-between;align-items:center;gap:20px}.reveal-heading h2{margin:0;font-size:1.6rem}.pull-summary{display:grid;gap:4px;color:#aab8ca;font-size:.78rem;text-align:right}.duplicate-note{margin:8px 0 18px;color:#aab8ca;text-align:center}.reveal-grid{grid-template-columns:repeat(5,minmax(0,1fr));max-width:1000px;margin:0 auto}.result-actions{display:flex;justify-content:center;flex-wrap:wrap;gap:10px;margin-top:20px}.collection-controls{display:flex;gap:8px}.search-box input,.collection-controls select{height:40px;padding:0 11px;border:1px solid #34465c;border-radius:9px;color:#eff3fa;background:#111a27;font:inherit;font-size:.8rem}.search-box input{width:min(230px,40vw)}.collection-controls select{max-width:160px}.owned-count{display:inline-grid;place-items:center;min-width:28px;height:25px;padding:0 7px;border-radius:99px;color:#bfd6ef;background:#263a51;font-size:.75rem;vertical-align:middle}.collection-grid .demon-card{min-height:250px}.empty-state{display:grid;justify-items:center;gap:7px;padding:38px 16px;border:1px dashed #344556;border-radius:12px;background:#101720;color:#aab5c2;text-align:center}.empty-icon{color:#86bfe1;font-size:1.8rem}.empty-state p{margin:3px 0 0;font-weight:700}.empty-state>span:last-child{color:#8794a3;font-size:.8rem}.inline-error,.error-notice{color:#ff9eaa}.notice{padding:22px;border:1px solid var(--line);border-radius:14px;background:#141c25;color:#b2adbd}.source-line{display:flex;justify-content:center;align-items:center;gap:9px;margin:25px 0 0;color:#8e9db0;font-size:.74rem}.source-line a{color:#80d2f3;text-decoration:underline;text-underline-offset:2px}.source-line span{color:#515f6d}.sr-only{position:absolute;width:1px;height:1px;padding:0;margin:-1px;overflow:hidden;clip:rect(0,0,0,0);white-space:nowrap;border:0}
@keyframes spin{to{transform:rotate(360deg)}}@keyframes card-in{from{opacity:0;transform:translateY(12px) scale(.97)}to{opacity:1;transform:translateY(0) scale(1)}}
@media(max-width:1100px){.card-grid{grid-template-columns:repeat(5,minmax(0,1fr))}.stage-layout{grid-template-columns:minmax(160px,1fr) minmax(235px,1fr) minmax(155px,1fr);gap:14px}}
@media(max-width:850px){.gacha-stage{min-height:0;padding:25px}.stage-layout{grid-template-columns:minmax(150px,1fr) minmax(220px,1fr);gap:18px}.timer-side{grid-column:1/-1;grid-template-columns:auto 1fr;justify-items:start;gap:14px;padding-top:15px;border-top:1px solid #ffffff13}.timer-dial{width:105px;height:105px}.timer-inner{width:91px;height:91px;gap:2px}.timer-inner span{font-size:.52rem}.timer-inner strong{font-size:1.25rem}.timer-caption{text-align:left}.card-grid{grid-template-columns:repeat(4,minmax(0,1fr))}.progress-stats{grid-template-columns:repeat(2,minmax(0,1fr))}}
@media(max-width:560px){.gacha-page{width:min(100% - 22px,1440px);padding-top:16px}.gacha-stage{padding:19px 16px;border-radius:15px}.stage-header h1{font-size:1.65rem}.stage-layout{grid-template-columns:1fr 1fr;gap:15px 8px;margin-top:21px}.side-label{font-size:.66rem}.available-count{gap:4px}.available-count strong{font-size:3.1rem}.available-count span{font-size:1rem}.pack-explainer{font-size:.77rem;line-height:1.4}.pack-stack{width:130px;height:198px;margin:0 0 12px}.booster{padding:10px}.booster-tear{font-size:.37rem}.booster-emblem{width:47px;height:47px;margin-top:15px;font-size:1.65rem}.booster-title{margin-top:9px;font-size:1.12rem}.booster-ribbon{margin-top:9px;padding:5px 8px;font-size:.4rem}.booster-mark{font-size:.38rem}.open-actions{grid-column:2;grid-row:1;align-self:end;display:grid;gap:7px}.open-button,.open-all-button{width:100%;min-width:0;min-height:39px;padding:0 8px;font-size:.72rem}.timer-side{grid-template-columns:auto 1fr;gap:10px}.timer-dial{width:82px;height:82px}.timer-inner{width:70px;height:70px}.timer-inner span{font-size:.43rem}.timer-inner strong{font-size:1rem}.timer-caption{font-size:.72rem}.progress-section,.collection-section{padding:17px 13px;border-radius:13px}.section-heading h2,.showcase-section h2{font-size:1.12rem}.progress-stat{padding:11px}.progress-stat span{font-size:.68rem}.card-rail{grid-auto-columns:minmax(155px,48%)}.card-grid{grid-template-columns:repeat(2,minmax(0,1fr));gap:9px}.card-grid .demon-card:last-child:nth-child(odd){grid-column:1/-1;width:calc(50% - 5px);justify-self:center}.reveal-grid{grid-template-columns:repeat(2,minmax(0,1fr))}.reveal-grid .demon-card:last-child:nth-child(odd){grid-column:1/-1;width:calc(50% - 5px);justify-self:center}.demon-card{border-radius:10px}.card-top{padding:7px 7px 0}.card-top strong{font-size:1rem}.rarity-label{font-size:.46rem;padding:4px 5px}.card-art{margin:7px 6px 0}.card-info{padding:8px 7px}.card-title{font-size:.72rem}.card-info>p{font-size:.59rem}.reveal-section{padding:17px 12px}.reveal-heading{align-items:flex-start;flex-direction:column}.pull-summary{text-align:left}.result-actions .button{flex:1 1 43%;padding:0 9px;font-size:.75rem}.collection-controls{width:100%}.collection-heading:has(.collection-controls){align-items:stretch;flex-direction:column}.search-box{flex:1}.search-box input{width:100%}.collection-controls select{max-width:45%}.source-line{flex-wrap:wrap;font-size:.68rem}}
@media(prefers-reduced-motion:reduce){*,*::before,*::after{scroll-behavior:auto!important;animation-duration:.01ms!important;animation-iteration-count:1!important;transition-duration:.01ms!important}}
</style>
