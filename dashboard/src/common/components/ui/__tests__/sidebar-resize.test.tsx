import { useLayoutEffect } from "react";
import { afterEach, describe, it, expect, beforeEach, vi } from "vitest";
import { act, render, screen, fireEvent, within } from "@testing-library/react";

// The real cookie helper is an isomorphic fn that resolves to its server
// (no-op) variant under vitest — there is no request context — so back it with
// an in-memory store here. This lets the tests seed a persisted value and
// assert what the provider writes, exercising the read/persist wiring directly.
// `setCookie` is a spy, for the options (the expiry) each write carries.
vi.mock("@/common/hooks/use-cookie-storage-state/cookie", () => {
  const store = new Map<string, string>();
  return {
    __cookieStore: store,
    getCookie: (key: string) => store.get(key),
    setCookie: vi.fn((key: string, value: string) =>
      store.set(key, String(value)),
    ),
    removeCookie: (key: string) => store.delete(key),
  };
});

import {
  getCookie,
  removeCookie,
  setCookie as seedCookie,
} from "@/common/hooks/use-cookie-storage-state/cookie";
import {
  Sidebar,
  SidebarContent,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
} from "../sidebar";
import {
  SIDEBAR_COOKIE_NAME,
  SIDEBAR_DEFAULT_WIDTH_PX,
  SIDEBAR_MAX_WIDTH_PX,
  SIDEBAR_MIN_WIDTH_PX,
} from "../sidebar-state";

// jsdom gives every element a zeroed getBoundingClientRect, so for the default
// left sidebar the drag math (clientX - wrapper.left) reduces to clientX — a
// pointerMove to clientX=N requests a width of N px.
function renderSidebar() {
  return render(
    <SidebarProvider>
      <Sidebar collapsible="icon">
        <SidebarContent>
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton tooltip="Projects">
                <span>Projects</span>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarContent>
      </Sidebar>
    </SidebarProvider>,
  );
}

const sidebarEl = () =>
  document.querySelector('[data-slot="sidebar"]') as HTMLElement;
const wrapperWidth = () =>
  (
    document.querySelector('[data-slot="sidebar-wrapper"]') as HTMLElement
  ).style.getPropertyValue("--sidebar-width");
const persisted = () => getCookie(SIDEBAR_COOKIE_NAME);
const FOR_A_YEAR = { expires: 365, sameSite: "lax", path: "/" };

/** Past the 200 ms in which a second toggle is dropped. */
const pastToggleGap = () => act(() => vi.advanceTimersByTime(200));
const click = (el: HTMLElement) => {
  fireEvent.pointerDown(el, { pointerId: 1, button: 0, clientX: 256 });
  fireEvent.pointerUp(el, { pointerId: 1, clientX: 257 });
};

describe("Sidebar resize + collapse (w2/m63)", () => {
  beforeEach(() => {
    removeCookie(SIDEBAR_COOKIE_NAME);
  });

  describe("persisted-state first paint (SSR read-back)", () => {
    it("renders collapsed at the remembered width from a signed cookie", () => {
      seedCookie(SIDEBAR_COOKIE_NAME, "-320");
      renderSidebar();
      expect(sidebarEl()).toHaveAttribute("data-state", "collapsed");
      // Icon-rail mode is engaged (the hook the label-hiding CSS keys off).
      expect(sidebarEl()).toHaveAttribute("data-collapsible", "icon");
      // Width memory is initialized even while collapsed, so re-expanding
      // restores it — and there is no width flash on hydration.
      expect(wrapperWidth()).toBe("320px");
    });

    it("renders expanded at the persisted width", () => {
      seedCookie(SIDEBAR_COOKIE_NAME, "300");
      renderSidebar();
      expect(sidebarEl()).toHaveAttribute("data-state", "expanded");
      expect(wrapperWidth()).toBe("300px");
      expect(screen.getByRole("separator")).toHaveAttribute(
        "aria-valuenow",
        "300",
      );
    });

    it("falls back to the default expanded width with no cookie", () => {
      renderSidebar();
      expect(sidebarEl()).toHaveAttribute("data-state", "expanded");
      expect(wrapperWidth()).toBe(`${SIDEBAR_DEFAULT_WIDTH_PX}px`);
    });
  });

  describe("drag to resize", () => {
    it("tracks the pointer within the band and commits + persists on release", () => {
      renderSidebar();
      const sep = screen.getByRole("separator");
      fireEvent.pointerDown(sep, { pointerId: 1, button: 0, clientX: 256 });
      fireEvent.pointerMove(sep, { pointerId: 1, clientX: 300 });
      // Live feedback: width var + aria-valuenow follow the pointer.
      expect(wrapperWidth()).toBe("300px");
      expect(sep).toHaveAttribute("aria-valuenow", "300");
      fireEvent.pointerUp(sep, { pointerId: 1, clientX: 300 });
      expect(wrapperWidth()).toBe("300px");
      expect(persisted()).toBe("300");
    });

    it("clamps a drag past the max width", () => {
      renderSidebar();
      const sep = screen.getByRole("separator");
      fireEvent.pointerDown(sep, { pointerId: 1, button: 0, clientX: 256 });
      fireEvent.pointerMove(sep, { pointerId: 1, clientX: 9999 });
      fireEvent.pointerUp(sep, { pointerId: 1, clientX: 9999 });
      expect(wrapperWidth()).toBe(`${SIDEBAR_MAX_WIDTH_PX}px`);
    });

    it("snaps to the collapsed rail when dragged below the threshold", () => {
      renderSidebar();
      const sep = screen.getByRole("separator");
      fireEvent.pointerDown(sep, { pointerId: 1, button: 0, clientX: 256 });
      fireEvent.pointerMove(sep, { pointerId: 1, clientX: 40 });
      fireEvent.pointerUp(sep, { pointerId: 1, clientX: 40 });
      expect(sidebarEl()).toHaveAttribute("data-state", "collapsed");
      // Negated remembered width persisted.
      expect(persisted()).toBe(`-${SIDEBAR_DEFAULT_WIDTH_PX}`);
    });

    it("re-expands when dragged back out from the collapsed rail", () => {
      seedCookie(SIDEBAR_COOKIE_NAME, "-256");
      renderSidebar();
      const sep = screen.getByRole("separator");
      expect(sidebarEl()).toHaveAttribute("data-state", "collapsed");
      fireEvent.pointerDown(sep, { pointerId: 1, button: 0, clientX: 48 });
      fireEvent.pointerMove(sep, { pointerId: 1, clientX: 300 });
      fireEvent.pointerUp(sep, { pointerId: 1, clientX: 300 });
      expect(sidebarEl()).toHaveAttribute("data-state", "expanded");
      expect(persisted()).toBe("300");
    });
  });

  describe("toggle affordances", () => {
    beforeEach(() => {
      vi.useFakeTimers();
    });
    afterEach(() => {
      vi.useRealTimers();
    });

    it("one click on the edge toggles, and never resizes", () => {
      renderSidebar();
      const sep = screen.getByRole("separator");
      click(sep);
      expect(sidebarEl()).toHaveAttribute("data-state", "collapsed");
      expect(persisted()).toBe(`-${SIDEBAR_DEFAULT_WIDTH_PX}`);
      pastToggleGap();
      click(sep);
      expect(sidebarEl()).toHaveAttribute("data-state", "expanded");
      expect(persisted()).toBe(`${SIDEBAR_DEFAULT_WIDTH_PX}`);
    });

    it("a double-click on the edge toggles once", () => {
      renderSidebar();
      const sep = screen.getByRole("separator");
      click(sep);
      act(() => vi.advanceTimersByTime(199));
      click(sep);
      fireEvent.doubleClick(sep);
      expect(sidebarEl()).toHaveAttribute("data-state", "collapsed");
    });

    it("a press the browser cancels does not toggle", () => {
      renderSidebar();
      const sep = screen.getByRole("separator");
      fireEvent.pointerDown(sep, { pointerId: 1, button: 0, clientX: 256 });
      fireEvent.pointerCancel(sep, { pointerId: 1, clientX: 256 });
      expect(sidebarEl()).toHaveAttribute("data-state", "expanded");
    });

    it("the item at the foot reads Collapse, then Expand", () => {
      renderSidebar();
      fireEvent.click(screen.getByRole("button", { name: "Collapse" }));
      expect(sidebarEl()).toHaveAttribute("data-state", "collapsed");
      pastToggleGap();
      fireEvent.click(screen.getByRole("button", { name: "Expand" }));
      expect(sidebarEl()).toHaveAttribute("data-state", "expanded");
    });

    it("the edge's tooltip follows a resting pointer, and hides on a press", () => {
      renderSidebar();
      const sep = screen.getByRole("separator");
      fireEvent.pointerMove(sep, { clientX: 256, clientY: 300 });
      expect(screen.queryByRole("tooltip")).toBeNull();
      act(() => vi.advanceTimersByTime(100));
      const tooltip = screen.getByRole("tooltip");
      expect(within(tooltip).getByText("Drag to resize")).toBeInTheDocument();
      expect(tooltip).toHaveTextContent("Click to collapse[");

      click(sep);
      expect(screen.queryByRole("tooltip")).toBeNull();
      expect(sep).toHaveAccessibleName("Expand sidebar");
      fireEvent.pointerMove(sep, { clientX: 48, clientY: 300 });
      act(() => vi.advanceTimersByTime(100));
      expect(screen.getByRole("tooltip").textContent).toBe("Expand sidebar[");
      fireEvent.pointerLeave(sep);
      expect(screen.queryByRole("tooltip")).toBeNull();
    });

    it("Enter toggles and Arrow keys resize", () => {
      renderSidebar();
      const sep = screen.getByRole("separator");
      fireEvent.keyDown(sep, { key: "ArrowLeft" });
      expect(wrapperWidth()).toBe(`${SIDEBAR_DEFAULT_WIDTH_PX - 16}px`);
      expect(sep).toHaveAttribute(
        "aria-valuenow",
        `${SIDEBAR_DEFAULT_WIDTH_PX - 16}`,
      );
      fireEvent.keyDown(sep, { key: "Enter" });
      expect(sidebarEl()).toHaveAttribute("data-state", "collapsed");
    });
  });

  describe("keyboard shortcuts (w39/004)", () => {
    const state = () => sidebarEl().getAttribute("data-state");

    it("[ toggles and persists; a second within 200 ms is dropped", () => {
      vi.useFakeTimers();
      try {
        renderSidebar();
        // False: the key was taken, so nothing else acts on it.
        expect(fireEvent.keyDown(document.body, { key: "[" })).toBe(false);
        expect(state()).toBe("collapsed");
        expect(persisted()).toBe(`-${SIDEBAR_DEFAULT_WIDTH_PX}`);
        act(() => vi.advanceTimersByTime(199));
        fireEvent.keyDown(document.body, { key: "[" });
        expect(state()).toBe("collapsed");
        act(() => vi.advanceTimersByTime(1));
        fireEvent.keyDown(document.body, { key: "[" });
        expect(state()).toBe("expanded");
        expect(persisted()).toBe(`${SIDEBAR_DEFAULT_WIDTH_PX}`);
      } finally {
        vi.useRealTimers();
      }
    });

    it.each(["metaKey", "ctrlKey"])(
      "%s-B still toggles, from a field too",
      (mod) => {
        renderSidebar();
        const input = document.body.appendChild(
          document.createElement("input"),
        );
        fireEvent.keyDown(input, { key: "b", [mod]: true });
        input.remove();
        expect(state()).toBe("collapsed");
      },
    );

    it.each([
      ["Ctrl is held", { ctrlKey: true }],
      ["Cmd is held", { metaKey: true }],
      ["Alt is held", { altKey: true }],
      ["Shift is held", { shiftKey: true }],
      ["the key repeats", { repeat: true }],
      ["an input method is composing", { isComposing: true }],
    ])("[ does nothing while %s", (_when, init) => {
      renderSidebar();
      fireEvent.keyDown(document.body, { key: "[", ...init });
      expect(state()).toBe("expanded");
    });

    it.each([
      ["an input", "<input />"],
      // xterm, the web shell, takes its keys through a textarea.
      ["a textarea", "<textarea></textarea>"],
      ["an editor", '<div contenteditable="true"><p></p></div>'],
    ])("[ is typed, not taken, in %s", (_where, html) => {
      renderSidebar();
      const host = document.body.appendChild(document.createElement("div"));
      host.innerHTML = html;
      const field = host.querySelector("p") ?? host.firstElementChild!;
      expect(fireEvent.keyDown(field, { key: "[" })).toBe(true);
      host.remove();
      expect(state()).toBe("expanded");
    });

    it.each(["dialog", "alertdialog"])(
      "[ does nothing behind an open %s",
      (role) => {
        renderSidebar();
        const modal = document.body.appendChild(document.createElement("div"));
        modal.setAttribute("role", role);
        modal.dataset.state = "open";
        fireEvent.keyDown(document.body, { key: "[" });
        modal.remove();
        expect(state()).toBe("expanded");
      },
    );

    it("[ leaves a phone's drawer closed, and the cookie alone", () => {
      const width = window.innerWidth;
      window.innerWidth = 390;
      try {
        renderSidebar();
        fireEvent.keyDown(document.body, { key: "[" });
        expect(screen.queryByRole("dialog")).toBeNull();
        expect(persisted()).toBeUndefined();
      } finally {
        window.innerWidth = width;
      }
    });
  });

  describe("how long the state is kept (w39/004)", () => {
    beforeEach(() => {
      vi.mocked(seedCookie).mockClear();
    });

    it("a toggle is kept for a year", () => {
      renderSidebar();
      fireEvent.keyDown(document.body, { key: "[" });
      expect(seedCookie).toHaveBeenCalledExactlyOnceWith(
        SIDEBAR_COOKIE_NAME,
        `-${SIDEBAR_DEFAULT_WIDTH_PX}`,
        FOR_A_YEAR,
      );
    });

    it("loading writes the same value back for another year", () => {
      seedCookie(SIDEBAR_COOKIE_NAME, "-320");
      vi.mocked(seedCookie).mockClear();
      renderSidebar();
      expect(seedCookie).toHaveBeenCalledExactlyOnceWith(
        SIDEBAR_COOKIE_NAME,
        "-320",
        FOR_A_YEAR,
      );
    });

    it("renews what the cookie holds now, not what this page rendered", () => {
      seedCookie(SIDEBAR_COOKIE_NAME, "300");
      // Another tab collapses the sidebar between the render and the effect.
      function OtherTab() {
        useLayoutEffect(() => {
          seedCookie(SIDEBAR_COOKIE_NAME, "-300");
        }, []);
        return null;
      }
      render(
        <SidebarProvider>
          <OtherTab />
        </SidebarProvider>,
      );
      expect(persisted()).toBe("-300");
    });

    it.each([undefined, "", "garbage"])(
      "loading with %j writes nothing",
      (raw) => {
        if (raw !== undefined) seedCookie(SIDEBAR_COOKIE_NAME, raw);
        vi.mocked(seedCookie).mockClear();
        renderSidebar();
        expect(seedCookie).not.toHaveBeenCalled();
      },
    );
  });

  describe("ARIA window-splitter semantics", () => {
    it("exposes separator role + orientation + value range", () => {
      renderSidebar();
      const sep = screen.getByRole("separator");
      expect(sep).toHaveAttribute("aria-orientation", "vertical");
      expect(sep).toHaveAttribute("aria-valuemin", `${SIDEBAR_MIN_WIDTH_PX}`);
      expect(sep).toHaveAttribute("aria-valuemax", `${SIDEBAR_MAX_WIDTH_PX}`);
      expect(sep).toHaveAttribute(
        "aria-valuenow",
        `${SIDEBAR_DEFAULT_WIDTH_PX}`,
      );
    });
  });
});
