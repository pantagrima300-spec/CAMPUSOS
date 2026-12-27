import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

describe("index.html and the production Content-Security-Policy", () => {
  const html = readFileSync(resolve(__dirname, "../../index.html"), "utf8");

  it("has no inline scripts", () => {
    const inline = [...html.matchAll(/<script\b([^>]*)>([\s\S]*?)<\/script>/gi)].filter(
      ([, attrs, body]) => !/\bsrc\s*=/.test(attrs ?? "") && (body ?? "").trim() !== "",
    );
    expect(inline).toHaveLength(0);
  });

  it("has no inline event handlers or javascript: URLs", () => {
    expect(html).not.toMatch(/\son[a-z]+\s*=/i);
    expect(html).not.toMatch(/javascript:/i);
  });

  it("keeps the theme script available to the page", () => {
    expect(html).toContain('src="/theme-init.js"');
    expect(readFileSync(resolve(__dirname, "../../public/theme-init.js"), "utf8")).toContain("campusos.theme");
  });
});
