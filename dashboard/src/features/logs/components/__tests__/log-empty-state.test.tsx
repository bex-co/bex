import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import { codedGraphQLError } from "@/test/mocks/apollo";
import {
  LOG_READ_FAILURE_TITLE,
  LOG_READ_FAILURES,
} from "@/test/log-read-failures";
import { LogEmptyState } from "../log-empty-state";

// w21/025: a first-load failure replaces the pane, so it is announced; an
// empty result is not an error and stays silent.
describe("LogEmptyState roles", () => {
  it("announces a failed load, a timed-out search included", () => {
    const { rerender } = render(
      <LogEmptyState reason="failed" error={new Error("boom")} />,
    );
    expect(screen.getByRole("alert")).toHaveTextContent(
      LOG_READ_FAILURE_TITLE.en,
    );
    rerender(
      <LogEmptyState
        reason="failed"
        fillViewport
        error={codedGraphQLError("QUERY_TIMEOUT")}
      />,
    );
    expect(screen.getByRole("alert")).toHaveTextContent(
      LOG_READ_FAILURE_TITLE.en,
    );
  });

  it("keeps an empty result silent", () => {
    render(
      <LogEmptyState
        reason="empty"
        filtered={false}
        emptyTitle="No logs"
        emptyBody="Nothing yet"
      />,
    );
    expect(screen.queryByRole("alert")).toBeNull();
  });
});

// w4/821: Render's explorer's error state, a ghost state titled "Something
// went wrong while loading your logs" over a sentence for the failure's kind
// or the error's own message, with no button (`Logs-*.js`, read 2026-12-10).
describe("LogEmptyState failed read", () => {
  it.each(LOG_READ_FAILURES)(
    "reads $name in Render's words, in the panel and as a card",
    ({ error, en }) => {
      const { rerender } = render(
        <LogEmptyState reason="failed" fillViewport error={error()} />,
      );
      expect(screen.getByRole("alert")).toHaveTextContent(
        LOG_READ_FAILURE_TITLE.en,
      );
      expect(screen.getByText(en)).toBeInTheDocument();
      expect(screen.queryByRole("button")).toBeNull();

      rerender(<LogEmptyState reason="failed" error={error()} />);
      expect(screen.getByRole("alert")).toHaveTextContent(
        LOG_READ_FAILURE_TITLE.en,
      );
      expect(screen.getByText(en)).toBeInTheDocument();
      expect(screen.queryByRole("button")).toBeNull();
    },
  );

  it.each(LOG_READ_FAILURES)(
    "reads $name in the dashboard's language",
    async ({ error, zh }) => {
      const i18n = (await import("@/i18n/init")).default;
      await i18n.changeLanguage("zh");
      try {
        render(<LogEmptyState reason="failed" fillViewport error={error()} />);
        expect(screen.getByRole("alert")).toHaveTextContent(
          LOG_READ_FAILURE_TITLE.zh,
        );
        expect(screen.getByText(zh)).toBeInTheDocument();
      } finally {
        await i18n.changeLanguage("en");
      }
    },
  );

  it.each([
    ["a transport failure", new TypeError("Failed to fetch")],
    ["the redacted internal error", codedGraphQLError("INTERNAL")],
  ])("asks for a refresh after %s, which has no reason to show", (_, error) => {
    render(<LogEmptyState reason="failed" fillViewport error={error} />);
    expect(
      screen.getByText("Refresh the page to try again."),
    ).toBeInTheDocument();
    expect(screen.queryByText("Failed to fetch")).toBeNull();
  });
});
