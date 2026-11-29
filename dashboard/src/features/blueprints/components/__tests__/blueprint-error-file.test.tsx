import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import { BlueprintErrorFile } from "@/features/blueprints/components/blueprint-error-file";
import { buildBlueprintErrorFileRows } from "@/features/blueprints/lib/error-file-rows";
import { BlueprintFileContentsDocument } from "@/graphql/definitions";
import type { BlueprintValidationError } from "@/features/blueprints/types";

const gateState = vi.hoisted(() => ({ denied: false }));
vi.mock("@/features/capabilities/hooks/use-capability-gate", () => ({
  useCapabilityGate: () => ({
    denied: gateState.denied,
    reason: gateState.denied ? "Restricted" : undefined,
  }),
}));

const queryMock = vi.hoisted(() => ({
  calls: [] as Array<{ document: unknown; options: Record<string, unknown> }>,
  data: undefined as
    | {
        blueprintPreview?: {
          found?: boolean;
          manifest?: string;
          commitId?: string;
        };
      }
    | undefined,
  loading: false,
}));

vi.mock("@apollo/client/react", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@apollo/client/react")>()),
  useQuery: (document: unknown, options: Record<string, unknown>) => {
    queryMock.calls.push({ document, options });
    return {
      data: options.skip ? undefined : queryMock.data,
      loading: options.skip ? false : queryMock.loading,
    };
  },
}));

const BLUEPRINT = {
  id: "exs-1",
  ownerId: "tea-1",
  repo: "https://github.com/bex-co/app",
  branch: "main",
  path: "render.yaml",
};

const MANIFEST = [
  "services:",
  "  - type: web",
  "    name: api",
  "    runtime: rocket",
  "    plan: starter",
].join("\n");

describe("buildBlueprintErrorFileRows", () => {
  it("groups multiple errors on the same line and separates unlocated/out-of-range errors", () => {
    const errors: BlueprintValidationError[] = [
      { code: "E0", error: "top-level error", line: 0, column: 0, path: "" },
      { code: "E1", error: "unsupported runtime", line: 4, column: 14, path: "#/services/0/runtime" },
      { code: "E2", error: "second issue on line 4", line: 4, column: 1, path: "#/services/0" },
      { code: "E3", error: "past end of file", line: 99, column: 1, path: "#/services/9" },
    ];
    const result = buildBlueprintErrorFileRows(MANIFEST, errors);
    expect(result.unlocated.map((e) => e.error)).toEqual([
      "top-level error",
      "past end of file",
    ]);
    expect(result.rows).toHaveLength(5);
    const line4 = result.rows[3];
    expect(line4.kind).toBe("line");
    if (line4.kind === "line") {
      expect(line4.lineNumber).toBe(4);
      expect(line4.errors.map((e) => e.error)).toEqual([
        "unsupported runtime",
        "second issue on line 4",
      ]);
    }
  });

  it("windows context lines with gap rows for manifests over 200 lines", () => {
    const bigManifest = Array.from({ length: 250 }, (_, i) => `line-${i + 1}`).join("\n");
    const result = buildBlueprintErrorFileRows(bigManifest, [
      { code: "E1", error: "bad value", line: 120, column: 1, path: "#/x" },
    ]);
    expect(result.unlocated).toEqual([]);
    expect(result.rows[0]).toEqual({ kind: "gap", fromLine: 1, toLine: 114 });
    expect(result.rows.at(-1)).toEqual({ kind: "gap", fromLine: 126, toLine: 250 });
    const lineRows = result.rows.filter((r) => r.kind === "line");
    expect(lineRows).toHaveLength(11); // 115..125
  });
});

describe("BlueprintErrorFile (w3/m719)", () => {
  beforeEach(() => {
    gateState.denied = false;
    queryMock.calls = [];
    queryMock.data = undefined;
    queryMock.loading = false;
  });

  it("fetches at commitId, marks erroring YAML lines inline, and lists unlocated errors above", () => {
    queryMock.data = {
      blueprintPreview: {
        found: true,
        manifest: MANIFEST,
        commitId: "1234567890abcdef1234567890abcdef12345678",
      },
    };
    render(
      <BlueprintErrorFile
        blueprint={BLUEPRINT}
        commitId="1234567890abcdef1234567890abcdef12345678"
        errors={[
          { code: "", error: "workspace quota reached", line: 0, column: 0, path: "" },
          { code: "", error: "unsupported runtime", line: 4, column: 14, path: "#/services/0/runtime" },
        ]}
      />,
    );

    expect(queryMock.calls[0]?.document).toBe(BlueprintFileContentsDocument);
    expect(queryMock.calls[0]?.options.skip).toBe(false);
    expect(queryMock.calls[0]?.options.variables).toMatchObject({
      repo: BLUEPRINT.repo,
      blueprintId: BLUEPRINT.id,
      commitId: "1234567890abcdef1234567890abcdef12345678",
    });

    // Unlocated error stays in the list above.
    expect(screen.getByText("workspace quota reached")).toBeInTheDocument();

    // YAML table highlights line 4 with its inline error text.
    const viewer = screen.getByTestId("blueprint-error-file");
    const line4Row = viewer.querySelector('tr[data-line="4"]');
    expect(line4Row).toHaveAttribute("data-error-line", "true");
    expect(within(line4Row as HTMLElement).getByText("unsupported runtime")).toBeInTheDocument();

    const line3Row = viewer.querySelector('tr[data-line="3"]');
    expect(line3Row).not.toHaveAttribute("data-error-line");
  });

  it("falls back cleanly to BlueprintErrorList and skips the query when viewer lacks canViewSensitive", () => {
    gateState.denied = true;
    render(
      <BlueprintErrorFile
        blueprint={BLUEPRINT}
        commitId="1234567890abcdef1234567890abcdef12345678"
        errors={[
          { code: "", error: "unsupported runtime", line: 4, column: 14, path: "#/services/0/runtime" },
        ]}
      />,
    );

    expect(queryMock.calls[0]?.options.skip).toBe(true);
    expect(screen.queryByTestId("blueprint-error-file")).toBeNull();
    expect(screen.getByText("unsupported runtime")).toBeInTheDocument();
  });

  it("falls back cleanly to BlueprintErrorList when the commit file cannot be fetched", () => {
    queryMock.data = { blueprintPreview: { found: false, manifest: "" } };
    render(
      <BlueprintErrorFile
        blueprint={BLUEPRINT}
        commitId="1234567890abcdef1234567890abcdef12345678"
        errors={[
          { code: "", error: "unsupported runtime", line: 4, column: 14, path: "#/services/0/runtime" },
        ]}
      />,
    );

    expect(screen.queryByTestId("blueprint-error-file")).toBeNull();
    expect(screen.getByText("unsupported runtime")).toBeInTheDocument();
  });
});
