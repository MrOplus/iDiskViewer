import type { NodeDTO } from "../api"

interface Props {
  path: NodeDTO[]
  onNavigate: (id: number) => void
}

/** Shorten a long absolute path segment label for the root crumb. */
function crumbLabel(n: NodeDTO, isRoot: boolean): string {
  if (!isRoot) return n.name
  const parts = n.name.split("/").filter(Boolean)
  return parts.length ? parts[parts.length - 1] : n.name
}

export default function Breadcrumb({ path, onNavigate }: Props) {
  return (
    <nav className="breadcrumb">
      {path.map((n, i) => (
        <span key={n.id} className="crumb-group">
          {i > 0 && <span className="crumb-sep">›</span>}
          <button
            className={`crumb ${i === path.length - 1 ? "current" : ""}`}
            onClick={() => onNavigate(n.id)}
            disabled={i === path.length - 1}
          >
            {crumbLabel(n, i === 0)}
          </button>
        </span>
      ))}
    </nav>
  )
}
