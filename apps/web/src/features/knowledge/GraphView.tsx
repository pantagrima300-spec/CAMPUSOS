import { layoutGraph, type KnowledgeGraph } from "@campusos/api-contracts";
import { useMemo } from "react";

const STROKE: Record<string, string> = { CONTAINS: "var(--color-line, #cbd5e1)", REQUIRES: "#dc2626", RELATED_TO: "#2563eb", FOLLOWS: "#7c3aed" };

/**
 * A drawn view of one subject. It adds nothing the outline does not have: it is the same data laid out
 * left to right. Dashed boxes and lines are suggestions the student has not confirmed yet.
 */
export function GraphView({ graph, selected, onSelect }: { graph: KnowledgeGraph; selected: string | null; onSelect: (id: string) => void }) {
  const layout = useMemo(() => layoutGraph(graph), [graph]);
  if (layout.nodes.length === 0) return null;
  return (
    <div>
      <div className="overflow-auto rounded-card border border-line bg-panel">
        <svg role="group" aria-label="Knowledge graph" width={layout.width} height={layout.height} viewBox={`0 0 ${layout.width} ${layout.height}`}>
          {layout.edges.map((e) => (
            <path key={e.id} d={e.d} fill="none" stroke={STROKE[e.kind]} strokeWidth={e.kind === "CONTAINS" ? 1.5 : 2} strokeDasharray={e.status === "suggested" ? "5 4" : undefined} opacity={e.kind === "CONTAINS" ? 0.9 : 0.8}>
              <title>{`${e.kind.replace("_", " ").toLowerCase()} (${e.status})`}</title>
            </path>
          ))}
          {layout.nodes.map((n) => (
            <g key={n.id} role="button" tabIndex={0} aria-label={`${n.node.title}, ${n.node.kind}, ${n.node.status}`} aria-pressed={selected === n.id} onClick={() => onSelect(n.id)} onKeyDown={(ev) => { if (ev.key === "Enter" || ev.key === " ") { ev.preventDefault(); onSelect(n.id); } }} className="cursor-pointer">
              <rect x={n.x} y={n.y} width={n.w} height={n.h} rx={8} fill="var(--color-panel, #fff)" stroke={selected === n.id ? "#4f46e5" : n.node.status === "suggested" ? "#d97706" : "#16a34a"} strokeWidth={selected === n.id ? 3 : 1.5} strokeDasharray={n.node.status === "suggested" ? "5 4" : undefined} />
              <text x={n.x + 10} y={n.y + n.h / 2 + 4} fontSize={13} fontWeight={n.node.kind === "unit" ? 700 : 500} fill="currentColor">{n.node.title.length > 24 ? `${n.node.title.slice(0, 23)}…` : n.node.title}</text>
            </g>
          ))}
        </svg>
      </div>
      <p className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted">
        <span><b style={{ color: STROKE.CONTAINS }}>—</b> contains</span>
        <span><b style={{ color: STROKE.REQUIRES }}>—</b> requires</span>
        <span><b style={{ color: STROKE.RELATED_TO }}>—</b> related to</span>
        <span><b style={{ color: STROKE.FOLLOWS }}>—</b> follows</span>
        <span>Dashed = suggested, not yet confirmed</span>
        {layout.hidden > 0 && <span>{layout.hidden} relationship(s) to other subjects are listed under Relationships</span>}
      </p>
    </div>
  );
}
