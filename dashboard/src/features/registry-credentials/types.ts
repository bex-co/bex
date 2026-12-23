// bex-native projection of a registry credential row, mapped from bex-api's
// GraphQL RegistryCredential (backend/internal/registrycreds/graphql.go).
// Never carries a secret — the server's read queries don't have one to send.

import type { RenderRegistry } from "@/features/registry-credentials/lib/registries";

export interface RegistryCredentialView {
  id: string;
  /** Human display label; defaults to the host or registry when left blank. */
  name: string;
  /** Render's enum; null for a self-hosted registry (w4/m670). */
  registry: RenderRegistry | null;
  /** The one host this credential authenticates to, e.g. "ghcr.io"; "" for a
   *  Google Artifact or ECR credential that serves every host of its registry
   *  (w27/m1136). */
  host: string;
  username: string;
  /** RFC3339, or null when the credential never expires. */
  expiresAt: string | null;
  /** "active" | "expiring_soon" | "expired" (w2/m14/t007). */
  status: string;
  /** Who added it (Render's createdByEmail, w1/m756); null when no person is
   *  known (an API key, or a credential from before it was recorded). */
  createdByEmail: string | null;
  createdAt: string | null;
  /** When it last changed (Render's Updated column, w1/222); null when the
   *  read did not ask. */
  updatedAt: string | null;
}
