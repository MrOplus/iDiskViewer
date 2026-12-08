import { motion } from "framer-motion"
import type { ScanProgress as Progress, Volume } from "../api"
import { formatBytes, formatCount } from "../format"

interface Props {
  target: Volume | null
  progress: Progress
  onCancel: () => void
}

export default function ScanProgress({ target, progress, onCancel }: Props) {
  return (
    <div className="scan-screen">
      <motion.div
        className="scan-orb"
        animate={{ scale: [1, 1.08, 1], opacity: [0.85, 1, 0.85] }}
        transition={{ duration: 2.2, repeat: Infinity, ease: "easeInOut" }}
      >
        <motion.div
          className="scan-ring"
          animate={{ rotate: 360 }}
          transition={{ duration: 1.6, repeat: Infinity, ease: "linear" }}
        />
        <div className="scan-orb-core">{Math.round(progress.bytes / 1024 ** 3)}<small>GB</small></div>
      </motion.div>

      <h2 className="scan-title">Scanning {target?.name ?? "disk"}</h2>
      <div className="scan-stats">
        <span>{formatCount(progress.files)} files</span>
        <span className="dot">·</span>
        <span>{formatBytes(progress.bytes)}</span>
      </div>
      <div className="scan-path" title={progress.currentPath}>
        {/* <bdi> keeps the path LTR inside the RTL (left-truncating) box. */}
        <bdi>{progress.currentPath || "Starting…"}</bdi>
      </div>

      <button className="ghost-btn" onClick={onCancel}>
        Cancel
      </button>
    </div>
  )
}
