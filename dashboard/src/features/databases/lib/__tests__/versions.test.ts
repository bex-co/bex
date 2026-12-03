import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import {
  DEFAULT_POSTGRES_VERSION,
  POSTGRES_VERSIONS,
} from "@/features/databases/lib/versions";

// The create form's versions are the API server's: Database.spec.version's
// enum and the default major both live in lego/types, and a form that lists a
// major the CRD refuses, or preselects one the API does not default to, only
// fails once someone submits it.
const source = readFileSync(
  `${process.cwd()}/../lego/types/v1alpha1/database_types.go`,
  "utf8",
);

describe("the PostgreSQL versions the create form offers", () => {
  it("are the CRD's permitted majors, newest first", () => {
    const marker = source.match(
      /\+kubebuilder:validation:Enum=((?:"\d+";?)+)\n\s*Version string/,
    );
    expect(marker, "DatabaseSpec.Version's enum marker").not.toBeNull();
    const permitted = [...marker![1].matchAll(/"(\d+)"/g)].map(([, v]) => v);
    expect(permitted.length).toBeGreaterThan(0);
    expect([...POSTGRES_VERSIONS]).toEqual([...permitted].reverse());
  });

  it("preselect the API's default major, which is 18 and not the newest", () => {
    const declared = source.match(/const DefaultPostgresVersion = "(\d+)"/);
    expect(declared, "DefaultPostgresVersion").not.toBeNull();
    expect(DEFAULT_POSTGRES_VERSION).toBe(declared![1]);
    expect(DEFAULT_POSTGRES_VERSION).toBe("18");
    expect(POSTGRES_VERSIONS[0]).toBe("19");
    expect(POSTGRES_VERSIONS).toContain(DEFAULT_POSTGRES_VERSION);
  });
});
