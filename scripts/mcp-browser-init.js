// .mcp.json's Playwright MCP server runs this in every page before the page's
// own scripts. The server hides that its browser is automated, and the
// dashboard's Google Analytics leaves out only the visits that show it
// (dashboard/src/common/lib/google-analytics.ts), so without this each QA hunt
// counts as a visitor.
Object.defineProperty(navigator, "webdriver", { get: () => true });
