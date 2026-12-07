import { act, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  ShellFrame,
  ShellOverlay,
  ShellWindow,
} from "@/common/components/shell-frame";
import {
  SHELL_RESIZE_DEBOUNCE_MS,
  shellBoxHeight,
} from "@/common/hooks/use-shell-box-height";
import {
  initialThemeContext,
  ThemeProviderContext,
} from "@/common/providers/theme-provider/context";

// w1/m763: Render's terminal height (`useSSHAddress`), measured on jsdom's
// layout stubbed. The page is a scroller with the box in it, and the window
// `innerHeight` tall.
const layout = vi.hoisted(() => ({
  boxTop: 0,
  scrollTop: 0,
  observed: [] as ResizeObserverCallback[],
}));

function rect(top: number, height: number): DOMRect {
  return {
    top,
    bottom: top + height,
    height,
    left: 0,
    right: 0,
    width: 0,
    x: 0,
    y: top,
    toJSON: () => ({}),
  } as DOMRect;
}

beforeEach(() => {
  vi.useFakeTimers();
  Object.assign(layout, { boxTop: 277, scrollTop: 0, observed: [] });
  vi.stubGlobal("innerHeight", 900);
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(callback: ResizeObserverCallback) {
        layout.observed.push(callback);
      }
      observe() {}
      disconnect() {}
    },
  );
  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(
    function (this: HTMLElement) {
      // Where each sits in the window, the page scrolled `scrollTop`.
      const top = layout.boxTop - layout.scrollTop;
      const height = this.closest("[data-shell-box]")
        ? Number.parseFloat(this.style.height) || 0
        : 0;
      if (this.hasAttribute("data-shell-box")) return rect(top, height);
      return rect(0, 0);
    },
  );
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

function Page({ maximized = false }: { maximized?: boolean }) {
  return (
    <div
      data-page-scroll=""
      ref={(el) => {
        if (el) el.scrollTop = layout.scrollTop;
      }}
    >
      <div>
        <ShellOverlay
          maximized={maximized}
          minimize={<button>Minimize</button>}
        >
          <ShellFrame testId="box" size={maximized ? "maximized" : "page"} />
        </ShellOverlay>
      </div>
    </div>
  );
}

const height = () => screen.getByTestId("box").style.height;

describe("the Shell's box height (w1/m763)", () => {
  it("is Render's rule: the room under its top, less the gap, at least 300", () => {
    expect(shellBoxHeight({ top: 277, windowHeight: 900, gap: 96 })).toBe(527);
    expect(shellBoxHeight({ top: 277, windowHeight: 600, gap: 96 })).toBe(300);
    expect(shellBoxHeight({ top: 60, windowHeight: 900, gap: 16 })).toBe(824);
  });

  // w1/235: Render's `windowHeight − top − 48 − 48`, whatever follows the
  // box in its card, at every width.
  it("ends 96 px above the window's bottom, as Render's terminal does", () => {
    render(<Page />);
    // 900 − 277 − 96
    expect(height()).toBe("527px");
    expect(screen.getByTestId("box")).toHaveAttribute("data-shell-box", "page");
  });

  it("is never shorter than 300 px", () => {
    vi.stubGlobal("innerHeight", 600);
    render(<Page />);
    expect(height()).toBe("300px");
  });

  it("measures a scrolled page as an unscrolled one", () => {
    layout.scrollTop = 200;
    render(<Page />);
    expect(height()).toBe("527px");
  });

  it("reaches 16 px above the window's bottom when maximized", () => {
    layout.boxTop = 60;
    render(<Page maximized />);
    expect(height()).toBe("824px");
    expect(screen.getByTestId("box")).toHaveAttribute(
      "data-shell-box",
      "maximized",
    );
  });

  it("follows a window resize after Render's debounce, not before", () => {
    render(<Page />);
    expect(height()).toBe("527px");
    vi.stubGlobal("innerHeight", 800);
    act(() => void window.dispatchEvent(new Event("resize")));
    act(() => void vi.advanceTimersByTime(SHELL_RESIZE_DEBOUNCE_MS - 1));
    expect(height()).toBe("527px");
    act(() => void vi.advanceTimersByTime(1));
    expect(height()).toBe("427px");
  });

  it("follows what sits above it when the page's content resizes", () => {
    render(<Page />);
    // A description wrapping onto another line moves the box down 20 px.
    layout.boxTop = 297;
    act(() => {
      for (const callback of layout.observed)
        callback([], {} as ResizeObserver);
    });
    expect(height()).toBe("527px");
    act(() => void vi.advanceTimersByTime(SHELL_RESIZE_DEBOUNCE_MS));
    expect(height()).toBe("507px");
  });

  it("keeps its CSS estimate until it is measured", () => {
    // jsdom without layout: nothing sits below the window's top.
    vi.restoreAllMocks();
    render(<ShellFrame testId="box" />);
    const box = screen.getByTestId("box");
    expect(box.style.height).toBe("");
    expect(box.className).toContain("h-[max(300px,calc(100dvh-386px))]");
  });

  it("is Render's fixed 300 px for the Free sample", () => {
    render(<ShellFrame testId="box" size="sample" />);
    const box = screen.getByTestId("box");
    expect(box).toHaveClass("h-[300px]");
    expect(box.style.height).toBe("");
  });
});

describe("ShellOverlay (w1/m763)", () => {
  it("puts the box over the whole window under its Minimize row, and back", () => {
    const { rerender, container } = render(<Page />);
    const box = screen.getByTestId("box");
    expect(container.querySelector("[data-shell-overlay]")).toBeNull();
    expect(screen.queryByRole("button", { name: "Minimize" })).toBeNull();

    rerender(<Page maximized />);
    const overlay = container.querySelector("[data-shell-overlay]")!;
    expect(overlay).toHaveClass("fixed", "inset-0", "z-50", "p-4");
    expect(screen.getByRole("button", { name: "Minimize" })).toBeVisible();
    // The same box, moved, not a new one: a terminal in it keeps its session.
    expect(screen.getByTestId("box")).toBe(box);

    rerender(<Page />);
    expect(screen.getByTestId("box")).toBe(box);
  });
});

// w1/250: Render's frame is dark whatever the page's theme.
describe("ShellWindow", () => {
  it.each([
    [false, ["dark"]],
    // High Contrast Mode keeps its dark twin inside it.
    [true, ["dark", "high-contrast"]],
  ])("is dark with High Contrast Mode %s", (highContrast, classes) => {
    const { container } = render(
      <ThemeProviderContext.Provider
        value={{ ...initialThemeContext, theme: "light", highContrast }}
      >
        <ShellWindow>terminal</ShellWindow>
      </ThemeProviderContext.Provider>,
    );
    const frame = container.querySelector("[data-shell-window]")!;
    expect(frame).toHaveClass(...classes);
    expect(frame.classList.contains("high-contrast")).toBe(highContrast);
  });
});
