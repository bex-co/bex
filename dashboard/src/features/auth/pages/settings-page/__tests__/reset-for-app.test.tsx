import { beforeEach, expect, it, vi } from "vitest";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { toast } from "sonner";
import { useOryFlow } from "@/common/hooks/use-ory-flow";
import { AppToaster } from "@/common/providers/app-toaster";
import { kratosFlow, kratosNode, oryField } from "@/test/kratos-flow";
import { AccountSettingsFlow } from "../account-settings-flow";

const navigate = vi.hoisted(() => vi.fn());
vi.mock("@tanstack/react-router", () => ({ useNavigate: () => navigate }));

// w42-routine/114, 116: Account Settings after a reset's code, with the real flow
// storage and forms. Kratos v26.2.0 opens a settings flow with the reset's
// `return_to`, and sends the browser there after each Save.
const ORIGIN = "https://dashboard.bex.co";
const GOES_ON = [
  ["app", `${ORIGIN}/auth/login?login_challenge=challenge-1`],
  ["page", `${ORIGIN}/billing?tab=plan`],
];
const PAGE = `${ORIGIN}/settings`;
const SAVED = { id: 1050001, type: "success", text: "Your changes are saved!" };

const assign = vi.fn();
const reload = vi.fn();
let flows: Map<string, ReturnType<typeof settingsFlow>>;
let saved: unknown[];

function settingsFlow(id: string, return_to: string) {
  const flow = kratosFlow("settings", "show_form", [
    kratosNode("default", "csrf_token", "hidden", "csrf-1"),
    kratosNode("profile", "traits.name", "text", "Pat"),
    kratosNode("profile", "method", "submit", "profile"),
    kratosNode("password", "password", "password"),
    kratosNode("password", "method", "submit", "password"),
  ]);
  const action = flow.ui.action.replace("flow-1", id);
  return { ...flow, id, return_to, ui: { ...flow.ui, action } };
}

async function kratos(url: string, init?: RequestInit) {
  const { pathname, searchParams } = new URL(url);
  if (pathname === "/self-service/settings/browser") {
    flows.set("own", settingsFlow("own", searchParams.get("return_to")!));
    return Response.json(flows.get("own"));
  }
  const flow = flows.get(searchParams.get("id") ?? searchParams.get("flow")!);
  if (!flow) return Response.json({});
  if (init?.method !== "POST") return Response.json(flow);
  saved.push((JSON.parse(String(init.body)) as { method: string }).method);
  flow.state = "success";
  flow.ui.messages = [SAVED];
  return Response.json({
    ...flow,
    continue_with: [
      { action: "redirect_browser_to", redirect_browser_to: flow.return_to },
    ],
  });
}

function SettingsPage() {
  const flow = useOryFlow("settings", undefined, { returnTo: "/settings" });
  return (
    <>
      {flow && <AccountSettingsFlow flow={flow} />}
      <AppToaster />
    </>
  );
}

/** Opens the page, or loads it again. */
async function load() {
  act(() => {
    toast.dismiss();
  });
  cleanup();
  assign.mockClear();
  reload.mockClear();
  render(<SettingsPage />);
  await waitFor(() => expect(oryField("traits.name")).toBeEnabled());
}

/** The code of a reset was right, and Kratos opened Account Settings. */
async function resetFor(return_to: string) {
  flows.set("reset", settingsFlow("reset", return_to));
  window.history.replaceState(
    { oryFlow: { kind: "settings", id: "reset" } },
    "",
  );
  await load();
}

function save(name: "traits.name" | "password", value: string) {
  const field = oryField(name);
  fireEvent.change(field, { target: { value } });
  fireEvent.click(field.closest("form")!.querySelector("button[type=submit]")!);
}

beforeEach(() => {
  flows = new Map();
  saved = [];
  sessionStorage.clear();
  vi.stubGlobal("fetch", kratos);
  vi.stubGlobal("location", {
    href: PAGE,
    origin: ORIGIN,
    pathname: "/settings",
    search: "",
    hash: "",
    assign,
    reload,
  });
});

it.each(GOES_ON)(
  "the new password goes on to the %s that the reset was for, once",
  async (_what, to) => {
    await resetFor(to);
    save("password", "a new password");
    await waitFor(() => expect(assign).toHaveBeenCalledWith(to));
    expect(reload).not.toHaveBeenCalled();

    await load();
    save("password", "another password");
    await waitFor(() => expect(assign).toHaveBeenCalledWith(PAGE));
    expect(saved).toEqual(["password", "password"]);
  },
);

it.each(GOES_ON)(
  "any other Save stays, and the new password still goes on to the %s",
  async (_what, to) => {
    await resetFor(to);
    save("traits.name", "Sam");
    await waitFor(() => expect(reload).toHaveBeenCalled());
    expect(assign).not.toHaveBeenCalled();

    await load();
    expect(await screen.findByText("Settings updated")).toBeInTheDocument();
    save("password", "a new password");
    await waitFor(() => expect(assign).toHaveBeenCalledWith(to));
  },
);

it("a reset for Account Settings itself says there that the password is saved", async () => {
  await resetFor(PAGE);
  save("password", "a new password");
  await waitFor(() => expect(assign).toHaveBeenCalledWith(PAGE));

  await load();
  expect(await screen.findByText("Settings updated")).toBeInTheDocument();
});

it("without either the new password ends where the reset does", async () => {
  await resetFor(`${ORIGIN}/`);
  save("password", "a new password");
  await waitFor(() => expect(assign).toHaveBeenCalledWith(`${ORIGIN}/`));
  expect(reload).not.toHaveBeenCalled();
});
