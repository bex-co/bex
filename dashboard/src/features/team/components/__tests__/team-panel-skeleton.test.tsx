import { beforeEach, describe, expect, it, vi } from "vitest";
import { render } from "@testing-library/react";
import { TeamRowView } from "@/features/team/components/team-row";
import { PLACEHOLDER_USER_ID } from "@/features/team/hooks/use-own-identity";
import {
  TeamMembersSkeleton,
  TeamPanelSkeleton,
} from "@/features/team/components/team-panel-skeleton";

// The root route's session (Kratos whoami), as UserNav reads it.
let session: unknown = null;
vi.mock("@/common/hooks/use-root-context", () => ({
  useRootContext: () => ({ session }),
}));

beforeEach(() => {
  session = null;
});

// The fixture of w7/094's production walk: 36 characters, which wrap over two
// lines at 390 where the placeholder fits on one.
const EMAIL = "qa-20261119-w7094-member@example.com";
const IDENTITY_ID = "9b2e4c1a-7d3f-4e8b-a6c5-1f0e2d3c4b5a";

/** The member cell's email and id line, in the frame or on the ready row. */
function ownCell(row: Element) {
  const cell = row.querySelector("td")!;
  return {
    // The first span after the avatar (w1/m648).
    email: cell.querySelector(":scope > div > span:not([data-slot])")!,
    subject: cell.querySelector(":scope > div.font-mono")!,
  };
}

function cellText(row: Element): string {
  const cell = row.querySelector("td")!.cloneNode(true) as Element;
  cell.querySelectorAll('[data-slot="monogram"]').forEach((m) => m.remove());
  return cell.textContent ?? "";
}

/** A class list without the colour, the one thing the frame changes. */
function layoutClasses(element: Element): string[] {
  return [...element.classList].filter(
    (name) => name !== "text-transparent" && name !== "text-muted-foreground",
  );
}

function renderFrame(canManage: boolean) {
  const { container, unmount } = render(
    <TeamMembersSkeleton canManage={canManage} />,
  );
  const row = container.querySelector("[data-skeleton-region=member-row]")!;
  return { row, unmount };
}

function renderReadyOwnRow(canManage: boolean) {
  const { container, unmount } = render(
    <table>
      <tbody>
        <TeamRowView
          row={{
            kind: "member",
            member: {
              userId: PLACEHOLDER_USER_ID,
              email: EMAIL,
              role: canManage ? "ADMIN" : "DEVELOPER",
              createdAt: null,
              mfaEnabled: false,
              identityResolved: true,
              isSelf: true,
            },
          }}
          canManage={canManage}
          assignableRoles={["DEVELOPER", "ADMIN"]}
          soleMember={false}
          busy={false}
          onChangeRole={vi.fn()}
          onAction={vi.fn()}
        />
      </tbody>
    </table>,
  );
  return { row: container.querySelector("tr")!, unmount };
}

describe("TeamMembersSkeleton's own row (w7/095)", () => {
  // At 390 the ready row wraps a long email over two lines and drops "(you)"
  // to a third; a frame that lays out a short placeholder stays on one, so
  // Team grows by 44 px when the page lands. The frame lays out the caller's
  // own text, transparent, in TeamRowView's classes.
  it.each([
    ["an Admin", true],
    ["a member", false],
  ])(
    "lays out the session's email and identity id as %s's ready row does",
    (_who, canManage) => {
      session = { identity: { id: IDENTITY_ID, traits: { email: EMAIL } } };
      const frame = renderFrame(canManage);
      const pending = ownCell(frame.row);
      const ready = renderReadyOwnRow(canManage);
      const loaded = ownCell(ready.row);

      expect(pending.email).toHaveTextContent(EMAIL);
      expect(pending.email).toHaveClass("text-transparent");
      expect(layoutClasses(pending.email)).toEqual(layoutClasses(loaded.email));
      expect(pending.subject).toHaveTextContent(PLACEHOLDER_USER_ID);
      expect(pending.subject).toHaveClass("text-transparent");
      expect(layoutClasses(pending.subject)).toEqual(
        layoutClasses(loaded.subject),
      );
      // The same words, the avatar's monogram letter aside (w1/m648).
      expect(cellText(frame.row)).toBe(cellText(ready.row));
      expect(frame.row.querySelector("td .rounded-full")).not.toBeNull();
      frame.unmount();
      ready.unmount();
    },
  );

  it("keeps the placeholder text without a session", () => {
    const frame = renderFrame(true);
    const pending = ownCell(frame.row);
    expect(pending.email).toHaveTextContent("member@example.com");
    expect(pending.subject).toHaveTextContent(PLACEHOLDER_USER_ID);
    frame.unmount();
  });
});

// w10/081: a workspace known to be on Hobby loads into Render's upgrade wall,
// so its frame already has no Invite and holds the footer strip's box.
describe("TeamPanelSkeleton on Hobby (w10/081)", () => {
  it("draws the wall's strip in Invite's place, over dimmed rows", () => {
    const { container } = render(<TeamPanelSkeleton hobbyWall />);
    expect(container.querySelector("[data-slot=card-action]")).toBeNull();
    const strip = container.querySelector(
      "[data-skeleton-item=team-hobby-wall]",
    );
    expect(strip).toHaveTextContent(
      "ProCollaborate with unlimited team members by upgrading to the Pro plan.Upgrade",
    );
    expect(strip).toHaveAttribute("aria-hidden", "true");
    expect(container.querySelector("[data-slot=card-content]")).toHaveAttribute(
      "inert",
    );
  });

  it("keeps a paid workspace's Invite and no strip", () => {
    const { container } = render(<TeamPanelSkeleton />);
    expect(
      container.querySelector("[data-slot=card-action]"),
    ).toHaveTextContent("Invite");
    expect(
      container.querySelector("[data-skeleton-item=team-hobby-wall]"),
    ).toBeNull();
    expect(
      container.querySelector("[data-slot=card-content]"),
    ).not.toHaveAttribute("inert");
  });
});
