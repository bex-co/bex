import { useRef } from "react";
import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, it, vi } from "vitest";
import { LoadMore } from "@/common/components/load-more";
import { clickInSafari, leaveDisabled, pressLoadMore } from "@/test/press";

const onLoad = vi.fn();

/** A list whose rows are named by letter; `plain` rows hold no control. */
function List({
  rows = "ab",
  plain = "",
  loading = false,
  hasMore = true,
}: {
  rows?: string;
  plain?: string;
  loading?: boolean;
  hasMore?: boolean;
}) {
  const list = useRef<HTMLUListElement>(null);
  return (
    <>
      <input aria-label="Search" />
      <ul ref={list}>
        {[...rows].map((row) => (
          <li key={row} data-testid={row}>
            {plain.includes(row) ? row : <a href={`/${row}`}>{row}</a>}
          </li>
        ))}
      </ul>
      {hasMore ? (
        <LoadMore list={list} loading={loading} onLoad={onLoad}>
          Load more
        </LoadMore>
      ) : null}
      <button>After</button>
    </>
  );
}

/** Presses Load more by keyboard; the list is then drawn as `arrived`. */
async function loadMore(
  arrived: Parameters<typeof List>[0],
  before: Parameters<typeof List>[0] = {},
) {
  const user = userEvent.setup();
  const view = render(<List {...before} />);
  await pressLoadMore(user, screen.getByRole("button", { name: "Load more" }), {
    reads: () => view.rerender(<List {...before} loading />),
    arrives: () => view.rerender(<List {...arrived} />),
  });
  return { user, ...view };
}

it("takes the keyboard to the first of the rows that came", async () => {
  await loadMore({ rows: "abcd" });
  expect(onLoad).toHaveBeenCalledOnce();
  expect(screen.getByRole("link", { name: "c" })).toHaveFocus();
});

it("does so when it goes with the last page", async () => {
  await loadMore({ rows: "abcd", hasMore: false });
  expect(screen.getByRole("link", { name: "c" })).toHaveFocus();
});

it("counts from the last row it had, not from the top", async () => {
  await loadMore({ rows: "+abcd" });
  expect(screen.getByRole("link", { name: "c" })).toHaveFocus();
});

it("focuses a row that holds no control itself, out of the Tab order", async () => {
  await loadMore({ rows: "abcd", plain: "cd" });
  expect(screen.getByTestId("c")).toHaveFocus();
  expect(screen.getByTestId("c")).toHaveAttribute("tabindex", "-1");
});

it("keeps the keyboard when the read fails or brings nothing", async () => {
  await loadMore({});
  expect(screen.getByRole("button", { name: "Load more" })).toHaveFocus();
});

it("hands it to the control after it when an empty page was the last", async () => {
  await loadMore({ hasMore: false });
  expect(screen.getByRole("button", { name: "After" })).toHaveFocus();
});

it("moves the focus from a browser that leaves it on a button that is off", async () => {
  const view = render(<List />);
  const button = screen.getByRole("button", { name: "Load more" });
  act(() => button.focus());
  view.rerender(<List loading />);
  expect(button).toHaveFocus();
  view.rerender(<List rows="abcd" />);
  expect(screen.getByRole("link", { name: "c" })).toHaveFocus();
});

it("carries the keyboard of a list that reads on without a press", async () => {
  const view = render(<List />);
  act(() => screen.getByRole("button", { name: "Load more" }).focus());
  view.rerender(<List loading />);
  leaveDisabled();
  view.rerender(<List rows="abcd" />);
  expect(screen.getByRole("link", { name: "c" })).toHaveFocus();
});

it("does so after a click in Safari, which focuses the page and not the button", async () => {
  const page = (props: Parameters<typeof List>[0]) => (
    <main tabIndex={-1}>
      <List {...props} />
    </main>
  );
  const view = render(page({}));
  clickInSafari(screen.getByRole("button", { name: "Load more" }));
  view.rerender(page({ loading: true }));
  // That the button is off is seen in a microtask.
  await act(async () => undefined);
  view.rerender(page({ rows: "abcd" }));
  expect(screen.getByRole("link", { name: "c" })).toHaveFocus();
});

it("moves nothing for a reader who is elsewhere", async () => {
  const user = userEvent.setup();
  const view = render(<List />);
  const search = screen.getByRole("textbox", { name: "Search" });
  await user.click(search);
  view.rerender(<List loading />);
  view.rerender(<List rows="abcd" />);
  expect(search).toHaveFocus();
});

it("moves nothing on a page opened while it read", () => {
  const view = render(<List />);
  act(() => screen.getByRole("button", { name: "Load more" }).focus());
  view.rerender(<List loading />);
  leaveDisabled();
  const here = window.location.pathname;
  window.history.pushState(null, "", "/next");
  view.rerender(<a href="/x">Next page</a>);
  expect(document.body).toHaveFocus();
  window.history.replaceState(null, "", here);
});

it("reads the rows of the list on the screen, of a table and its cards", async () => {
  function Both({ rows, loading }: { rows: string; loading?: boolean }) {
    const table = useRef<HTMLDivElement>(null);
    const cards = useRef<HTMLDivElement>(null);
    const links = (of: string) =>
      [...rows].map((row) => (
        <a key={row} href={`/${row}`}>{`${of} ${row}`}</a>
      ));
    return (
      <>
        <div ref={table} data-drawn={false}>
          {links("row")}
        </div>
        <div ref={cards}>{links("card")}</div>
        <LoadMore list={[table, cards]} loading={!!loading} onLoad={onLoad}>
          Load more
        </LoadMore>
      </>
    );
  }
  // jsdom draws everything and has no checkVisibility.
  HTMLElement.prototype.checkVisibility = function () {
    return !this.closest("[data-drawn=false]");
  };
  try {
    const view = render(<Both rows="ab" />);
    await pressLoadMore(
      userEvent.setup(),
      screen.getByRole("button", { name: "Load more" }),
      {
        reads: () => view.rerender(<Both rows="ab" loading />),
        arrives: () => view.rerender(<Both rows="abc" />),
      },
    );
    expect(screen.getByRole("link", { name: "card c" })).toHaveFocus();
  } finally {
    Reflect.deleteProperty(HTMLElement.prototype, "checkVisibility");
  }
});
