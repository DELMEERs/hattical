import type { Edge, Kind, Node } from '../../api/types/hattical'

const kindOrder: Record<Kind, number> = {
  host: 0,
  project: 1,
  process: 2,
  binary: 3,
  connection: 4,
  module: 5,
  endpoint: 6,
  vulnerability: 7,
}

const chainPriority: Record<Kind, number> = {
  vulnerability: 0,
  module: 1,
  endpoint: 2,
  binary: 3,
  connection: 4,
  process: 5,
  project: 6,
  host: 7,
}

/**
 * Selects up to `limit` nodes while preserving connected subgraphs and
 * end-to-end chains (e.g. host -> process -> binary -> module -> vulnerability,
 * process -> connection -> endpoint) instead of slicing alphabetically by ID.
 */
export function selectVisibleNodes(nodes: Node[], edges: Edge[], limit: number): Node[] {
  if (nodes.length <= limit) return nodes

  const byId = new Map<string, Node>()
  const out = new Map<string, string[]>()
  const incoming = new Map<string, string[]>()

  for (const node of nodes) {
    byId.set(node.id, node)
    out.set(node.id, [])
    incoming.set(node.id, [])
  }

  for (const edge of edges) {
    if (!byId.has(edge.source) || !byId.has(edge.target)) continue
    out.get(edge.source)!.push(edge.target)
    incoming.get(edge.target)!.push(edge.source)
  }

  // Prefer nodes with richer downstream diversity (binary/connection/module/vuln)
  // over bare process-tree hubs like kthreadd that only spawn kernel threads.
  const outCount = (id: string) => out.get(id)?.length ?? 0
  const degree = (id: string) => (out.get(id)?.length ?? 0) + (incoming.get(id)?.length ?? 0)
  const richness = new Map<string, number>()
  for (const node of nodes) {
    const types = new Set<Kind>()
    let nonSelfKind = 0
    for (const target of out.get(node.id)!) {
      const targetKind = byId.get(target)!.type
      types.add(targetKind)
      if (targetKind !== node.type) nonSelfKind++
    }
    // Distinct non-self downstream types matter most, then having at least one
    // cross-type edge, then capped out-degree.
    richness.set(node.id, types.size * 100 + (nonSelfKind > 0 ? 50 : 0) + Math.min(nonSelfKind, 10))
  }

  const compareNeighbor = (a: string, b: string) => {
    const na = byId.get(a)!
    const nb = byId.get(b)!
    const ra = richness.get(a) ?? 0
    const rb = richness.get(b) ?? 0
    if (ra !== rb) return rb - ra
    if (chainPriority[na.type] !== chainPriority[nb.type]) {
      return chainPriority[na.type] - chainPriority[nb.type]
    }
    const oa = outCount(a)
    const ob = outCount(b)
    if (oa !== ob) return ob - oa
    return na.name.localeCompare(nb.name)
  }

  for (const targets of out.values()) {
    if (targets.length > 1) targets.sort(compareNeighbor)
  }

  // Order candidate seeds: structural roots (host/project) first, then other
  // connected roots (in-degree 0), then remaining connected nodes, then isolated.
  const seeds = [...nodes].sort((a, b) => {
    const da = degree(a.id)
    const db = degree(b.id)
    if ((da > 0) !== (db > 0)) return da > 0 ? -1 : 1
    const aRootKind = a.type === 'host' || a.type === 'project'
    const bRootKind = b.type === 'host' || b.type === 'project'
    if (aRootKind !== bRootKind) return aRootKind ? -1 : 1
    const ia = incoming.get(a.id)!.length === 0
    const ib = incoming.get(b.id)!.length === 0
    if (ia !== ib) return ia ? -1 : 1
    if (kindOrder[a.type] !== kindOrder[b.type]) return kindOrder[a.type] - kindOrder[b.type]
    const ra = richness.get(a.id) ?? 0
    const rb = richness.get(b.id) ?? 0
    if (ra !== rb) return rb - ra
    return a.name.localeCompare(b.name)
  })

  // Cap how many children of the same type a single parent enqueues in the
  // primary pass so one chatty process (e.g. 100 sockets) cannot monopolize
  // the entire overview; overflow goes to a lower-priority spillover queue.
  const compact = limit <= 100
  const maxPerType = (parentKind: Kind, childKind: Kind): number => {
    if (parentKind === 'host') return compact ? Math.max(8, Math.floor(limit / 4)) : 60
    if (parentKind === 'project') return compact ? 6 : 60
    if (childKind === 'vulnerability') return compact ? 4 : 50
    if (childKind === 'binary' || childKind === 'endpoint') return compact ? 2 : 12
    if (childKind === 'connection' || childKind === 'module') return compact ? 2 : 16
    if (childKind === 'process') return compact ? 2 : 12
    return compact ? 2 : 16
  }

  const visited = new Set<string>()
  const result: Node[] = []
  const priorityQueue: string[] = []
  const normalQueue: string[] = []
  const spilloverQueue: string[] = []
  let pHead = 0
  let nHead = 0
  let sHead = 0

  const enqueue = (id: string, tier: 'priority' | 'normal' | 'spillover') => {
    if (visited.has(id)) return
    if (tier === 'priority') priorityQueue.push(id)
    else if (tier === 'normal') normalQueue.push(id)
    else spilloverQueue.push(id)
  }

  const nextFromQueues = (): string | undefined => {
    if (pHead < priorityQueue.length) return priorityQueue[pHead++]
    if (nHead < normalQueue.length) return normalQueue[nHead++]
    if (sHead < spilloverQueue.length) return spilloverQueue[sHead++]
    return undefined
  }

  for (const seed of seeds) {
    if (result.length >= limit) break
    if (visited.has(seed.id)) continue
    enqueue(seed.id, 'normal')

    while (result.length < limit) {
      const currentId = nextFromQueues()
      if (!currentId) break
      if (visited.has(currentId)) continue
      const current = byId.get(currentId)
      if (!current) continue
      visited.add(currentId)
      result.push(current)

      const takenByType = new Map<Kind, number>()
      const seenNames = compact && current.type === 'host' ? new Set<string>() : null
      for (const nextId of out.get(currentId)!) {
        if (visited.has(nextId)) continue
        const next = byId.get(nextId)!
        if (seenNames && next.type === 'process') {
          const key = next.name.toLowerCase()
          if (seenNames.has(key)) {
            enqueue(nextId, 'spillover')
            continue
          }
          seenNames.add(key)
        }
        const used = takenByType.get(next.type) ?? 0
        const cap = maxPerType(current.type, next.type)
        if (used < cap) {
          takenByType.set(next.type, used + 1)
          const isChainStep = current.type !== 'host' && next.type !== current.type
          enqueue(nextId, isChainStep ? 'priority' : 'normal')
        } else {
          enqueue(nextId, 'spillover')
        }
      }

      for (const prevId of incoming.get(currentId)!) {
        if (visited.has(prevId)) continue
        enqueue(prevId, 'spillover')
      }
    }
  }

  return result
}

export interface Point {
  x: number
  y: number
}

const COL_STEP = 224
const SUBROW_STEP = 132
const LAYER_GAP = 180

/**
 * Computes a deterministic top-to-bottom layered layout.
 * Wide layers wrap into compact centered rows so both small (10-node) and
 * large (500-node) graphs remain structured and legible.
 */
export function computeHierarchicalLayout(
  nodes: Node[],
  edges: Edge[],
  aspectRatio = 1.6,
): Record<string, Point> {
  const positions: Record<string, Point> = {}
  if (!nodes.length) return positions

  const byId = new Map<string, Node>()
  const out = new Map<string, string[]>()
  const incoming = new Map<string, string[]>()

  for (const node of nodes) {
    byId.set(node.id, node)
    out.set(node.id, [])
    incoming.set(node.id, [])
  }

  let edgeCount = 0
  for (const edge of edges) {
    if (!byId.has(edge.source) || !byId.has(edge.target) || edge.source === edge.target) continue
    out.get(edge.source)!.push(edge.target)
    incoming.get(edge.target)!.push(edge.source)
    edgeCount++
  }

  const clampedAspect = Math.max(0.8, Math.min(2.6, aspectRatio || 1.6))
  // Account for card aspect ratio (COL_STEP / SUBROW_STEP ≈ 1.7) so wide
  // screens use horizontal space instead of collapsing into a tall column.
  const maxCols = Math.max(
    6,
    Math.min(22, Math.ceil(Math.sqrt((nodes.length * clampedAspect) / 1.35))),
  )

  // If there are no edges at all, lay out a clean centered grid.
  if (edgeCount === 0) {
    const sorted = [...nodes].sort((a, b) =>
      kindOrder[a.type] - kindOrder[b.type] || a.name.localeCompare(b.name),
    )
    placeRows(sorted, maxCols, 0, positions)
    return positions
  }

  const connected: Node[] = []
  const isolated: Node[] = []
  for (const node of nodes) {
    if (out.get(node.id)!.length > 0 || incoming.get(node.id)!.length > 0) connected.push(node)
    else isolated.push(node)
  }

  // Assign each connected node a layer via BFS from structural roots.
  const depth = new Map<string, number>()
  const roots = connected
    .filter(node => incoming.get(node.id)!.length === 0)
    .sort((a, b) => kindOrder[a.type] - kindOrder[b.type] || a.name.localeCompare(b.name))

  const queue: string[] = []
  let head = 0

  for (const root of roots) {
    depth.set(root.id, 0)
    queue.push(root.id)
  }

  const runBfs = () => {
    while (head < queue.length) {
      const id = queue[head++]
      const d = depth.get(id)!
      for (const next of out.get(id)!) {
        if (!depth.has(next)) {
          depth.set(next, d + 1)
          queue.push(next)
        }
      }
    }
  }

  runBfs()

  // Handle any cycles with no in-degree-0 root.
  if (depth.size < connected.length) {
    const remaining = connected
      .filter(node => !depth.has(node.id))
      .sort((a, b) =>
        kindOrder[a.type] - kindOrder[b.type] ||
        out.get(b.id)!.length - out.get(a.id)!.length ||
        a.name.localeCompare(b.name),
      )
    for (const node of remaining) {
      if (depth.has(node.id)) continue
      depth.set(node.id, 0)
      queue.push(node.id)
      runBfs()
    }
  }

  const layers = new Map<number, Node[]>()
  let maxDepth = 0
  for (const node of connected) {
    const d = depth.get(node.id) ?? 0
    if (d > maxDepth) maxDepth = d
    if (!layers.has(d)) layers.set(d, [])
    layers.get(d)!.push(node)
  }

  // Order each layer by parent barycenter to reduce edge crossings, then place.
  const xOrder = new Map<string, number>()
  let cursorY = 0

  for (let d = 0; d <= maxDepth; d++) {
    const layer = layers.get(d)
    if (!layer?.length) continue

    layer.sort((a, b) => {
      if (d > 0) {
        const ba = parentBarycenter(a.id, incoming, xOrder)
        const bb = parentBarycenter(b.id, incoming, xOrder)
        if (ba !== bb) return ba - bb
      }
      if (kindOrder[a.type] !== kindOrder[b.type]) return kindOrder[a.type] - kindOrder[b.type]
      return a.name.localeCompare(b.name)
    })

    cursorY = placeRows(layer, maxCols, cursorY, positions)
    for (let i = 0; i < layer.length; i++) {
      xOrder.set(layer[i].id, positions[layer[i].id].x)
    }
    cursorY += LAYER_GAP - SUBROW_STEP
  }

  if (isolated.length) {
    isolated.sort((a, b) => kindOrder[a.type] - kindOrder[b.type] || a.name.localeCompare(b.name))
    placeRows(isolated, maxCols, cursorY + 40, positions)
  }

  return positions
}

function parentBarycenter(id: string, incoming: Map<string, string[]>, xOrder: Map<string, number>): number {
  let sum = 0
  let count = 0
  for (const parent of incoming.get(id) ?? []) {
    const x = xOrder.get(parent)
    if (x !== undefined) {
      sum += x
      count++
    }
  }
  return count > 0 ? sum / count : Number.POSITIVE_INFINITY
}

function placeRows(nodes: Node[], maxCols: number, startY: number, positions: Record<string, Point>): number {
  let y = startY
  for (let i = 0; i < nodes.length; i += maxCols) {
    const slice = nodes.slice(i, i + maxCols)
    const width = (slice.length - 1) * COL_STEP
    const startX = -width / 2
    for (let j = 0; j < slice.length; j++) {
      positions[slice[j].id] = { x: startX + j * COL_STEP, y }
    }
    y += SUBROW_STEP
  }
  return y
}
