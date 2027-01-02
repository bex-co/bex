import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { RepoView } from "@/features/services/hooks/use-repos";

// Names the availability check reports taken, each with its free suggestion.
const takenNames = new Map<string, string>();
vi.mock("@/features/services/hooks/use-service-name-availability", () => ({
  useServiceNameAvailability: (name: string) => {
    const suggestion = takenNames.get(name) ?? null;
    return { taken: suggestion !== null, suggestion, checking: false };
  },
}));

import { useServiceNameDraft } from "@/features/services/hooks/use-service-name-draft";

function repo(fullName: string): RepoView {
  return {
    id: fullName.length,
    fullName,
    private: false,
    defaultBranch: "main",
    htmlUrl: `https://github.com/${fullName}`,
    cloneUrl: `https://github.com/${fullName}.git`,
    accountLogin: fullName.split("/")[0],
  };
}

type Source = Parameters<typeof useServiceNameDraft>[0];

const EMPTY: Source = {
  tab: "github",
  selectedRepo: null,
  gitUrl: "",
  image: "",
};

function renderDraft(initial: Source = EMPTY) {
  return renderHook((source: Source) => useServiceNameDraft(source), {
    initialProps: initial,
  });
}

beforeEach(() => {
  takenNames.clear();
});

describe("useServiceNameDraft", () => {
  it("fills the name from a picked repository", () => {
    const { result, rerender } = renderDraft();
    expect(result.current.name).toBe("");

    rerender({ ...EMPTY, selectedRepo: repo("acme/web-frontend") });
    expect(result.current.name).toBe("web-frontend");
  });

  it("fills from a repository already picked on the first render", () => {
    const { result } = renderDraft({
      ...EMPTY,
      selectedRepo: repo("acme/api-service"),
    });
    expect(result.current.name).toBe("api-service");
  });

  it("fills from a Git URL and from an image", () => {
    const { result, rerender } = renderDraft();
    rerender({
      ...EMPTY,
      tab: "git",
      gitUrl: "https://example.com/acme/Docs.git",
    });
    expect(result.current.name).toBe("docs");

    rerender({ ...EMPTY, tab: "image", image: "ghcr.io/acme/worker:1.2" });
    expect(result.current.name).toBe("worker");
  });

  it("keeps a typed name while its repository stays, and an emptied one empty", () => {
    const git = (gitUrl: string): Source => ({ ...EMPTY, tab: "git", gitUrl });
    const { result, rerender } = renderDraft(git("https://example.com/a/docs"));
    act(() => result.current.editName("my-docs"));
    rerender(git("https://example.com/a/docs.git"));
    expect(result.current.name).toBe("my-docs");

    act(() => result.current.editName(""));
    expect(result.current.name).toBe("");
    rerender(git("https://example.com/a/docs"));
    expect(result.current.name).toBe("");
    act(() => result.current.editName("a"));
    expect(result.current.name).toBe("a");

    act(() => result.current.editName(""));
    rerender(git("https://example.com/a/wiki"));
    expect(result.current.name).toBe("wiki");
  });

  // w3-routine/389: at the last letter the whole name came back.
  it("lets the proposed name be erased letter by letter, its free form included", () => {
    takenNames.set("web", "web-2");
    const { result, rerender } = renderDraft({
      ...EMPTY,
      selectedRepo: repo("acme/web"),
    });
    for (const left of ["web-", "web", "we", "w", ""]) {
      act(() => result.current.editName(left));
      expect(result.current.name).toBe(left);
    }
    expect(result.current.nameValid).toBe(false);

    // Nor does a tab without a source bring it back.
    rerender({ ...EMPTY, tab: "git" });
    expect(result.current.name).toBe("");
    rerender({ ...EMPTY, selectedRepo: repo("acme/web") });
    expect(result.current.name).toBe("");
  });

  it("fills a name emptied before there was a source from the first one", () => {
    const { result, rerender } = renderDraft();
    act(() => result.current.editName("x"));
    act(() => result.current.editName(""));
    expect(result.current.name).toBe("");
    rerender({ ...EMPTY, selectedRepo: repo("acme/web-frontend") });
    expect(result.current.name).toBe("web-frontend");
  });

  it("keeps a name emptied while its image was checked", () => {
    const image = (imageDeployable: boolean): Source => ({
      ...EMPTY,
      tab: "image",
      image: "acme/web:1",
      imageDeployable,
    });
    const { result, rerender } = renderDraft(image(false));
    expect(result.current.name).toBe("web");
    act(() => result.current.editName("w"));
    act(() => result.current.editName(""));
    rerender(image(true));
    expect(result.current.name).toBe("");
  });

  // w3-routine/332: Render's form starts afresh for another repository, its
  // Name included.
  it("fills in another repository's name over a typed one", () => {
    const { result, rerender } = renderDraft({
      ...EMPTY,
      selectedRepo: repo("acme/web-frontend"),
    });
    act(() => result.current.editName("my-web"));
    rerender({ ...EMPTY, selectedRepo: repo("acme/api-service") });
    expect(result.current.name).toBe("api-service");
  });

  // w3-routine/334
  it("fills in another image's or Build Source's name over a typed one, and keeps it for another tag", () => {
    const image = (name: string): Source => ({
      ...EMPTY,
      tab: "image",
      image: name,
    });
    const { result, rerender } = renderDraft(image("acme/web:1"));
    act(() => result.current.editName("typed"));
    rerender(image("acme/web:2"));
    expect(result.current.name).toBe("typed");
    rerender(image("acme/worker:1"));
    expect(result.current.name).toBe("worker");

    const linked = (id: string): Source => ({
      ...EMPTY,
      tab: "build-source",
      buildSourceId: id,
      selectedBuildSource: {
        id,
        name: `name of ${id}`,
        source: "",
        kind: "git",
        nativeRuntime: null,
      },
    });
    rerender(linked("bds-old"));
    act(() => result.current.editName("typed"));
    rerender(linked("bds-new"));
    expect(result.current.name).toBe("name of bds-new");
  });

  it("swaps a taken auto-filled name for the free suggestion, never a typed one", () => {
    takenNames.set("web-frontend", "web-frontend-2");
    const { result, rerender } = renderDraft();

    rerender({ ...EMPTY, selectedRepo: repo("acme/web-frontend") });
    expect(result.current.name).toBe("web-frontend-2");

    act(() => result.current.editName("web-frontend"));
    expect(result.current.name).toBe("web-frontend");
    expect(result.current.nameTaken).toBe(true);
    expect(result.current.nameSuggestion).toBe("web-frontend-2");
  });

  // w6/465: two names are one only when typed the same, so availability is
  // checked for the name itself, not the resource name bex-api derives.
  it("checks the availability of the name as typed", () => {
    takenNames.set("my-api", "my-api-1");
    const { result } = renderDraft();

    act(() => result.current.editName("  My API "));
    expect(result.current.nameValid).toBe(true);
    expect(result.current.resourceName).toBe("my-api");
    expect(result.current.resourceNamePreview).toBe("my-api");
    expect(result.current.nameTaken).toBe(false);

    act(() => result.current.editName("my-api"));
    expect(result.current.nameTaken).toBe(true);
    expect(result.current.nameSuggestion).toBe("my-api-1");
    expect(result.current.resourceName).toBe("my-api");
    expect(result.current.resourceNamePreview).toBeNull();
  });

  // As on Render (w5/m118 reversed w8/049).
  it("accepts a name shaped like a resource ID", () => {
    const { result } = renderDraft();

    act(() => result.current.editName("srv-abcdefghij0123456789"));
    expect(result.current.nameValid).toBe(true);
    expect(result.current.resourceName).toBe("srv-abcdefghij0123456789");
  });
});
