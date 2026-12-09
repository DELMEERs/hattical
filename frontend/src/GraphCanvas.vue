<script setup lang="ts">
import cytoscape, { type Core } from 'cytoscape'
import { onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import type { Edge, Node } from '../../api/types/hattical'
import { duration, motionPreference } from './useCountUp'
import Icon from './Icon.vue'
import { kindIcons, kindLabels, nodeSubtitle } from './labels'
import { computeHierarchicalLayout } from './graphLayout'

const props = defineProps<{ nodes: Node[]; edges: Edge[]; selected: string }>()
const emit = defineEmits<{ select: [id: string]; zoom: [value: number] }>()
const surface = useTemplateRef('surface')
const overlay = useTemplateRef('overlay')
const cards = shallowRef<{ node: Node; x: number; y: number }[]>([])
const hovered = shallowRef('')
const focusIds = shallowRef<Set<string> | null>(null)
const initialNodes = new Map(props.nodes.map((node, index) => [node.id, Math.min(index, 10)]))
const entering = shallowRef(true)
let entranceTimer = 0
let edgeTimer = 0
const preference = motionPreference()
let graph: Core | undefined
let resizeObserver: ResizeObserver | undefined
let viewportFrame = 0
let positionFrame = 0
let lastZoom = -1

// Keep the built-in demo legible at the reference window size.
const demoPositions: Record<string, { x: number; y: number }> = {
  'demo:host': { x: 0, y: 0 },
  'demo:init': { x: 0, y: 162 },
  'demo:process': { x: 220, y: 162 },
  'demo:binary': { x: 440, y: 162 },
  'demo:project': { x: 660, y: 0 },
  'demo:module': { x: 660, y: 162 },
  'demo:connection': { x: 220, y: 324 },
  'demo:endpoint': { x: 0, y: 324 },
  'demo:dependency': { x: 660, y: 324 },
  'demo:vulnerability': { x: 440, y: 324 },
}

// Fast path for pan/zoom: mutates the GPU-composited transform directly on the
// overlay element without triggering a Vue reactivity pass over all node cards.
function applyViewport() {
  if (!graph) return
  const pan = graph.pan()
  const zoom = graph.zoom()
  if (overlay.value) {
    overlay.value.style.transform = `translate3d(${pan.x}px, ${pan.y}px, 0) scale(${zoom})`
  }
  const percent = Math.round(zoom * 100)
  if (percent !== lastZoom) {
    lastZoom = percent
    emit('zoom', percent)
  }
}

function scheduleViewport() {
  if (viewportFrame) return
  viewportFrame = requestAnimationFrame(() => {
    viewportFrame = 0
    applyViewport()
  })
}

function syncCardPositions() {
  if (!graph) return
  const cy = graph
  cards.value = props.nodes.map(node => {
    const point = cy.getElementById(node.id).position()
    return { node, x: point.x, y: point.y }
  })
  applyViewport()
}

function schedulePositions() {
  if (positionFrame) return
  positionFrame = requestAnimationFrame(() => {
    positionFrame = 0
    syncCardPositions()
  })
}

function render() {
  const cy = graph
  if (!cy) return
  const nodeIDs = new Set(props.nodes.map(node => node.id))
  const validEdges = props.edges.filter(edge => nodeIDs.has(edge.source) && nodeIDs.has(edge.target))
  const dense = validEdges.length > 40
  cy.batch(() => {
    cy.elements().remove()
    cy.add([
      ...props.nodes.map(node => ({ group: 'nodes' as const, data: { id: node.id } })),
      ...validEdges.map(edge => ({
        group: 'edges' as const,
        data: { id: edge.id, source: edge.source, target: edge.target },
        classes: dense ? 'dense' : '',
      })),
    ])
  })
  if (props.nodes.length === 10 && props.nodes.every(node => node.metadata.synthetic && demoPositions[node.id])) {
    cy.layout({ name: 'preset', positions: demoPositions, padding: 28 }).run()
  } else if (props.nodes.length) {
    const width = cy.width() || 1000
    const height = cy.height() || 620
    const positions = computeHierarchicalLayout(props.nodes, validEdges, width / height)
    cy.layout({ name: 'preset', positions, padding: 36, fit: true }).run()
    // For large graphs, avoid starting at an unreadable 15% zoom: focus the
    // top/root region at a readable scale; clicking the % button still fits all.
    if (props.nodes.length > 80 && cy.zoom() < 0.45) {
      const targetZoom = 0.55
      const bb = cy.elements().boundingBox()
      const cx = (bb.x1 + bb.x2) / 2
      cy.viewport({
        zoom: targetZoom,
        pan: { x: width / 2 - cx * targetZoom, y: 64 - bb.y1 * targetZoom },
      })
    }
  }
  highlight()
  syncCardPositions()
}

function finishEntrance() {
  clearTimeout(edgeTimer)
  clearTimeout(entranceTimer)
  graph?.edges('.drawing').stop(true, false).removeStyle('line-style line-dash-pattern line-dash-offset').removeClass('drawing')
  entering.value = false
}

function drawEntrance() {
  const cy = graph
  if (!cy || preference.matches || cy.edges().length > 60) {
    finishEntrance()
    return
  }
  cy.edges().forEach(edge => {
    const points = [edge.sourceEndpoint(), ...(edge.controlPoints() ?? []), edge.targetEndpoint()]
    let length = 1
    for (let i = 1; i < points.length; i++) {
      length += Math.hypot(points[i].x - points[i - 1].x, points[i].y - points[i - 1].y)
    }
    if (Number.isFinite(length)) {
      edge.addClass('drawing').style({ 'line-style': 'dashed', 'line-dash-pattern': [length, length], 'line-dash-offset': length })
    }
  })
  const delay = Math.min(Math.max(initialNodes.size - 1, 0), 10) * duration('--step-node') + duration('--dur-base')
  edgeTimer = window.setTimeout(() => {
    const milliseconds = duration('--dur-edge')
    cy.edges('.drawing').animate({ style: { 'line-dash-offset': 0 } }, { duration: milliseconds, queue: false })
    entranceTimer = window.setTimeout(finishEntrance, milliseconds)
  }, delay)
}

function highlight() {
  if (!graph) return
  graph.elements(':selected').unselect()
  graph.edges('.linked').removeClass('linked')
  graph.edges('.dimmed').removeClass('dimmed')
  if (props.selected) {
    const element = graph.getElementById(props.selected)
    if (element.nonempty()) {
      element.select()
      const linked = new Set<string>()
      if (element.isNode()) {
        linked.add(element.id())
        const edges = element.connectedEdges()
        edges.addClass('linked')
        edges.connectedNodes().forEach(n => { linked.add(n.id()) })
        graph.edges().not(edges).addClass('dimmed')
      } else {
        const edge = element as cytoscape.EdgeSingular
        edge.addClass('linked')
        linked.add(edge.source().id())
        linked.add(edge.target().id())
        graph.edges().not(edge).addClass('dimmed')
      }
      focusIds.value = linked
      return
    }
  }
  focusIds.value = null
}

function fit() { if (graph?.nodes().length) graph.fit(undefined, 40) }

function changeZoom(factor: number) {
  if (!graph) return
  graph.stop(true, false)
  const zoom = {
    level: Math.min(graph.maxZoom(), Math.max(graph.minZoom(), graph.zoom() * factor)),
    renderedPosition: { x: graph.width() / 2, y: graph.height() / 2 },
  }
  if (preference.matches) graph.zoom(zoom)
  else graph.animate({ zoom }, { duration: duration('--dur-base'), easing: 'ease-out' })
}

defineExpose({ fit, changeZoom })

onMounted(() => {
  if (!surface.value) return
  graph = cytoscape({
    container: surface.value,
    minZoom: 0.03,
    maxZoom: 4,
    boxSelectionEnabled: false,
    textureOnViewport: true,
    motionBlur: false,
    pixelRatio: Math.min(window.devicePixelRatio || 1, 2),
    style: [
      { selector: 'node', style: { width: 190, height: 90, shape: 'round-rectangle', 'background-opacity': 0, 'overlay-opacity': 0 } },
      { selector: 'edge', style: { 'curve-style': 'bezier', 'line-color': '#938274', 'target-arrow-color': '#938274', 'target-arrow-shape': 'triangle', width: 1.45, opacity: 0.85 } },
      { selector: 'edge.dense', style: { 'curve-style': 'straight', width: 1.1, opacity: 0.22 } },
      { selector: 'edge.dimmed', style: { opacity: 0.08 } },
      { selector: 'edge:selected, edge.linked', style: { 'line-color': '#ede5d8', 'target-arrow-color': '#ede5d8', width: 2.2, opacity: 1, 'z-index': 10 } },
    ],
  })
  graph.on('tap', 'node, edge', event => emit('select', event.target.id()))
  graph.on('tap', event => { if (event.target === graph) emit('select', '') })
  graph.on('mouseover', 'node', event => { hovered.value = event.target.id() })
  graph.on('mouseout', 'node', () => { hovered.value = '' })
  graph.on('viewport', scheduleViewport)
  graph.on('drag', 'node', schedulePositions)
  graph.on('free', 'node', syncCardPositions)
  resizeObserver = new ResizeObserver(() => {
    graph?.resize()
    scheduleViewport()
  })
  resizeObserver.observe(surface.value)
  render()
  drawEntrance()
  preference.addEventListener('change', finishEntrance)
})
watch(() => [props.nodes, props.edges], () => {
  finishEntrance()
  render()
})
watch(() => props.selected, highlight)
onBeforeUnmount(() => {
  preference.removeEventListener('change', finishEntrance)
  finishEntrance()
  resizeObserver?.disconnect()
  cancelAnimationFrame(viewportFrame)
  cancelAnimationFrame(positionFrame)
  graph?.destroy()
})
</script>

<template>
  <div class="graph-surface" :class="{ entering }" :style="{ '--last-node': Math.max(0, Math.min(initialNodes.size - 1, 10)) }">
    <div ref="surface" aria-label="Граф снимка" class="graph-canvas"></div>
    <div ref="overlay" class="node-overlay" aria-hidden="true">
      <div v-for="card in cards" :key="card.node.id" class="node-card"
        :class="{
          'node-selected': card.node.id === selected,
          'node-hover': card.node.id === hovered,
          'node-dimmed': focusIds && !focusIds.has(card.node.id),
          'node-enter': entering && initialNodes.has(card.node.id),
        }"
        :style="{ '--node': initialNodes.get(card.node.id), left: card.x + 'px', top: card.y + 'px' }">
        <div class="node-kind"><Icon :name="kindIcons[card.node.type]" />{{ kindLabels[card.node.type] }}</div>
        <div class="node-name" :class="{ mono: card.node.type === 'module' }">{{ card.node.name }}</div>
        <div class="node-subtitle mono">{{ nodeSubtitle(card.node) }}</div>
      </div>
    </div>
  </div>
</template>
