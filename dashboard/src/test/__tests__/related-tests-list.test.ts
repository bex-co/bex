// @vitest-environment node
import { execFile } from "node:child_process";
import { resolve } from "node:path";
import { promisify } from "node:util";
import { describe, expect, it } from "vitest";

// Ship gate 3 lists the tests a push can reach with `vitest list --filesOnly`,
// the push's files in BEX_VITEST_RELATED, and runs that list (w22/163). vitest
// 5's `related` follows the setup files too, which reach status.ts, every
// locale and about 120 other files, so the list leaves them out
// (vitest.config.ts): with them, a change to status.ts selected all 1,268 test
// files. A vitest upgrade that follows them some other way, or a list that
// drops BEX_VITEST_RELATED, selects every test again and fails here.

const dashboard = resolve(import.meta.dirname, "../../..");

async function listRelated(file: string): Promise<string[]> {
  // The child is a vitest of its own, not a worker of this run.
  const env = Object.fromEntries(
    Object.entries(process.env).filter(([key]) => !key.startsWith("VITEST")),
  );
  const { stdout } = await promisify(execFile)(
    process.execPath,
    [
      resolve(dashboard, "node_modules/vitest/vitest.mjs"),
      "list",
      "--filesOnly",
    ],
    {
      cwd: dashboard,
      env: { ...env, BEX_VITEST_RELATED: file },
      maxBuffer: 16 * 1024 * 1024,
    },
  );
  return stdout.split("\n").filter(Boolean);
}

describe("the ship gate's list of related tests (w22/163)", () => {
  it("names the tests that import a file, not every test the setup files run", async () => {
    const listed = await listRelated("src/features/services/lib/status.ts");
    expect(listed).toContain(
      "src/features/services/lib/__tests__/status.test.ts",
    );
    // Imports only ./git-url: the setup files are its one way to status.ts.
    expect(listed).not.toContain("src/common/lib/utils/git-url.test.ts");
  }, 180_000);
});
