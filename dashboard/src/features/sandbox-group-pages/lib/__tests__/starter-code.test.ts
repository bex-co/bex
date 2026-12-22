import { describe, expect, it } from "vitest";
import {
  cliCreateSandbox,
  sdkRestoreSnapshot,
  sdkStartFromImage,
  type SdkLanguage,
} from "../starter-code";

const target = {
  apiBaseUrl: "https://api.bex.co",
  workspaceId: "tea-1",
  sandboxGroupId: "sbg-1",
};

// Names a workspace member may give an image: bex-api refuses control
// characters and line separators, and nothing else.
const NAMES = [
  'x";y();//',
  "it's \\ done",
  "a $(b) `c` ; d | e",
  'say "quoted"',
];

/** The value the generated `<prefix>…<suffix>` line assigns, read as JSON. */
function assigned(code: string, prefix: string, suffix = ""): unknown {
  const line = code.split("\n").find((l) => l.startsWith(prefix));
  expect(line, `no line starts with ${prefix}`).toBeDefined();
  const rest = line!.slice(prefix.length);
  expect(rest.endsWith(suffix)).toBe(true);
  return JSON.parse(rest.slice(0, rest.length - suffix.length));
}

describe("starter code keeps every server value inside its literal", () => {
  it("leaves plain values as they were", () => {
    expect(cliCreateSandbox("sbg-1", "agent-runtime")).toBe(
      "bex sandboxes create --image agent-runtime --group sbg-1 --wait",
    );
    const js = sdkStartFromImage("typescript", {
      ...target,
      imageName: "agent-runtime",
    });
    expect(js).toContain('const IMAGE_NAME = "agent-runtime";');
    expect(js).toContain(
      `ownerId: WORKSPACE_ID, baseUrl: "https://api.bex.co"`,
    );
  });

  it.each(NAMES)("an image name is one JavaScript string: %s", (name) => {
    const js = sdkStartFromImage("typescript", { ...target, imageName: name });
    expect(assigned(js, "const IMAGE_NAME = ", ";")).toBe(name);
  });

  it.each(NAMES)("an image name is one Python string: %s", (name) => {
    const py = sdkStartFromImage("python", { ...target, imageName: name });
    expect(assigned(py, "IMAGE_NAME = ")).toBe(name);
  });

  it.each<SdkLanguage>(["typescript", "python"])(
    "a version's comment stays one line in %s",
    (language) => {
      const plain = sdkStartFromImage(language, {
        ...target,
        imageName: "agent-runtime",
        versionId: "sbv-1",
      });
      const odd = sdkStartFromImage(language, {
        ...target,
        imageName: "a\nb\u2028c\rd",
        versionId: "sbv-1",
      });
      expect(odd.split("\n")).toHaveLength(plain.split("\n").length);
      expect(odd).not.toMatch(/[\r\u2028\u2029]/);
    },
  );

  it("an image name is one shell word", () => {
    expect(cliCreateSandbox("sbg-1", "a'b; c")).toBe(
      "bex sandboxes create --image 'a'\\''b; c' --group sbg-1 --wait",
    );
    expect(cliCreateSandbox("sbg-1", "$(id)")).toBe(
      "bex sandboxes create --image '$(id)' --group sbg-1 --wait",
    );
  });

  it("every id of a snapshot's starter code is a literal", () => {
    const js = sdkRestoreSnapshot("typescript", {
      ...target,
      snapshotId: 'snp-1", x: "y',
    });
    expect(assigned(js, "  snapshotId: ", ",")).toBe('snp-1", x: "y');
  });
});
