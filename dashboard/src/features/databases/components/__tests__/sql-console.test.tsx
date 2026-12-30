import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { press } from "@/test/press";
import { useAccountId } from "@/common/hooks/use-account-id";
import { SQLConsole } from "@/features/databases/components/sql-console";
import { isReadOnlySQL } from "@/features/databases/lib/sql";
import { uncodedGraphQLError } from "@/test/mocks/apollo";

const mocks = vi.hoisted(() => ({
  execute: vi.fn(),
}));

vi.mock("@/features/databases/hooks/use-execute-database-query", () => ({
  useExecuteDatabaseQuery: () => ({ execute: mocks.execute, loading: false }),
}));

beforeEach(() => {
  mocks.execute.mockReset();
  window.sessionStorage.clear();
  vi.mocked(useAccountId).mockReset().mockReturnValue("usr-test");
});

describe("SQLConsole", () => {
  it("shows its query history to the account that ran it, and to no other", async () => {
    mocks.execute.mockResolvedValue({
      columns: [],
      rows: [],
      rowCount: 0,
      truncated: false,
    });
    const openAs = (account: string) => {
      vi.mocked(useAccountId).mockReturnValue(account);
      return render(<SQLConsole id="shared-db" />);
    };
    const ran = () => screen.queryByRole("button", { name: /marker_a/ });
    const user = userEvent.setup();

    const first = openAs("usr-a");
    const editor = screen.getByRole("textbox", { name: "SQL query" });
    await user.clear(editor);
    await user.type(editor, "SELECT 1 AS marker_a");
    await user.click(screen.getByRole("button", { name: "Run query" }));
    await waitFor(() => expect(ran()).toBeInTheDocument());
    first.unmount();

    const again = openAs("usr-a");
    expect(ran()).toBeInTheDocument();
    again.unmount();

    openAs("usr-b");
    expect(ran()).toBeNull();
    expect(sessionStorage).toHaveLength(0);
  });

  it("holds execution while suspended and keeps the draft for after resume (w4/177)", async () => {
    mocks.execute.mockResolvedValue({
      columns: ["marker"],
      rows: [["29"]],
      rowCount: 1,
      truncated: false,
    });
    const user = userEvent.setup();
    const { rerender } = render(
      <SQLConsole id="sleepy-db" blocked="suspended" />,
    );
    const editor = screen.getByRole("textbox", { name: "SQL query" });
    await user.clear(editor);
    await user.type(editor, "SELECT 29 AS marker");

    expect(
      screen.getByText(/This database is suspended\. Resume it to run SQL/),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Run query" })).toBeDisabled();
    await user.type(editor, "{Control>}{Enter}{/Control}");
    expect(mocks.execute).not.toHaveBeenCalled();

    rerender(<SQLConsole id="sleepy-db" blocked={null} />);
    expect(editor).toHaveValue("SELECT 29 AS marker");
    expect(screen.queryByText(/This database is suspended/)).toBeNull();
    await user.click(screen.getByRole("button", { name: "Run query" }));
    await waitFor(() =>
      expect(mocks.execute).toHaveBeenCalledWith("SELECT 29 AS marker", false),
    );
  });

  // a233: an open write confirmation that learns the database is suspended
  // used to keep an enabled Run statement, then close silently on click.
  it("disables an open write confirmation while blocked and runs only on a fresh confirm", async () => {
    mocks.execute.mockResolvedValue({
      columns: [],
      rows: [],
      rowCount: 1,
      truncated: false,
    });
    const user = userEvent.setup();
    const { rerender } = render(<SQLConsole id="sleepy-db" />);
    const editor = screen.getByRole("textbox", { name: "SQL query" });
    await user.clear(editor);
    await user.type(editor, "DELETE FROM t");
    await user.click(screen.getByRole("button", { name: "Run query" }));
    const dialog = await screen.findByRole("alertdialog");

    rerender(<SQLConsole id="sleepy-db" blocked="suspended" />);
    const confirm = within(dialog).getByRole("button", {
      name: "Run statement",
    });
    expect(confirm).toBeDisabled();
    expect(
      within(dialog).getByText(/This database is suspended/),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByRole("button", { name: /cancel/i }),
    ).toBeEnabled();

    // Readiness re-enables the action but never runs the queued write itself.
    rerender(<SQLConsole id="sleepy-db" blocked={null} />);
    expect(mocks.execute).not.toHaveBeenCalled();
    expect(confirm).toBeEnabled();
    await user.click(confirm);
    await waitFor(() =>
      expect(mocks.execute).toHaveBeenCalledWith("DELETE FROM t", true),
    );
  });

  // a54 / a619: Creating, Upgrading and Restarting offered Run query and
  // answered with an internal error.
  it.each([
    ["creating", /still being created/],
    ["upgrading", /offline PostgreSQL upgrade is running/],
    ["restarting", /This database is restarting/],
  ] as const)(
    "holds SQL while %s with its own explanation, keeping the draft",
    async (blocked, message) => {
      const user = userEvent.setup();
      const { rerender } = render(
        <SQLConsole id="busy-db" blocked={blocked} />,
      );
      const editor = screen.getByRole("textbox", { name: "SQL query" });
      await user.clear(editor);
      await user.type(editor, "SELECT 54 AS qa_a54_ready");

      expect(screen.getByText(message)).toBeInTheDocument();
      expect(screen.getByRole("button", { name: "Run query" })).toBeDisabled();
      await user.type(editor, "{Control>}{Enter}{/Control}");
      expect(mocks.execute).not.toHaveBeenCalled();

      mocks.execute.mockResolvedValue({
        columns: ["qa_a54_ready"],
        rows: [["54"]],
        rowCount: 1,
        truncated: false,
      });
      rerender(<SQLConsole id="busy-db" blocked={null} />);
      expect(editor).toHaveValue("SELECT 54 AS qa_a54_ready");
      await user.click(screen.getByRole("button", { name: "Run query" }));
      await waitFor(() =>
        expect(mocks.execute).toHaveBeenCalledWith(
          "SELECT 54 AS qa_a54_ready",
          false,
        ),
      );
    },
  );

  // w6/203: a failed recovery offered Run query, which the server answered
  // with not found or an internal error. It never becomes available, so the
  // console names the way out instead of promising to run later.
  it("holds SQL on a failed recovery and says to delete it and recover again", async () => {
    const user = userEvent.setup();
    render(<SQLConsole id="failed-db" blocked="recoveryFailed" />);

    expect(
      screen.getByText(
        "This database's recovery failed, so it cannot run SQL. Delete it and start a new recovery from the source database.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Run query" })).toBeDisabled();
    await user.type(
      screen.getByRole("textbox", { name: "SQL query" }),
      "{Control>}{Enter}{/Control}",
    );
    expect(mocks.execute).not.toHaveBeenCalled();
  });

  it("runs read-only SQL, renders paginated rows, and recalls session history", async () => {
    const rows = Array.from({ length: 55 }, (_, index) => [
      String(index),
      `row-${index}`,
    ]);
    mocks.execute.mockResolvedValue({
      columns: ["id", "name"],
      rows,
      rowCount: 55,
      truncated: false,
    });
    const user = userEvent.setup();
    const { unmount } = render(<SQLConsole id="orders-db" />);
    const editor = screen.getByRole("textbox", { name: "SQL query" });

    await user.clear(editor);
    await user.type(editor, "SELECT 42");
    await user.click(screen.getByRole("button", { name: "Run query" }));

    await waitFor(() =>
      expect(mocks.execute).toHaveBeenCalledWith("SELECT 42", false),
    );
    expect(await screen.findByText("row-0")).toBeInTheDocument();
    expect(screen.queryByText("row-50")).not.toBeInTheDocument();
    await press(user, screen.getByRole("button", { name: "Next" }));
    expect(await screen.findByText("row-50")).toBeInTheDocument();
    expect(screen.getByText("Page 2 of 2")).toBeInTheDocument();
    // Next is off on the last page: the keyboard is on Previous (w3-routine/343).
    expect(screen.getByRole("button", { name: "Previous" })).toHaveFocus();

    unmount();
    render(<SQLConsole id="orders-db" />);
    const recalled = await screen.findByRole("button", { name: "SELECT 42" });
    const newEditor = screen.getByRole("textbox", { name: "SQL query" });
    await user.clear(newEditor);
    await user.type(newEditor, "SELECT 99");
    await user.click(recalled);
    expect(newEditor).toHaveValue("SELECT 42");
  });

  it("requires explicit confirmation before a non-read-only statement", async () => {
    mocks.execute.mockResolvedValue({
      columns: [],
      rows: [],
      rowCount: 3,
      truncated: false,
    });
    const user = userEvent.setup();
    render(<SQLConsole id="orders-db" />);
    const editor = screen.getByRole("textbox", { name: "SQL query" });

    await user.clear(editor);
    await user.type(editor, "DELETE FROM orders");
    await user.click(screen.getByRole("button", { name: "Run query" }));
    expect(mocks.execute).not.toHaveBeenCalled();

    const dialog = await screen.findByRole("alertdialog");
    expect(
      within(dialog).getByText(/can change or delete database data/i),
    ).toBeInTheDocument();
    await user.click(
      within(dialog).getByRole("button", { name: "Run statement" }),
    );

    await waitFor(() =>
      expect(mocks.execute).toHaveBeenCalledWith("DELETE FROM orders", true),
    );
    expect(await screen.findByText("3 rows affected")).toBeInTheDocument();
  });

  it("renders typed-value cells verbatim and only null as NULL (w4/m157)", async () => {
    // The GraphQL cells bex-api returns for special numerics, temporal
    // infinities, UUIDs, a native matrix and an exact numeric.
    const cells = [
      "NaN",
      "-Infinity",
      "infinity",
      "550e8400-e29b-41d4-a716-446655440000",
      "[[1,2],[3,4]]",
      '[["a",null],["NULL","b"]]',
      "12345678901234567890.123456789",
      null,
    ];
    mocks.execute.mockResolvedValue({
      columns: cells.map((_, index) => `c${index}`),
      rows: [cells],
      rowCount: 1,
      truncated: false,
    });
    const user = userEvent.setup();
    render(<SQLConsole id="orders-db" />);

    await user.click(screen.getByRole("button", { name: "Run query" }));

    const row = (await screen.findByText("NaN")).closest("tr");
    expect(row).not.toBeNull();
    const rendered = within(row as HTMLElement)
      .getAllByRole("cell")
      .map((cell) => cell.textContent);
    expect(rendered.slice(0, -1)).toEqual(cells.slice(0, -1));
    expect(
      within(row as HTMLElement).getByRole("cell", {
        name: "SQL NULL (no value)",
      }),
    ).toBeInTheDocument();
  });

  it("distinguishes SQL null from the literal text NULL (w4/292)", async () => {
    mocks.execute.mockResolvedValue({
      columns: ["value"],
      rows: [[null], ["NULL"], ["null"], [""], ["雪 café"]],
      rowCount: 5,
      truncated: false,
    });
    const user = userEvent.setup();
    render(<SQLConsole id="orders-db" />);

    await user.click(screen.getByRole("button", { name: "Run query" }));
    await screen.findByText("5 rows returned");

    const table = screen.getByRole("table");
    const cells = within(table).getAllByRole("cell");
    const [missing, literal] = cells;
    // Distinct accessible meanings: exactly one cell is named "NULL" (the
    // string) and the real null is announced as SQL NULL / no value.
    expect(within(table).getAllByRole("cell", { name: "NULL" })).toEqual([
      literal,
    ]);
    expect(
      within(table).getByRole("cell", { name: "SQL NULL (no value)" }),
    ).toBe(missing);
    expect(cells.slice(1).map((cell) => cell.textContent)).toEqual([
      "NULL",
      "null",
      "",
      "雪 café",
    ]);
    // The literal string stays a bare, unstyled text node; the null marker is
    // a separate decorated element, so they cannot render identically.
    expect(literal.innerHTML).toBe("NULL");
    expect(missing.innerHTML).not.toBe(literal.innerHTML);
    expect(within(missing).getByText("NULL")).toHaveClass("italic");
  });

  it("shows execution errors without swallowing them", async () => {
    mocks.execute.mockRejectedValue(
      uncodedGraphQLError('bad request: syntax error at or near "SELEC"'),
    );
    const user = userEvent.setup();
    render(<SQLConsole id="orders-db" />);

    await user.click(screen.getByRole("button", { name: "Run query" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      'Syntax error at or near "SELEC"',
    );
  });

  // w5/166: a query that never reached Postgres has no error of its own to
  // show, so the console's copy replaces the browser's "Failed to fetch".
  it("shows its own copy when the query never reached the server", async () => {
    mocks.execute.mockRejectedValue(new TypeError("Failed to fetch"));
    const user = userEvent.setup();
    render(<SQLConsole id="orders-db" />);

    await user.click(screen.getByRole("button", { name: "Run query" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Couldn't run the query. Please try again.",
    );
  });
});

describe("isReadOnlySQL", () => {
  it("recognizes safe leading keywords and conservatively confirms everything else", () => {
    expect(isReadOnlySQL("-- inspect\n SELECT 1")).toBe(true);
    expect(isReadOnlySQL("/* inspect */ SHOW work_mem")).toBe(true);
    expect(isReadOnlySQL("EXPLAIN SELECT 1")).toBe(true);
    expect(isReadOnlySQL("DELETE FROM orders")).toBe(false);
    expect(isReadOnlySQL("WITH rows AS (SELECT 1) SELECT * FROM rows")).toBe(
      false,
    );
  });
});
