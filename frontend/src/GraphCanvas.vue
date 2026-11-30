<script setup lang="ts">
import cytoscape, { type Core } from 'cytoscape'
import { onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import type { Edge, Node } from '../../api/types/hattical'
import { duration, motionPreference } from './useCountUp'
import Icon from './Icon.vue'
import { kindIcons, kindLabels, nodeSubtitle } from './labels'

const props = defineProps<{ nodes: Node[]; edges: Edge[]; selected: string }>()
const emit = defineEmits<{ select: [id: string]; zoom: [value: number] }>()
const surface = useTemplateRef('surface')
const cards = shallowRef<{ node: Node; x: number; y: number }[]>([])
const hovered = shallowRef('')
const initialNodes = new Map(props.nodes.map((node, index) => [node.id, Math.min(index, 10)]))
const entering = shallowRef(true)
let entranceTimer = 0
let edgeTimer = 0
const preference = motionPreference()
const transform = shallowRef('')
let graph: Core | undefined
let resizeObserver: ResizeObserver | undefined
let scheduled = 0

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

function syncCards() {
  if (!graph || scheduled) return
  scheduled = requestAnimationFrame(() => {
    scheduled = 0
    if (!graph) return
    const cy = graph
    const pan = cy.pan()
    const zoom = cy.zoom()
    transform.value = `translate(${pan.x}px, ${pan.y}px) scale(${zoom})`
    emit('zoom', Math.round(zoom * 100))
    cards.value = props.nodes.map(node => {
      const point = cy.getElementById(node.id).position()
      return { node, x: point.x, y: point.y }
    })
  })
}

function render() {
  const cy = graph
  if (!cy) return
  const nodeIDs = new Set(props.nodes.map(node => node.id))
  cy.batch(() => {
    cy.elements().remove()
    cy.add([
      ...props.nodes.map(node => ({ group: 'nodes' as const, data: { id: node.id } })),
      ...props.edges.filter(edge => nodeIDs.has(edge.source) && nodeIDs.has(edge.target))
        .map(edge => ({ group: 'edges' as const, data: { id: edge.id, source: edge.source, target: edge.target } })),
    ])
  })
  if (props.nodes.length === 10 && props.nodes.every(node => node.metadata.synthetic && demoPositions[node.id])) {
    cy.layout({ name: 'preset', positions: demoPositions, padding: 28 }).run()
  } else if (props.nodes.length) {
    cy.layout(props.nodes.length > 25
      ? { name: 'grid', avoidOverlap: true, avoidOverlapPadding: 32, padding: 32 }
      : { name: 'breadthfirst', directed: true, spacingFactor: 1.35, padding: 40 }).run()
  }
  highlight()
  syncCards()
}

function finishEntrance() {
  clearTimeout(edgeTimer)
  clearTimeout(entranceTimer)
  graph?.edges('.drawing').stop(true, false).removeStyle('line-style line-dash-pattern line-dash-offset').removeClass('drawing')
  entering.value = false
}

function drawEntrance() {
  const cy = graph
  if (!cy || preference.matches) {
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
  graph?.elements(':selected').unselect()
  graph?.edges('.linked').removeClass('linked')
  if (props.selected && graph) {
    const element = graph.getElementById(props.selected)
    element.select()
    if (element.isNode()) element.connectedEdges().addClass('linked')
  }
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
    style: [
      { selector: 'node', style: { width: 190, height: 90, shape: 'round-rectangle', 'background-opacity': 0, 'overlay-opacity': 0 } },
      { selector: 'edge', style: { 'curve-style': 'bezier', 'line-color': '#938274', 'target-arrow-color': '#938274', 'target-arrow-shape': 'triangle', width: 1.45, 'transition-property': 'line-color target-arrow-color', 'transition-duration': preference.matches ? 0 : duration('--dur-state') } },
      { selector: 'edge:selected, edge.linked', style: { 'line-color': '#ede5d8', 'target-arrow-color': '#ede5d8', width: 2 } },
    ],
  })
  graph.on('tap', 'node, edge', event => emit('select', event.target.id()))
  graph.on('tap', event => { if (event.target === graph) emit('select', '') })
  graph.on('mouseover', 'node', event => { hovered.value = event.target.id() })
  graph.on('mouseout', 'node', () => { hovered.value = '' })
  graph.on('viewport position', syncCards)
  resizeObserver = new ResizeObserver(() => {
    graph?.resize()
    fit()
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
  cancelAnimationFrame(scheduled)
  graph?.destroy()
})
</script>

<template>
  <div class="graph-surface" :class="{ entering }" :style="{ '--last-node': Math.max(0, Math.min(initialNodes.size - 1, 10)) }">
    <div ref="surface" aria-label="Граф снимка" class="graph-canvas"></div>
    <div class="node-overlay" aria-hidden="true" :style="{ transform }">
      <div v-for="card in cards" :key="card.node.id" class="node-card"
        :class="{ 'node-selected': card.node.id === selected, 'node-hover': card.node.id === hovered, 'node-enter': entering && initialNodes.has(card.node.id) }"
        :style="{ '--node': initialNodes.get(card.node.id), left: card.x + 'px', top: card.y + 'px' }">
        <div class="node-kind"><Icon :name="kindIcons[card.node.type]" />{{ kindLabels[card.node.type] }}</div>
        <div class="node-name" :class="{ mono: card.node.type === 'module' }">{{ card.node.name }}</div>
        <div class="node-subtitle mono">{{ nodeSubtitle(card.node) }}</div>
      </div>
    </div>
  </div>
</template>
