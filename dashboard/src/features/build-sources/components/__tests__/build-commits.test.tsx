import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { press } from "@/test/press";
import { codedGraphQLError, uncodedGraphQLError } from "@/test/mocks/apollo";
import { BuildCommits } from "../build-commits";

// Render's Commits tab in a Build Source build's drawer (w2/m862): the source
// branch's latest 25 commits, a search over them, and its loading, empty and
// error states.

const query = vi.hoisted(() => ({
  state: {
    data: undefined as unknown,
    loading: false,
    error: undefined as unknown,
  },
  options: null as Record<string, unknown> | null,
  refetch: vi.fn(async () => ({})),
}));

vi.mock("@apollo/client/react", () => ({
  useQuery: (_doc: unknown, options: Record<string, unknown>) => {
    query.options = options;
    return { ...query.state, refetch: query.refetch };
  },
}));

function commit(n: number, message: string) {
  const id = n.toString(16).padStart(7, "0") + "f".repeat(33);
  return {
    __typename: "GitCommit",
    id,
    shortId: id.slice(0, 7),
    message,
    url: `https://github.com/acme/mono/commit/${id}`,
    createdAt: "2026-12-07T09:30:00Z",
  };
}

function holding(commits: unknown) {
  return { buildSource: { id: "bds-1", repoCommits: commits } };
}

beforeEach(() => {
  vi.clearAllMocks();
  query.state = { data: undefined, loading: false, error: undefined };
  query.options = null;
});

describe("BuildCommits", () => {
  it("reads Render's 25 latest commits of the source's branch", () => {
    query.state.data = holding(
      Array.from({ length: 25 }, (_, i) =>
        commit(25 - i, `Change ${25 - i}\n\nDetails`),
      ),
    );
    render(<BuildCommits buildSourceId="bds-1" branch="release" />);

    expect(query.options).toMatchObject({
      variables: { id: "bds-1", branch: "release", num: 25 },
      fetchPolicy: "cache-and-network",
    });
    const items = within(screen.getByRole("list")).getAllByRole("listitem");
    expect(items).toHaveLength(25);
    // Newest first, each SHA linking to the commit, the message's first line.
    const first = within(items[0]);
    expect(first.getByRole("link", { name: "0000019" })).toHaveAttribute(
      "href",
      expect.stringContaining("/commit/0000019"),
    );
    expect(first.getByText("Change 25")).toHaveAttribute(
      "title",
      "Change 25\n\nDetails",
    );
  });

  it.each(["", "ftp://example.com/c", "//example.com/c"])(
    "shows a commit's SHA as plain text when it has no web URL: %s",
    (url) => {
      query.state.data = holding([{ ...commit(3, "Fix the header"), url }]);
      render(<BuildCommits buildSourceId="bds-1" branch="main" />);
      expect(screen.getByText("0000003").closest("a")).toBeNull();
    },
  );

  it("searches the commits by SHA and message, and resets a search that matches none", async () => {
    const user = userEvent.setup();
    query.state.data = holding([
      commit(3, "Fix the header"),
      commit(2, "Add billing"),
      commit(1, "Initial commit"),
    ]);
    render(<BuildCommits buildSourceId="bds-1" branch="main" />);

    const search = screen.getByRole("searchbox", { name: "Search commits…" });
    await user.type(search, "billing");
    expect(
      within(screen.getByRole("list")).getAllByRole("listitem"),
    ).toHaveLength(1);
    await user.clear(search);
    await user.type(search, "0000003");
    expect(screen.getByText("Fix the header")).toBeInTheDocument();
    expect(screen.queryByText("Add billing")).toBeNull();

    await user.clear(search);
    await user.type(search, "nothing like it");
    expect(screen.getByText("No matching results")).toBeInTheDocument();
    await press(user, screen.getByRole("button", { name: "Reset search" }));
    expect(search).toHaveFocus();
    expect(
      within(screen.getByRole("list")).getAllByRole("listitem"),
    ).toHaveLength(3);
  });

  it("draws a loading frame while it reads", () => {
    query.state.loading = true;
    render(<BuildCommits buildSourceId="bds-1" branch="main" />);
    expect(
      screen.getByRole("status", { name: "Loading commits" }),
    ).toBeInTheDocument();
  });

  it("says when the branch has no commits", () => {
    query.state.data = holding([]);
    render(<BuildCommits buildSourceId="bds-1" branch="main" />);
    expect(screen.getByText("No commits found")).toBeInTheDocument();
    expect(
      screen.getByText("Recent commits on main will appear here."),
    ).toBeInTheDocument();
  });

  it("offers to try again when the read failed", async () => {
    const user = userEvent.setup();
    query.state.error = uncodedGraphQLError("boom");
    render(<BuildCommits buildSourceId="bds-1" branch="main" />);
    expect(screen.getByText("Couldn't load commits")).toBeInTheDocument();
    expect(
      screen.getByText("Something went wrong. Please try again."),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(query.refetch).toHaveBeenCalledOnce();
  });

  it("names the git provider when it gave no commits", () => {
    query.state.error = codedGraphQLError("REPO_COMMITS_UNLISTABLE");
    render(<BuildCommits buildSourceId="bds-1" branch="main" />);
    expect(
      screen.getByText(
        "Commits on main couldn't be fetched from your git provider. Please try again.",
      ),
    ).toBeInTheDocument();
  });
});
