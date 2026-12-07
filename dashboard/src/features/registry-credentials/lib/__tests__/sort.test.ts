import { describe, expect, it } from "vitest";
import { registryLabel } from "@/features/registry-credentials/lib/registries";
import {
  DEFAULT_REGISTRY_CREDENTIAL_SORT,
  sortRegistryCredentials,
} from "@/features/registry-credentials/lib/sort";
import type { RegistryCredentialView } from "@/features/registry-credentials/types";

function cred(
  id: string,
  overrides: Partial<RegistryCredentialView> = {},
): RegistryCredentialView {
  return {
    id,
    name: id,
    registry: "GITHUB",
    host: "ghcr.io",
    username: "u",
    expiresAt: null,
    status: "active",
    createdByEmail: null,
    createdAt: null,
    updatedAt: null,
    ...overrides,
  };
}

const ids = (rows: RegistryCredentialView[]) => rows.map((r) => r.id);

// w1/222: Render's DataTable sorts its registry credentials by updatedAt,
// descending, first; a header sorts ascending, then descending; a null sorts
// last whichever way.
describe("sortRegistryCredentials", () => {
  it("starts with the most recently updated, a credential with no update last", () => {
    const rows = [
      cred("old", { updatedAt: "2026-01-01T00:00:00Z" }),
      cred("none"),
      cred("new", { updatedAt: "2026-03-01T00:00:00Z" }),
    ];
    expect(
      ids(sortRegistryCredentials(rows, DEFAULT_REGISTRY_CREDENTIAL_SORT)),
    ).toEqual(["new", "old", "none"]);
    expect(
      ids(
        sortRegistryCredentials(rows, {
          key: "updatedAt",
          direction: "ascending",
        }),
      ),
    ).toEqual(["old", "new", "none"]);
  });

  it("sorts names as people read them, numbers by value", () => {
    const rows = [cred("a", { name: "reg-10" }), cred("b", { name: "Reg-9" })];
    expect(
      ids(
        sortRegistryCredentials(rows, { key: "name", direction: "ascending" }),
      ),
    ).toEqual(["b", "a"]);
  });

  it("sorts by the Registry cell's text: Render's label, or a self-hosted host", () => {
    const rows = [
      cred("gar", { registry: "GOOGLE_ARTIFACT" }),
      cred("self", { registry: null, host: "a.example.com" }),
      cred("docker", { registry: "DOCKER" }),
    ];
    expect(registryLabel(rows[1])).toBe("a.example.com");
    expect(
      ids(
        sortRegistryCredentials(rows, {
          key: "registry",
          direction: "ascending",
        }),
      ),
    ).toEqual(["self", "docker", "gar"]);
  });

  it("keeps a credential with no known creator last, then breaks ties by name", () => {
    const rows = [
      cred("nobody"),
      cred("z", { createdByEmail: "ada@example.com" }),
      cred("a", { createdByEmail: "ada@example.com" }),
    ];
    expect(
      ids(
        sortRegistryCredentials(rows, {
          key: "createdByEmail",
          direction: "descending",
        }),
      ),
    ).toEqual(["a", "z", "nobody"]);
  });
});
