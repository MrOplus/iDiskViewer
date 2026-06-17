import { create } from "zustand"
import { api, type NodeDTO, type ScanProgress, type ScanSummary, type TreeNode, type Volume } from "./api"

export type View = "volumes" | "scanning" | "result"

export interface CollectorItem {
  id: number
  name: string
  path: string
  size: number
}

interface State {
  view: View
  volumes: Volume[]
  scanTarget: Volume | null
  progress: ScanProgress
  summary: ScanSummary | null
  error: string | null

  // Navigation within a completed scan.
  subtree: TreeNode | null // the focused node + pruned descendants (sunburst data)
  breadcrumb: NodeDTO[] // root -> focus
  hover: NodeDTO | null // arc under the cursor
  selected: NodeDTO | null // clicked leaf / detail target

  collector: CollectorItem[]

  // actions
  loadVolumes: () => Promise<void>
  beginScan: (v: Volume) => Promise<void>
  cancelScan: () => void
  setProgress: (p: ScanProgress) => void
  finishScan: (s: ScanSummary) => Promise<void>
  failScan: (msg: string) => void
  focus: (id: number) => Promise<void>
  setHover: (n: NodeDTO | null) => void
  setSelected: (n: NodeDTO | null) => void
  toggleCollect: (n: NodeDTO) => void
  removeCollected: (id: number) => void
  clearCollector: () => void
  trashCollected: () => Promise<Record<string, string>>
  reset: () => void
}

const emptyProgress: ScanProgress = { files: 0, bytes: 0, currentPath: "", done: false }

export const useStore = create<State>((set, get) => ({
  view: "volumes",
  volumes: [],
  scanTarget: null,
  progress: emptyProgress,
  summary: null,
  error: null,
  subtree: null,
  breadcrumb: [],
  hover: null,
  selected: null,
  collector: [],

  loadVolumes: async () => {
    const vols = await api.listVolumes()
    set({ volumes: vols })
  },

  beginScan: async (v) => {
    set({ view: "scanning", scanTarget: v, progress: emptyProgress, error: null, summary: null })
    await api.startScan(v.mountpoint)
  },

  cancelScan: () => {
    api.cancelScan()
    set({ view: "volumes", scanTarget: null })
  },

  setProgress: (p) => set({ progress: p }),

  finishScan: async (s) => {
    set({ summary: s, selected: null, hover: null })
    // Load the chart data BEFORE switching views so we never flash an empty
    // result screen while the (possibly large) subtree is being fetched.
    try {
      await get().focus(s.root.id)
      set({ view: "result" })
    } catch (e) {
      set({ error: String(e), view: "volumes" })
    }
  },

  failScan: (msg) => set({ error: msg, view: "volumes" }),

  focus: async (id) => {
    const [subtree, breadcrumb] = await Promise.all([api.getSubtree(id), api.getPath(id)])
    set({ subtree, breadcrumb, selected: null })
  },

  setHover: (n) => set({ hover: n }),
  setSelected: (n) => set({ selected: n }),

  toggleCollect: (n) => {
    const { collector } = get()
    if (collector.some((c) => c.id === n.id)) {
      set({ collector: collector.filter((c) => c.id !== n.id) })
    } else {
      set({ collector: [...collector, { id: n.id, name: n.name, path: n.path, size: n.size }] })
    }
  },
  removeCollected: (id) => set({ collector: get().collector.filter((c) => c.id !== id) }),
  clearCollector: () => set({ collector: [] }),

  trashCollected: async () => {
    const ids = get().collector.map((c) => c.id)
    const failed = await api.moveToTrash(ids)
    // Drop successfully-trashed items from the collector.
    const failedPaths = new Set(Object.keys(failed))
    set({ collector: get().collector.filter((c) => failedPaths.has(c.path)) })
    // Re-fetch the current focus so freed space disappears from the chart.
    const focusId = get().breadcrumb.at(-1)?.id
    if (focusId != null) await get().focus(focusId)
    return failed
  },

  reset: () =>
    set({
      view: "volumes",
      scanTarget: null,
      progress: emptyProgress,
      summary: null,
      subtree: null,
      breadcrumb: [],
      hover: null,
      selected: null,
      collector: [],
      error: null,
    }),
}))
