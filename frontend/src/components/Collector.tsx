import { AnimatePresence, motion } from "framer-motion"
import type { CollectorItem } from "../store"
import { formatBytes } from "../format"

interface Props {
  items: CollectorItem[]
  open: boolean
  onToggle: () => void
  onRemove: (id: number) => void
  onClear: () => void
  onTrash: () => void
}

export default function Collector({ items, open, onToggle, onRemove, onClear, onTrash }: Props) {
  const total = items.reduce((s, i) => s + i.size, 0)

  return (
    <AnimatePresence mode="wait">
      {items.length > 0 && !open && (
        <motion.button
          key="pill"
          className="collector-pill"
          onClick={onToggle}
          title="Show collector"
          initial={{ y: 60, opacity: 0 }}
          animate={{ y: 0, opacity: 1 }}
          exit={{ y: 60, opacity: 0 }}
          transition={{ type: "spring", stiffness: 320, damping: 30 }}
        >
          <span className="collector-title">Collector</span>
          <span className="collector-total">
            {formatBytes(total)} · {items.length} items
          </span>
          <span className="collector-chevron">▴</span>
        </motion.button>
      )}
      {items.length > 0 && open && (
        <motion.div
          key="panel"
          className="collector"
          initial={{ y: 120, opacity: 0 }}
          animate={{ y: 0, opacity: 1 }}
          exit={{ y: 120, opacity: 0 }}
          transition={{ type: "spring", stiffness: 320, damping: 30 }}
        >
          <div className="collector-head">
            <span className="collector-title">Collector</span>
            <span className="collector-head-right">
              <span className="collector-total">{formatBytes(total)} · {items.length} items</span>
              <button className="collector-min" onClick={onToggle} title="Hide collector">
                ▾
              </button>
            </span>
          </div>

          <div className="collector-items">
            <AnimatePresence>
              {items.map((it) => (
                <motion.div
                  key={it.id}
                  className="chip"
                  layout
                  initial={{ scale: 0.8, opacity: 0 }}
                  animate={{ scale: 1, opacity: 1 }}
                  exit={{ scale: 0.8, opacity: 0 }}
                  title={it.path}
                >
                  <span className="chip-name">{it.name}</span>
                  <span className="chip-size">{formatBytes(it.size)}</span>
                  <button className="chip-x" onClick={() => onRemove(it.id)}>
                    ×
                  </button>
                </motion.div>
              ))}
            </AnimatePresence>
          </div>

          <div className="collector-actions">
            <button className="ghost-btn" onClick={onClear}>
              Clear
            </button>
            <button className="danger-btn" onClick={onTrash}>
              Move to Trash
            </button>
          </div>
        </motion.div>
      )}
    </AnimatePresence>
  )
}
