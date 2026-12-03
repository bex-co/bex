import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import i18n, { ensureLanguage } from "@/i18n/init";
import { memoryStorage } from "@/test/mocks/storage";
import { OIDC_DISMISSED_KEY } from "@/features/services/hooks/use-oidc-recommendation";
import type { OidcProvider } from "@/features/services/lib/oidc-recommendation";
import { OIDC_DOCS_URL, OidcRecommendation } from "../oidc-recommendation";

// Render's banner (`kn`, w1/m701): its title, text and links, and its
// dismissal per provider in this browser.

const TITLE = "Use OIDC for more secure authentication";

function links() {
  return screen
    .queryAllByRole("link")
    .map((link) => [link.textContent, link.getAttribute("href")]);
}

beforeEach(() => {
  vi.stubGlobal("localStorage", memoryStorage());
});
afterEach(async () => {
  vi.unstubAllGlobals();
  await act(() => i18n.changeLanguage("en"));
});

describe("OidcRecommendation: words and links", () => {
  it("one provider: Render's title, API keys, and one Set up OIDC link", () => {
    render(<OidcRecommendation providers={["openai"]} />);
    expect(screen.getByRole("status")).toHaveTextContent(TITLE);
    expect(
      screen.getByText(
        "You're using long-lived OpenAI API keys. For better security, we recommend switching to bex-managed OIDC to use short-lived credentials that rotate automatically.",
      ),
    ).toBeInTheDocument();
    expect(links()).toEqual([["Set up OIDC", `${OIDC_DOCS_URL}#openai-setup`]]);
    expect(screen.getByRole("link")).toHaveAttribute("target", "_blank");
  });

  it("OpenAI and Anthropic together are still API keys, with a link each", () => {
    render(<OidcRecommendation providers={["anthropic", "openai"]} />);
    expect(
      screen.getByText(/long-lived Anthropic and OpenAI API keys\./),
    ).toBeInTheDocument();
    expect(links()).toEqual([
      ["Set up Anthropic", `${OIDC_DOCS_URL}#anthropic-setup`],
      ["Set up OpenAI", `${OIDC_DOCS_URL}#openai-setup`],
    ]);
  });

  it("AWS or Google Cloud among them makes them keys", () => {
    render(<OidcRecommendation providers={["aws", "gcp", "openai"]} />);
    expect(
      screen.getByText(/long-lived AWS, Google Cloud, and OpenAI keys\./),
    ).toBeInTheDocument();
    expect(links()).toEqual([
      ["Set up AWS", `${OIDC_DOCS_URL}#aws-setup`],
      ["Set up Google Cloud", `${OIDC_DOCS_URL}#gcp-setup`],
      ["Set up OpenAI", `${OIDC_DOCS_URL}#openai-setup`],
    ]);
  });

  it("names the providers with the viewer's own list rules", async () => {
    await act(async () => {
      await ensureLanguage("de");
      await i18n.changeLanguage("de");
    });
    const { unmount } = render(
      <OidcRecommendation providers={["aws", "gcp", "openai"]} />,
    );
    expect(
      screen.getByText(/von AWS, Google Cloud und OpenAI\./),
    ).toBeInTheDocument();
    expect(links()[0]?.[0]).toBe("AWS einrichten");
    unmount();

    await act(() => i18n.changeLanguage("zh"));
    render(<OidcRecommendation providers={["anthropic", "openai"]} />);
    expect(
      screen.getByText(/长期有效的 Anthropic和OpenAI API 密钥/),
    ).toBeInTheDocument();
  });

  it("draws nothing without a provider", () => {
    const { container } = render(<OidcRecommendation providers={[]} />);
    expect(container).toBeEmptyDOMElement();
  });
});

describe("OidcRecommendation: dismissal", () => {
  const dismiss = () =>
    userEvent.setup().click(screen.getByRole("button", { name: "Dismiss" }));

  it("hides the banner for those providers and keeps them in this browser", async () => {
    render(<OidcRecommendation providers={["aws", "openai"]} />);
    await dismiss();
    expect(screen.queryByText(TITLE)).toBeNull();
    expect(JSON.parse(localStorage.getItem(OIDC_DISMISSED_KEY) ?? "")).toEqual([
      "aws",
      "openai",
    ]);
  });

  it("hides every banner on the page at once, and one in another tab on its storage event", async () => {
    render(
      <>
        <OidcRecommendation providers={["openai"]} />
        <OidcRecommendation providers={["openai"]} />
      </>,
    );
    await userEvent
      .setup()
      .click(screen.getAllByRole("button", { name: "Dismiss" })[0]!);
    expect(screen.queryByText(TITLE)).toBeNull();

    // Another tab dismisses Anthropic: this tab hears the storage event.
    render(<OidcRecommendation providers={["anthropic"]} />);
    expect(screen.getByText(TITLE)).toBeInTheDocument();
    act(() => {
      localStorage.setItem(
        OIDC_DISMISSED_KEY,
        JSON.stringify(["openai", "anthropic"]),
      );
      window.dispatchEvent(
        new StorageEvent("storage", { key: OIDC_DISMISSED_KEY }),
      );
    });
    expect(screen.queryByText(TITLE)).toBeNull();
  });

  it("comes back, listing every provider found, once one not yet dismissed is found", async () => {
    const { rerender } = render(<OidcRecommendation providers={["openai"]} />);
    await dismiss();
    rerender(<OidcRecommendation providers={["openai"]} />);
    expect(screen.queryByText(TITLE)).toBeNull();

    const found: OidcProvider[] = ["openai", "aws"];
    rerender(<OidcRecommendation providers={found} />);
    expect(screen.getByText(/long-lived OpenAI and AWS keys\./)).toBeVisible();
    expect(links().map(([text]) => text)).toEqual([
      "Set up OpenAI",
      "Set up AWS",
    ]);
  });

  it("reads a damaged or foreign stored list as nothing dismissed", () => {
    localStorage.setItem(OIDC_DISMISSED_KEY, '{"openai":true}');
    const { unmount } = render(<OidcRecommendation providers={["openai"]} />);
    expect(screen.getByText(TITLE)).toBeInTheDocument();
    unmount();
    localStorage.setItem(OIDC_DISMISSED_KEY, '["azure", 1, "openai"]');
    render(<OidcRecommendation providers={["openai"]} />);
    expect(screen.queryByText(TITLE)).toBeNull();
  });

  // Last: a refused write is kept for the rest of the page's life.
  it("still shows, and still dismisses for this page, when storage is blocked", async () => {
    const blocked = () => {
      throw new DOMException("blocked", "SecurityError");
    };
    vi.stubGlobal("localStorage", {
      ...memoryStorage(),
      getItem: blocked,
      setItem: blocked,
    });
    render(<OidcRecommendation providers={["gcp"]} />);
    expect(screen.getByText(TITLE)).toBeInTheDocument();
    await dismiss();
    expect(screen.queryByText(TITLE)).toBeNull();
  });
});
