import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { CreateSecretFileEditor } from "../create-secret-file-editor";

// Render's create form describes Secret Files with the same card as the
// Environment page: during builds and at runtime by default, during builds for
// a static site or a build source, at runtime for an image or a build
// source's service (index-cUtRrPdm.js, read 2026-12-01). bex's create form
// said only "Mounted read-only under /etc/secrets from the first deploy"
// (w4/m738).
describe("CreateSecretFileEditor description (w4/m738)", () => {
  it.each([
    ["default", "during builds and at runtime"],
    ["build-time-only", "during builds"],
    ["run-time-only", "at runtime"],
  ] as const)("%s says Access %s", (access, when) => {
    render(
      <CreateSecretFileEditor rows={[]} onChange={() => {}} access={access} />,
    );
    expect(
      screen.getByText(
        `Store plaintext files containing secret data (such as a .env file or a private key). Access ${when} from your app's root, or from /etc/secrets/<filename>.`,
      ),
    ).toBeInTheDocument();
  });
});
