import type { Diff, JobStatus, Query, Snapshot, SnapshotSummary, Walk } from '../../api/types/hattical'

export type SnapshotRow = SnapshotSummary & Pick<Snapshot, 'complete' | 'synthetic'>

export interface DesktopBridge {
  OpenRepository(): Promise<void>
  SelectProject(): Promise<string>
  StartScan(mode: ScanMode, project: string, resolveCached: boolean): Promise<string>
  ScanStatus(id: string): Promise<JobStatus>
  CancelScan(id: string): Promise<void>
  Snapshots(offset: number, limit: number): Promise<SnapshotRow[]>
  Load(id: string): Promise<Snapshot>
  OpenDemo(): Promise<Snapshot>
  ImportSnapshot(): Promise<Snapshot | null>
  ExportSnapshot(id: string): Promise<boolean>
  Delete(id: string): Promise<void>
  Compare(before: string, after: string): Promise<Diff>
  Query(id: string, mode: QueryMode, source: string, target: string, query: Query): Promise<Walk>
}

export type ScanMode = 'system' | 'project' | 'hybrid'
export type QueryMode = 'expand' | 'impact' | 'trace'

export function desktop(): DesktopBridge {
  const binding = (window as Window & { go?: { main?: { Bridge?: DesktopBridge } } }).go?.main?.Bridge
  if (!binding) throw new Error('Интерфейс доступен в приложении Wails.')
  return binding
}
