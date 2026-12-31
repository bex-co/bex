import { act, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { FormSource } from "@/features/services/hooks/use-repo-field";

const asked = vi.fn((_question: { repo: string }) => null);
vi.mock("@/features/services/hooks/use-repo-runtime-detection", () => ({
  useRepoRuntimeDetection: (question: { repo: string }) => asked(question),
}));

import { useBuildRuntimeFields } from "@/features/services/hooks/use-build-runtime-fields";

const git = (gitUrl: string, more?: Partial<FormSource>): FormSource => ({
  tab: "git",
  selectedRepo: null,
  gitUrl,
  ...more,
});
const URL = "https://github.com/acme/app";

function render(source: FormSource, hasRuntime?: boolean) {
  const { result } = renderHook(() =>
    useBuildRuntimeFields(source, { branch: "", rootDir: "", hasRuntime }),
  );
  return result;
}

describe("the repository useBuildRuntimeFields asks about", () => {
  it.each([
    ["a whole URL", git(` ${URL} `), URL],
    [
      "another spelling",
      git("git@github.com:acme/app.git"),
      "git@github.com:acme/app.git",
    ],
    ["no URL", git(""), ""],
    ["an account alone", git("https://github.com/acme/"), ""],
    ["not a URL", git("acme/app"), ""],
    ["a link the form has not read", git(`${URL}/tree/dev/api`), ""],
    ["a link being read", git(URL, { linkReading: true }), ""],
    ["a file's page", git(`${URL}/blob/main/app.py`), ""],
    [
      "an image, whatever URL the other tab holds",
      git(URL, { tab: "image" }),
      "",
    ],
    ["a Build Source", git(URL, { tab: "build-source" }), ""],
    ["a tab with nothing picked", git(URL, { tab: "github" }), ""],
  ])("is right for %s", (_name, source, repo) => {
    render(source);
    expect(asked).toHaveBeenLastCalledWith(expect.objectContaining({ repo }));
  });

  it("is none for a static site", () => {
    render(git(URL), false);
    expect(asked).toHaveBeenLastCalledWith(
      expect.objectContaining({ repo: "" }),
    );
  });
});

// Render's forms keep a command the customer touched when the language changes
// (FieldWithLabel, NewArtifactSource).
describe("useBuildRuntimeFields choosing a runtime", () => {
  it("brings its own commands, but for one the customer typed", () => {
    const form = render(git(URL));
    act(() => form.current.setRuntime("python"));
    expect(form.current).toMatchObject({
      buildCommand: "pip install -r requirements.txt",
      startCommand: "gunicorn app:app",
    });
    act(() => form.current.setBuildCommand("make"));
    act(() => form.current.setRuntime("ruby"));
    expect(form.current).toMatchObject({
      runtime: "ruby",
      buildCommand: "make",
      startCommand: "bundle exec puma",
    });
    act(() => form.current.setStartCommand(""));
    act(() => form.current.setRuntime("go"));
    expect(form.current).toMatchObject({
      buildCommand: "make",
      startCommand: "",
    });
  });

  it("carries no start command and no Dockerfile path between a native build and Docker's", () => {
    const form = render(git(URL));
    act(() => form.current.setStartCommand("node server.js"));
    act(() => form.current.setRuntime("docker"));
    expect(form.current.startCommand).toBe("");
    act(() => form.current.setStartCommand("serve"));
    act(() => form.current.setDockerfilePath("web/Dockerfile"));
    act(() => form.current.setRuntime("node"));
    expect(form.current).toMatchObject({
      buildCommand: "npm install",
      startCommand: "npm start",
      dockerfilePath: "",
    });
  });
});
