import { z } from "zod";

/**
 * Knowledge graph contracts (evolution Phase 1, slice A). Everything here is the student's own view of their
 * subjects. Items made by the syllabus parser start as "suggested" and carry a heuristic confidence that is
 * NOT a probability. Only the student can confirm or reject them.
 */

export const NODE_KINDS = ["unit", "topic", "subtopic", "concept"] as const;
export type NodeKind = (typeof NODE_KINDS)[number];
export const NODE_KIND_LABELS: Record<NodeKind, string> = { unit: "Unit", topic: "Topic", subtopic: "Subtopic", concept: "Concept" };

export const EDGE_KINDS = ["CONTAINS", "REQUIRES", "RELATED_TO", "FOLLOWS"] as const;
export type EdgeKind = (typeof EDGE_KINDS)[number];
export const EDGE_KIND_LABELS: Record<EdgeKind, string> = { CONTAINS: "Contains", REQUIRES: "Requires", RELATED_TO: "Related to", FOLLOWS: "Follows" };

export const REVIEW_STATUSES = ["suggested", "confirmed", "rejected"] as const;
export type ReviewStatus = (typeof REVIEW_STATUSES)[number];
export const REVIEW_STATUS_LABELS: Record<ReviewStatus, string> = { suggested: "Suggested", confirmed: "Confirmed", rejected: "Rejected" };

export const knowledgeNodeSchema = z.object({
  id: z.string(),
  subject_id: z.string(),
  topic_id: z.string().nullable(),
  kind: z.enum(NODE_KINDS),
  title: z.string(),
  origin: z.enum(["student", "extracted"]),
  method: z.string().nullable(),
  confidence: z.number().nullable(),
  status: z.enum(REVIEW_STATUSES),
});
export type KnowledgeNode = z.infer<typeof knowledgeNodeSchema>;

export const knowledgeEdgeSchema = z.object({
  id: z.string(),
  from_id: z.string(),
  to_id: z.string(),
  kind: z.enum(EDGE_KINDS),
  origin: z.enum(["student", "extracted"]),
  method: z.string().nullable(),
  confidence: z.number().nullable(),
  status: z.enum(REVIEW_STATUSES),
});
export type KnowledgeEdge = z.infer<typeof knowledgeEdgeSchema>;

export const linkCountSchema = z.object({ documents: z.number(), questions: z.number() });
export const knowledgeGraphSchema = z.object({
  nodes: z.array(knowledgeNodeSchema),
  edges: z.array(knowledgeEdgeSchema),
  external: z.array(knowledgeNodeSchema),
  links: z.record(z.string(), linkCountSchema),
});
export type KnowledgeGraph = z.infer<typeof knowledgeGraphSchema>;

export const graphImportResultSchema = z.object({ created_nodes: z.number(), created_edges: z.number(), skipped: z.number(), linked_topics: z.number() });
export const bulkResultSchema = z.object({ nodes: z.number(), edges: z.number() });

export const prereqSchema = z.object({ node: knowledgeNodeSchema, depth: z.number(), all_confirmed: z.boolean(), topic_status: z.string().nullable() });
export type Prereq = z.infer<typeof prereqSchema>;
export const prereqListSchema = z.object({ items: z.array(prereqSchema) });

export const gapReportSchema = z.object({
  gaps: z.array(z.object({ node: knowledgeNodeSchema, prerequisite: knowledgeNodeSchema, depth: z.number(), reason: z.string() })),
  unlinked_prerequisites: z.number(),
  notes: z.array(z.string()),
});
export type GapReport = z.infer<typeof gapReportSchema>;

// ---- inputs (mirror the server's validation) ----

export const nodeInputSchema = z.object({
  subject_id: z.string().min(1, "Choose a subject"),
  kind: z.enum(NODE_KINDS),
  title: z.string().trim().min(1, "Enter a title").max(200, "Title must be at most 200 characters"),
  parent_id: z.string().nullable().optional(),
});
export type NodeInput = z.infer<typeof nodeInputSchema>;

export const graphImportInputSchema = z.object({
  subject_id: z.string().min(1, "Choose a subject"),
  text: z.string().refine((v) => v.trim() !== "", "Paste your syllabus text").refine((v) => countBytes(v) <= 64 * 1024, "Too long (64 KB at most)"),
});

export const edgeInputSchema = z
  .object({ from_id: z.string().min(1, "Choose an item"), to_id: z.string().min(1, "Choose an item"), kind: z.enum(EDGE_KINDS) })
  .refine((v) => v.from_id !== v.to_id, { path: ["to_id"], message: "An item cannot relate to itself" });
export type EdgeInput = z.infer<typeof edgeInputSchema>;

// ---- helpers ----

/** UTF-8 byte length without TextEncoder (not in this package's TS lib). */
export function countBytes(s: string): number {
  let n = 0;
  for (const ch of s) {
    const c = ch.codePointAt(0)!;
    n += c < 0x80 ? 1 : c < 0x800 ? 2 : c < 0x10000 ? 3 : 4;
  }
  return n;
}

export interface TreeItem {
  node: KnowledgeNode;
  children: TreeItem[];
  /** Whether the node's placement under its parent is still only a suggestion. */
  placementStatus: ReviewStatus | null;
}

/**
 * Builds the unit > topic > subtopic outline from CONTAINS edges that are not rejected. Rejected nodes are
 * left out. Nodes without a parent are roots, ordered units first, then by title.
 */
export function buildTree(g: Pick<KnowledgeGraph, "nodes" | "edges">): TreeItem[] {
  const live = g.nodes.filter((n) => n.status !== "rejected");
  const byId = new Map(live.map((n) => [n.id, n]));
  const parentOf = new Map<string, { id: string; status: ReviewStatus }>();
  for (const e of g.edges) {
    if (e.kind === "CONTAINS" && e.status !== "rejected" && byId.has(e.from_id) && byId.has(e.to_id)) parentOf.set(e.to_id, { id: e.from_id, status: e.status });
  }
  const items = new Map<string, TreeItem>(live.map((n) => [n.id, { node: n, children: [], placementStatus: parentOf.get(n.id)?.status ?? null }]));
  const rank = (k: NodeKind) => NODE_KINDS.indexOf(k);
  const roots: TreeItem[] = [];
  for (const it of items.values()) {
    const p = parentOf.get(it.node.id);
    if (p) items.get(p.id)!.children.push(it);
    else roots.push(it);
  }
  const sort = (xs: TreeItem[]) => {
    xs.sort((a, b) => rank(a.node.kind) - rank(b.node.kind) || a.node.title.localeCompare(b.node.title));
    xs.forEach((x) => sort(x.children));
  };
  sort(roots);
  return roots;
}

/** Plain-language label for the confidence of a suggestion. */
export function describeConfidence(c: number | null): string {
  if (c === null) return "";
  return c >= 0.85 ? "clear heading" : c >= 0.65 ? "numbered or indented" : "plain line";
}

// ---- links, suggestions, recommendations (slice B) ----

export const LINK_RELATION_LABELS: Record<string, string> = { EXPLAINED_BY: "Explained by", PRACTISED_BY: "Practised by", ASSESSED_BY: "Asked in a previous paper" };

export const nodeLinksSchema = z.object({
  documents: z.array(z.object({ link_id: z.string(), id: z.string(), title: z.string() })),
  questions: z.array(z.object({ link_id: z.string(), id: z.string(), prompt: z.string(), kind: z.string(), source_kind: z.string(), relation: z.string() })),
});
export type NodeLinks = z.infer<typeof nodeLinksSchema>;

export const suggestionListSchema = z.object({
  items: z.array(z.object({ kind: z.enum(["document", "question"]), id: z.string(), title: z.string(), matched: z.array(z.string()) })),
  note: z.string(),
});
export type SuggestionList = z.infer<typeof suggestionListSchema>;

export const knowledgeRecsSchema = z.object({
  recommendations: z.array(z.object({ id: z.string(), kind: z.string(), node_id: z.string(), score: z.number(), title: z.string(), reason: z.string() })),
  notes: z.array(z.string()),
});
export type KnowledgeRecs = z.infer<typeof knowledgeRecsSchema>;

// ---- drawing ----

export const LAYOUT = { colWidth: 230, nodeWidth: 190, nodeHeight: 34, rowHeight: 46, pad: 16 } as const;

export interface PlacedNode { id: string; node: KnowledgeNode; x: number; y: number; w: number; h: number }
export interface PlacedEdge { id: string; kind: EdgeKind; status: ReviewStatus; from: string; to: string; d: string }
export interface GraphLayout { nodes: PlacedNode[]; edges: PlacedEdge[]; width: number; height: number; hidden: number }

/**
 * Lays the subject out left to right: the CONTAINS outline sets the column (depth) and row (reading order),
 * and every other live relationship between two drawn nodes is a curve between them. Rejected items are not
 * drawn. Relationships to other subjects' nodes are not drawn (they are listed beside the graph); `hidden`
 * counts them. Pure and deterministic, so it can be tested without a browser.
 */
export function layoutGraph(g: Pick<KnowledgeGraph, "nodes" | "edges">): GraphLayout {
  const { colWidth, nodeWidth, nodeHeight, rowHeight, pad } = LAYOUT;
  const placed = new Map<string, PlacedNode>();
  let row = 0;
  const visit = (it: TreeItem, depth: number) => {
    placed.set(it.node.id, { id: it.node.id, node: it.node, x: pad + depth * colWidth, y: pad + row * rowHeight, w: nodeWidth, h: nodeHeight });
    row++;
    it.children.forEach((c) => visit(c, depth + 1));
  };
  buildTree(g).forEach((r) => visit(r, 0));
  const edges: PlacedEdge[] = [];
  let hidden = 0;
  for (const e of g.edges) {
    if (e.status === "rejected") continue;
    const a = placed.get(e.from_id);
    const b = placed.get(e.to_id);
    if (!a || !b) {
      hidden++;
      continue;
    }
    let d: string;
    if (e.kind === "CONTAINS") {
      const x1 = a.x + a.w, y1 = a.y + a.h / 2, x2 = b.x, y2 = b.y + b.h / 2, mx = (x1 + x2) / 2;
      d = `M${x1},${y1} C${mx},${y1} ${mx},${y2} ${x2},${y2}`;
    } else {
      // Loop out to the right of the narrower column so the curve does not run through the boxes.
      const x1 = a.x + a.w, y1 = a.y + a.h / 2, x2 = b.x + b.w, y2 = b.y + b.h / 2, out = Math.max(x1, x2) + 28;
      d = `M${x1},${y1} C${out},${y1} ${out},${y2} ${x2},${y2}`;
    }
    edges.push({ id: e.id, kind: e.kind, status: e.status, from: e.from_id, to: e.to_id, d });
  }
  const nodes = [...placed.values()];
  const width = Math.max(0, ...nodes.map((n) => n.x + n.w)) + pad + 40;
  const height = pad * 2 + Math.max(row, 1) * rowHeight;
  return { nodes, edges, width, height, hidden };
}
