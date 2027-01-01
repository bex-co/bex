import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import i18n, { ensureLanguage } from "@/i18n/init";
import { WebShellPanel } from "@/features/services/components/web-shell-panel";
import { ServiceShellSkeleton } from "@/features/services/components/service-shell-skeleton";
import type { ShellGate } from "@/features/services/hooks/use-shell-gate";
import {
  type ShellInstance,
  useShellInstance,
} from "@/features/services/hooks/use-shell-instance";

const refresh = async () => {};
const allowed: ShellGate = {
  gate: { kind: "ready" },
  reason: undefined,
  refresh,
};
const checking: ShellGate = {
  gate: { kind: "checking" },
  reason: "Checking whether you can perform this action…",
  refresh,
};
const adminOnly: ShellGate = {
  gate: { kind: "denied", reasonKey: "capabilities.actionAdminOnly" },
  reason: "This action is limited to admins.",
  refresh,
};
const unconfirmed: ShellGate = {
  gate: { kind: "unavailable", reasonKey: "capabilities.actionUnavailable" },
  reason: "The server could not confirm this action right now. Try again.",
  refresh,
};
const noReleaseYet: ShellGate = {
  gate: {
    kind: "blocked",
    precondition: "no_running_instance",
    reasonKey: "capabilities.blockedNoRunningInstance",
  },
  reason: "The service has no running instance yet.",
  refresh,
};

// The list useServiceInstances reads, and what a refetch answers.
const list = vi.hoisted(() => ({
  listed: [] as { id: string; acceptsShell: boolean }[],
  answered: true,
  refetch: vi.fn(async () => undefined as unknown),
}));
vi.mock("@/features/services/hooks/use-service-instances", () => ({
  useServiceInstances: () => ({ ...list }),
}));

const toasts = vi.hoisted(() => ({ info: vi.fn() }));
vi.mock("sonner", () => ({ toast: toasts }));

// Stands in for the terminal without opening a socket: what it is pointed
// at, how many have mounted, and the gateway's instance_gone.
const terminals = vi.hoisted(() => ({ mounted: 0 }));
vi.mock("@/features/services/components/web-shell-terminal", async () => {
  const { useEffect } = await import("react");
  return {
    WebShellTerminal: ({
      instanceId,
      onInstanceGone,
      onAccessEnded,
      onRefused,
      maximized,
      ephemeral = false,
    }: {
      instanceId?: string;
      onInstanceGone: (instanceId: string) => void;
      onAccessEnded?: () => void;
      onRefused: () => void;
      maximized: boolean;
      ephemeral?: boolean;
    }) => {
      useEffect(() => {
        terminals.mounted++;
      }, []);
      return (
        <>
          <div
            data-testid="terminal-target"
            data-maximized={String(maximized)}
            data-ephemeral={String(ephemeral)}
          >
            {instanceId ?? "unnamed"}
          </div>
          <button onClick={() => instanceId && onInstanceGone(instanceId)}>
            gateway: instance_gone
          </button>
          <button onClick={() => onRefused()}>bex-api: mint refused</button>
          <button onClick={() => onAccessEnded?.()}>gateway: revoked</button>
          {/* What xterm.js does with a key it handles (w1/m763). */}
          <textarea
            aria-label="Terminal input"
            onKeyDown={(event) => event.nativeEvent.stopPropagation()}
          />
        </>
      );
    },
  };
});

function lists(...ids: string[]) {
  list.listed = ids.map((id) => ({
    id: `srv-x-${id}`,
    acceptsShell: true,
  }));
}

const onParamChange = vi.fn();
const onMaximizedChange = vi.fn();

function Panel({
  serviceId = "srv-x",
  param,
  shell = allowed,
  maximized: initiallyMaximized = false,
  unreleased = false,
}: {
  serviceId?: string;
  param?: string;
  shell?: ShellGate;
  /** `?mode=maximize` when the page loads; the panel's toggles change it. */
  maximized?: boolean;
  /** No release of the service has gone live (w1/201). */
  unreleased?: boolean;
}) {
  const instance = useShellInstance({
    serviceId,
    param,
    skip: false,
    announce: shell.gate.kind === "ready",
    onParamChange,
  });
  const [maximized, setMaximized] = useState(initiallyMaximized);
  return (
    <>
      <WebShellPanel
        serviceId={serviceId}
        instance={instance}
        shell={shell}
        maximized={maximized}
        onMaximizedChange={(next) => {
          onMaximizedChange(next);
          setMaximized(next);
        }}
        unreleased={unreleased}
      />
      <output data-testid="named">{instance.named ?? "none"}</output>
    </>
  );
}

const target = () => screen.getByTestId("terminal-target").textContent;
const picker = () =>
  screen.getByRole("combobox", { name: /^Select an instance/ });

beforeEach(() => {
  lists("pod01", "pod02");
  list.answered = true;
  list.refetch.mockReset().mockResolvedValue(undefined);
  toasts.info.mockReset();
  onParamChange.mockReset();
  onMaximizedChange.mockReset();
  terminals.mounted = 0;
});

// w1/m691, docs/render-artifacts/shell-page.md § Instances.
describe("the Shell's instance", () => {
  it("opens on the first instance, named, and offers no other choice but them", async () => {
    render(<Panel />);
    expect(target()).toBe("srv-x-pod01");
    expect(picker()).toHaveTextContent("pod01");

    await userEvent.click(picker());
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual(["pod01", "pod02"]);
  });

  it("opens on the instance the URL names", () => {
    render(<Panel param="pod02" />);
    expect(target()).toBe("srv-x-pod02");
    expect(toasts.info).not.toHaveBeenCalled();
  });

  // w3-routine/378: that terminal takes the focus.
  it("keeps the focus from the picker once another instance is picked", async () => {
    render(<Panel />);
    /** Radix gives the focus back a moment after the list closes. */
    const settle = () =>
      act(() => new Promise((resolve) => setTimeout(resolve, 50)));
    await userEvent.click(picker());
    await userEvent.click(screen.getByRole("option", { name: "pod02" }));
    await settle();
    expect(picker()).not.toHaveFocus();

    await userEvent.click(picker());
    await userEvent.keyboard("{Escape}");
    await settle();
    expect(picker()).toHaveFocus();
  });

  it("opens a new terminal on the picked instance, and names it in the URL", async () => {
    const { rerender } = render(<Panel param="pod01" />);
    expect(onParamChange).not.toHaveBeenCalled();
    await userEvent.click(picker());
    await userEvent.click(screen.getByRole("option", { name: "pod02" }));
    expect(target()).toBe("srv-x-pod02");
    expect(terminals.mounted).toBe(2);
    expect(onParamChange).toHaveBeenCalledExactlyOnceWith("pod02");
    expect(screen.getByTestId("named")).toHaveTextContent("srv-x-pod02");

    // The URL catching up changes nothing.
    rerender(<Panel param="pod02" />);
    expect(target()).toBe("srv-x-pod02");
    expect(terminals.mounted).toBe(2);
    expect(onParamChange).toHaveBeenCalledOnce();
    expect(toasts.info).not.toHaveBeenCalled();
  });

  // w4/m733, w4/m736: the picker names an instance by the slug a log row and
  // the metrics menu show; the terminal opens on the whole id.
  it("names a 20-character instance id by its five-character slug", () => {
    list.listed = [
      { id: "srv-x-ohoplujmv928mnmaj7j7", acceptsShell: true },
      { id: "srv-x-a1b2c", acceptsShell: true },
    ];
    render(<Panel />);
    expect(target()).toBe("srv-x-ohoplujmv928mnmaj7j7");
    expect(picker()).toHaveTextContent("ohopl");
    expect(picker()).not.toHaveTextContent("ohoplujmv928mnmaj7j7");
  });

  it("names an instance by the suffix its id ends in, a lengthened one too", async () => {
    lists("ohoplu", "ohoplv");
    render(<Panel />);
    expect(picker()).toHaveTextContent("ohoplu");
    await userEvent.click(picker());
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual(["ohoplu", "ohoplv"]);
  });

  // A 20-character id from before w4/m736, as an old link or a stored event
  // carries, names the listed instance whose id it begins, as the gateway
  // reads it (ADR035 step 5).
  it("opens on the listed instance a 20-character id begins with", () => {
    lists("a1b2c", "ohopl");
    render(<Panel param="ohoplujmv928mnmaj7j7" />);
    expect(target()).toBe("srv-x-ohopl");
    expect(toasts.info).not.toHaveBeenCalled();
    expect(onParamChange).toHaveBeenLastCalledWith("ohopl");
  });

  it("announces a 20-character id that begins no listed instance's", () => {
    lists("a1b2c", "ohopl");
    render(<Panel param="zzzzzujmv928mnmaj7j7" />);
    expect(target()).toBe("srv-x-a1b2c");
    expect(toasts.info).toHaveBeenCalledOnce();
  });

  it("names neither of two lengthened ids by the five characters they share", () => {
    lists("ohoplu", "ohoplv");
    render(<Panel param="ohopl" />);
    expect(target()).toBe("srv-x-ohoplu");
    expect(toasts.info).toHaveBeenCalledOnce();
  });

  it("names an instance in the URL only while several run", () => {
    const { rerender } = render(<Panel />);
    expect(onParamChange).toHaveBeenLastCalledWith("pod01");
    rerender(<Panel param="pod01" />);

    lists("pod01");
    rerender(<Panel param="pod01" />);
    expect(onParamChange).toHaveBeenLastCalledWith(undefined);
    expect(screen.getByTestId("named")).toHaveTextContent("none");
    expect(target()).toBe("srv-x-pod01");
    expect(terminals.mounted).toBe(1);
  });

  it("writes a whole id in the URL as its suffix", () => {
    render(<Panel param="srv-x-pod02" />);
    expect(target()).toBe("srv-x-pod02");
    expect(onParamChange).toHaveBeenCalledExactlyOnceWith("pod02");
  });

  it("reads the list again as the picker opens", async () => {
    render(<Panel param="pod01" />);
    expect(list.refetch).not.toHaveBeenCalled();
    await userEvent.click(picker());
    expect(list.refetch).toHaveBeenCalledOnce();
  });

  it("shows one instance in a read-only picker that says why", async () => {
    lists("pod01");
    render(<Panel />);
    expect(picker()).toHaveTextContent("pod01");
    expect(picker()).toBeDisabled();
    // Read-only, not unavailable: it is not dimmed.
    expect(picker()).toHaveClass("disabled:opacity-100");
    await userEvent.tab();
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "This service only has one instance. If it scales up, you can SSH into different instances.",
    );
  });

  it("has no picker while no instance runs, and lets the server say why", () => {
    lists();
    const { rerender } = render(<Panel param="pod09" />);
    expect(screen.queryByRole("combobox")).toBeNull();
    expect(target()).toBe("unnamed");
    expect(toasts.info).not.toHaveBeenCalled();
    expect(onParamChange).toHaveBeenLastCalledWith(undefined);

    // It opens on the first to start.
    lists("pod01");
    rerender(<Panel />);
    expect(target()).toBe("srv-x-pod01");
    expect(toasts.info).not.toHaveBeenCalled();
  });

  it("opens no terminal, and leaves the URL alone, until the list has answered", () => {
    list.answered = false;
    lists();
    const { rerender } = render(<Panel param="pod02" />);
    expect(screen.queryByTestId("terminal-target")).toBeNull();
    // The terminal's own box, the size the terminal and its loading frame
    // take (w1/m692): measured by Render's rule in the page (w1/m763). It
    // shows Render's starting spinner and "Connecting…", with no status bar,
    // as the frame and the terminal do while a shell starts (w1/203).
    const waiting = screen.getByTestId("web-shell-awaiting-instances");
    expect(waiting).toHaveAttribute("data-shell-box", "page");
    expect(waiting.querySelector("[data-shell-starting]")).toHaveTextContent(
      "Connecting…",
    );
    expect(waiting.querySelector(':scope > [role="status"]')).toBeNull();
    expect(onParamChange).not.toHaveBeenCalled();

    list.answered = true;
    lists("pod01", "pod02");
    rerender(<Panel param="pod02" />);
    expect(target()).toBe("srv-x-pod02");
    expect(terminals.mounted).toBe(1);
  });

  it("starts over for another service", () => {
    const { rerender } = render(<Panel key="srv-x" param="pod02" />);
    expect(target()).toBe("srv-x-pod02");
    list.listed = [{ id: "srv-y-pod07", acceptsShell: true }];
    rerender(<Panel key="srv-y" serviceId="srv-y" />);
    expect(target()).toBe("srv-y-pod07");
    expect(toasts.info).not.toHaveBeenCalled();
  });
});

// w1/199, docs/render-artifacts/shell-page.md § The picker: Render's button
// reads "Instance {suffix}", and its label "Select an instance" is visually
// hidden; the button is named by both.
describe("the picker's words", () => {
  afterEach(async () => {
    await i18n.changeLanguage("en");
  });

  it.each([
    ["en", "Select an instance", "Instance"],
    ["de", "Instanz auswählen", "Instanz"],
    ["es", "Selecciona una instancia", "Instancia"],
    ["ja", "インスタンスを選択", "インスタンス"],
    ["ko", "인스턴스 선택", "인스턴스"],
    ["pt", "Selecione uma instância", "Instância"],
    ["ru", "Выберите инстанс", "Инстанс"],
    ["zh", "选择实例", "实例"],
  ])(
    "reads %s's words inside the button, as Render's does",
    async (lang, label, words) => {
      await ensureLanguage(lang);
      await i18n.changeLanguage(lang);
      render(<Panel />);
      const button = screen.getByRole("combobox");
      expect(button).toHaveTextContent(`${words} pod01`);
      // The words are the button's own, not a label beside it.
      expect(button).toContainElement(screen.getByText(words));
      expect(screen.getByText(words)).toHaveClass("text-muted-foreground");
      // Its label is read only by assistive technology, which names the
      // button by the label and then by what it reads, as Render's does.
      const hidden = screen.getByText(label);
      expect(hidden).toHaveClass("sr-only");
      expect(button).toHaveAttribute(
        "aria-labelledby",
        `${hidden.id} ${button.id}`,
      );
    },
  );
});

const NOTICE = (unavailable: string, connected: string) =>
  [
    `${unavailable} is not available.`,
    {
      description: `Now connected to ${connected}.`,
      duration: Infinity,
      closeButton: true,
    },
  ] as const;

describe("an instance that is not available", () => {
  it("is announced when the URL names one that does not run", () => {
    const { rerender } = render(<Panel param="gone1" />);
    expect(target()).toBe("srv-x-pod01");
    expect(onParamChange).toHaveBeenCalledExactlyOnceWith("pod01");
    rerender(<Panel param="pod01" />);
    expect(toasts.info).toHaveBeenCalledExactlyOnceWith(
      ...NOTICE("gone1", "pod01"),
    );
  });

  // A name only a link could hold never reaches the page as an instance's.
  it("is not announced for text that is no instance's name", () => {
    render(<Panel param="Your account is suspended" />);
    expect(target()).toBe("srv-x-pod01");
    expect(toasts.info).not.toHaveBeenCalled();
    expect(onParamChange).toHaveBeenCalledExactlyOnceWith("pod01");
  });

  it("never opens another service's instance, whatever the URL names", () => {
    render(<Panel param="srv-y-pod02" />);
    expect(target()).toBe("srv-x-pod01");
    expect(toasts.info).toHaveBeenCalledExactlyOnceWith(
      ...NOTICE("pod02", "pod01"),
    );
  });

  it("is announced, and not offered again, once the gateway finds it gone", async () => {
    const { rerender } = render(<Panel param="pod01" />);
    await userEvent.click(screen.getByText("gateway: instance_gone"));
    expect(target()).toBe("srv-x-pod02");
    expect(toasts.info).toHaveBeenCalledExactlyOnceWith(
      ...NOTICE("pod01", "pod02"),
    );
    expect(list.refetch).toHaveBeenCalledOnce();

    // A list that still has it, as bex-api's can for a moment.
    lists("pod01", "pod02", "pod03");
    rerender(<Panel param="pod02" />);
    await userEvent.click(picker());
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual(["pod02", "pod03"]);
    expect(toasts.info).toHaveBeenCalledOnce();
  });

  it("is announced once it leaves the list", () => {
    const { rerender } = render(<Panel param="pod02" />);
    lists("pod01", "pod03");
    rerender(<Panel param="pod02" />);
    expect(target()).toBe("srv-x-pod01");
    expect(toasts.info).toHaveBeenCalledExactlyOnceWith(
      ...NOTICE("pod02", "pod01"),
    );
  });

  it("waits for a new list when it was the last, and opens on it unannounced", async () => {
    lists("pod01");
    let answer!: () => void;
    list.refetch.mockImplementation(
      () => new Promise((resolve) => (answer = () => resolve(undefined))),
    );
    render(<Panel />);
    await userEvent.click(screen.getByText("gateway: instance_gone"));
    expect(
      screen.getByTestId("web-shell-awaiting-instances"),
    ).toBeInTheDocument();
    expect(screen.queryByTestId("terminal-target")).toBeNull();

    lists("pod02");
    await act(async () => answer());
    expect(target()).toBe("srv-x-pod02");
    expect(terminals.mounted).toBe(2);
    expect(toasts.info).not.toHaveBeenCalled();
  });

  // Render's: the server opens one, such as this one once it has restarted.
  it.each([
    ["answers only the one that is gone", () => Promise.resolve(undefined)],
    ["fails", () => Promise.reject(new Error("offline"))],
  ])("lets the server choose when the new list %s", async (_, refetch) => {
    lists("pod01");
    list.refetch.mockImplementation(refetch);
    render(<Panel />);
    await userEvent.click(screen.getByText("gateway: instance_gone"));
    await waitFor(() => expect(target()).toBe("unnamed"));
    expect(screen.queryByRole("combobox")).toBeNull();
    expect(toasts.info).not.toHaveBeenCalled();
  });
});

describe("an open session", () => {
  it("stays as instances start and stop around it", () => {
    const { rerender } = render(<Panel param="pod02" />);
    for (const ids of [["new", "pod02"], ["pod02"], ["pod03", "pod02"]]) {
      lists(...ids);
      rerender(<Panel param="pod02" />);
      expect(target()).toBe("srv-x-pod02");
    }
    expect(terminals.mounted).toBe(1);
    expect(toasts.info).not.toHaveBeenCalled();
  });

  // One failed health check, or a rollout going live: the gateway decides
  // when the session ends, not the list.
  it("stays while its instance is listed but takes no new shell", () => {
    const { rerender } = render(<Panel param="pod02" />);
    list.listed[1]!.acceptsShell = false;
    list.listed = [...list.listed];
    rerender(<Panel param="pod02" />);
    expect(target()).toBe("srv-x-pod02");
    expect(terminals.mounted).toBe(1);
    expect(toasts.info).not.toHaveBeenCalled();
  });

  it("never starts on an instance that takes no shell", () => {
    list.listed[0]!.acceptsShell = false;
    render(<Panel param="pod01" />);
    expect(target()).toBe("srv-x-pod02");
    expect(toasts.info).toHaveBeenCalledExactlyOnceWith(
      ...NOTICE("pod01", "pod02"),
    );
  });
});

// w4/726: Render keeps a protected environment's shell to Admins, so the
// terminal, which mints its ticket as it mounts, opens only once the shell
// decision allows it; a refused caller reads why in its place.
describe("WebShellPanel's shell decision", () => {
  beforeEach(() => lists("pod01"));

  it("shows a protected Developer Render's reason and opens no terminal", () => {
    lists("pod01", "pod02");
    render(<Panel shell={adminOnly} param="gone1" />);
    expect(screen.queryByTestId("terminal-target")).toBeNull();
    expect(screen.getByTestId("web-shell-refused")).toHaveTextContent(
      "This action is limited to admins.",
    );
    // In the terminal's box, at its size (w1/m692): the page's measured box,
    // not the Free sample's 300 px (w1/m763).
    expect(screen.getByTestId("web-shell-refused")).toHaveAttribute(
      "data-shell-box",
      "page",
    );
    // Render draws no picker for them (w1/199). Its row keeps its height,
    // so the box does not move when the decision arrives.
    expect(screen.queryByRole("combobox")).toBeNull();
    expect(screen.queryByText("Select an instance")).toBeNull();
    expect(
      screen.getByTestId("web-shell-refused").closest("[data-shell-window]")
        ?.firstElementChild,
    ).toHaveClass("h-8");
    // Nothing is connected, so nothing says it is.
    expect(toasts.info).not.toHaveBeenCalled();
  });

  it("opens no terminal, and announces nothing, until the decision arrives", () => {
    lists("pod01", "pod02");
    const { rerender } = render(<Panel shell={checking} param="gone1" />);
    expect(screen.queryByTestId("terminal-target")).toBeNull();
    expect(
      screen.getByTestId("web-shell-awaiting-decision"),
    ).toBeInTheDocument();
    expect(toasts.info).not.toHaveBeenCalled();
    rerender(<Panel shell={allowed} param="pod01" />);
    expect(target()).toBe("srv-x-pod01");
    // A later re-check does not announce it again.
    rerender(<Panel shell={checking} param="pod01" />);
    rerender(<Panel shell={allowed} param="pod01" />);
    expect(toasts.info).toHaveBeenCalledExactlyOnceWith(
      ...NOTICE("gone1", "pod01"),
    );
  });

  it("fails closed when the decision is unavailable before the first open", () => {
    render(<Panel shell={unconfirmed} />);
    expect(screen.queryByTestId("terminal-target")).toBeNull();
    expect(screen.getByTestId("web-shell-refused")).toHaveTextContent(
      "The server could not confirm this action right now.",
    );
  });

  it("names the blocker and opens no terminal when no release has gone live", () => {
    render(<Panel shell={noReleaseYet} />);
    expect(screen.queryByTestId("terminal-target")).toBeNull();
    expect(screen.getByTestId("web-shell-refused")).toHaveTextContent(
      "The service has no running instance yet.",
    );
  });

  it("waits for another service's own decision before it opens its terminal", () => {
    const { rerender } = render(<Panel shell={allowed} />);
    rerender(<Panel serviceId="srv-y" shell={checking} />);
    expect(screen.queryByTestId("terminal-target")).toBeNull();
    expect(
      screen.getByTestId("web-shell-awaiting-decision"),
    ).toBeInTheDocument();
  });

  // A routine re-check must not drop a live session; a refusal ends it.
  it("keeps an open terminal through a re-check and closes it on a refusal", () => {
    const { rerender } = render(<Panel shell={allowed} />);
    rerender(<Panel shell={checking} />);
    expect(screen.getByTestId("terminal-target")).toBeInTheDocument();
    rerender(<Panel shell={unconfirmed} />);
    expect(screen.getByTestId("terminal-target")).toBeInTheDocument();
    rerender(<Panel shell={adminOnly} />);
    expect(screen.queryByTestId("terminal-target")).toBeNull();
    expect(screen.getByTestId("web-shell-refused")).toHaveTextContent(
      "This action is limited to admins.",
    );
  });
});

// w1/201: before a service's first release goes live, the shell decision
// can only refuse it (no_running_instance, or the caller's own denial). The
// panel drew the full Shell while it waited, with Maximize and the status
// bar, and the route's frame drew the unavailable card, so the page changed
// shape when the refusal arrived.
describe("WebShellPanel before the first release goes live (w1/201)", () => {
  const refusedBox = () => screen.getByTestId("web-shell-refused");

  it("draws the refusal's shape while the decision is awaited, then its reason in the same box", () => {
    const { rerender } = render(<Panel shell={checking} unreleased />);
    expect(screen.queryByTestId("web-shell-awaiting-decision")).toBeNull();
    expect(screen.queryByRole("combobox")).toBeNull();
    expect(screen.queryByRole("button", { name: "Maximize" })).toBeNull();
    const box = refusedBox();
    expect(box).toHaveAttribute("data-shell-box", "page");
    expect(box.querySelector('[role="status"]')).toBeNull();
    // A bar where the reason will be, and no words yet: a denied caller's
    // reason is not the blocked one.
    expect(box.querySelector('[data-slot="skeleton"]')).not.toBeNull();
    expect(box).toHaveTextContent(/^$/);
    const row = box.closest("[data-shell-window]")!.firstElementChild!;
    expect(row).toHaveClass("h-8");
    expect(row).toBeEmptyDOMElement();

    rerender(<Panel shell={noReleaseYet} unreleased />);
    // The same row and box, with the reason in place of the bar.
    expect(refusedBox()).toBe(box);
    expect(box.closest("[data-shell-window]")!.firstElementChild).toBe(row);
    expect(box).toHaveTextContent("The service has no running instance yet.");
    expect(box.querySelector('[data-slot="skeleton"]')).toBeNull();
    expect(screen.queryByTestId("terminal-target")).toBeNull();
  });

  it("names a denied caller's reason in that box too", () => {
    const { rerender } = render(<Panel shell={checking} unreleased />);
    const box = refusedBox();
    rerender(<Panel shell={adminOnly} unreleased />);
    expect(refusedBox()).toBe(box);
    expect(box).toHaveTextContent("This action is limited to admins.");
  });

  it("opens the terminal if the release went live before the decision", () => {
    const { rerender } = render(<Panel shell={checking} unreleased />);
    rerender(<Panel shell={allowed} unreleased />);
    expect(target()).toBe("srv-x-pod01");
    expect(screen.queryByTestId("web-shell-refused")).toBeNull();
  });

  it("stays in the page on `?mode=maximize`, as the refusal does", () => {
    render(<Panel shell={checking} unreleased maximized />);
    expect(document.querySelector("[data-shell-overlay]")).toBeNull();
    expect(screen.queryByRole("button", { name: "Minimize" })).toBeNull();
    expect(refusedBox()).toHaveAttribute("data-shell-box", "page");
  });

  it("is what the route's frame draws for such a service", () => {
    const page = render(<Panel shell={checking} unreleased />);
    const panel = page.container.querySelector("[data-shell-window]")!;
    const frame = render(
      <ServiceShellSkeleton access={{ eligible: true, unreleased: true }} />,
    );
    // The header, then the panel's own frame.
    const region = frame.container.querySelector(
      '[data-skeleton-region="web-terminal"]',
    )!;
    expect(region.children).toHaveLength(2);
    expect(region.lastElementChild!.outerHTML).toBe(panel.outerHTML);
  });
});

// w1/235, docs/render-artifacts/shell-page.md § Maximize: Render's divider
// (`border-t`, `mt-3`) between the picker's row and the terminal, in the page.
describe("WebShellPanel's divider", () => {
  // Render's frame (w1/250): the picker's row, the divider, then the
  // terminal's place.
  const stack = () => [
    ...document.querySelector("[data-shell-window]")!.children,
  ];

  // Render's frame is dark whatever the page's theme, with the picker and
  // Maximize inside it, and its box draws no border of its own.
  it("holds the row and the terminal in one dark bordered frame", () => {
    render(<Panel />);
    const frame = document.querySelector("[data-shell-window]")!;
    expect(frame).toHaveClass("dark", "border", "pt-3");
    expect(frame).toHaveClass("[&_[data-shell-box]]:border-0");
    expect(frame).toContainElement(picker());
    expect(frame).toContainElement(
      screen.getByRole("button", { name: "Maximize" }),
    );
    expect(frame).toContainElement(screen.getByTestId("terminal-target"));
  });

  it("sits between the picker's row and the terminal, and stays behind the overlay", async () => {
    render(<Panel />);
    const [row, divider, place] = stack();
    expect(row).toContainElement(picker());
    expect(divider).toHaveAttribute("data-slot", "separator");
    expect(divider).toHaveAttribute("data-orientation", "horizontal");
    expect(divider).toBeEmptyDOMElement();
    expect(place).toContainElement(screen.getByTestId("terminal-target"));

    // Maximized, Render draws no divider: the row and it stay in the page.
    await userEvent.click(screen.getByRole("button", { name: "Maximize" }));
    const overlay = document.querySelector("[data-shell-overlay]")!;
    expect(overlay).toContainElement(screen.getByTestId("terminal-target"));
    expect(overlay.querySelector('[data-slot="separator"]')).toBeNull();
    expect(stack()[1]).toBe(divider);
  });

  it.each([
    ["while the decision is awaited", checking],
    ["over a refusal", adminOnly],
  ])("keeps its place %s, so nothing moves", (_, shell) => {
    render(<Panel shell={shell} />);
    const [row, divider, place] = stack();
    expect(row).toHaveClass("h-8");
    expect(divider).toHaveAttribute("data-slot", "separator");
    expect(place).toContainElement(
      document.querySelector<HTMLElement>('[data-shell-box="page"]'),
    );
  });
});

// w1/m763, docs/render-artifacts/shell-page.md § Size and Maximize: Render's
// Maximize, at the right end of the picker's row.
describe("WebShellPanel's Maximize", () => {
  const maximize = () => screen.queryByRole("button", { name: "Maximize" });
  const minimize = () => screen.queryByRole("button", { name: "Minimize" });
  const overlay = () => document.querySelector("[data-shell-overlay]");

  it("sits at the end of the picker's row, and puts the terminal over the window", async () => {
    render(<Panel />);
    const button = maximize()!;
    expect(button).toBeEnabled();
    expect(button.parentElement).toBe(picker().parentElement);
    expect(button).toHaveClass("ml-auto");
    // Its label shows at every width, as Render's does (w1/235).
    expect(button).toHaveTextContent(/^Maximize$/);
    expect(button.querySelector(".sr-only, .max-sm\\:sr-only")).toBeNull();
    expect(overlay()).toBeNull();

    await userEvent.click(button);
    expect(onMaximizedChange).toHaveBeenLastCalledWith(true);
    expect(overlay()).toHaveClass("fixed", "inset-0");
    expect(overlay()).toContainElement(screen.getByTestId("terminal-target"));
    expect(screen.getByTestId("terminal-target")).toHaveAttribute(
      "data-maximized",
      "true",
    );
    // The picker stays behind; the overlay has its own Minimize.
    expect(overlay()).not.toContainElement(picker());
    expect(maximize()).toBeNull();
    expect(overlay()).toContainElement(minimize());

    await userEvent.click(minimize()!);
    expect(onMaximizedChange).toHaveBeenLastCalledWith(false);
    expect(overlay()).toBeNull();
    // Neither toggle opened another terminal.
    expect(terminals.mounted).toBe(1);
  });

  it("opens maximized when the URL says so", () => {
    render(<Panel maximized />);
    expect(overlay()).toContainElement(screen.getByTestId("terminal-target"));
    expect(minimize()).toBeEnabled();
  });

  it("minimizes on an Escape that reaches the document", async () => {
    render(<Panel maximized />);
    minimize()!.focus();
    await userEvent.keyboard("{Escape}");
    expect(onMaximizedChange).toHaveBeenLastCalledWith(false);
    expect(overlay()).toBeNull();

    // Nothing listens once it is in the page.
    onMaximizedChange.mockClear();
    fireEvent.keyDown(document.body, { key: "Escape" });
    expect(onMaximizedChange).not.toHaveBeenCalled();
  });

  it("leaves an Escape the terminal took to the shell", () => {
    render(<Panel maximized />);
    fireEvent.keyDown(screen.getByRole("textbox", { name: "Terminal input" }), {
      key: "Escape",
    });
    expect(onMaximizedChange).not.toHaveBeenCalled();
    expect(overlay()).not.toBeNull();
    fireEvent.keyDown(document.body, { key: "Enter" });
    expect(overlay()).not.toBeNull();
  });

  it("is disabled until the terminal opens", () => {
    list.answered = false;
    lists();
    const { rerender } = render(<Panel shell={checking} />);
    expect(maximize()).toBeDisabled();
    list.answered = true;
    lists("pod01");
    rerender(<Panel shell={checking} />);
    expect(maximize()).toBeDisabled();
    rerender(<Panel />);
    expect(maximize()).toBeEnabled();
  });

  it("draws the waits maximized, with the box over the window", () => {
    list.answered = false;
    lists();
    render(<Panel maximized />);
    expect(overlay()).toContainElement(
      screen.getByTestId("web-shell-awaiting-instances"),
    );
    expect(screen.getByTestId("web-shell-awaiting-instances")).toHaveAttribute(
      "data-shell-box",
      "maximized",
    );
  });

  it("is not drawn where no terminal can open: a refusal", () => {
    render(<Panel shell={adminOnly} maximized />);
    expect(maximize()).toBeNull();
    expect(minimize()).toBeNull();
    expect(overlay()).toBeNull();
  });

  it("is not drawn after a refused ticket mint", async () => {
    render(<Panel maximized />);
    await userEvent.click(
      screen.getByRole("button", { name: "bex-api: mint refused" }),
    );
    expect(maximize()).toBeNull();
    expect(minimize()).toBeNull();
    // The refusal reads in the page, in the same terminal.
    expect(overlay()).toBeNull();
    expect(terminals.mounted).toBe(1);
  });

  // w1/203: the gateway ended the session because access to it ended, so
  // the page reads what decides it again.
  it("tells the page when a session's access ended", async () => {
    const onAccessEnded = vi.fn();
    const instance: ShellInstance = {
      instances: ["srv-x-pod01"],
      selected: "srv-x-pod01",
      named: null,
      select: () => {},
      drop: () => {},
      refresh: () => {},
    };
    render(
      <WebShellPanel
        serviceId="srv-x"
        instance={instance}
        shell={allowed}
        onAccessEnded={onAccessEnded}
      />,
    );
    await userEvent.click(
      screen.getByRole("button", { name: "gateway: revoked" }),
    );
    expect(onAccessEnded).toHaveBeenCalledOnce();
  });

  it("gives another instance's terminal its own try after a refused mint", async () => {
    render(<Panel param="pod01" />);
    await userEvent.click(
      screen.getByRole("button", { name: "bex-api: mint refused" }),
    );
    expect(maximize()).toBeNull();
    await userEvent.click(picker());
    await userEvent.click(screen.getByRole("option", { name: "pod02" }));
    expect(target()).toBe("srv-x-pod02");
    expect(maximize()).toBeEnabled();
  });

  it("keeps one instance's picker beside it on a phone", () => {
    lists("pod01");
    render(<Panel />);
    // The read-only picker's tooltip wrapper gives way, and inside it the
    // suffix does before the words in front of it.
    expect(picker().closest("span[tabindex]")).toHaveClass("min-w-0");
    expect(picker()).toHaveClass("min-w-0");
    expect(screen.getByText("Instance")).toHaveClass("shrink-0");
    expect(screen.getByText("pod01").parentElement).toHaveClass(
      "min-w-0",
      "truncate",
    );
    expect(maximize()).toBeEnabled();
  });

  // w38/m1053: cron job temporary shells pass ephemeral through to the terminal.
  it("forwards ephemeral to WebShellTerminal", () => {
    const instance: ShellInstance = {
      instances: [],
      selected: null,
      named: null,
      select: () => {},
      drop: () => {},
      refresh: () => {},
    };
    const { rerender } = render(
      <WebShellPanel
        serviceId="srv-cron"
        instance={instance}
        shell={allowed}
        ephemeral
      />,
    );
    expect(screen.getByTestId("terminal-target")).toHaveAttribute(
      "data-ephemeral",
      "true",
    );
    rerender(
      <WebShellPanel serviceId="srv-web" instance={instance} shell={allowed} />,
    );
    expect(screen.getByTestId("terminal-target")).toHaveAttribute(
      "data-ephemeral",
      "false",
    );
  });
});
