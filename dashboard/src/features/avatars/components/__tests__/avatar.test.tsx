import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import {
  UserAvatar,
  WorkspaceAvatar,
} from "@/features/avatars/components/avatar";
import { gravatarHash } from "@/features/avatars/lib/avatar-utils";
import { sha256Hex } from "@/common/lib/utils/sha256";
import { stubGravatar } from "@/test/gravatar";

// The three cases every avatar site draws (w1/m648): an upload, else (for a
// person) the Gravatar, else the monogram, and a Gravatar 404 is the monogram
// with no broken image.

vi.mock("@/config/config", () => ({
  config: { apiBaseUrl: "https://api.bex.test" },
}));

const { probes, answer } = stubGravatar();

const monogram = (container: HTMLElement) =>
  container.querySelector<HTMLElement>('[data-slot="monogram"]');

describe("UserAvatar", () => {
  it("shows an upload, on the API origin when bex-api answers a path", () => {
    render(<UserAvatar email="ada@example.com" imageURL="/v1/avatars/k1" />);
    const img = screen.getByRole("img", {
      name: "User-uploaded Avatar for ada@example.com",
    });
    expect(img).toHaveAttribute("src", "https://api.bex.test/v1/avatars/k1");
    expect(probes).toEqual([]);
  });

  it("falls back to the default when the upload cannot load", async () => {
    const { container } = render(
      <UserAvatar email="ada@example.com" imageURL="https://x.test/a.jpg" />,
    );
    fireEvent.error(screen.getByRole("img"));
    await waitFor(() => expect(monogram(container)).toHaveTextContent("A"));
  });

  it("shows the Gravatar when the email has one", async () => {
    answer(true);
    render(<UserAvatar email=" Ada@Example.com" size="large" />);
    const hash = await sha256Hex("ada@example.com");
    const img = await screen.findByRole("img", {
      name: "Gravatar for ada@example.com",
    });
    expect(img).toHaveAttribute(
      "src",
      `https://en.gravatar.com/avatar/${hash}?s=32&r=x&d=404`,
    );
    // One image, the size this screen shows: the probe already fetched it.
    expect(img).not.toHaveAttribute("srcset");
    expect(probes).toEqual([img.getAttribute("src")]);
  });

  it("draws the monogram on a Gravatar 404, never a broken image, and does not ask again", async () => {
    const { container, unmount } = render(
      <UserAvatar email="ada@example.com" />,
    );
    await waitFor(() => expect(probes).toHaveLength(1));
    await act(async () => {});
    expect(screen.queryByRole("img")).toBeNull();
    const letter = monogram(container);
    expect(letter).toHaveTextContent("A");
    // Render's palette for ada@example.com: orange.
    expect(letter).toHaveStyle({ backgroundColor: "#ffedd5" });
    unmount();

    // The miss is remembered: a second avatar for the same email draws the
    // monogram with no second request.
    render(<UserAvatar email="ada@example.com" />);
    await act(async () => {});
    expect(probes).toHaveLength(1);
  });

  // The hash settles after the avatar is gone: awaiting the same promise the
  // avatar waits on runs its callback first, so a stale probe is in `probes`
  // by the time the test reads it.
  it("asks Gravatar nothing for an avatar unmounted before its hash settles", async () => {
    answer(true);
    const { unmount } = render(<UserAvatar email="grace@example.com" />);
    unmount();
    await act(async () => {
      await gravatarHash("grace@example.com");
    });
    expect(probes).toEqual([]);
  });

  it("asks Gravatar only for the size it shows when the size changes before its hash settles", async () => {
    answer(true);
    const { rerender } = render(
      <UserAvatar email="hopper@example.com" size="medium" />,
    );
    rerender(<UserAvatar email="hopper@example.com" size="large" />);
    const hash = await sha256Hex("hopper@example.com");
    const img = await screen.findByRole("img", {
      name: "Gravatar for hopper@example.com",
    });
    const large = `https://en.gravatar.com/avatar/${hash}?s=32&r=x&d=404`;
    expect(img).toHaveAttribute("src", large);
    expect(probes).toEqual([large]);
  });
});

describe("WorkspaceAvatar", () => {
  it("shows the workspace's upload", () => {
    render(
      <WorkspaceAvatar
        id="tea-acme"
        name="acme"
        imageURL="https://api.bex.test/v1/avatars/k2"
      />,
    );
    expect(
      screen.getByRole("img", { name: "User-uploaded Avatar" }),
    ).toHaveAttribute("src", "https://api.bex.test/v1/avatars/k2");
  });

  it("is the monogram of its name colored by its id, with no Gravatar", async () => {
    const { container } = render(<WorkspaceAvatar id="tea-acme" name="acme" />);
    await act(async () => {});
    expect(monogram(container)).toHaveTextContent("A");
    expect(monogram(container)).toHaveStyle({ backgroundColor: "#dcfce7" });
    expect(probes).toEqual([]);
  });
});
