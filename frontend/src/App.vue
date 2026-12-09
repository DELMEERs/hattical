<script setup lang="ts">
import { computed, defineAsyncComponent, onBeforeUnmount, onMounted, ref, shallowRef, useTemplateRef } from 'vue'
import type { Diff, JobStatus, Kind, Snapshot, Walk } from '../../api/types/hattical'
import { desktop, type QueryMode, type ScanMode, type SnapshotRow } from './bridge'
import { duration, useCountUp } from './useCountUp'
import Icon from './Icon.vue'
import { kindLabels } from './labels'
import { selectVisibleNodes } from './graphLayout'
import AboutDialog from './AboutDialog.vue'
import mark from './art/mark.svg'
import type GraphCanvasComponent from './GraphCanvas.vue'

const GraphCanvas = defineAsyncComponent(() => import('./GraphCanvas.vue'))

const page = ref<'welcome' | 'scan' | 'graph' | 'snapshots' | 'compare'>('welcome')
const snapshot = shallowRef<Snapshot>()
const snapshots = shallowRef<SnapshotRow[]>([])
const offset = ref(0)
const pageSize = 25
const mode = ref<ScanMode>('system')
const project = ref('')
const resolveCached = ref(false)
const job = shallowRef<JobStatus>()
const busy = ref(false)
const scanning = ref(false)
const error = ref('')
const kind = ref<Kind | ''>('')
const search = ref('')
const selected = ref('')
const canvas = useTemplateRef<InstanceType<typeof GraphCanvasComponent>>('canvas')
const deleting = ref(false)
const about = ref(false)
const settings = useTemplateRef<HTMLDetailsElement>('settings')
const leavingRows = ref(0)
const deleteID = ref('')
const deleteLabel = computed(() => {
  const row = snapshots.value.find(item => item.id === deleteID.value)
  return row ? snapshotLabel(row) : deleteID.value
})
const compared = ref<SnapshotRow[]>([])
const zoom = ref(100)
const openedAt = ref(0)
const elapsed = ref(0)
const modes = [
  { id: 'system', label: 'система', icon: 'system' },
  { id: 'project', label: 'Go-проект', icon: 'code' },
  { id: 'hybrid', label: 'оба режима', icon: 'layers' },
] as const
const stages = computed(() => [
  ...(mode.value !== 'project' ? [{ id: 'linux-system', label: 'сбор системных данных' }] : []),
  ...(mode.value !== 'system' ? [{ id: 'go-project', label: 'анализ зависимостей Go-проекта' }] : []),
])
const progress = computed(() => job.value?.progress.total ? Math.round(100 * job.value.progress.completed / job.value.progress.total) : 0)
const shownProgress = useCountUp(progress, duration('--dur-progress'))
const stepLabel = computed(() => stages.value.find(step => step.id === job.value?.progress.stage)?.label ?? 'ожидание запуска')
const noticeCount = computed(() => job.value?.progress.diagnostics.length ?? 0)
const difference = shallowRef<Diff>()
const traversal = shallowRef<Walk>()
const traceTarget = ref('')
let disposed = false
let activeJob = ''

const displayedGraph = computed(() => traversal.value ?? snapshot.value?.graph)
const matching = computed(() => {
  const query = search.value.trim().toLowerCase()
  return (displayedGraph.value?.nodes ?? []).filter(node =>
    (!kind.value || node.type === kind.value) &&
    (!query || node.name.toLowerCase().includes(query) || node.id.toLowerCase().includes(query)),
  )
})
const nodeLimitPresets = [36, 150, 500] as const
const queryLimit = 500
const nodeLimitMode = ref<number | 'all'>(36)
const customLimitInput = ref('')
const showLimitControls = computed(() => !traversal.value && matching.value.length > nodeLimitPresets[0])
const activeLimit = computed(() => {
  if (traversal.value || nodeLimitMode.value === 'all') return matching.value.length
  return Math.max(1, nodeLimitMode.value)
})
const visibleNodes = computed(() =>
  selectVisibleNodes(matching.value, displayedGraph.value?.edges ?? [], activeLimit.value),
)

const isCustomLimit = computed(
  () =>
    nodeLimitMode.value !== 'all' &&
    !nodeLimitPresets.includes(nodeLimitMode.value as (typeof nodeLimitPresets)[number]),
)

function setNodeLimit(value: number | 'all') {
  nodeLimitMode.value = value
  customLimitInput.value = ''
}

function applyCustomLimit() {
  const raw = String(customLimitInput.value ?? '').trim()
  if (!raw) return
  const parsed = Number.parseInt(raw, 10)
  if (!Number.isFinite(parsed) || parsed < 1) {
    customLimitInput.value = isCustomLimit.value ? String(nodeLimitMode.value) : ''
    return
  }
  const max = Math.max(1, matching.value.length)
  if (parsed >= max) {
    nodeLimitMode.value = 'all'
    customLimitInput.value = ''
  } else {
    nodeLimitMode.value = parsed
    customLimitInput.value = String(parsed)
  }
}
const visibleEdges = computed(() => {
  const ids = new Set(visibleNodes.value.map(node => node.id))
  return (displayedGraph.value?.edges ?? []).filter(edge => ids.has(edge.source) && ids.has(edge.target))
})
const kinds = computed(() => [...new Set(snapshot.value?.graph.nodes.map(node => node.type))].sort())
const element = computed(() =>
  snapshot.value?.graph.nodes.find(node => node.id === selected.value) ??
  snapshot.value?.graph.edges.find(edge => edge.id === selected.value),
)
const evidence = computed(() => {
  const ids = new Set(element.value?.evidence)
  return snapshot.value?.graph.evidence.filter(record => ids.has(record.id)) ?? []
})

async function perform(action: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    await action()
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : String(cause)
  } finally {
    busy.value = false
  }
}

async function refresh(nextOffset = offset.value) {
  const result = await desktop().Snapshots(nextOffset, pageSize)
  if (!result.length && nextOffset > 0) {
    await refresh(nextOffset - pageSize)
    return
  }
  snapshots.value = result
  offset.value = nextOffset
}

function showSnapshot(value: Snapshot) {
  snapshot.value = value
  // Refresh the chooser on capture/import, including snapshots created in another window.
  void refresh(0).catch(() => {})
  selected.value = ''
  search.value = ''
  kind.value = ''
  traversal.value = undefined
  nodeLimitMode.value = 36
  customLimitInput.value = ''
  traceTarget.value = ''
  page.value = 'graph'
}

function pickProject() {
  void perform(async () => {
    const chosen = await desktop().SelectProject()
    if (chosen) project.value = chosen
  })
}

function start() {
  void perform(async () => {
    const api = desktop()
    job.value = undefined
    elapsed.value = 0
    openedAt.value = Date.now()
    const id = await api.StartScan(mode.value, mode.value === 'system' ? '' : project.value, resolveCached.value)
    activeJob = id
    scanning.value = true
    try {
      while (!disposed) {
        const status = await api.ScanStatus(id)
        job.value = status
        elapsed.value = Math.floor((Date.now() - openedAt.value) / 1000)
        if (status.state === 'complete' && status.snapshot_id) {
          showSnapshot(await api.Load(status.snapshot_id))
          return
        }
        if (status.state === 'failed') {
          if (status.error?.code !== 'cancelled') throw new Error(status.error?.message || 'Ошибка сканирования')
          return
        }
        await new Promise(resolve => setTimeout(resolve, 300))
      }
    } finally {
      activeJob = ''
      scanning.value = false
    }
  })
}

async function cancel() {
  if (!activeJob) return
  try {
    await desktop().CancelScan(activeJob)
  } catch (cause) {
    error.value = String(cause)
  }
}

function query(mode: QueryMode) {
  if (!snapshot.value || !element.value || !('name' in element.value)) return
  const snapshotID = snapshot.value.id
  const source = element.value.id
  void perform(async () => {
    traversal.value = await desktop().Query(snapshotID, mode, source, mode === 'trace' ? traceTarget.value.trim() : '', {
      depth: 5, limit: queryLimit, reverse: mode === 'impact',
    })
    search.value = ''
    kind.value = ''
  })
}

function remove() {
  const id = deleteID.value
  if (!id) return
  deleting.value = false
  void perform(async () => {
    await desktop().Delete(id)
    if (snapshot.value?.id === id) snapshot.value = undefined
    compared.value = compared.value.filter(row => row.id !== id)
    difference.value = undefined
    await refresh()
  })
}

function toggleCompare(row: SnapshotRow, checked: boolean) {
  if (!checked) compared.value = compared.value.filter(item => item.id !== row.id)
  else if (compared.value.length < 2) {
    compared.value = [...compared.value, row].sort((a, b) => Date.parse(a.started_at) - Date.parse(b.started_at))
  }
}

function compareSnapshots() {
  const [before, after] = compared.value
  if (!before || !after) return
  void perform(async () => {
    difference.value = await desktop().Compare(before.id, after.id)
    page.value = 'compare'
  })
}

function changeSnapshot(event: Event) {
  const id = (event.target as HTMLSelectElement).value
  if (id && id !== snapshot.value?.id) void perform(async () => showSnapshot(await desktop().Load(id)))
}

function readableDate(date: string) {
  return new Date(date).toLocaleString('ru-RU', { dateStyle: 'medium', timeStyle: 'short' })
}

function snapshotLabel(row: Pick<Snapshot, 'id' | 'started_at' | 'synthetic'>) {
  if (row.synthetic) return row.id
  const date = new Date(row.started_at)
  const localDate = new Intl.DateTimeFormat('sv-SE', {
    year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit',
  }).format(date).replace(' ', '_').replace(':', '-')
  return `local-${localDate}`
}

function openHistory() {
  void perform(async () => {
    await refresh(0)
    page.value = 'snapshots'
  })
}

onMounted(() => void perform(() => refresh(0)))
onBeforeUnmount(() => {
  disposed = true
  void cancel()
})
</script>

<template>
  <Transition name="screen" mode="out-in">
  <main :key="page" class="app-shell" :class="{ 'welcome-shell': page === 'welcome' }">
    <p v-if="error" class="app-error" role="alert">{{ error }} <button class="icon-button" aria-label="Закрыть сообщение" @click="error = ''"><Icon name="close" /></button></p>
    <section v-if="page === 'welcome'" class="welcome">
      <div class="welcome-center">
        <img :src="mark" class="brand-mark" alt="hattical" width="296" height="292">
        <div class="welcome-actions">
          <button class="button primary hero-button" :disabled="busy" @click="page = 'scan'">новое сканирование</button>
          <button class="button hero-button import" :disabled="busy" aria-label="Импорт JSON"
            @click="perform(async () => { const data = await desktop().ImportSnapshot(); if (data) showSnapshot(data) })"><Icon name="download" />json</button>
        </div>
      </div>
      <footer class="welcome-footer">
        <details ref="settings" class="welcome-settings" @keydown.esc.stop.prevent="settings?.removeAttribute('open'); settings?.querySelector('summary')?.focus()">
          <summary class="icon-button" aria-label="Настройки" title="Настройки"><Icon name="settings" /></summary>
          <div class="panel settings-menu">
            <button class="button quiet" :disabled="busy" @click="settings?.removeAttribute('open'); openHistory()">снимки JSON</button>
            <button class="button quiet" @click="settings?.removeAttribute('open'); settings?.querySelector('summary')?.focus(); about = true">о программе</button>
          </div>
        </details>
        <button class="button quiet demo-button" :disabled="busy" @click="perform(async () => showSnapshot(await desktop().OpenDemo()))">демо</button>
        <button class="icon-button repository" aria-label="Репозиторий GitHub" title="Репозиторий GitHub"
          @click="perform(() => desktop().OpenRepository())"><Icon name="github" /></button>
      </footer>
    </section>

    <template v-else>
      <header class="screen-heading">
        <button class="icon-button" aria-label="Назад" :disabled="busy" @click="page = page === 'compare' ? 'snapshots' : 'welcome'"><Icon name="back" /></button>
        <h1>{{ { scan: 'новое сканирование', graph: 'исследование графа', snapshots: 'снимки', compare: 'сравнение снимков' }[page] }}</h1>
        <label v-if="page === 'graph' && snapshot" class="snapshot-picker">
          <span>снимок</span>
          <select aria-label="Снимок" class="mono" :value="snapshot.id" :disabled="busy" @change="changeSnapshot">
            <option :value="snapshot.id">{{ snapshotLabel(snapshot) }}</option>
            <option v-for="row in snapshots.filter(row => row.id !== snapshot?.id)" :key="row.id" :value="row.id">{{ snapshotLabel(row) }}</option>
          </select>
        </label>
      </header>

      <section v-if="page === 'scan'" class="scan-grid">
        <form class="panel pad scan-panel" @submit.prevent="start">
          <h2><Icon name="settings" />настройка сканирования</h2>
          <fieldset :disabled="busy">
            <legend>режим сканирования</legend>
            <div class="mode-grid">
              <label v-for="item in modes" :key="item.id" class="mode-card" :class="{ active: mode === item.id }">
                <input v-model="mode" type="radio" name="scan-mode" :value="item.id"><Icon :name="item.icon" />
                {{ item.label }}
              </label>
            </div>
          </fieldset>
          <fieldset :disabled="busy">
            <legend>папка проекта</legend>
            <div class="project-row">
              <div class="path-box mono"><Icon name="folder" /><span :title="project">{{ project || 'папка не выбрана' }}</span>
                <Transition name="quick"><button v-if="project" class="icon-button plain" type="button" aria-label="Очистить путь" @click="project = ''"><Icon name="close" /></button></Transition>
              </div>
              <button class="button" type="button" :disabled="mode === 'system'" @click="pickProject">выбрать</button>
            </div>
          </fieldset>
          <fieldset class="scan-options" :disabled="busy">
            <legend>дополнительно</legend>
            <label class="option-row"><span class="check-control"><input v-model="resolveCached" :disabled="mode === 'system'" type="checkbox"><svg aria-hidden="true" viewBox="0 0 20 20"><path d="m4 10 4 4 8-9" pathLength="1"/></svg></span> определить зависимости из локального кэша</label>
            <p class="option-row muted">Снимок сохраняется после завершения сбора.</p>
          </fieldset>
          <div class="panel-actions"><button class="button primary wide" :disabled="busy || (mode !== 'system' && !project)">начать сканирование</button></div>
        </form>
        <section class="panel pad scan-panel" aria-labelledby="scan-status">
          <h2 id="scan-status"><Icon name="scan" />сканирование</h2>
          <div class="progress-heading"><strong>{{ shownProgress }}%</strong><span><Icon name="clock" />{{ Math.floor(elapsed / 60) }} мин {{ elapsed % 60 }} с</span></div>
          <span class="scan-progress" role="progressbar" aria-valuemin="0" aria-valuemax="100" :aria-valuenow="progress" aria-label="Ход сканирования"><i :style="{ transform: 'scaleX(' + progress / 100 + ')' }"></i></span>
          <h3>текущий этап</h3>
          <div class="status-card" aria-live="polite"><Icon name="settings" /><div><Transition name="swap" mode="out-in"><strong :key="job?.error?.code || stepLabel">{{ job?.error?.code === 'cancelled' ? 'сканирование отменено' : stepLabel }}</strong></Transition></div></div>
          <ol class="stage-list">
            <li v-for="(step, i) in stages" :key="step.id" :class="{ current: scanning && job?.progress.stage === step.id }">
              <span class="stage-icon"><Transition name="stage"><span :key="i < (job?.progress.completed ?? 0) ? 'done' : scanning && job?.progress.stage === step.id ? 'active' : 'waiting'" class="stage-dot" :class="{ spinning: scanning && job?.progress.stage === step.id && i >= (job?.progress.completed ?? 0) }">{{ i < (job?.progress.completed ?? 0) ? '✓' : '' }}</span></Transition></span>{{ step.label }}
              <span>{{ i < (job?.progress.completed ?? 0) ? 'завершено' : scanning && job?.progress.stage === step.id ? 'выполняется' : 'ожидается' }}</span>
            </li>
          </ol>
          <Transition name="rise"><div v-if="noticeCount" class="status-card notices"><Icon name="shield" /><div><strong>предупреждения</strong><Transition name="swap" mode="out-in"><small :key="noticeCount">{{ noticeCount ? `на текущем этапе: ${noticeCount}` : 'пока нет' }}</small></Transition></div></div></Transition>
          <div class="panel-actions"><button class="button quiet wide" :disabled="!scanning" @click="cancel"><Icon name="stop" />отменить сканирование</button></div>
        </section>
      </section>

      <section v-else-if="page === 'graph' && snapshot" class="graph-grid" :class="{ 'has-details': element }">
        <div class="panel graph-panel">
          <div class="graph-toolbar">
            <span>{{ visibleNodes.length }} узлов · {{ visibleEdges.length }} связей
              <template v-if="matching.length > visibleNodes.length"> · показано {{ visibleNodes.length }} из {{ matching.length }}</template>
            </span>
            <span v-if="snapshot.synthetic" class="badge good">демо</span>
            <span v-if="!snapshot.complete" class="badge warn" role="status">частичный сбор</span>
            <details class="graph-filters">
              <summary>фильтры</summary>
              <div class="filter-popover panel">
                <label>поиск <input v-model="search" placeholder="Имя или ID"></label>
                <label>тип узла <select v-model="kind"><option value="">Все типы</option><option v-for="type in kinds" :key="type" :value="type">{{ kindLabels[type] }}</option></select></label>
              </div>
            </details>
            <Transition name="quick"><select v-if="!element" class="node-picker" aria-label="Сведения об узле" v-model="selected">
              <option value="">сведения об узле</option>
              <option v-for="node in visibleNodes" :key="node.id" :value="node.id">{{ node.name }} · {{ kindLabels[node.type] }}</option>
            </select></Transition>
          </div>
          <div class="graph-stage">
            <p v-if="!matching.length" class="graph-message" role="status">Узлы не найдены.</p>
            <Transition name="graph-fade"><GraphCanvas :key="snapshot.id" ref="canvas" :nodes="visibleNodes" :edges="visibleEdges" :selected="selected" @select="selected = $event" @zoom="zoom = $event" /></Transition>
          </div>
          <div class="graph-footer">
            <span v-if="traversal?.truncated" class="muted">выдача ограничена глубиной или размером</span>
            <button v-if="traversal" class="button quiet" @click="traversal = undefined">весь снимок</button>
            <div v-else-if="showLimitControls" class="limit-controls" role="group" aria-label="Количество узлов">
              <span class="limit-label">узлы</span>
              <button
                v-for="preset in nodeLimitPresets"
                :key="preset"
                type="button"
                :class="{ active: nodeLimitMode === preset }"
                :disabled="matching.length <= preset && preset !== nodeLimitPresets[0]"
                @click="setNodeLimit(preset)"
              >{{ preset }}</button>
              <button
                type="button"
                :class="{ active: nodeLimitMode === 'all' }"
                @click="setNodeLimit('all')"
              >все ({{ matching.length }})</button>
              <form class="limit-custom" :class="{ active: isCustomLimit }" @submit.prevent="applyCustomLimit">
                <input
                  v-model="customLimitInput"
                  type="text"
                  inputmode="numeric"
                  pattern="[0-9]*"
                  aria-label="Своё количество узлов"
                  placeholder="своё"
                  @keydown.enter.prevent="applyCustomLimit"
                  @change="applyCustomLimit"
                  @blur="applyCustomLimit"
                >
              </form>
            </div>
            <div class="zoom-controls">
              <button aria-label="Уменьшить масштаб" @click="canvas?.changeZoom(0.8)">−</button>
              <button title="Вместить граф" aria-label="Вместить граф" @click="canvas?.fit()">{{ zoom }}%</button>
              <button aria-label="Увеличить масштаб" @click="canvas?.changeZoom(1.25)">+</button>
            </div>
          </div>
        </div>
        <Transition name="inspector"><aside v-if="element" class="panel pad node-details" aria-label="Сведения об элементе">
          <button class="icon-button collapse" aria-label="Закрыть детали" @click="selected = ''"><Icon name="collapse" /></button>
          <Transition name="swap" mode="out-in"><div :key="element.id" class="detail-content">
          <p class="muted">{{ 'name' in element ? kindLabels[element.type] : 'связь' }}</p>
          <h2>{{ 'name' in element ? element.name : element.type }}</h2>
          <p class="mono element-id" :title="element.id">{{ element.id }}</p>
          <section class="detail-section">
            <h3>сведения</h3>
            <p v-if="'source' in element" class="mono">{{ element.source }} → {{ element.target }}</p>
            <dl v-if="Object.keys(element.metadata).length">
              <div v-for="(value, key) in element.metadata" :key="key"><dt>{{ key }}</dt><dd class="mono">{{ value }}</dd></div>
            </dl>
            <p v-else-if="'name' in element" class="muted">Дополнительных сведений нет.</p>
          </section>
          <section class="detail-section">
            <h3><Icon name="shield" />доказательства</h3>
            <details v-for="item in evidence" :key="item.id">
              <summary>{{ item.method }} · {{ item.category }}</summary>
              <p class="mono">{{ item.source }} · {{ readableDate(item.observed_at) }}</p>
              <p v-if="item.detail">{{ item.detail }}</p>
            </details>
          </section>
          <section v-if="'name' in element" class="detail-section">
            <h3>исследование</h3>
            <div class="detail-buttons">
              <button class="button quiet" :disabled="busy" @click="query('expand')">соседи</button>
              <button class="button quiet" :disabled="busy" @click="query('impact')">обратные связи</button>
            </div>
            <form class="trace-form" @submit.prevent="query('trace')">
              <input v-model="traceTarget" aria-label="Целевой узел" placeholder="ID целевого узла">
              <button class="button" :disabled="busy || !traceTarget.trim()">найти путь</button>
            </form>
          </section>
          </div></Transition>
        </aside></Transition>
      </section>

      <section v-else-if="page === 'snapshots'" class="panel history-panel">
        <div class="history-toolbar">
          <span>выбрано <span class="count-slot"><Transition name="count"><span :key="compared.length">{{ compared.length }}</span></Transition></span> из {{ snapshots.length }}</span>
          <button class="button primary" :disabled="busy || compared.length !== 2" @click="compareSnapshots"><Icon name="compare" />сравнить снимки</button>
        </div>
        <p v-if="!snapshots.length && !leavingRows" class="empty muted">Сохранённых снимков пока нет.</p>
        <table v-show="snapshots.length || leavingRows" class="history-table">
          <thead><tr><th scope="col">имя снимка</th><th scope="col">дата создания</th><th scope="col">статус</th><th scope="col">действия</th></tr></thead>
          <TransitionGroup tag="tbody" name="history" appear @before-leave="leavingRows++" @after-leave="leavingRows--">
            <tr v-for="(row, index) in snapshots" :style="{ '--row': Math.min(index, 5) }" :key="row.id" :class="{ 'after-cascade': index >= 6, checked: compared.some(item => item.id === row.id) }">
              <td><label class="snapshot-name" :title="row.id">
                <span class="check-control"><input type="checkbox" :aria-label="'Выбрать ' + snapshotLabel(row)" :checked="compared.some(item => item.id === row.id)"
                  :disabled="compared.length === 2 && !compared.some(item => item.id === row.id)"
                  @change="toggleCompare(row, ($event.target as HTMLInputElement).checked)"><svg aria-hidden="true" viewBox="0 0 20 20"><path d="m4 10 4 4 8-9" pathLength="1"/></svg></span>
                <Icon name="folder" /><span class="mono">{{ snapshotLabel(row) }}</span>
              </label></td>
              <td>{{ readableDate(row.started_at) }}</td>
              <td><span class="badge" :class="row.complete ? 'good' : 'warn'">{{ row.synthetic ? 'демо' : row.complete ? 'готов' : 'с предупреждениями' }}</span></td>
              <td><div class="row-actions">
                <button class="button quiet" :disabled="busy" @click="perform(async () => showSnapshot(await desktop().Load(row.id)))"><Icon name="open" />открыть</button>
                <button class="icon-button" aria-label="Экспорт" title="Экспорт" :disabled="busy" @click="perform(async () => { await desktop().ExportSnapshot(row.id) })"><Icon name="export" /></button>
                <button class="icon-button" aria-label="Удалить" title="Удалить" :disabled="busy" @click="deleteID = row.id; deleting = true"><Icon name="row-delete" /></button>
              </div></td>
            </tr>
          </TransitionGroup>
        </table>
        <div v-if="offset || snapshots.length === pageSize" class="pagination">
          <button class="button quiet" :disabled="busy || !offset" @click="perform(() => refresh(offset - pageSize))">предыдущие</button>
          <button class="button quiet" :disabled="busy || snapshots.length < pageSize" @click="perform(() => refresh(offset + pageSize))">следующие</button>
        </div>
      </section>

      <section v-else-if="page === 'compare' && difference" class="compare-screen">
        <div class="compare-head">
          <article v-for="(row, index) in compared" :key="row.id" class="panel pad">
            <div class="muted">{{ index === 0 ? 'предыдущий снимок' : 'новый снимок' }}</div>
            <p class="mono">{{ snapshotLabel(row) }}</p><div class="muted">{{ readableDate(row.started_at) }}</div>
          </article>
        </div>
        <article class="panel pad comparison">
          <h2>изменения в графе</h2>
          <table>
            <thead><tr><th scope="col">показатель</th><th scope="col">добавлено</th><th scope="col">не наблюдалось</th><th scope="col">изменилось</th></tr></thead>
            <tbody>
              <tr v-for="item in [{ title: 'узлы', changes: difference.nodes }, { title: 'связи', changes: difference.edges }, { title: 'доказательства', changes: difference.evidence }]" :key="item.title">
                <td>{{ item.title }}</td><td class="mono">{{ item.changes.added.length }}</td><td class="mono">{{ item.changes.removed.length }}</td><td><span class="badge mono">{{ item.changes.changed.length }}</span></td>
              </tr>
            </tbody>
          </table>
          <p class="muted">«Не наблюдалось» означает, что объект отсутствует во втором снимке.</p>
        </article>
      </section>
    </template>

  </main>
  </Transition>

  <AboutDialog v-if="about" @close="about = false" />

  <Teleport to="body">
    <Transition name="confirm" @enter="el => (el as HTMLDialogElement).showModal()" @after-leave="el => (el as HTMLDialogElement).close()">
    <dialog v-if="deleting" aria-labelledby="delete-title" @cancel.prevent="deleting = false">
      <div class="delete-heading"><div class="delete-mark"><Icon name="delete" /></div>
        <form @submit.prevent="deleting = false"><button class="icon-button" aria-label="Закрыть"><Icon name="close" /></button></form>
      </div>
      <h2 id="delete-title">удалить снимок?</h2>
      <p class="mono">{{ deleteLabel }}</p>
      <p class="muted">Снимок будет удалён без возможности восстановления.</p>
      <form @submit.prevent="deleting = false" class="dialog-actions"><button class="button quiet" autofocus>отмена</button><button class="button danger" type="button" @click="remove">удалить</button></form>
    </dialog>
    </Transition>
  </Teleport>
</template>
