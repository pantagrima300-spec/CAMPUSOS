import { describe, expect, it } from "vitest";
import { layoutGraph, LAYOUT, buildTree, countBytes, describeConfidence, edgeInputSchema, graphImportInputSchema, nodeInputSchema, type KnowledgeGraph, type KnowledgeNode } from "./knowledge";

const node = (id: string, kind: KnowledgeNode["kind"], title: string, status: KnowledgeNode["status"] = "confirmed"): KnowledgeNode =>
  ({ id, subject_id: "s", topic_id: null, kind, title, origin: "student", method: null, confidence: null, status });
const contains = (id: string, from_id: string, to_id: string, status: "suggested" | "confirmed" | "rejected" = "confirmed") =>
  ({ id, from_id, to_id, kind: "CONTAINS" as const, origin: "student" as const, method: null, confidence: null, status });

describe("knowledge contracts", () => {
  it("builds the outline from live CONTAINS edges only", () => {
    const g: Pick<KnowledgeGraph, "nodes" | "edges"> = {
      nodes: [node("u", "unit", "Unit 1"), node("t2", "topic", "Strings"), node("t1", "topic", "Arrays"), node("s", "subtopic", "Indexing", "suggested"), node("x", "topic", "Gone", "rejected"), node("lone", "concept", "Memory")],
      edges: [contains("1", "u", "t1"), contains("2", "u", "t2"), contains("3", "t1", "s", "suggested"), contains("4", "u", "x")],
    };
    const tree = buildTree(g);
    expect(tree.map((t) => t.node.title)).toEqual(["Unit 1", "Memory"]); // units first; rejected nodes never appear
    expect(tree[0]!.children.map((c) => c.node.title)).toEqual(["Arrays", "Strings"]);
    expect(tree[0]!.children[0]!.children[0]!.placementStatus).toBe("suggested");
  });
  it("ignores rejected placements", () => {
    const tree = buildTree({ nodes: [node("u", "unit", "U"), node("t", "topic", "T")], edges: [contains("1", "u", "t", "rejected")] });
    expect(tree.map((t) => t.node.title)).toEqual(["U", "T"]);
  });
  it("validates inputs like the server", () => {
    expect(nodeInputSchema.safeParse({ subject_id: "s", kind: "topic", title: "  " }).success).toBe(false);
    expect(nodeInputSchema.safeParse({ subject_id: "s", kind: "chapter", title: "a" }).success).toBe(false);
    expect(edgeInputSchema.safeParse({ from_id: "a", to_id: "a", kind: "REQUIRES" }).success).toBe(false);
    expect(edgeInputSchema.safeParse({ from_id: "a", to_id: "b", kind: "REQUIRES" }).success).toBe(true);
    expect(graphImportInputSchema.safeParse({ subject_id: "s", text: "  \n" }).success).toBe(false);
    expect(graphImportInputSchema.safeParse({ subject_id: "s", text: "é".repeat(40000) }).success).toBe(false); // 80,000 bytes
    expect(countBytes("aé€😀")).toBe(1 + 2 + 3 + 4);
  });
  it("describes confidence without implying a probability", () => {
    expect(describeConfidence(0.9)).toBe("clear heading");
    expect(describeConfidence(0.5)).toBe("plain line");
    expect(describeConfidence(null)).toBe("");
  });

  it("lays out the outline left to right and draws live relationships between drawn nodes only", () => {
    const g: Pick<KnowledgeGraph, "nodes" | "edges"> = {
      nodes: [node("u", "unit", "Unit 1"), node("a", "topic", "Arrays"), node("p", "topic", "Pointers"), node("x", "topic", "Gone", "rejected")],
      edges: [
        contains("1", "u", "a"), contains("2", "u", "p"),
        { id: "r1", from_id: "a", to_id: "p", kind: "REQUIRES", origin: "student", method: null, confidence: null, status: "confirmed" },
        { id: "r2", from_id: "a", to_id: "outside", kind: "RELATED_TO", origin: "student", method: null, confidence: null, status: "confirmed" },
        { id: "r3", from_id: "p", to_id: "a", kind: "RELATED_TO", origin: "student", method: null, confidence: null, status: "rejected" },
      ],
    };
    const l = layoutGraph(g);
    const by = Object.fromEntries(l.nodes.map((n) => [n.id, n]));
    expect(l.nodes.map((n) => n.id)).toEqual(["u", "a", "p"]); // reading order, rejected node absent
    expect(by.u!.x).toBe(LAYOUT.pad);
    expect(by.a!.x).toBe(LAYOUT.pad + LAYOUT.colWidth);
    expect(by.p!.y - by.a!.y).toBe(LAYOUT.rowHeight);
    expect(l.edges.map((e) => e.id)).toEqual(["1", "2", "r1"]); // rejected edge not drawn
    expect(l.hidden).toBe(1); // the edge to a node outside this subject
    expect(l.width).toBeGreaterThan(by.a!.x + by.a!.w);
    expect(layoutGraph(g)).toEqual(l); // deterministic
    expect(layoutGraph({ nodes: [], edges: [] })).toMatchObject({ nodes: [], edges: [], hidden: 0 });
  });
});
