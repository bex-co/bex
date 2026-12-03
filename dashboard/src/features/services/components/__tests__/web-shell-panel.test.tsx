import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { WebShellPanel } from "@/features/services/components/web-shell-panel";
import type { ShellGate } from "@/features/services/hooks/use-shell-gate";
import { useShellInstance } from "@/features/services/hooks/use-shell-instance";

const allowed: ShellGate = { gate: { kind: "ready" }, reason: undefined };
const checking: ShellGate = {
  gate: { kind: "checking" },
  reason: "Checking whether you can perform this action…",
};
const adminOnly: ShellGate = {
  gate: { kind: "denied", reasonKey: "capabilities.actionAdminOnly" },
  reason: "This action is limited to admins.",
};
const unconfirmed: ShellGate = {
  gate: { kind: "unavailable", reasonKey: "capabilities.actionUnavailable" },
  reason: "The server could not confirm this action right now. Try again.",
};
const noReleaseYet: ShellGate = {
  gate: {
    kind: "blocked",
    precondition: "no_running_instance",
    reasonKey: "capabilities.blockedNoRunningInstance",
  },
  reason:
    "The service has no running instance yet. Wait for the current deploy to go live.",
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
    }: {
      instanceId?: string;
      onInstanceGone: (instanceId: string) => void;
    }) => {
      useEffect(() => {
        terminals.mounted++;
      }, []);
      return (
        <>
          <div data-testid="terminal-target">{instanceId ?? "unnamed"}</div>
          <button onClick={() => instanceId && onInstanceGone(instanceId)}>
            gateway: instance_gone
          </button>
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

function Panel({
  serviceId = "srv-x",
  param,
  shell = allowed,
}: {
  serviceId?: string;
  param?: string;
  shell?: ShellGate;
}) {
  const instance = useShellInstance({
    serviceId,
    param,
    skip: false,
    announce: shell.gate.kind === "ready",
    onParamChange,
  });
  return (
    <>
      <WebShellPanel serviceId={serviceId} instance={instance} shell={shell} />
      <output data-testid="named">{instance.named ?? "none"}</output>
    </>
  );
}

const target = () => screen.getByTestId("terminal-target").textContent;
const picker = () => screen.getByRole("combobox", { name: "Instance" });

beforeEach(() => {
  lists("pod01", "pod02");
  list.answered = true;
  list.refetch.mockReset().mockResolvedValue(undefined);
  toasts.info.mockReset();
  onParamChange.mockReset();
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
    // take (w1/m692).
    expect(screen.getByTestId("web-shell-awaiting-instances")).toHaveClass(
      "h-[430px]",
    );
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
    // In the terminal's box, at its size (w1/m692).
    expect(screen.getByTestId("web-shell-refused")).toHaveClass("h-[430px]");
    expect(picker()).toBeDisabled();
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
      "The service has no running instance yet. Wait for the current deploy to go live.",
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
