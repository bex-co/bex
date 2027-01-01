import type { ReactNode } from "react";
import { describe, expect, it, vi, beforeEach } from "vitest";
import { render, screen, within } from "@testing-library/react";
import { NotificationOverridesCard } from "@/features/notifications/components/notification-overrides-card";
import { serviceSettingsSections } from "@/features/services/lib/settings-sections";
import { extractMessages } from "@/i18n/extract-messages";
import en from "@/features/notifications/locales/en";
import zh from "@/features/notifications/locales/zh";
import ko from "@/features/notifications/locales/ko";
import ja from "@/features/notifications/locales/ja";
import es from "@/features/notifications/locales/es";
import pt from "@/features/notifications/locales/pt";
import ru from "@/features/notifications/locales/ru";
import de from "@/features/notifications/locales/de";

const query = {
  data: undefined as unknown,
  loading: false,
  error: undefined as Error | undefined,
};
vi.mock("@apollo/client/react", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@apollo/client/react")>()),
  useQuery: () => query,
}));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: ({
    to,
    params,
    hash = "",
    children,
  }: {
    to: string;
    params: { serviceId: string };
    hash?: string;
    children: ReactNode;
  }) => (
    <a href={`${to.replace("$serviceId", params.serviceId)}#${hash}`}>
      {children}
    </a>
  ),
}));

const service = (
  id: string,
  name: string,
  type: string,
  notificationsToSend: string,
) => ({
  __typename: "Service",
  id,
  name,
  displayName: "",
  type,
  notificationsToSend,
});

beforeEach(() => {
  query.data = undefined;
  query.loading = false;
  query.error = undefined;
});

// w3/m305: Render's Notification Overrides — the services that do not use the
// workspace default, each linking to its own setting.
describe("NotificationOverridesCard", () => {
  it("lists only overriding services, by name, linking to each one's notification setting", () => {
    query.data = {
      services: [
        service("srv-b", "worker", "background_worker", "none"),
        service("srv-a", "api", "web_service", "default"),
        service("srv-c", "docs", "static_site", "all"),
      ],
    };
    render(<NotificationOverridesCard ownerId="tea-1" />);

    const items = within(screen.getByRole("list")).getAllByRole("listitem");
    expect(items.map((li) => li.textContent)).toEqual([
      expect.stringMatching(/^docs/),
      expect.stringMatching(/^worker/),
    ]);
    expect(screen.getByRole("link", { name: "docs" })).toHaveAttribute(
      "href",
      "/static/srv-c/settings#notifications",
    );
    expect(screen.getByRole("link", { name: "worker" })).toHaveAttribute(
      "href",
      "/services/srv-b/settings#notifications",
    );
    // The page scrolls to a section it has, and to nothing else.
    for (const type of ["static_site", "background_worker"]) {
      expect(serviceSettingsSections({ type })).toContain("notifications");
    }
    expect(screen.queryByText("api")).not.toBeInTheDocument();
  });

  // A service set to None under a default of None is in the list too, so the
  // sentence over it must not promise a difference (w3-routine/376).
  it.each<[string, Record<string, string>, own: string, differs: RegExp]>([
    ["en", extractMessages(en), "their own", /differ/],
    ["zh", zh, "自己的", /不同/],
    ["ko", ko, "자체", /다른/],
    ["ja", ja, "独自", /異な/],
    ["es", es, "propia", /difier|distint/],
    ["pt", pt, "própria", /difer/],
    ["ru", ru, "собственн", /отлича/],
    ["de", de, "eigenen", /abweich|unterscheid/],
  ])(
    "%s calls the list services with a setting of their own, not a different one",
    (_, catalog, own, differs) => {
      const sentence = catalog["notifications.overridesDescription"]!;
      expect(sentence).toContain(own);
      expect(sentence).not.toMatch(differs);
    },
  );

  // As on Render (w3-routine/381): its section is drawn only when a service
  // overrides the default.
  it("draws no card while no service overrides the default", () => {
    query.data = {
      services: [service("srv-a", "api", "web_service", "default")],
    };
    const { container } = render(<NotificationOverridesCard ownerId="tea-1" />);
    expect(container).toBeEmptyDOMElement();
  });

  it("draws no card until the list is read", () => {
    query.loading = true;
    const { container } = render(<NotificationOverridesCard ownerId="tea-1" />);
    expect(container).toBeEmptyDOMElement();
  });

  it("says that the list could not be read, not that it is empty", () => {
    query.error = new Error("boom");
    render(<NotificationOverridesCard ownerId="tea-1" />);
    expect(screen.getByText("Notification Overrides")).toBeInTheDocument();
    expect(
      screen.getByText("Couldn't load the services that override the default."),
    ).toBeInTheDocument();
  });
});
