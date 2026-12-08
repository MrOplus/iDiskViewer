import { useEffect, useLayoutEffect, useRef, useState } from "react"
import { motion } from "framer-motion"
import type { NodeDTO } from "../api"
import { formatBytes } from "../format"

export interface MenuState {
  node: NodeDTO
  x: number
  y: number
}

interface Props {
  menu: MenuState
  collected: boolean
  onOpen: (id: number) => void
  onReveal: (id: number) => void
  onCollect: (n: NodeDTO) => void
  onRescan: (n: NodeDTO) => void
  rescanning: boolean
  onClose: () => void
}

export default function ContextMenu({ menu, collected, onOpen, onReveal, onCollect, onRescan, rescanning, onClose }: Props) {
  const ref = useRef<HTMLDivElement>(null)
  const [pos, setPos] = useState({ x: menu.x, y: menu.y })

  // Clamp the menu inside the viewport once we know its real size.
  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    const { width, height } = el.getBoundingClientRect()
    const pad = 8
    setPos({
      x: Math.min(menu.x, window.innerWidth - width - pad),
      y: Math.min(menu.y, window.innerHeight - height - pad),
    })
  }, [menu])

  // Dismiss on outside click, Escape, or scroll/resize.
  useEffect(() => {
    const close = () => onClose()
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose()
    window.addEventListener("mousedown", close)
    window.addEventListener("resize", close)
    window.addEventListener("keydown", onKey)
    return () => {
      window.removeEventListener("mousedown", close)
      window.removeEventListener("resize", close)
      window.removeEventListener("keydown", onKey)
    }
  }, [onClose])

  const { node } = menu
  const run = (fn: () => void) => () => {
    fn()
    onClose()
  }

  return (
    <motion.div
      ref={ref}
      className="ctx-menu"
      style={{ left: pos.x, top: pos.y }}
      initial={{ opacity: 0, scale: 0.94 }}
      animate={{ opacity: 1, scale: 1 }}
      transition={{ duration: 0.12 }}
      // Keep the menu's own mousedown from triggering the outside-close handler.
      onMouseDown={(e) => e.stopPropagation()}
    >
      <div className="ctx-head" title={node.path}>
        <span className="ctx-name">{node.name}</span>
        <span className="ctx-size">{formatBytes(node.size)}</span>
      </div>
      {node.isDir && node.childCount > 0 && (
        <button className="ctx-item" onClick={run(() => onOpen(node.id))}>
          <span className="ctx-ico">⊙</span> Open
        </button>
      )}
      <button className="ctx-item" onClick={run(() => onReveal(node.id))}>
        <span className="ctx-ico">↪</span> Reveal in Finder
      </button>
      {node.isDir && (
        <button className="ctx-item" disabled={rescanning} onClick={run(() => onRescan(node))}>
          <span className="ctx-ico">↻</span> Re-analyze
        </button>
      )}
      <button className="ctx-item" onClick={run(() => onCollect(node))}>
        <span className="ctx-ico">{collected ? "✓" : "＋"}</span>
        {collected ? "Remove from Collector" : "Add to Collector"}
      </button>
    </motion.div>
  )
}
