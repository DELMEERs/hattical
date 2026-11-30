import type { Kind, Node } from '../../api/types/hattical'

export const kindLabels: Record<Kind, string> = {
  host: 'хост', process: 'процесс', binary: 'бинарник', connection: 'соединение',
  endpoint: 'адрес', project: 'проект', module: 'модуль', vulnerability: 'уязвимость',
}
export const kindIcons: Record<Kind, string> = {
  host: 'host', process: 'process', binary: 'code', connection: 'connection',
  endpoint: 'endpoint', project: 'folder', module: 'module', vulnerability: 'shield',
}

export function nodeSubtitle(node: Node): string {
  const m = node.metadata
  switch (node.type) {
    case 'host': return [m.os, m.version].filter(Boolean).join(' ')
    case 'process': return m.pid ? 'pid ' + m.pid : m.state ?? ''
    case 'binary':
    case 'project': return m.path ?? ''
    case 'connection': return m.remote || m.local || ''
    case 'endpoint': return m.protocol ?? ''
    case 'module': return m.version ?? ''
    case 'vulnerability': return 'применимость неизвестна'
  }
}
