import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import { CommitSha } from "@/features/deploys/components/commit-sha";

const SHA = "0123456789abcdef0123456789abcdef01234567";

describe("CommitSha", () => {
  it("links the short SHA to the commit's web page", () => {
    const url = `https://github.com/acme/widgets/commit/${SHA}`;
    render(<CommitSha commitId={SHA} url={url} />);
    expect(screen.getByRole("link", { name: "0123456" })).toHaveAttribute(
      "href",
      url,
    );
  });

  it.each([null, "ftp://example.com/c", "//example.com/c"])(
    "shows plain text when the commit has no web URL: %s",
    (url) => {
      render(<CommitSha commitId={SHA} url={url} />);
      expect(screen.getByText("0123456").closest("a")).toBeNull();
    },
  );
});
