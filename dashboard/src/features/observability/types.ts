/** The workspace's default log destination. The token is never read back: `hasToken` says one is stored. */
export interface LogStreamDefaultView {
  endpoint: string;
  /** Render's `preview` (`send` or `drop`), kept as stored when the default is saved. */
  preview: string;
  hasToken: boolean;
}

/** One resource's override: `drop` stops its lines, `send` redirects them to `endpoint`. */
export interface LogStreamOverrideView {
  resourceId: string;
  setting: "send" | "drop";
  endpoint: string;
  hasToken: boolean;
}

/** What the workspace's plan lets a service override (Render's `ownerLogStreamEligability`). */
export interface LogStreamEligibilityView {
  canDrop: boolean;
  canRedirect: boolean;
}
