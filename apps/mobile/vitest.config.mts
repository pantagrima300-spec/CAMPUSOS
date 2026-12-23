import { defineConfig } from "vitest/config";

// Logic tests only (session, token handling). They run in plain Node with the
// keystore mocked. Screen/component tests need a React Native runtime; see docs/testing.md.
export default defineConfig({
  test: { environment: "node", include: ["src/**/*.test.ts"] },
});
