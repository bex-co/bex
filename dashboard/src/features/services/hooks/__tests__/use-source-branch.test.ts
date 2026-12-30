import { act, renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { RepoView } from "@/features/services/hooks/use-repos";
import {
  useSourceBranch,
  useSourceBranchAndFolder,
} from "@/features/services/hooks/use-source-branch";

type Source = Parameters<typeof useSourceBranch>[0];

function repo(name: string, defaultBranch: string): RepoView {
  return {
    id: name.length,
    fullName: `acme/${name}`,
    private: false,
    defaultBranch,
    htmlUrl: `https://github.com/acme/${name}`,
    cloneUrl: `https://github.com/acme/${name}.git`,
    accountLogin: "acme",
  };
}
const OLD = repo("old-app", "master");
const NEW = repo("new-app", "main");

const GITHUB: Source = { tab: "github", selectedRepo: null, gitUrl: "" };
const git = (gitUrl: string): Source => ({
  tab: "git",
  selectedRepo: null,
  gitUrl,
});

function renderBranch(initial: Source) {
  const { result, rerender } = renderHook(useSourceBranch, {
    initialProps: initial,
  });
  return {
    branch: () => result.current.branch,
    type: (branch: string) => act(() => result.current.setBranch(branch)),
    fill: (url: string, branch: string) =>
      act(() => result.current.fillBranch(url, branch)),
    to: rerender,
  };
}

describe("useSourceBranch on the GitHub tab", () => {
  it("takes each picked repository's default branch", () => {
    const form = renderBranch(GITHUB);
    expect(form.branch()).toBe("");
    form.to({ ...GITHUB, selectedRepo: OLD });
    expect(form.branch()).toBe("master");
    form.to({ ...GITHUB, selectedRepo: NEW });
    expect(form.branch()).toBe("main");
  });

  it("drops a typed branch with its repository, and keeps it through a refresh of the list", () => {
    const form = renderBranch({ ...GITHUB, selectedRepo: OLD });
    form.type("dev");
    form.to({ ...GITHUB, selectedRepo: { ...OLD } });
    expect(form.branch()).toBe("dev");

    form.to({ ...GITHUB, selectedRepo: NEW });
    expect(form.branch()).toBe("main");
    form.to({ ...GITHUB, selectedRepo: OLD });
    expect(form.branch()).toBe("master");
  });

  it("keeps a cleared branch empty, so the default is not written back", () => {
    const form = renderBranch({ ...GITHUB, selectedRepo: OLD });
    form.type("");
    expect(form.branch()).toBe("");
  });

  it("gives a branch typed before any repository to the first one alone", () => {
    const form = renderBranch(GITHUB);
    form.type("dev");
    form.to({ ...GITHUB, selectedRepo: OLD });
    expect(form.branch()).toBe("dev");
    form.to({ ...GITHUB, selectedRepo: NEW });
    expect(form.branch()).toBe("main");
  });

  it("takes the default after a branch was typed and removed before any repository", () => {
    const form = renderBranch(GITHUB);
    form.type("d");
    form.type("");
    form.to({ ...GITHUB, selectedRepo: OLD });
    expect(form.branch()).toBe("master");
  });
});

describe("useSourceBranch on the Public Git tab", () => {
  const URL = "https://github.com/acme/app";

  it.each([
    `${URL}.git`,
    `${URL}/`,
    ` ${URL} `,
    "https://github.com/Acme/App",
    "git@github.com:acme/app.git",
  ])("keeps a typed branch for the same repository spelled %j", (spelling) => {
    const form = renderBranch(git(URL));
    form.type("dev");
    // What typing ".git" passes through names another repository.
    form.to(git(`${URL}.gi`));
    expect(form.branch()).toBe("");
    form.to(git(spelling));
    expect(form.branch()).toBe("dev");
  });

  it("keeps each tab's branch while the other tab is open", () => {
    const form = renderBranch(git(URL));
    form.type("dev");
    form.to({ ...GITHUB, gitUrl: URL, selectedRepo: OLD });
    expect(form.branch()).toBe("master");
    form.type("next");
    form.to({ ...git(URL), selectedRepo: OLD });
    expect(form.branch()).toBe("dev");
    form.to({ ...GITHUB, gitUrl: URL, selectedRepo: OLD });
    expect(form.branch()).toBe("next");
  });

  it("holds no branch on a source without one, and brings it back", () => {
    const form = renderBranch(git(URL));
    form.type("dev");
    form.to({ ...git(URL), tab: "image" });
    form.type("ignored");
    expect(form.branch()).toBe("");
    form.to(git(URL));
    expect(form.branch()).toBe("dev");
  });

  it("keeps a branch typed before the URL while the URL is typed", () => {
    const form = renderBranch(git(""));
    form.type("dev");
    for (const url of ["https://", "https://github.com/a", URL]) {
      form.to(git(url));
      expect(form.branch()).toBe("dev");
    }
    form.fill(URL, "main");
    expect(form.branch()).toBe("dev");
  });

  it("goes back to blank for a plain URL after a link to a branch", () => {
    const form = renderBranch(git(`${URL}/tree/ag/test-branch`));
    form.to(git(URL));
    form.fill(URL, "ag/test-branch");
    expect(form.branch()).toBe("ag/test-branch");
    form.to(git("https://github.com/acme/other"));
    expect(form.branch()).toBe("");
  });

  it("takes a link's branch over one typed before it, not over one typed after", () => {
    const form = renderBranch(git(URL));
    form.type("dev");
    form.to(git(`${URL}/tree/release`));
    form.to(git(URL));
    expect(form.branch()).toBe("");
    form.fill(URL, "release");
    expect(form.branch()).toBe("release");

    form.to(git(`${URL}/tree/other`));
    form.to(git(URL));
    form.type("mine");
    form.fill(URL, "other");
    expect(form.branch()).toBe("mine");
  });

  it("opens on the page address's branch, for its repository only", () => {
    const form = renderBranch({ ...git(URL), linkedBranch: "feature/x/web" });
    expect(form.branch()).toBe("feature/x/web");
    form.fill(URL, "feature/x");
    expect(form.branch()).toBe("feature/x");
    form.to(git("https://github.com/acme/other"));
    expect(form.branch()).toBe("");
  });
});

describe("useSourceBranchAndFolder", () => {
  const URL = "https://github.com/acme/app";

  function renderFolder(initial: Source) {
    const { result, rerender } = renderHook(useSourceBranchAndFolder, {
      initialProps: initial,
    });
    return {
      fields: () => [result.current.branch, result.current.rootDir],
      typeFolder: (rootDir: string) =>
        act(() => result.current.setRootDir(rootDir)),
      typeBranch: (branch: string) =>
        act(() => result.current.setBranch(branch)),
      read: (repo: string, branch: string, rootDir: string) =>
        act(() =>
          result.current.fillFromPage({ repo, branch, rootDir, file: false }),
        ),
      to: rerender,
    };
  }

  it("drops a typed folder with its picked repository, and keeps it for the same one", () => {
    const form = renderFolder({ ...GITHUB, selectedRepo: OLD });
    expect(form.fields()).toEqual(["master", ""]);
    form.typeFolder("apps/web");
    form.to({ ...GITHUB, selectedRepo: { ...OLD } });
    expect(form.fields()).toEqual(["master", "apps/web"]);

    form.to({ ...GITHUB, selectedRepo: NEW });
    expect(form.fields()).toEqual(["main", ""]);
    form.to({ ...GITHUB, selectedRepo: OLD });
    expect(form.fields()).toEqual(["master", ""]);
  });

  it("keeps a typed folder through a change of tab, and never gives it to the other tab's repository", () => {
    const form = renderFolder(git(URL));
    form.typeFolder("apps/web");
    form.to({ ...GITHUB, gitUrl: URL, selectedRepo: NEW });
    expect(form.fields()).toEqual(["main", ""]);
    form.to({ ...git(URL), tab: "image" });
    expect(form.fields()).toEqual(["", ""]);
    form.to(git(`${URL}.git`));
    expect(form.fields()).toEqual(["", "apps/web"]);
  });

  it("takes a link's folder, or its lack of one, over what was typed before the link", () => {
    const form = renderFolder(git(URL));
    form.typeFolder("apps/web");
    form.to(git(`${URL}/tree/dev/apps/api`));
    form.to(git(URL));
    form.read(URL, "dev", "apps/api");
    expect(form.fields()).toEqual(["dev", "apps/api"]);

    form.to(git(`${URL}/tree/dev`));
    form.to(git(URL));
    form.read(URL, "dev", "");
    expect(form.fields()).toEqual(["dev", ""]);
  });

  it("keeps the one field typed while a link was read, and fills the other", () => {
    const form = renderFolder(git(`${URL}/tree/dev/apps/api`));
    form.to(git(URL));
    form.typeFolder("apps/web");
    form.read(URL, "dev", "apps/api");
    expect(form.fields()).toEqual(["dev", "apps/web"]);

    form.to(git(`${URL}/tree/next/apps/api`));
    form.to(git(URL));
    form.typeBranch("mine");
    form.read(URL, "next", "apps/api");
    expect(form.fields()).toEqual(["mine", "apps/api"]);
  });
});
