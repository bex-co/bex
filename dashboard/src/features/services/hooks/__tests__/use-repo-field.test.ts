import { act, renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import {
  useRepoField,
  type FormSource,
} from "@/features/services/hooks/use-repo-field";
import type { RepoView } from "@/features/services/hooks/use-repos";

// Branch and Root Directory, the two fields a link names, have the same rule
// tested in use-source-branch.test.ts. This one holds a group of plain fields.
interface Fields {
  command: string;
  keys: string[];
}
const START: Fields = { command: "", keys: [] };

function repo(name: string): RepoView {
  return {
    id: name.length,
    fullName: `acme/${name}`,
    private: false,
    defaultBranch: "main",
    htmlUrl: `https://github.com/acme/${name}`,
    cloneUrl: `https://github.com/acme/${name}.git`,
    accountLogin: "acme",
  };
}
const OLD = repo("old-app");
const NEW = repo("new-app");

const github = (selectedRepo: RepoView | null = null): FormSource => ({
  tab: "github",
  selectedRepo,
  gitUrl: "",
});
const git = (gitUrl: string): FormSource => ({
  tab: "git",
  selectedRepo: null,
  gitUrl,
});
const IMAGE: FormSource = { ...github(), tab: "image" };
const URL = "https://github.com/acme/app";
const OTHER_URL = "https://github.com/acme/other";

function renderFields(initial: FormSource) {
  const { result, rerender } = renderHook(
    (source: FormSource) => useRepoField(source, { start: START }),
    { initialProps: initial },
  );
  return {
    fields: () => result.current.value,
    set: (patch: Partial<Fields>) =>
      act(() => result.current.update((fields) => ({ ...fields, ...patch }))),
    to: rerender,
  };
}

describe("useRepoField", () => {
  it("starts afresh for another picked repository, for good", () => {
    const form = renderFields(github(OLD));
    form.set({ command: "make" });
    form.to(github({ ...OLD }));
    form.set({ keys: ["A"] });
    expect(form.fields()).toEqual({ command: "make", keys: ["A"] });

    form.to(github(NEW));
    expect(form.fields()).toEqual(START);
    form.to(github(OLD));
    expect(form.fields()).toEqual(START);
  });

  it("starts from nothing on another repository's URL, never from the hidden fields", () => {
    const form = renderFields(git(URL));
    form.set({ command: "make" });
    form.to(git(OTHER_URL));
    expect(form.fields()).toEqual(START);
    form.set({ keys: ["A"] });
    expect(form.fields()).toEqual({ command: "", keys: ["A"] });
  });

  it("keeps the fields while the URL is typed again, half of it another repository's", () => {
    const form = renderFields(git(URL));
    form.set({ command: "make" });
    // Cleared, it names none: the last repository's fields stay, and a change
    // is still for it.
    for (const url of ["", "https://"]) {
      form.to(git(url));
      expect(form.fields().command).toBe("make");
    }
    form.set({ keys: ["A"] });
    form.to(git("https://github.com/acme/ap"));
    expect(form.fields()).toEqual(START);
    form.to(git(`${URL}.git`));
    expect(form.fields()).toEqual({ command: "make", keys: ["A"] });
  });

  it("gives what was set before any source to the first one, on whichever tab", () => {
    const form = renderFields(github());
    form.set({ command: "make" });
    form.to(git(""));
    form.to(git(URL));
    expect(form.fields().command).toBe("make");
    form.set({ keys: ["A"] });
    form.to(git(OTHER_URL));
    expect(form.fields()).toEqual(START);
    form.to(github(NEW));
    expect(form.fields()).toEqual(START);

    const picked = renderFields(git(""));
    picked.set({ command: "make" });
    picked.to(github(OLD));
    expect(picked.fields().command).toBe("make");
    picked.to(github(NEW));
    expect(picked.fields()).toEqual(START);
  });

  it("keeps each tab's fields, whatever is set on another one", () => {
    const form = renderFields(github(OLD));
    form.set({ command: "make" });
    for (const elsewhere of [git(""), git(OTHER_URL), IMAGE]) {
      form.to(elsewhere);
      expect(form.fields().command).toBe("");
      form.set({ keys: ["A"] });
      form.to(github());
      form.to(github(OLD));
      expect(form.fields()).toEqual({ command: "make", keys: [] });
    }
    form.to(IMAGE);
    expect(form.fields().keys).toEqual(["A"]);
  });

  it("starts afresh for a link to its own repository's branch, but keeps what was set before any repository", () => {
    const form = renderFields(git(""));
    form.set({ command: "make" });
    form.to(git(`${URL}/tree/dev`));
    form.to(git(URL));
    expect(form.fields().command).toBe("make");
    form.set({ keys: ["A"] });

    form.to(git(`${URL}/tree/next`));
    form.to(git(URL));
    expect(form.fields()).toEqual(START);
  });
});
