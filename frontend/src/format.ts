// Small formatting + color helpers shared across the UI.

const UNITS = ["B", "KB", "MB", "GB", "TB", "PB"]

/** formatBytes renders a byte count the way disk tools do (1024-based). */
export function formatBytes(bytes: number): string {
  if (!bytes || bytes < 0) return "0 B"
  const i = Math.min(UNITS.length - 1, Math.floor(Math.log(bytes) / Math.log(1024)))
  const val = bytes / Math.pow(1024, i)
  const digits = val >= 100 || i === 0 ? 0 : val >= 10 ? 1 : 2
  return `${val.toFixed(digits)} ${UNITS[i]}`
}

export function formatCount(n: number): string {
  return n.toLocaleString("en-US")
}

export function formatDate(unixSec: number): string {
  if (!unixSec) return "—"
  return new Date(unixSec * 1000).toLocaleDateString(undefined, {
    year: "numeric",
    month: "short",
    day: "numeric",
  })
}

/**
 * Palette of base hues for the top-level sunburst branches. Picked to read well
 * on a dark background and stay distinct from each other.
 */
const BRANCH_HUES = [
  205, // azure
  280, // violet
  330, // pink
  15, // coral
  40, // amber
  150, // emerald
  185, // teal
  255, // indigo
  95, // lime
  0, // red
]

export function branchHue(index: number): number {
  return BRANCH_HUES[index % BRANCH_HUES.length]
}

/**
 * Color for a sunburst arc. Deeper rings get progressively lighter/desaturated
 * so the radial gradient reads as "drilling down", à la DaisyDisk.
 */
export function arcColor(hue: number, depth: number, highlight = false): string {
  const sat = Math.max(38, 70 - depth * 7)
  const light = Math.min(78, 50 + depth * 6) + (highlight ? 12 : 0)
  return `hsl(${hue}, ${sat}%, ${light}%)`
}

/** A faint color for the "other / unaccounted" remainder slivers. */
export function remainderColor(): string {
  return "hsla(220, 12%, 60%, 0.18)"
}
