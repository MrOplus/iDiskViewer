import { motion } from "framer-motion"
import type { Volume } from "../api"
import { formatBytes } from "../format"

interface Props {
  volumes: Volume[]
  activeMount: string | null
  onScan: (v: Volume) => void
}

function volumeIcon(v: Volume): string {
  if (v.network) return "🌐"
  if (v.removable) return "💾"
  if (v.isRoot) return "💻"
  return "🗄️"
}

export default function Sidebar({ volumes, activeMount, onScan }: Props) {
  return (
    <aside className="sidebar">
      <div className="brand">
        <div className="brand-mark" />
        <span>DiskViewer</span>
      </div>

      <div className="sidebar-label">Disks</div>
      <div className="volume-list">
        {volumes.map((v) => {
          const pct = Math.min(100, v.usedPercent)
          const active = v.mountpoint === activeMount
          return (
            <motion.button
              key={v.mountpoint}
              className={`volume-card ${active ? "active" : ""}`}
              onClick={() => onScan(v)}
              whileHover={{ y: -2 }}
              whileTap={{ scale: 0.98 }}
            >
              <div className="volume-top">
                <span className="volume-icon">{volumeIcon(v)}</span>
                <div className="volume-meta">
                  <div className="volume-name" title={v.mountpoint}>
                    {v.name}
                  </div>
                  <div className="volume-sub">
                    {formatBytes(v.used)} of {formatBytes(v.total)} · {v.fsType}
                  </div>
                </div>
              </div>
              <div className="usage-track">
                <motion.div
                  className="usage-fill"
                  initial={{ width: 0 }}
                  animate={{ width: `${pct}%` }}
                  transition={{ duration: 0.8, ease: "easeOut" }}
                  style={{
                    background:
                      pct > 90
                        ? "linear-gradient(90deg,#ff7a7a,#ff4d4d)"
                        : "linear-gradient(90deg,#5ad1ff,#7b8cff)",
                  }}
                />
              </div>
            </motion.button>
          )
        })}
        {volumes.length === 0 && <div className="empty-hint">Looking for disks…</div>}
      </div>

      <div className="sidebar-footer">Click a disk to scan</div>
    </aside>
  )
}
