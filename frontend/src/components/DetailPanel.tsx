import { AnimatePresence, motion } from "framer-motion"
import type { NodeDTO } from "../api"
import { formatBytes, formatCount, formatDate } from "../format"

interface Props {
  node: NodeDTO | null // hovered or selected node to describe
  focusSize: number // size of the current focus, for share %
  collected: boolean
  onOpen: (id: number) => void // drill into directory
  onReveal: (id: number) => void
  onCollect: (n: NodeDTO) => void
  onRescan: (n: NodeDTO) => void
  rescanning: boolean
}

export default function DetailPanel({ node, focusSize, collected, onOpen, onReveal, onCollect, onRescan, rescanning }: Props) {
  return (
    <aside className="detail">
      <AnimatePresence mode="wait">
        {node ? (
          <motion.div
            key={node.id}
            initial={{ opacity: 0, y: 8 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -8 }}
            transition={{ duration: 0.18 }}
          >
            <div className="detail-icon">{node.isDir ? "📁" : "📄"}</div>
            <div className="detail-name" title={node.path}>
              {node.name}
            </div>
            <div className="detail-size">{formatBytes(node.size)}</div>

            <div className="detail-rows">
              <Row label="Share of view" value={focusSize ? `${((node.size / focusSize) * 100).toFixed(1)}%` : "—"} />
              <Row label="Type" value={node.isDir ? "Folder" : "File"} />
              {node.isDir && <Row label="Items" value={formatCount(node.childCount)} />}
              <Row label="Modified" value={formatDate(node.modTime)} />
            </div>

            <div className="detail-path" title={node.path}>
              {node.path}
            </div>

            <div className="detail-actions">
              {node.isDir && node.childCount > 0 && (
                <button className="primary-btn" onClick={() => onOpen(node.id)}>
                  Open
                </button>
              )}
              <button className="ghost-btn" onClick={() => onReveal(node.id)}>
                Reveal
              </button>
              {node.isDir && (
                <button
                  className="ghost-btn"
                  disabled={rescanning}
                  onClick={() => onRescan(node)}
                  title="Rescan this folder"
                >
                  ↻ Re-analyze
                </button>
              )}
              <button
                className={`collect-btn ${collected ? "on" : ""}`}
                onClick={() => onCollect(node)}
              >
                {collected ? "Collected ✓" : "Collect"}
              </button>
            </div>
          </motion.div>
        ) : (
          <motion.div
            key="empty"
            className="detail-empty"
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
          >
            <div className="detail-icon dim">◎</div>
            <p>Hover a segment to inspect it.</p>
            <p className="muted">Click a folder to zoom in.</p>
            <p className="muted">Right-click a segment for actions.</p>
          </motion.div>
        )}
      </AnimatePresence>
    </aside>
  )
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <div className="detail-row">
      <span className="detail-row-label">{label}</span>
      <span className="detail-row-value">{value}</span>
    </div>
  )
}
