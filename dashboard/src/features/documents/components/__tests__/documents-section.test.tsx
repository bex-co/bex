import { ApolloProvider } from "@apollo/client/react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { toast } from "sonner";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { a11yViolations } from "@/test/axe";
import { fakeBexApi } from "@/test/fake-bex-api";
import { codedGraphQLError } from "@/test/mocks/apollo";
import { DocumentsSection } from "@/features/documents/components/documents-section";

vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-1" }),
}));
vi.mock("sonner", () => ({ toast: { error: vi.fn() } }));

const HANDBOOK = {
  __typename: "Document",
  id: "handbook",
  name: "Made-up Handbook",
  date: "2027-01-01",
  description: "A file for this test.",
};
const AGREEMENT = {
  __typename: "Document",
  id: "gdpr-dpa",
  name: "the API's name",
  date: "2027-02-03",
  description: "the API's description",
};
const ADDRESS = "https://api.example.com/documents/tea-1/handbook";

function draw(answers: Parameters<typeof fakeBexApi>[0]) {
  const api = fakeBexApi(answers);
  const view = render(
    <ApolloProvider client={api.client}>
      <DocumentsSection />
    </ApolloProvider>,
  );
  return { api, view };
}

/** The tab a click opens. */
function newTab() {
  const tab = { opener: window, location: { href: "" }, close: vi.fn() };
  const open = vi.spyOn(window, "open").mockReturnValue(tab as never);
  return { tab, open };
}

beforeEach(() => vi.clearAllMocks());
afterEach(() => vi.restoreAllMocks());

describe("Compliance and Documents", () => {
  it("says that there are no documents, and nothing of any to come", async () => {
    const { view } = draw({ Documents: { documents: [] } });
    expect(await screen.findByText("No documents")).toBeInTheDocument();
    expect(screen.getByText("There are no documents here.")).toBeVisible();
    expect(screen.queryByRole("button")).toBeNull();
    expect(view.container.textContent).not.toMatch(/soon|later|20\d\d/i);
  });

  it("draws a card for each: name, the day in UTC, description, and a button that names it", async () => {
    const { view } = draw({
      Documents: { documents: [AGREEMENT, HANDBOOK] },
    });
    expect(
      (await screen.findAllByRole("heading", { level: 3 })).map(
        (h) => h.textContent,
      ),
    ).toEqual(["GDPR Data Processing Agreement", "Made-up Handbook"]);
    // The agreement is named in the dashboard's language, and says its own.
    expect(screen.getByText(/The agreement is in English/)).toBeVisible();
    expect(screen.queryByText("the API's description")).toBeNull();
    expect(screen.getByText("January 1, 2027")).toBeVisible();
    expect(screen.getByText("A file for this test.")).toBeVisible();
    expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual([
      "View document",
      "View document",
    ]);
    expect(
      screen.getByRole("button", { name: "View document: Made-up Handbook" }),
    ).toBeVisible();
    expect(await a11yViolations(view.container)).toEqual([]);
  });

  it("opens the file in a tab the click itself opened, from the keyboard too", async () => {
    const { api } = draw({
      Documents: { documents: [HANDBOOK] },
      DocumentDownloadUrl: { documentDownloadURL: ADDRESS },
    });
    const { tab, open } = newTab();
    await screen.findByRole("button");
    await userEvent.tab();
    await userEvent.keyboard("{Enter}");
    await vi.waitFor(() => expect(tab.location.href).toBe(ADDRESS));
    expect(open.mock.calls).toEqual([["", "_blank"]]);
    expect(tab.opener).toBeNull();
    expect(api.asked.at(-1)).toEqual({
      name: "DocumentDownloadUrl",
      variables: { ownerId: "tea-1", documentId: "handbook" },
    });
    expect(toast.error).not.toHaveBeenCalled();
  });

  it.each([
    ["the request fails", "fail" as const, undefined],
    ["bex-api refuses it", codedGraphQLError("NOT_FOUND"), expect.any(String)],
  ])(
    "when %s, says so, closes the tab and leaves the button usable",
    async (_when, answer, description) => {
      draw({
        Documents: { documents: [HANDBOOK] },
        DocumentDownloadUrl: answer,
      });
      const { tab } = newTab();
      await userEvent.click(await screen.findByRole("button"));
      await vi.waitFor(() =>
        expect(toast.error).toHaveBeenCalledWith(
          "We weren’t able to load this document. Try again?",
          { description },
        ),
      );
      expect(tab.close).toHaveBeenCalledOnce();
      expect(tab.location.href).toBe("");
      expect(screen.getByRole("button")).toBeEnabled();
    },
  );

  it("offers Try again when the list cannot be read, and never calls it empty", async () => {
    const answers: Parameters<typeof fakeBexApi>[0] = { Documents: "fail" };
    draw(answers);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "We weren’t able to load your documents",
    );
    expect(screen.queryByText("No documents")).toBeNull();
    answers.Documents = { documents: [HANDBOOK] };
    await userEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByText("Made-up Handbook")).toBeVisible();
  });
});
