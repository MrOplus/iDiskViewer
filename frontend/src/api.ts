// Typed facade over the generated Wails bindings + scan event stream.
import {
  ListVolumes,
  StartScan,
  CancelScan,
  GetRoot,
  GetChildren,
  GetPath,
  GetSubtree,
  RevealInFinder,
  MoveToTrash,
} from "../wailsjs/go/main/App"
import { EventsOn } from "../wailsjs/runtime/runtime"
import type { tree, volumes } from "../wailsjs/go/models"

export type Volume = volumes.Volume
export type NodeDTO = tree.NodeDTO
export type TreeNode = tree.TreeNode

export interface ScanProgress {
  files: number
  bytes: number
  currentPath: string
  done: boolean
}

export interface ScanSummary {
  root: NodeDTO
  files: number
  bytes: number
  denied: string[]
  durationMs: number
  cancelled: boolean
}

export const api = {
  listVolumes: (): Promise<Volume[]> => ListVolumes(),
  startScan: (path: string): Promise<void> => StartScan(path),
  cancelScan: (): Promise<void> => CancelScan(),
  getRoot: (): Promise<NodeDTO> => GetRoot(),
  getChildren: (id: number): Promise<NodeDTO[]> => GetChildren(id),
  getPath: (id: number): Promise<NodeDTO[]> => GetPath(id),
  getSubtree: (id: number): Promise<TreeNode> => GetSubtree(id),
  revealInFinder: (id: number): Promise<void> => RevealInFinder(id),
  moveToTrash: (ids: number[]): Promise<Record<string, string>> => MoveToTrash(ids),
}

export function onScanProgress(cb: (p: ScanProgress) => void): () => void {
  return EventsOn("scan:progress", cb)
}
export function onScanDone(cb: (s: ScanSummary) => void): () => void {
  return EventsOn("scan:done", cb)
}
export function onScanError(cb: (msg: string) => void): () => void {
  return EventsOn("scan:error", cb)
}
