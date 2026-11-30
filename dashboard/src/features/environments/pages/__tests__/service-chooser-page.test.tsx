import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { a11yViolations } from "@/test/axe";
import { ServiceChooserPageSkeleton } from "@/features/environments/components/service-chooser-skeleton";
import {
  CHOOSER_CARDS,
  CHOOSER_CLASS,
} from "@/features/environments/lib/service-chooser";
import {
  NewServiceChooserPage,
  ServiceChooserPage,
} from "../environment-new-service-page";

function linkHref(
  to: string,
  params?: Record<string, string>,
  search?: Record<string, string>,
): string {
  const path = Object.entries(params ?? {}).reduce(
    (acc, [key, value]) => acc.replace(`$${key}`, value),
    to,
  );
  const query = search ? new URLSearchParams(search).toString() : "";
  return query ? `${path}?${query}` : path;
}

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: ({
    to,
    params,
    search,
    children,
    ...rest
  }: {
    to: string;
    params?: Record<string, string>;
    search?: Record<string, string>;
    children?: React.ReactNode;
    className?: string;
  }) => (
    <a href={linkHref(to, params, search)} {...rest}>
      {children}
    </a>
  ),
}));

describe("NewServiceChooserPage (/new, w3/154)", () => {
  it("renders Render's heading, description and every chooser card with its create URL", async () => {
    const { container } = render(<NewServiceChooserPage />);

    expect(
      screen.getByRole("heading", { level: 1, name: "Create a new Service" }),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Select the type of service you'd like to create"),
    ).toBeInTheDocument();

    const expected: Array<[title: string, linkLabel: string, href: string]> = [
      ["Static Sites", "New Static Site", "/static/new"],
      ["Web Services", "New Web Service", "/web/new"],
      ["Private Services", "New Private Service", "/pserv/new"],
      ["Background Workers", "New Background Worker", "/worker/new"],
      ["Cron Jobs", "New Cron Job", "/cron/new"],
      ["Postgres", "New Postgres", "/new/database"],
      ["Key Value", "New Key Value", "/new/redis"],
      ["Sandbox Group", "New Sandbox Group", "/?new=sandbox-group"],
    ];

    const items = screen.getAllByRole("listitem");
    expect(items).toHaveLength(CHOOSER_CARDS.length);
    expect(items).toHaveLength(expected.length);

    for (const [index, [title, linkLabel, href]] of expected.entries()) {
      const card = items[index]!;
      expect(
        within(card).getByRole("heading", { level: 2, name: title }),
      ).toBeInTheDocument();
      expect(
        within(card).getByRole("link", { name: linkLabel }),
      ).toHaveAttribute("href", href);
    }

    // Sandbox Group carries Render's Beta badge.
    expect(within(items.at(-1)!).getByText("Beta")).toBeInTheDocument();

    expect(await a11yViolations(container)).toEqual([]);
  });

  it("replaces 'Service' in the heading on pointer hover and keyboard focus, then restores it", () => {
    render(<NewServiceChooserPage />);

    const heading = () => screen.getByRole("heading", { level: 1 });
    const list = screen.getByRole("list");
    const items = screen.getAllByRole("listitem");

    expect(heading()).toHaveTextContent("Create a new Service");

    fireEvent.mouseEnter(items[1]!);
    expect(heading()).toHaveTextContent("Create a new Web Service");

    fireEvent.mouseEnter(items[5]!);
    expect(heading()).toHaveTextContent("Create a new Postgres");

    fireEvent.mouseLeave(list);
    expect(heading()).toHaveTextContent("Create a new Service");

    const cronLink = screen.getByRole("link", { name: "New Cron Job" });
    fireEvent.focus(cronLink);
    expect(heading()).toHaveTextContent("Create a new Cron Job");

    fireEvent.blur(list, { relatedTarget: document.body });
    expect(heading()).toHaveTextContent("Create a new Service");
  });

  it("links cards into the environment when scoped", () => {
    render(
      <ServiceChooserPage
        scope={{ projectId: "prj-1", environmentId: "evm-staging" }}
      />,
    );

    expect(
      screen.getByRole("link", { name: "New Web Service" }),
    ).toHaveAttribute("href", "/project/prj-1/environment/evm-staging/web/new");
    expect(screen.getByRole("link", { name: "New Postgres" })).toHaveAttribute(
      "href",
      "/project/prj-1/environment/evm-staging/new/database",
    );
    expect(screen.getByRole("link", { name: "New Key Value" })).toHaveAttribute(
      "href",
      "/project/prj-1/environment/evm-staging/new/redis",
    );
    expect(
      screen.getByRole("link", { name: "New Sandbox Group" }),
    ).toHaveAttribute(
      "href",
      "/project/prj-1/environment/evm-staging/sandbox-group/new",
    );
  });

  it("shares identical heading, grid and card count with ServiceChooserPageSkeleton", () => {
    const { container: ready } = render(<NewServiceChooserPage />);
    const { container: pending } = render(<ServiceChooserPageSkeleton />);

    const skeletonFrame = pending.querySelector(
      '[data-route-skeleton="service-chooser"]',
    );
    expect(skeletonFrame).not.toBeNull();
    expect(
      pending.querySelector('[data-skeleton-region="page-header"]'),
    ).toHaveTextContent("Create a new Service");
    expect(
      pending.querySelector('[data-skeleton-region="page-header"]'),
    ).toHaveTextContent("Select the type of service you'd like to create");

    const pendingGrid = pending.querySelector(
      '[data-skeleton-region="type-cards"]',
    );
    expect(pendingGrid).toHaveClass(CHOOSER_CLASS.grid);
    expect(pendingGrid?.children).toHaveLength(CHOOSER_CARDS.length);
    expect(ready.querySelector("ul")).toHaveClass(CHOOSER_CLASS.grid);
    expect(ready.querySelectorAll("ul > li")).toHaveLength(
      CHOOSER_CARDS.length,
    );
  });
});
