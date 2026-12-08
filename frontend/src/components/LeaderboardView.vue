<script setup>
import { computed, defineAsyncComponent, ref } from 'vue'
import { countryMeta } from '../data'
import RecentChanges from './RecentChanges.vue'
const PlayerDetailsView = defineAsyncComponent(() => import('./PlayerDetailsView.vue'))

const props = defineProps({players: Array, changes: Array, hasMoreChanges: Boolean, loadingMoreChanges: Boolean, loading: Boolean, error: String, lang: String, isAdmin: Boolean, playerId: String})
const emit = defineEmits(['edit', 'delete', 'delete-change', 'load-more-changes', 'retry', 'open-player', 'close-player'])
const search = ref('')
const country = ref('ALL')
const sortBy = ref('points')

const sorted = computed(() => [...(props.players || [])].sort((a, b) => {
  if (sortBy.value === 'completed') {
    return Number(b.completedLevels || 0) - Number(a.completedLevels || 0) || Number(b.points) - Number(a.points) || a.name.localeCompare(b.name)
  }
  if (sortBy.value === 'hardest') {
    const ap = Number(a.demonPlacement) || Infinity
    const bp = Number(b.demonPlacement) || Infinity
    return ap - bp || Number(b.points) - Number(a.points) || a.name.localeCompare(b.name)
  }
  return Number(b.points) - Number(a.points) || a.name.localeCompare(b.name)
}))
const visible = computed(() => sorted.value.filter(player => {
  const matchesSearch = player.name.toLowerCase().includes(search.value.trim().toLowerCase())
  return matchesSearch && (country.value === 'ALL' || player.country === country.value)
}))
const countries = computed(() => [...new Set(sorted.value.map(player => player.country))].sort((a, b) => (a === 'OTHER') - (b === 'OTHER') || a.localeCompare(b)))
const statsPlayers = computed(() => country.value === 'ALL' ? sorted.value : sorted.value.filter(player => player.country === country.value))
const total = computed(() => statsPlayers.value.reduce((sum, player) => sum + Number(player.points || 0), 0))
const average = computed(() => statsPlayers.value.length ? total.value / statsPlayers.value.length : 0)
const countryStats = computed(() => {
  const counts = new Map()
  for (const player of sorted.value) counts.set(player.country, (counts.get(player.country) || 0) + 1)
  return [...counts.entries()].sort((a, b) => (a[0] === 'OTHER') - (b[0] === 'OTHER') || b[1] - a[1])
})
const selected = computed(() => props.playerId ? sorted.value.find(player => String(player.gdlId || player.id) === props.playerId) || null : null)
</script>

<template>
  <div class="page leaderboard-page">
    <h1 class="sr-only">SMLT Leaderboard</h1>
    <div class="leaderboard-layout">
      <div class="leaderboard-col">
        <section class="leaderboard-card">
          <div class="leaderboard-toolbar">
            <div class="section-kicker"><strong>{{ lang === 'en' ? 'Top players' : 'Топ игроков' }}</strong></div>
            <div class="filters">
              <label class="search-box"><span>⌕</span><input v-model="search" type="search" autocomplete="off" :placeholder="lang === 'en' ? 'Search player…' : 'Поиск игрока…'"></label>
              <label class="select-box"><span class="sr-only">{{ lang === 'en' ? 'Sort by' : 'Сортировка' }}</span><select v-model="sortBy"><option value="points">{{ lang === 'en' ? 'Sort: points' : 'По очкам' }}</option><option value="completed">{{ lang === 'en' ? 'Sort: completed levels' : 'По пройденным уровням' }}</option><option value="hardest">{{ lang === 'en' ? 'Sort: hardest' : 'По хардесту' }}</option></select></label>
              <label class="select-box"><span class="sr-only">{{ lang === 'en' ? 'Country' : 'Страна' }}</span><select v-model="country"><option value="ALL">{{ lang === 'en' ? 'All countries' : 'Все страны' }}</option><option v-for="code in countries" :key="code" :value="code">{{ countryMeta(code, lang).name }}</option></select></label>
            </div>
          </div>

          <div class="leaderboard-stats">
            <div class="stat"><strong>{{ statsPlayers.length }}</strong><small>{{ country === 'ALL' ? (lang === 'en' ? 'Total players' : 'Всего игроков') : (lang === 'en' ? 'Players in country' : 'Игроков в стране') }}</small></div>
            <div class="stat"><strong>{{ average.toFixed(2) }}</strong><small>{{ lang === 'en' ? 'Average points' : 'Средние очки' }}</small></div>
            <div class="stat accent"><strong>{{ total.toFixed(2) }}</strong><small>{{ country === 'ALL' ? (lang === 'en' ? 'Total points' : 'Общее количество очков') : (lang === 'en' ? 'Country points' : 'Очки страны') }}</small></div>
          </div>

          <div v-if="loading" class="large-state"><span class="loader"></span><p>{{ lang === 'en' ? 'Loading leaderboard…' : 'Загружаем рейтинг…' }}</p></div>
          <div v-else-if="error" class="large-state error-state"><p>{{ error }}</p><button class="primary-button" @click="$emit('retry')">{{ lang === 'en' ? 'Try again' : 'Повторить' }}</button></div>
          <template v-else>
            <div role="table" :aria-label="lang === 'en' ? 'SMLT player leaderboard' : 'Рейтинг игроков SMLT'">
            <div class="table-header" role="row"><span role="columnheader">{{ lang === 'en' ? 'Top' : 'Топ' }}</span><span role="columnheader">{{ lang === 'en' ? 'Country' : 'Страна' }}</span><span role="columnheader">{{ lang === 'en' ? 'Player' : 'Игрок' }}</span><span role="columnheader">{{ lang === 'en' ? 'Points' : 'Очки' }}</span><span role="columnheader">{{ lang === 'en' ? 'Hardest' : 'Хардест' }}</span><span role="columnheader">{{ lang === 'en' ? 'Global rank' : 'Мировой рейтинг' }}</span><span v-if="isAdmin" role="columnheader" :aria-label="lang === 'en' ? 'Actions' : 'Действия'"></span></div>
            <div class="player-list" role="rowgroup">
              <article v-for="player in visible" :key="player.id" role="row" :class="['player-row', {'top-three': player.rank <= 3}]">
                <span class="rank" role="cell" :aria-label="(lang === 'en' ? 'Rank ' : 'Место ') + player.rank">{{ player.rank }}</span>
                <img v-if="countryMeta(player.country, lang).flagSrc" class="flag" role="cell" :src="countryMeta(player.country, lang).flagSrc" :alt="countryMeta(player.country, lang).name" :title="countryMeta(player.country, lang).name"><span v-else class="flag" role="cell" :title="countryMeta(player.country, lang).name">{{ countryMeta(player.country, lang).flag }}</span>
                <div class="player-cell" role="cell" :aria-label="(lang === 'en' ? 'Player: ' : 'Игрок: ') + player.name"><button class="player-name-button" @click.stop="emit('open-player', player.gdlId || player.id)">{{ player.name }}</button><small class="mobile-demon">{{ player.demon }}</small></div>
                <strong class="points" role="cell" :aria-label="(lang === 'en' ? 'Points: ' : 'Очки: ') + Number(player.points).toFixed(2)">{{ Number(player.points).toFixed(2) }}</strong>
                <span class="demon" role="cell" :aria-label="(lang === 'en' ? 'Hardest: ' : 'Хардест: ') + (player.demon || '—')">{{ player.demon || '—' }}<small v-if="player.demonPlacement"> #{{ player.demonPlacement }}</small></span>
                <span class="global-rank" role="cell" :aria-label="(lang === 'en' ? 'Global rank: ' : 'Мировой рейтинг: ') + (player.globalRank || '—')">#{{ player.globalRank || '—' }}</span>
                <div v-if="isAdmin" class="row-actions" role="cell" :aria-label="lang === 'en' ? 'Row actions' : 'Действия со строкой'"><button type="button" :aria-label="lang === 'en' ? `Edit ${player.name}` : `Изменить игрока ${player.name}`" :title="lang === 'en' ? 'Edit player' : 'Изменить игрока'" @click="$emit('edit', player)">✎</button><button type="button" :aria-label="lang === 'en' ? `Delete ${player.name}` : `Удалить игрока ${player.name}`" :title="lang === 'en' ? 'Delete player' : 'Удалить игрока'" @click="$emit('delete', player)">×</button></div>
              </article>
              <div v-if="!visible.length" role="row"><p role="cell" class="no-results">{{ lang === 'en' ? 'No players found' : 'Игроки не найдены' }}</p></div>
            </div>
            </div>
          </template>
        </section>

        <RecentChanges :changes="changes" :players="players" :lang="lang" :is-admin="isAdmin" :has-more="hasMoreChanges" :loading-more="loadingMoreChanges" @delete="emit('delete-change', $event)" @load-more="emit('load-more-changes')" />
      </div>

      <aside class="panel countries-sidebar">
        <div class="panel-title"><h2>{{ lang === 'en' ? 'Players by country' : 'Игроки по странам' }}</h2></div>
        <div class="country-list"><button v-for="([code, count]) in countryStats" :key="code" :aria-pressed="country === code" @click="country = code"><img v-if="countryMeta(code, lang).flagSrc" class="flag" :src="countryMeta(code, lang).flagSrc" :alt="countryMeta(code, lang).name"><span v-else>{{ countryMeta(code, lang).flag }}</span><span>{{ countryMeta(code, lang).name }}</span><strong>{{ count }}</strong></button></div>
      </aside>
    </div>

    <PlayerDetailsView v-if="selected" :player="selected" :players="sorted" :lang="lang" @close="emit('close-player')" />
  </div>
</template>
