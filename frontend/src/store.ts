import { create } from "zustand"
import { api, type NodeDTO, type RescanSummary, type ScanProgress, type ScanSummary, type TreeNode, type Volume } from "./api"
import { formatBytes } from "./format"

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
  collectorOpen: boolean // expanded panel vs. collapsed pill
  freedBytes: number // total trashed during this scan session
  freedFiles: number
  rescanning: { id: number; name: string } | null // folder being re-analyzed
  notice: string | null // transient status message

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
  toggleCollectorOpen: () => void
  rescan: (n: NodeDTO) => void
  cancelRescan: () => void
  finishRescan: (s: RescanSummary) => Promise<void>
  failRescan: (msg: string) => void
  setNotice: (msg: string | null) => void
  trashCollected: () => Promise<Record<string, string>>
  reset: () => void
}

// Re-fetch the chart at the deepest breadcrumb node that still exists: the
// focused folder (or one above it) may have been trashed or re-analyzed.
async function refreshFocus() {
  for (const n of [...useStore.getState().breadcrumb].reverse()) {
    const path = await api.getPath(n.id)
    if (path?.length) {
      await useStore.getState().focus(n.id)
      return
    }
  }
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
  collectorOpen: true,
  freedBytes: 0,
  freedFiles: 0,
  rescanning: null,
  notice: null,

  loadVolumes: async () => {
    const vols = await api.listVolumes()
    set({ volumes: vols })
  },

  beginScan: async (v) => {
    set({ view: "scanning", scanTarget: v, progress: emptyProgress, error: null, summary: null, freedBytes: 0, freedFiles: 0, rescanning: null })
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
      get().loadVolumes() // usage may have changed since app start

    } catch (e) {
      set({ error: String(e), view: "volumes" })
    }
  },

  failScan: (msg) => set({ error: msg, view: "volumes" }),

  focus: async (id) => {
    const [subtree, breadcrumb] = await Promise.all([api.getSubtree(id), api.getPath(id)])
    if (!subtree || !breadcrumb?.length) return // node no longer exists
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
  toggleCollectorOpen: () => set({ collectorOpen: !get().collectorOpen }),

  trashCollected: async () => {
    const ids = get().collector.map((c) => c.id)
    const res = await api.moveToTrash(ids)
    const failed = res.failed ?? {}
    // Drop successfully-trashed items from the collector.
    const failedPaths = new Set(Object.keys(failed))
    const { summary } = get()
    set({
      collector: get().collector.filter((c) => failedPaths.has(c.path)),
      freedBytes: get().freedBytes + res.freedBytes,
      freedFiles: get().freedFiles + res.freedFiles,
      summary:
        summary && res.root
          ? {
              ...summary,
              root: res.root,
              bytes: Math.max(0, summary.bytes - res.freedBytes),
              files: Math.max(0, summary.files - res.freedFiles),
            }
          : summary,
      hover: null,
      selected: null,
    })
    // Re-fetch the chart so freed space disappears from it.
    await refreshFocus()
    // Refresh disk usage in the sidebar.
    get().loadVolumes()
    return failed
  },

  rescan: (n) => {
    if (!n.isDir || get().rescanning) return
    set({ rescanning: { id: n.id, name: n.name }, progress: emptyProgress, notice: null })
    api.rescanNode(n.id)
  },

  cancelRescan: () => {
    api.cancelScan() // backend then emits rescan:done with applied=false
    set({ rescanning: null })
  },

  finishRescan: async (r) => {
    const target = get().rescanning
    if (!target || target.id !== r.id) return // superseded / already cancelled
    if (!r.applied) {
      set({ rescanning: null })
      return
    }
    const { summary } = get()
    set({
      summary: summary
        ? {
            ...summary,
            root: r.root,
            bytes: Math.max(0, summary.bytes + r.deltaBytes),
            files: Math.max(0, summary.files + r.deltaFiles),
          }
        : summary,
      hover: null,
      selected: null,
    })
    await refreshFocus()
    // Collected items inside the re-analyzed folder got new IDs; drop stale ones.
    const alive = await Promise.all(get().collector.map((c) => api.getPath(c.id)))
    set({ collector: get().collector.filter((_, i) => alive[i]?.length), rescanning: null })

    const d = r.deltaBytes
    const change = d === 0 ? "no change" : `${d > 0 ? "+" : "−"}${formatBytes(Math.abs(d))}`
    get().setNotice(`Re-analyzed ${target.name}: ${change}`)
    get().loadVolumes()
  },

  failRescan: (msg) => {
    set({ rescanning: null })
    get().setNotice(`Re-analyze failed: ${msg}`)
  },

  setNotice: (msg) => {
    set({ notice: msg })
    if (msg) setTimeout(() => get().notice === msg && set({ notice: null }), 5000)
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
      freedBytes: 0,
      freedFiles: 0,
      rescanning: null,
      notice: null,
      error: null,
    }),
}))
