/** The workspace's default log destination. The token is never read back: `hasToken` says one is stored. */
export interface LogStreamDefaultView {
  endpoint: string;
  /** Render's `preview` (`send` or `drop`), kept as stored when the default is saved. */
  preview: string;
  hasToken: boolean;
}

/**
 * The resource an override is for, as Render's row names it
 * (`resource {id name type subtype}`, w22/081).
 */
export interface LogStreamResourceView {
  id: string;
  name: string;
  /** Render's type: `SERVER`, `CRON_JOB`, `POSTGRES` (a read replica too) or `REDIS`. */
  type: string;
  /** A `SERVER`'s kind (`web`, `pserv`, `worker`, `static`); null for any other type. */
  subtype: string | null;
}

/** One resource's override: `drop` stops its lines, `send` redirects them to `endpoint`. */
export interface LogStreamOverrideView {
  resourceId: string;
  setting: "send" | "drop";
  endpoint: string;
  hasToken: boolean;
  resource: LogStreamResourceView;
}

/** What the workspace's plan lets a service override (Render's `ownerLogStreamEligability`). */
export interface LogStreamEligibilityView {
  canDrop: boolean;
  canRedirect: boolean;
}
