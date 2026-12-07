<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'

const props = defineProps({lang: {type: String, default: 'ru'}})
const apiOrigin = 'https://chat.smlt.lol'
const levels = ref([])
const account = ref(null)
const bank = ref({packs: 0, max_packs: 10, cards_per_pack: 5, seconds_until_next: 0})
const cards = ref([])
const reveal = ref([])
const loading = ref(true)
const opening = ref(false)
const error = ref('')
const secondsLeft = ref(0)
let timer
let refreshingState = false
const isEnglish = computed(() => props.lang === 'en')
const totalCards = computed(() => cards.value.reduce((sum, card) => sum + card.copies, 0))
const uniqueLevels = computed(() => new Set(cards.value.map(card => card.level.id)).size)
const holoCards = computed(() => cards.value.reduce((sum, card) => sum + (card.holo ? card.copies : 0), 0))
const packsOpened = computed(() => Math.floor(totalCards.value / (bank.value.cards_per_pack || 5)))
const timeLabel = computed(() => {
  const seconds = Math.max(0, secondsLeft.value)
  return `${String(Math.floor(seconds / 60)).padStart(2, '0')}:${String(seconds % 60).padStart(2, '0')}`
})
const rarityNames = computed(() => isEnglish.value
  ? {apex: 'Apex', mythic: 'Mythic', legendary: 'Legendary', epic: 'Epic', rare: 'Rare', uncommon: 'Uncommon', common: 'Common'}
  : {apex: 'Вершина', mythic: 'Мифическая', legendary: 'Легендарная', epic: 'Эпическая', rare: 'Редкая', uncommon: 'Необычная', common: 'Обычная'})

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
  secondsLeft.value = state.bank?.seconds_until_next || 0
}

async function refreshState() {
  if (!account.value || refreshingState) return
  refreshingState = true
  try {
    applyState(await request('/api/gacha/state'))
  } finally {
    refreshingState = false
  }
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
  } finally {
    loading.value = false
  }
}

async function openPack() {
  if (!account.value || !bank.value.packs || opening.value) return
  opening.value = true
  error.value = ''
  try {
    const result = await request('/api/gacha/open', {method: 'POST', body: JSON.stringify({})})
    reveal.value = result.pack || []
    bank.value = result.bank
    secondsLeft.value = result.bank?.seconds_until_next || 0
    await refreshState()
  } catch (issue) {
    if (issue.status === 409 && issue.data.bank) {
      bank.value = issue.data.bank
      secondsLeft.value = issue.data.bank.seconds_until_next || 0
    } else if (issue.status === 401) account.value = null
    error.value = issue.message
  } finally {
    opening.value = false
  }
}

function signIn() {
  location.href = 'https://max.smlt.lol/?return=gacha'
}
function cardTitle(card) { return card.level?.name || (isEnglish.value ? 'Unknown level' : 'Неизвестный уровень') }
function cardHref(card) { return card.level?.verification_url || `https://demonlist.org/level/${card.level?.id}` }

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
      <header class="stage-header">
        <div><p class="eyebrow">GLOBAL DEMONLIST</p><h1>{{ isEnglish ? 'Demon Gacha' : 'Демон-гача' }}</h1></div>
      </header>
      <div class="stage-layout">
        <div class="pack-summary">
          <p class="side-label">{{ isEnglish ? 'PACKS AVAILABLE' : 'ПАКОВ ДОСТУПНО' }}</p>
          <div class="available-count"><strong>{{ account ? bank.packs : '—' }}</strong><span>/ {{ bank.max_packs || 10 }}</span></div>
          <p class="pack-explainer">{{ isEnglish ? 'One pack every 10 minutes, up to 10 stored. Five level cards inside.' : 'Один пак каждые 10 минут, в запасе — до 10. Внутри пять карточек.' }}</p>
        </div>

        <div class="pack-action">
          <div class="booster" :class="{opening}">
            <div class="booster-tear"><span>{{ isEnglish ? 'TEAR HERE' : 'ОТКРОЙ ЗДЕСЬ' }}</span><i></i></div>
            <div class="booster-emblem"><span>✦</span><small>GLOBAL<br>DEMONLIST</small></div>
            <strong class="booster-title">DEMON<br>GACHA</strong>
            <div class="booster-ribbon">{{ isEnglish ? '5 LEVEL CARDS' : '5 КАРТОЧЕК УРОВНЕЙ' }}</div>
            <div class="booster-mark">SMLT · 01</div>
          </div>
          <button v-if="account" class="button primary open-button" :disabled="opening || bank.packs < 1" @click="openPack">
            <span v-if="opening" class="button-spinner"></span><span>{{ opening ? (isEnglish ? 'Opening…' : 'Открываем…') : (isEnglish ? 'Open pack' : 'Открыть пак') }}</span><b>×5</b>
          </button>
          <button v-else class="button primary open-button" @click="signIn">{{ isEnglish ? 'Sign in with SMLT Max' : 'Войти через SMLT Max' }} <span>↗</span></button>
        </div>

        <aside class="timer-side">
          <div class="timer-dial" :style="{'--timer-progress': `${Math.min(100, Math.max(0, 100 - secondsLeft / 600 * 100))}%`}">
            <div class="timer-inner"><span>{{ isEnglish ? 'NEXT PACK' : 'СЛЕДУЮЩИЙ ПАК' }}</span><strong>{{ account ? (bank.packs >= bank.max_packs ? 'MAX' : timeLabel) : '10:00' }}</strong></div>
          </div>
          <p class="timer-caption">{{ account ? (bank.packs >= bank.max_packs ? (isEnglish ? 'Pack storage is full' : 'Запас паков заполнен') : (isEnglish ? 'Earned while you are away' : 'Паки копятся, даже когда ты офлайн')) : (isEnglish ? 'Sign in to start collecting' : 'Войди, чтобы начать собирать') }}</p>
        </aside>
      </div>
    </section>

    <div v-if="loading" class="notice" role="status">{{ isEnglish ? 'Loading the list…' : 'Загружаю список…' }}</div>
    <div v-else-if="error && !levels.length" class="notice error-notice" role="alert"><p>{{ error }}</p><button class="button primary" @click="load">{{ isEnglish ? 'Try again' : 'Повторить' }}</button></div>
    <template v-else>
      <section v-if="reveal.length" class="collection-section reveal-section" aria-live="polite">
        <div class="collection-heading"><div><p class="eyebrow">{{ isEnglish ? 'FRESH FROM THE PACK' : 'НОВЫЕ КАРТОЧКИ' }}</p><h2>{{ isEnglish ? 'Pack opened!' : 'Пак открыт!' }}</h2></div><span class="collection-total">+5</span></div>
        <div class="card-grid reveal-grid">
          <article v-for="(card, index) in reveal" :key="card.id || index" class="demon-card" :class="[`rarity-${card.rarity}`, {holo: card.holo}]" :style="{'--card-order': index}">
            <div class="card-top"><span>{{ rarityNames[card.rarity] || rarityNames.common }}</span><span>{{ card.holo ? '✧ FOIL' : 'GDL CARD' }}</span></div>
            <div class="card-art"><span class="art-orbit orbit-one"></span><span class="art-orbit orbit-two"></span><strong>#{{ card.level.placement }}</strong><small>GLOBAL<br>DEMONLIST</small></div>
            <div class="card-info"><a :href="cardHref(card)" target="_blank" rel="noopener noreferrer" class="card-title">{{ cardTitle(card) }} <span>↗</span></a><p>{{ isEnglish ? 'by' : 'автор' }} {{ card.level.holder || '—' }}</p><div class="card-bottom"><span>{{ isEnglish ? 'PLACEMENT' : 'ПОЗИЦИЯ' }}</span><strong>#{{ card.level.placement }}</strong></div></div>
          </article>
        </div>
      </section>

      <section class="collection-section">
        <div class="collection-heading"><div><p class="eyebrow">{{ isEnglish ? 'YOUR COLLECTION' : 'ТВОЯ КОЛЛЕКЦИЯ' }}</p><h2>{{ isEnglish ? 'Demon cards' : 'Карточки демонов' }}</h2></div><span class="collection-total"><b>{{ totalCards }}</b> {{ isEnglish ? 'cards' : 'карточек' }}</span></div>
        <div v-if="account" class="collection-stats">
          <div><strong>{{ totalCards }}</strong><span>{{ isEnglish ? 'Cards owned' : 'Карточек собрано' }}</span></div>
          <div><strong>{{ uniqueLevels }}</strong><span>{{ isEnglish ? 'Unique levels' : 'Уникальных уровней' }}</span></div>
          <div><strong>{{ holoCards }}</strong><span>{{ isEnglish ? 'Holo cards' : 'Холо-карточек' }}</span></div>
          <div><strong>{{ packsOpened }}</strong><span>{{ isEnglish ? 'Packs opened' : 'Паков открыто' }}</span></div>
        </div>
        <div v-if="!account" class="empty-state"><span class="empty-icon">▧</span><p>{{ isEnglish ? 'Sign in to save your cards and packs.' : 'Войди, чтобы сохранять карточки и паки.' }}</p><button class="text-link" @click="signIn">{{ isEnglish ? 'Sign in / create account' : 'Войти или создать аккаунт' }} ↗</button></div>
        <div v-else-if="!cards.length" class="empty-state"><span class="empty-icon">▧</span><p>{{ isEnglish ? 'Your collection is waiting for its first pack.' : 'Коллекция ждёт первый пак.' }}</p><span>{{ isEnglish ? 'Open a pack to get five cards.' : 'Открой пак, чтобы получить пять карточек.' }}</span></div>
        <div v-else class="card-grid collection-grid">
          <article v-for="card in cards" :key="`${card.id}-${card.rarity}-${card.holo}`" class="demon-card collection-card" :class="[`rarity-${card.rarity}`, {holo: card.holo}]">
            <div class="card-top"><span>{{ rarityNames[card.rarity] || rarityNames.common }}</span><span>{{ card.holo ? '✧ FOIL' : `×${card.copies}` }}</span></div>
            <div class="card-art"><span class="art-orbit orbit-one"></span><span class="art-orbit orbit-two"></span><strong>#{{ card.level.placement }}</strong><small>GLOBAL<br>DEMONLIST</small></div>
            <div class="card-info"><a :href="cardHref(card)" target="_blank" rel="noopener noreferrer" class="card-title">{{ cardTitle(card) }} <span>↗</span></a><p>{{ isEnglish ? 'by' : 'автор' }} {{ card.level.holder || '—' }}</p><div class="card-bottom"><span>{{ isEnglish ? 'COPIES' : 'ЭКЗЕМПЛЯРЫ' }}</span><strong>×{{ card.copies }}</strong></div></div>
          </article>
        </div>
      </section>
      <p v-if="error" class="inline-error" role="alert">{{ error }}</p>
      <footer class="source-line">{{ isEnglish ? 'Cards and placements from' : 'Карточки и позиции из' }} <a href="https://demonlist.org/" target="_blank" rel="noopener noreferrer">Global Demonlist</a><span>·</span>{{ levels.length }} {{ isEnglish ? 'levels' : 'уровней' }}</footer>
    </template>
  </main>
</template>

<style scoped>
.gacha-page{--ink:#f4f3fa;--muted:#a5b4ca;--line:#24364b;width:min(1240px,calc(100% - 40px));margin:auto;padding:28px 0 70px;color:var(--ink)}
.gacha-stage{position:relative;min-height:510px;margin-bottom:28px;padding:34px 42px 32px;overflow:hidden;border:1px solid #304a63;border-radius:20px;background:radial-gradient(ellipse at 50% 30%,#23608a3b,transparent 45%),linear-gradient(120deg,#0e1b2cfa,#10263afa 56%,#101b2af7);box-shadow:0 20px 70px #0004}.gacha-stage:before,.gacha-stage:after{content:"";position:absolute;pointer-events:none;border:1px solid #80c4ef0d;border-radius:50%}.gacha-stage:before{width:760px;height:760px;top:-560px;left:calc(50% - 380px);box-shadow:0 0 0 38px #80c4ef08,0 0 0 88px #80c4ef05}.gacha-stage:after{inset:10px;border-radius:14px;border-color:#ffffff08}.stage-glow{position:absolute;width:380px;height:380px;left:calc(50% - 190px);top:95px;border-radius:50%;background:#286a9340;filter:blur(58px);pointer-events:none}.stage-header,.stage-layout{position:relative;z-index:1}.stage-header{display:flex;align-items:flex-start;justify-content:space-between;gap:20px}.eyebrow{margin:0 0 8px;color:#9e8af3;font-size:.7rem;font-weight:850;letter-spacing:.16em}.eyebrow span{padding:0 5px;color:#606b95}.stage-header h1{margin:0;font-size:clamp(1.7rem,3vw,2.4rem);line-height:1;letter-spacing:-.04em}.series-mark{display:grid;place-items:center;gap:2px;flex:none;width:84px;height:84px;border:1px solid #8e7ddd77;border-radius:50%;color:#d8d0ff;transform:rotate(6deg)}.series-mark span{font-size:.52rem;letter-spacing:.2em}.series-mark strong{font-size:1rem}.series-mark small{font-size:.35rem;letter-spacing:.1em;color:#a49ec0}.stage-layout{display:grid;grid-template-columns:minmax(180px,1fr) minmax(240px,1fr) minmax(180px,1fr);align-items:center;gap:24px;min-height:365px;margin-top:12px}.pack-summary{align-self:center}.side-label{margin:0;color:#a9bdd3;font-size:.85rem;font-weight:700;letter-spacing:.07em}.available-count{display:flex;align-items:baseline;gap:8px;margin:6px 0 12px}.available-count strong{font-size:clamp(3.2rem,6vw,5.3rem);line-height:1;font-weight:850;letter-spacing:-.06em}.available-count span{color:#93a9c2;font-size:1.55rem}.pack-explainer{max-width:290px;margin:0;color:#a8b8cb;font-size:.98rem;line-height:1.55}.card-count{display:flex;align-items:center;gap:9px;margin-top:21px;color:#bbc8d8;font-size:.82rem}.mini-card{display:grid;place-items:center;width:25px;height:31px;border:1px solid #87a7c7;border-radius:5px;color:#c5a6ff;background:#ffffff0b;box-shadow:2px 2px 0 #75bce433}
.pack-action{display:grid;justify-items:center;align-self:center}.booster{position:relative;display:flex;flex-direction:column;align-items:center;width:188px;height:280px;padding:13px 15px 15px;overflow:hidden;border:1px solid #b5c5ce8c;border-radius:9px;background:radial-gradient(ellipse at 50% 35%,#9fb5c849,transparent 52%),linear-gradient(120deg,#5d6470 0%,#a7a5a0 13%,#4a505b 25%,#8d9294 40%,#4e5864 57%,#92928c 76%,#454b58 100%);box-shadow:0 18px 35px #0008,inset 0 0 0 5px #192333a8,inset 0 0 30px #e8f4ff4a;transform:perspective(700px) rotateY(-5deg);transition:transform .35s,filter .35s}.booster:before,.booster:after{content:"";position:absolute;left:0;right:0;height:12px;background:repeating-linear-gradient(90deg,#d9e0db 0 2px,#59616c 2px 5px);opacity:.8}.booster:before{top:0}.booster:after{bottom:0}.booster.opening{transform:perspective(700px) rotateY(8deg) rotateZ(-3deg) scale(1.04);filter:brightness(1.3)}.booster-tear{display:flex;align-items:center;justify-content:space-between;width:100%;padding:4px 3px 8px;border-bottom:1px dashed #e2e7dc88;color:#182538;font-size:.44rem;font-weight:900;letter-spacing:.1em}.booster-tear i{width:30px;border-top:1px solid #15233877}.booster-shine{position:absolute;inset:12px 0;background:linear-gradient(110deg,transparent 25%,#ffffff22 44%,transparent 62%);pointer-events:none}.booster-emblem{display:grid;place-items:center;gap:2px;width:62px;height:62px;margin-top:14px;border:1px solid #d5dbe888;border-radius:50%;background:#1723379c;color:#e3ddff;box-shadow:0 0 20px #10192a66}.booster-emblem span{font-size:1.4rem;line-height:1}.booster-emblem small{font-size:.36rem;line-height:1.15;letter-spacing:.1em;text-align:center}.booster-title{margin-top:8px;color:#151c27;font-size:1.52rem;line-height:.9;letter-spacing:.04em;text-align:center;text-shadow:0 1px #e6e5d7b3}.booster-ribbon{position:relative;margin-top:11px;padding:5px 15px;color:#182538;background:linear-gradient(90deg,transparent,#d8d3c4dd 15%,#d8d3c4dd 85%,transparent);font-size:.5rem;font-weight:900;letter-spacing:.11em}.booster-mark{margin-top:auto;color:#182437b5;font-size:.43rem;font-weight:800;letter-spacing:.15em}.open-button{min-width:208px;margin-top:20px}.button{display:flex;align-items:center;justify-content:center;gap:9px;min-height:46px;padding:0 20px;border:1px solid transparent;border-radius:10px;font:inherit;font-weight:800;cursor:pointer;transition:filter .15s,transform .15s}.button.primary{color:#071b2b;background:linear-gradient(110deg,#83c8ed,#64abe0);box-shadow:0 8px 26px #53a9e33b}.button:hover:not(:disabled){filter:brightness(1.08);transform:translateY(-1px)}.button:disabled{opacity:.52;cursor:not-allowed}.open-button b{padding:3px 7px;border-radius:6px;background:#1a466454;font-size:.75rem}.button-spinner{width:14px;height:14px;border:2px solid #174265;border-right-color:transparent;border-radius:50%;animation:spin .65s linear infinite}.open-hint{max-width:250px;margin:9px 0 0;color:#94a9bd;font-size:.72rem;text-align:center;line-height:1.4}
.timer-side{display:grid;justify-items:center;gap:16px;align-self:center}.timer-dial{display:grid;place-items:center;width:174px;height:174px;border-radius:50%;background:conic-gradient(#6ec5f5 var(--timer-progress),#36506a 0);box-shadow:0 0 25px #49b5ed1c}.timer-inner{display:grid;place-content:center;justify-items:center;gap:7px;width:150px;height:150px;border:1px solid #ffffff0b;border-radius:50%;background:linear-gradient(145deg,#10263bf5,#111e2dfb)}.timer-inner span{color:#a7bad0;font-size:.73rem;letter-spacing:.06em}.timer-inner strong{font-size:1.95rem;font-variant-numeric:tabular-nums;letter-spacing:-.04em}.timer-caption{max-width:225px;margin:0;color:#a9b8cb;font-size:.82rem;text-align:center;line-height:1.45}.storage-chip{display:flex;align-items:center;gap:7px;padding:7px 11px;border:1px solid #66819c52;border-radius:99px;background:#ffffff07;color:#bac7d6;font-size:.72rem}.storage-dot{width:7px;height:7px;border-radius:50%;background:#83c9ee;box-shadow:0 0 9px #83c9ee88}
.collection-section{padding:24px 25px;margin-top:20px;border:1px solid #283747;border-radius:16px;background:linear-gradient(145deg,#111a26,#111720)}.collection-heading{display:flex;align-items:center;justify-content:space-between;gap:16px;margin-bottom:17px}.collection-heading h2{margin:0;font-size:1.35rem;letter-spacing:-.025em}.collection-heading .eyebrow{margin-bottom:5px}.collection-total{color:#9eabc0;font-size:.78rem}.collection-total b{color:#deebf9;font-size:1.15rem}.card-grid{display:grid;grid-template-columns:repeat(5,minmax(0,1fr));gap:12px}.demon-card{--accent:#a7a0b7;position:relative;min-width:0;overflow:hidden;border:1px solid color-mix(in srgb,var(--accent) 45%,#253445);border-radius:11px;background:linear-gradient(155deg,color-mix(in srgb,var(--accent) 11%,#141c27),#10161f 60%);animation:card-in .35s both;animation-delay:calc(var(--card-order,0)*75ms)}.demon-card.holo{box-shadow:inset 0 0 24px #fff1,0 0 16px color-mix(in srgb,var(--accent) 16%,transparent)}.card-top{display:flex;align-items:center;justify-content:space-between;gap:5px;padding:9px 10px 0;color:var(--accent);font-size:.57rem;font-weight:850;letter-spacing:.07em;text-transform:uppercase}.card-top span:last-child{color:#827d91;font-size:.48rem}.card-art{position:relative;display:grid;place-items:center;aspect-ratio:1.3;margin:8px 9px 0;overflow:hidden;border:1px solid color-mix(in srgb,var(--accent) 27%,transparent);border-radius:8px;background:radial-gradient(ellipse at 50% 45%,color-mix(in srgb,var(--accent) 23%,transparent),transparent 58%),linear-gradient(145deg,#1d2732,#151a22)}.card-art strong{position:relative;z-index:1;color:#f4efff;font-size:clamp(1.3rem,2.4vw,2rem);letter-spacing:-.06em;text-shadow:0 3px 15px #000}.card-art small{position:absolute;right:7px;bottom:6px;color:#a9a1b8;font-size:.4rem;font-weight:750;line-height:1.25;letter-spacing:.12em;text-align:right}.art-orbit{position:absolute;width:100px;height:100px;border:1px solid color-mix(in srgb,var(--accent) 22%,transparent);border-radius:50%;transform:rotate(-30deg) scaleY(.4)}.orbit-two{width:130px;height:130px;transform:rotate(50deg) scaleY(.38)}.card-info{padding:9px 10px 10px}.card-title{display:flex;align-items:center;justify-content:space-between;gap:3px;color:#f0edf5;font-size:.8rem;font-weight:800;line-height:1.2;text-decoration:none}.card-title span{flex:none;color:var(--accent);font-size:.7rem}.card-title:hover{color:var(--accent)}.card-info>p{margin:5px 0 9px;overflow:hidden;color:#8d97a6;font-size:.64rem;text-overflow:ellipsis;white-space:nowrap}.card-bottom{display:flex;align-items:center;justify-content:space-between;padding-top:7px;border-top:1px solid #ffffff10}.card-bottom span{color:#778291;font-size:.52rem;font-weight:750;letter-spacing:.08em}.card-bottom strong{color:var(--accent);font-size:.76rem}.rarity-apex{--accent:#ffe083}.rarity-mythic{--accent:#ff8cbe}.rarity-legendary{--accent:#c59cff}.rarity-epic{--accent:#8eabff}.rarity-rare{--accent:#71d5ed}.rarity-uncommon{--accent:#8be2ac}.rarity-common{--accent:#b5afc3}.empty-state{display:grid;justify-items:center;gap:7px;padding:38px 16px;border:1px dashed #344556;border-radius:12px;background:#101720;color:#aab5c2;text-align:center}.empty-icon{color:#86bfe1;font-size:1.8rem}.empty-state p{margin:3px 0 0;font-weight:700}.empty-state>span:last-child{color:#8794a3;font-size:.8rem}.text-link{padding:4px;border:0;background:none;color:#85c9ef;font:inherit;font-size:.83rem;cursor:pointer}.inline-error,.error-notice{color:#ff9eaa}.notice{padding:22px;border:1px solid var(--line);border-radius:14px;background:#141c25;color:#b2adbd}.source-line{display:flex;justify-content:center;align-items:center;gap:9px;margin:20px 0 0;color:#7f8a98;font-size:.74rem}.source-line a{color:#9dbbd2;text-decoration:underline;text-underline-offset:2px}.source-line span{color:#515f6d}
@keyframes spin{to{transform:rotate(360deg)}}@keyframes card-in{from{opacity:0;transform:translateY(8px) scale(.98)}to{opacity:1;transform:translateY(0) scale(1)}}
@media(max-width:850px){.gacha-stage{padding:28px 25px}.stage-layout{grid-template-columns:minmax(130px,1fr) minmax(210px,1fr);gap:20px}.timer-side{grid-column:1/-1;grid-template-columns:auto 1fr auto;justify-items:start;gap:14px}.timer-dial{width:105px;height:105px}.timer-inner{width:91px;height:91px;gap:2px}.timer-inner span{font-size:.52rem}.timer-inner strong{font-size:1.25rem}.timer-caption{text-align:left}.card-grid{grid-template-columns:repeat(3,minmax(0,1fr))}}
@media(max-width:560px){.gacha-page{width:min(100% - 22px,1240px);padding-top:16px}.gacha-stage{min-height:0;padding:20px 17px 22px;border-radius:15px}.stage-header h1{font-size:1.65rem}.series-mark{width:64px;height:64px}.series-mark strong{font-size:.8rem}.series-mark small{font-size:.29rem}.stage-layout{grid-template-columns:1fr 1fr;gap:16px 8px;min-height:0;margin-top:27px}.pack-summary{align-self:start}.side-label{font-size:.66rem}.available-count{gap:4px}.available-count strong{font-size:3.25rem}.available-count span{font-size:1rem}.pack-explainer{font-size:.79rem;line-height:1.4}.card-count{align-items:flex-start;font-size:.67rem;line-height:1.3}.mini-card{flex:none;width:20px;height:26px}.pack-action{grid-column:2;grid-row:1/3;align-self:center}.booster{width:139px;height:216px;padding:11px 11px 12px}.booster-emblem{width:49px;height:49px;margin-top:11px}.booster-title{font-size:1.13rem}.booster-ribbon{margin-top:9px;padding:4px 8px;font-size:.39rem}.booster-mark{font-size:.35rem}.open-button{min-width:0;width:100%;min-height:42px;padding:0 10px;margin-top:13px;font-size:.8rem}.open-hint{font-size:.64rem}.timer-side{grid-column:1/-1;grid-template-columns:auto 1fr;gap:10px;padding-top:14px;border-top:1px solid #ffffff13}.timer-dial{width:86px;height:86px}.timer-inner{width:74px;height:74px}.timer-inner span{font-size:.46rem}.timer-inner strong{font-size:1.05rem}.timer-caption{font-size:.72rem}.storage-chip{grid-column:2;font-size:.65rem}.collection-section{padding:18px 14px;border-radius:13px}.collection-heading h2{font-size:1.15rem}.card-grid{grid-template-columns:repeat(2,minmax(0,1fr));gap:9px}.card-grid .demon-card:last-child:nth-child(odd){grid-column:1/-1;width:calc(50% - 5px);justify-self:center}.collection-grid .demon-card:last-child:nth-child(odd){grid-column:auto;width:auto}.source-line{flex-wrap:wrap;font-size:.68rem}}

/* Keep the play screen focused on the pack, inventory and timer. */
.gacha-stage{min-height:470px;padding:24px 32px 26px;background:linear-gradient(125deg,#101d2c,#10243a 60%,#111d2a);box-shadow:none}
.gacha-stage:before,.gacha-stage:after,.stage-glow,.series-mark,.card-count,.mini-card,.storage-chip,.open-hint,.booster-shine{display:none}
.stage-header h1{font-size:1.8rem;letter-spacing:-.03em}.stage-header .eyebrow{margin-bottom:5px}
.stage-layout{margin-top:0}.pack-explainer{max-width:250px;font-size:.9rem}
.booster{box-shadow:0 14px 28px #0006,inset 0 0 0 4px #192333a8;transform:none}.booster.opening{transform:rotate(2deg) scale(1.03)}
.collection-stats{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:1px;margin:-2px 0 18px;overflow:hidden;border:1px solid #283747;border-radius:10px;background:#283747}
.collection-stats>div{display:grid;gap:4px;padding:14px 16px;background:#111a25}.collection-stats strong{font-size:1.25rem}.collection-stats span{color:#98a8bb;font-size:.72rem}
@media(max-width:850px){.gacha-stage{min-height:0;padding:24px}.stage-layout{margin-top:0}}
@media(max-width:560px){.gacha-stage{padding:18px 16px}.collection-stats{grid-template-columns:repeat(2,minmax(0,1fr))}.collection-stats>div{padding:11px 12px}.collection-stats strong{font-size:1.05rem}.collection-stats span{font-size:.66rem}}

</style>
