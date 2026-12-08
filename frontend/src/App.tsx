import { useEffect, useMemo, useState } from "react"
import { AnimatePresence, motion } from "framer-motion"
import { useStore } from "./store"
import { onRescanDone, onRescanError, onScanDone, onScanError, onScanProgress, api, type NodeDTO } from "./api"
import { formatBytes, formatCount } from "./format"
import Sidebar from "./components/Sidebar"
import ScanProgress from "./components/ScanProgress"
import Sunburst from "./components/Sunburst"
import Breadcrumb from "./components/Breadcrumb"
import DetailPanel from "./components/DetailPanel"
import Collector from "./components/Collector"
import ContextMenu, { type MenuState } from "./components/ContextMenu"

export default function App() {
  const s = useStore()
  const [menu, setMenu] = useState<MenuState | null>(null)

  // Load volumes + subscribe to the scan event stream once.
  useEffect(() => {
    s.loadVolumes()
    const offP = onScanProgress((p) => useStore.getState().setProgress(p))
    const offD = onScanDone((sum) => useStore.getState().finishScan(sum))
    const offE = onScanError((msg) => useStore.getState().failScan(msg))
    const offRD = onRescanDone((r) => useStore.getState().finishRescan(r))
    const offRE = onRescanError((msg) => useStore.getState().failRescan(msg))
    // Disk usage changes outside the app (e.g. emptying the Trash): refresh the
    // sidebar whenever the window regains focus.
    const onWinFocus = () => useStore.getState().loadVolumes()
    window.addEventListener("focus", onWinFocus)
    return () => {
      window.removeEventListener("focus", onWinFocus)
      offP()
      offD()
      offE()
      offRD()
      offRE()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const focus = s.breadcrumb.at(-1) ?? null
  const parent = s.breadcrumb.at(-2) ?? null

  // Keyboard: Escape / Backspace navigates up one ring.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (useStore.getState().rescanning) return
      if ((e.key === "Escape" || e.key === "Backspace") && parent) {
        e.preventDefault()
        useStore.getState().focus(parent.id)
      }
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [parent])
  const detailNode = s.hover ?? s.selected
  const collectedIds = useMemo(() => new Set(s.collector.map((c) => c.id)), [s.collector])

  return (
    <div className="app">
      <div className="titlebar" />
      <Sidebar volumes={s.volumes} activeMount={s.scanTarget?.mountpoint ?? null} onScan={s.beginScan} />

      <main className="main">
        <AnimatePresence mode="wait">
          {s.view === "volumes" && (
            <motion.div
              key="welcome"
              className="welcome"
              initial={{ opacity: 0, scale: 0.96 }}
              animate={{ opacity: 1, scale: 1 }}
              exit={{ opacity: 0 }}
            >
              <div className="welcome-orb" />
              <h1>Visualize your storage</h1>
              <p>Pick a disk on the left to scan it. DiskViewer maps every folder as an interactive sunburst.</p>
            </motion.div>
          )}

          {s.view === "scanning" && (
            <motion.div key="scanning" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} style={{ height: "100%" }}>
              <ScanProgress target={s.scanTarget} progress={s.progress} onCancel={s.cancelScan} />
            </motion.div>
          )}

          {s.view === "result" && s.subtree && (
            <motion.div key="result" className="result" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }}>
              <div className="result-top">
                <Breadcrumb path={s.breadcrumb} onNavigate={s.focus} />
                <div className="result-top-right">
                  {s.freedBytes > 0 && (
                    <span
                      className="freed-badge"
                      title="Moved to Trash. On-disk space is reclaimed once the Trash is emptied."
                    >
                      Freed {formatBytes(s.freedBytes)} · {formatCount(s.freedFiles)} files
                    </span>
                  )}
                  {s.notice && <span className="notice-badge">{s.notice}</span>}
                  {focus?.isDir && (
                    <button
                      className="ghost-btn small"
                      onClick={() => s.rescan(focus)}
                      disabled={!!s.rescanning}
                      title={`Rescan ${focus.path} to pick up changes made outside DiskViewer`}
                    >
                      ↻ Re-analyze
                    </button>
                  )}
                  <button className="ghost-btn small" onClick={s.reset}>
                    New scan
                  </button>
                </div>
              </div>

              {s.summary && s.summary.denied.length > 0 && (
                <div className="hidden-banner" title={s.summary.denied.slice(0, 20).join("\n")}>
                  ⚠ {formatCount(s.summary.denied.length)} location(s) couldn't be read — hidden space may be larger.
                  Grant Full Disk Access for a complete scan.
                </div>
              )}

              <div className="chart-area">
                <Sunburst
                  data={s.subtree}
                  hoverId={s.hover?.id ?? null}
                  collectedIds={collectedIds}
                  onHover={s.setHover}
                  onClick={(n) => {
                    s.setSelected(n)
                    if (n.isDir && n.childCount > 0) s.focus(n.id)
                  }}
                  onContextMenu={(n: NodeDTO, x: number, y: number) => setMenu({ node: n, x, y })}
                />

                {/* Center hub overlay: focus label + up-navigation. */}
                <button
                  className="hub"
                  onClick={() => parent && s.focus(parent.id)}
                  disabled={!parent}
                  title={parent ? "Go up" : undefined}
                >
                  <span className="hub-name">{(detailNode ?? focus)?.name}</span>
                  <span className="hub-size">{formatBytes((detailNode ?? focus)?.size ?? 0)}</span>
                  {parent && <span className="hub-up">▲ up</span>}
                </button>

                <AnimatePresence>
                  {s.rescanning && (
                    <motion.div
                      className="rescan-overlay"
                      initial={{ opacity: 0 }}
                      animate={{ opacity: 1 }}
                      exit={{ opacity: 0 }}
                    >
                      <div className="rescan-card">
                        <div className="rescan-spinner" />
                        <div className="rescan-title">Re-analyzing {s.rescanning.name}</div>
                        <div className="rescan-stats">
                          {formatCount(s.progress.files)} files · {formatBytes(s.progress.bytes)}
                        </div>
                        <div className="scan-path rescan-path" title={s.progress.currentPath}>
                          <bdi>{s.progress.currentPath || "Starting…"}</bdi>
                        </div>
                        <button className="ghost-btn small" onClick={s.cancelRescan}>
                          Cancel
                        </button>
                      </div>
                    </motion.div>
                  )}
                </AnimatePresence>
              </div>
            </motion.div>
          )}
        </AnimatePresence>
      </main>

      {s.view === "result" && (
        <DetailPanel
          node={detailNode}
          focusSize={focus?.size ?? 0}
          collected={detailNode ? collectedIds.has(detailNode.id) : false}
          onOpen={s.focus}
          onReveal={(id) => api.revealInFinder(id)}
          onCollect={s.toggleCollect}
          onRescan={s.rescan}
          rescanning={!!s.rescanning}
        />
      )}

      <Collector
        items={s.collector}
        open={s.collectorOpen}
        onToggle={s.toggleCollectorOpen}
        onRemove={s.removeCollected}
        onClear={s.clearCollector}
        onTrash={async () => {
          const failed = await s.trashCollected()
          const n = Object.keys(failed).length
          if (n > 0) alert(`${n} item(s) could not be moved to Trash.`)
        }}
      />

      {menu && (
        <ContextMenu
          menu={menu}
          collected={collectedIds.has(menu.node.id)}
          onOpen={s.focus}
          onReveal={(id) => api.revealInFinder(id)}
          onCollect={s.toggleCollect}
          onRescan={s.rescan}
          rescanning={!!s.rescanning}
          onClose={() => setMenu(null)}
        />
      )}
    </div>
  )
}
