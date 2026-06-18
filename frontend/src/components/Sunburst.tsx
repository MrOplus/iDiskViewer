import { useEffect, useRef } from "react"
import { hierarchy, partition, type HierarchyRectangularNode } from "d3-hierarchy"
import type { NodeDTO, TreeNode } from "../api"
import { arcColor, branchHue, remainderColor } from "../format"

interface Arc {
  id: number
  depth: number
  x0: number
  x1: number
  hue: number
  isRemainder: boolean
  data: NodeDTO
}

interface Props {
  data: TreeNode
  hoverId: number | null
  collectedIds: Set<number>
  onHover: (n: NodeDTO | null) => void
  onClick: (n: NodeDTO) => void
  onContextMenu: (n: NodeDTO, x: number, y: number) => void // right-click menu
}

const MAX_RINGS = 7
const HUB_FRACTION = 0.26 // hub radius as a fraction of the max radius
const PAD = 8 // padding in px around the chart
const TWO_PI = Math.PI * 2

// easeOutCubic — snappy at the start, gentle settle. Drives the ring tween.
const ease = (t: number) => 1 - Math.pow(1 - t, 3)
const lerp = (a: number, b: number, t: number) => a + (b - a) * t

/**
 * augment injects "remainder" leaves so each directory's children (plus the
 * unaccounted remainder) sum exactly to its size — that keeps every arc angle
 * faithful to true disk usage even though the backend prunes tiny entries.
 */
function augment(node: TreeNode): any {
  const kids = node.children ?? []
  if (kids.length === 0) return { ...node, _leafSize: node.isDir ? 0 : node.size, children: undefined }
  const sum = kids.reduce((s, c) => s + c.size, 0)
  const remainder = node.size - sum
  const children = kids.map(augment)
  if (remainder > node.size * 0.004) {
    children.push({
      id: -node.id - 1, // synthetic, negative so it never collides with real ids
      name: "Other small items",
      path: node.path,
      size: remainder,
      isDir: false,
      modTime: 0,
      childCount: 0,
      percent: (remainder / node.size) * 100,
      _leafSize: remainder,
      _remainder: true,
    })
  }
  return { ...node, children }
}

/** Build the flat list of arcs to render, with stable per-branch hues. */
function buildArcs(data: TreeNode): Arc[] {
  const root = hierarchy<any>(augment(data), (d) => d.children).sum((d) => d._leafSize ?? 0)
  partition<any>().size([TWO_PI, 1])(root)

  // Hue per top-level branch; descendants inherit their branch's hue.
  const branchHueOf = new Map<any, number>()
  root.children?.forEach((c, i) => branchHueOf.set(c, branchHue(i)))

  const arcs: Arc[] = []
  for (const node of root.descendants() as HierarchyRectangularNode<any>[]) {
    if (node.depth === 0 || node.depth > MAX_RINGS) continue
    let branch = node
    while (branch.depth > 1 && branch.parent) branch = branch.parent
    arcs.push({
      id: node.data.id,
      depth: node.depth,
      x0: node.x0,
      x1: node.x1,
      hue: branchHueOf.get(branch) ?? 210,
      isRemainder: !!node.data._remainder,
      data: node.data as NodeDTO,
    })
  }
  return arcs
}

export default function Sunburst({ data, hoverId, collectedIds, onHover, onClick, onContextMenu }: Props) {
  const canvasRef = useRef<HTMLCanvasElement>(null)
  const arcsRef = useRef<Arc[]>([])
  const prevRef = useRef<Map<number, { x0: number; x1: number }>>(new Map())
  const geomRef = useRef({ cx: 0, cy: 0, hub: 0, ring: 0 })
  const rafRef = useRef<number>(0)
  const hoverRef = useRef<number | null>(hoverId)
  hoverRef.current = hoverId

  // Recompute + animate whenever the focused subtree changes.
  useEffect(() => {
    const canvas = canvasRef.current
    if (!canvas) return
    // Ensure the canvas has real dimensions before the first draw — effects run
    // in declaration order, so the resize effect below hasn't sized it yet.
    sizeCanvas(canvas, geomRef)
    const arcs = buildArcs(data)
    arcsRef.current = arcs

    const prev = prevRef.current
    const start = performance.now()
    const DURATION = 520

    const frame = (now: number) => {
      const t = Math.min(1, (now - start) / DURATION)
      drawAll(canvas, arcs, prev, ease(t), geomRef, hoverRef.current, collectedIds)
      if (t < 1) {
        rafRef.current = requestAnimationFrame(frame)
      } else {
        prevRef.current = new Map(arcs.map((a) => [a.id, { x0: a.x0, x1: a.x1 }]))
      }
    }
    cancelAnimationFrame(rafRef.current)
    rafRef.current = requestAnimationFrame(frame)
    return () => cancelAnimationFrame(rafRef.current)
    // collectedIds handled via redraw effect below
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [data])

  // Cheap redraw (no tween) on hover / selection-state changes.
  useEffect(() => {
    const canvas = canvasRef.current
    if (!canvas || arcsRef.current.length === 0) return
    drawAll(canvas, arcsRef.current, null, 1, geomRef, hoverId, collectedIds)
  }, [hoverId, collectedIds])

  // Handle resize (and initial sizing) via ResizeObserver.
  useEffect(() => {
    const canvas = canvasRef.current
    if (!canvas) return
    const ro = new ResizeObserver(() => {
      sizeCanvas(canvas, geomRef)
      drawAll(canvas, arcsRef.current, null, 1, geomRef, hoverRef.current, collectedIds)
    })
    ro.observe(canvas.parentElement as Element)
    sizeCanvas(canvas, geomRef)
    return () => ro.disconnect()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  // Pointer interaction: hit-test against the final arc layout.
  const hit = (e: React.MouseEvent): Arc | null => {
    const canvas = canvasRef.current!
    const rect = canvas.getBoundingClientRect()
    const { cx, cy, hub, ring } = geomRef.current
    const dx = e.clientX - rect.left - cx
    const dy = e.clientY - rect.top - cy
    const r = Math.hypot(dx, dy)
    if (r < hub || r > hub + ring * MAX_RINGS) return null
    const depth = Math.floor((r - hub) / ring) + 1
    let ang = Math.atan2(dy, dx) + Math.PI / 2
    if (ang < 0) ang += TWO_PI
    for (const a of arcsRef.current) {
      if (a.depth === depth && ang >= a.x0 && ang < a.x1) return a
    }
    return null
  }

  return (
    <div className="sunburst-wrap">
      <canvas
        ref={canvasRef}
        className="sunburst-canvas"
        onMouseMove={(e) => {
          const a = hit(e)
          onHover(a && !a.isRemainder ? a.data : null)
        }}
        onMouseLeave={() => onHover(null)}
        onClick={(e) => {
          const a = hit(e)
          if (a && !a.isRemainder) onClick(a.data)
        }}
        onContextMenu={(e) => {
          // Right-click opens an actions menu for the segment under the cursor.
          e.preventDefault()
          const a = hit(e)
          if (a && !a.isRemainder) onContextMenu(a.data, e.clientX, e.clientY)
        }}
      />
    </div>
  )
}

function sizeCanvas(canvas: HTMLCanvasElement, geomRef: React.MutableRefObject<any>) {
  const parent = canvas.parentElement!
  const dpr = window.devicePixelRatio || 1
  const w = parent.clientWidth
  const h = parent.clientHeight
  canvas.width = w * dpr
  canvas.height = h * dpr
  canvas.style.width = `${w}px`
  canvas.style.height = `${h}px`
  const ctx = canvas.getContext("2d")!
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
  const maxR = Math.min(w, h) / 2 - PAD
  const hub = maxR * HUB_FRACTION
  geomRef.current = { cx: w / 2, cy: h / 2, hub, ring: (maxR - hub) / MAX_RINGS }
}

function drawAll(
  canvas: HTMLCanvasElement,
  arcs: Arc[],
  prev: Map<number, { x0: number; x1: number }> | null,
  t: number,
  geomRef: React.MutableRefObject<any>,
  hoverId: number | null,
  collectedIds: Set<number>,
) {
  const ctx = canvas.getContext("2d")!
  const { cx, cy, hub, ring } = geomRef.current
  const dpr = window.devicePixelRatio || 1
  ctx.clearRect(0, 0, canvas.width / dpr, canvas.height / dpr)

  for (const a of arcs) {
    // Animate from the previous layout (or fan out from a sliver when entering).
    let x0 = a.x0
    let x1 = a.x1
    if (prev) {
      const from = prev.get(a.id) ?? { x0: (a.x0 + a.x1) / 2, x1: (a.x0 + a.x1) / 2 }
      x0 = lerp(from.x0, a.x0, t)
      x1 = lerp(from.x1, a.x1, t)
    }
    if (x1 - x0 < 0.0015) continue // skip sub-pixel slivers

    const r0 = hub + (a.depth - 1) * ring
    const r1 = r0 + ring - 1.2 // 1.2px gap between rings
    const gap = Math.min(0.006, (x1 - x0) * 0.12) // angular gap between siblings
    const a0 = x0 - Math.PI / 2 + gap
    const a1 = x1 - Math.PI / 2 - gap

    const hovered = a.id === hoverId
    ctx.beginPath()
    ctx.arc(cx, cy, r1, a0, a1)
    ctx.arc(cx, cy, r0, a1, a0, true)
    ctx.closePath()

    if (a.isRemainder) {
      ctx.fillStyle = remainderColor()
    } else {
      // Radial gradient gives each arc subtle depth (CleanMyMac sheen).
      const g = ctx.createRadialGradient(cx, cy, r0, cx, cy, r1)
      g.addColorStop(0, arcColor(a.hue, a.depth, hovered))
      g.addColorStop(1, arcColor(a.hue, a.depth + 0.8, hovered))
      ctx.fillStyle = g
    }
    ctx.fill()

    if (collectedIds.has(a.id)) {
      ctx.strokeStyle = "rgba(255,90,90,0.95)"
      ctx.lineWidth = 2
      ctx.stroke()
    } else if (hovered) {
      ctx.strokeStyle = "rgba(255,255,255,0.9)"
      ctx.lineWidth = 1.5
      ctx.stroke()
    }
  }
}
