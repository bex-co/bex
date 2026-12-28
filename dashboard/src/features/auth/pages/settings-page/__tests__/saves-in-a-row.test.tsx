import { afterEach, beforeEach, expect, it, vi } from "vitest";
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

// w28-routine/012: the page, with the real flow storage, forms and toasts,
// against a Kratos that keeps each flow and its last message as v26.2.0 does.
const SAVED = { id: 1050001, type: "success", text: "Your changes are saved!" };
const PAGE = "#saved";

let flows: Map<string, ReturnType<typeof kratosFlow>>;
let saves: number;

async function kratos(url: string, init?: RequestInit) {
  const { pathname, searchParams } = new URL(url);
  if (pathname === "/self-service/settings/browser") {
    const id = `flow-${flows.size + 1}`;
    const flow = kratosFlow("settings", "show_form", [
      kratosNode("default", "csrf_token", "hidden", "csrf-1"),
      kratosNode("profile", "traits.name", "text", "Pat"),
      kratosNode("profile", "method", "submit", "profile"),
    ]);
    flow.ui.action = flow.ui.action.replace("flow-1", id);
    flows.set(id, { ...flow, id });
    return Response.json(flows.get(id));
  }
  const flow = flows.get(searchParams.get("id") ?? searchParams.get("flow")!);
  if (!flow) return Response.json({});
  if (init?.method !== "POST") return Response.json(flow);
  saves += 1;
  flow.state = "success";
  flow.ui.messages = [SAVED];
  return Response.json({
    ...flow,
    continue_with: [
      { action: "redirect_browser_to", redirect_browser_to: PAGE },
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

/** Opens the page, or loads it again: the flow is all that the tab keeps. */
async function load() {
  act(() => {
    toast.dismiss();
  });
  cleanup();
  window.location.hash = "";
  render(<SettingsPage />);
  await waitFor(() => expect(oryField("traits.name")).toBeEnabled());
}

function pressSave() {
  const button = screen.getByTestId("ory/form/node/button/method");
  expect(button).toBeEnabled();
  fireEvent.click(button);
}

async function save() {
  pressSave();
  // Ory follows Kratos to the page, which jsdom does not load.
  await waitFor(() => expect(window.location.hash).toBe(PAGE));
  await load();
}

beforeEach(() => {
  flows = new Map();
  saves = 0;
  sessionStorage.clear();
  vi.stubGlobal("fetch", kratos);
});
afterEach(() => {
  act(() => {
    toast.dismiss();
  });
});

it("each of three Saves in a row says that it was made", async () => {
  await load();
  for (const made of [1, 2, 3]) {
    await save();
    expect(await screen.findByText("Settings updated")).toBeInTheDocument();
    expect(saves).toBe(made);
  }
});

it("a refresh after a Save that was lost says nothing of the ones before", async () => {
  await load();
  await save();
  await save();
  await screen.findByText("Settings updated");

  vi.stubGlobal("fetch", async () => {
    throw new TypeError("Failed to fetch");
  });
  pressSave();
  await screen.findByText("Couldn't confirm this change");

  vi.stubGlobal("fetch", kratos);
  await load();
  expect(saves).toBe(2);
  expect(screen.queryByText("Settings updated")).toBeNull();
});
