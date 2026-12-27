import {
  afterAll,
  afterEach,
  beforeEach,
  describe,
  expect,
  it,
  onTestFinished,
  vi,
} from "vitest";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import type { SettingsFlow } from "@ory/client-fetch";
import { toast } from "sonner";
import i18n, { ensureLanguage } from "@/i18n/init";
import { createFrontendApi } from "@/common/lib/ory/frontend";
import { AppToaster } from "@/common/providers/app-toaster";
import { withholdAnswers } from "@/test/withhold-answers";
import { AccountSettingsFlow } from "../account-settings-flow";

// Account Settings with the real forms, Ory client and toasts; only Kratos's
// answers are the test's.
const STORED = "bex.ory-flow.settings";
const SUBMIT = "/self-service/settings?flow=";

const input = (group: string, name: string, type: string, value = "") => ({
  type: "input",
  group,
  attributes: { node_type: "input", name, type, value, disabled: false },
  messages: [],
  meta: { label: { id: 1070004, type: "info", text: `${group} ${name}` } },
});
const text = (id: string) => ({
  type: "text",
  group: "totp",
  attributes: { node_type: "text", id, text: { id: 1, text: "S3CRET" } },
  messages: [],
  meta: {},
});
const PROFILE = [
  input("profile", "traits.email", "email", "dev@example.com"),
  input("profile", "traits.name", "text", "Pat"),
  input("profile", "method", "submit", "profile"),
];
const PASSWORD = [
  input("password", "password", "password"),
  input("password", "method", "submit", "password"),
];
const AUTHENTICATOR = [
  {
    type: "img",
    group: "totp",
    attributes: { node_type: "img", id: "totp_qr", src: "data:," },
    messages: [],
    meta: {},
  },
  text("totp_secret_key"),
  input("totp", "totp_code", "text"),
  input("totp", "method", "submit", "totp"),
];
const AUTHENTICATOR_ON = [input("totp", "totp_unlink", "submit", "true")];
const RECOVERY_CODES = [
  input("lookup_secret", "lookup_secret_disable", "submit", "true"),
  input("lookup_secret", "lookup_secret_reveal", "submit", "true"),
];
const SECURITY_KEY = [
  input("webauthn", "webauthn_register_displayname", "text"),
  input("webauthn", "webauthn_register_trigger", "button"),
  input("webauthn", "webauthn_remove", "submit", "key-1"),
];
const ACCOUNTS = [input("oidc", "unlink", "submit", "github")];

const flow = (nodes: unknown[], rest: Record<string, unknown> = {}) => ({
  id: "flow-1",
  type: "browser",
  state: "show_form",
  ui: {
    action: `https://auth.bex.co${SUBMIT}flow-1`,
    method: "POST",
    nodes: [input("default", "csrf_token", "hidden", "csrf-1"), ...nodes],
  },
  ...rest,
});
const SAVED = { id: 1050001, type: "success", text: "Your changes are saved!" };

const submitted = vi.fn<(body: Record<string, unknown>) => void>();

/** The page opens `form`, as Kratos gives it; every submit succeeds. */
async function open(form: ReturnType<typeof flow>) {
  vi.stubGlobal("fetch", async (url: string, init?: RequestInit) => {
    if (url.endsWith("/sessions/whoami")) return Response.json({});
    if (init?.method !== "POST") return Response.json(form);
    submitted(JSON.parse(init.body as string) as Record<string, unknown>);
    return Response.json({
      ...form,
      state: "success",
      ui: { ...form.ui, messages: [SAVED] },
    });
  });
  const given: SettingsFlow = await createFrontendApi().getSettingsFlow({
    id: "flow-1",
  });
  return render(
    <>
      <AccountSettingsFlow flow={given} />
      <AppToaster />
    </>,
  );
}

const field = (name: string) =>
  screen.getByTestId<HTMLInputElement>(`ory/form/node/input/${name}`);
const type = (name: string, value: string) =>
  fireEvent.change(field(name), { target: { value } });
/** Presses the last button of the group's card, or the one named. */
function press(group: string, selector = "button[type=submit]") {
  const card = screen.getByTestId(`ory/screen/settings/group/${group}`);
  const buttons = card.querySelectorAll<HTMLButtonElement>(selector);
  const button = buttons[buttons.length - 1]!;
  expect(button).toBeEnabled();
  fireEvent.click(button);
}

const TITLE = "Couldn't confirm this change";
const WORDS =
  "No answer came back in time. This may still have gone through, so refresh the page to check before you try again.";

beforeEach(() => {
  submitted.mockReset();
  sessionStorage.clear();
});
afterEach(() => {
  act(() => {
    toast.dismiss();
  });
});

// Ory's buttons set their "clicked" state from a 100 ms timer, which an unmount
// does not cancel (usehooks-ts `useDebounceCallback`). The last one fires here,
// while this file still has a window.
afterAll(() => new Promise((resolve) => setTimeout(resolve, 150)));

describe("a Save in Account Settings nobody answers", () => {
  it.each<[string, unknown[], () => void, Record<string, unknown>]>([
    [
      "the name",
      PROFILE,
      () => {
        type("traits.name", "Sam");
        press("profile");
      },
      { method: "profile", traits: { email: "dev@example.com", name: "Sam" } },
    ],
    [
      "the password",
      PASSWORD,
      () => {
        type("password", "hunter2");
        press("password");
      },
      { method: "password", password: "hunter2" },
    ],
    [
      "the authenticator app",
      AUTHENTICATOR,
      () => {
        type("totp_code", "123456");
        press("totp");
      },
      { method: "totp", totp_code: "123456" },
    ],
    [
      "removing the authenticator app",
      AUTHENTICATOR_ON,
      () => press("totp", "button"),
      { method: "totp", totp_unlink: "true" },
    ],
    [
      "the recovery codes",
      RECOVERY_CODES,
      () => press("lookup_secret"),
      { method: "lookup_secret", lookup_secret_disable: "true" },
    ],
    [
      "removing a security key",
      SECURITY_KEY,
      () => press("webauthn", "button[type=submit]"),
      { method: "webauthn", webauthn_remove: "key-1" },
    ],
    [
      "a connected account",
      ACCOUNTS,
      () => press("oidc", "button"),
      { method: "oidc", unlink: "github" },
    ],
  ])("says so for %s, and takes the next one", async (_, nodes, save, sent) => {
    await open(flow(nodes));
    const answers = globalThis.fetch;
    withholdAnswers(SUBMIT);

    save();

    expect(await screen.findByText(TITLE)).toBeInTheDocument();
    expect(screen.getByText(WORDS)).toBeInTheDocument();
    expect(screen.queryByText("Could not update settings")).toBeNull();

    vi.stubGlobal("fetch", answers);
    save();

    expect(await screen.findByText("Settings updated")).toBeInTheDocument();
    await waitFor(() => expect(screen.queryByText(TITLE)).toBeNull());
    expect(submitted.mock.calls).toMatchObject([[sent], [sent]]);
  });

  it("says so at once when the network is down, and keeps the name but no password", async () => {
    await open(flow([...PROFILE, ...PASSWORD]));
    vi.stubGlobal("fetch", async () => {
      throw new TypeError("Failed to fetch");
    });

    type("traits.name", "Sam");
    press("profile");
    expect(await screen.findByText(TITLE)).toBeInTheDocument();
    expect(field("traits.name")).toHaveValue("Sam");

    type("password", "hunter2");
    press("password");
    await waitFor(() => expect(field("password")).toHaveValue(""));
  });

  it("says so once, until it is closed or a later Save is answered, also under a field", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    onTestFinished(() => void vi.useRealTimers());
    await open(flow([...PROFILE, ...PASSWORD]));
    const down = async () => {
      throw new TypeError("Failed to fetch");
    };
    const saveName = async () => {
      vi.stubGlobal("fetch", down);
      press("profile");
      await screen.findAllByText(TITLE);
      // In steps: sonner takes a toast away over more than one render.
      for (let at = 0; at < 15_000; at += 500) {
        await act(() => vi.advanceTimersByTimeAsync(500));
      }
      expect(screen.getAllByText(TITLE)).toHaveLength(1);
    };

    await saveName();
    await saveName();
    fireEvent.click(screen.getByRole("button", { name: "Close" }));
    await waitFor(() => expect(screen.queryByText(TITLE)).toBeNull());

    await saveName();
    const [password, submit] = PASSWORD;
    const messages = [{ id: 4000005, type: "error", text: "Too short." }];
    const refused = flow([...PROFILE, { ...password, messages }, submit]);
    vi.stubGlobal("fetch", async () => Response.json(refused, { status: 400 }));
    type("password", "x");
    press("password");
    await waitFor(() => expect(screen.queryByText(TITLE)).toBeNull());
    expect(
      screen.getByTestId("ory/screen/settings/group/password"),
    ).toHaveTextContent("The password can not be used");
  });

  it("reads in the person's language", async () => {
    await ensureLanguage("de");
    await i18n.changeLanguage("de");
    try {
      await open(flow(PASSWORD));
      withholdAnswers(SUBMIT);
      type("password", "hunter2");
      press("password");
      expect(
        await screen.findByText(i18n.t("common.outcomeUnknownTitle")),
      ).toBeInTheDocument();
      expect(i18n.t("common.outcomeUnknownTitle")).not.toBe(TITLE);
    } finally {
      await i18n.changeLanguage("en");
    }
  });
});

// Kratos keeps a flow's last message and gives it with every read.
describe("the flow a refresh resumes", () => {
  beforeEach(() => sessionStorage.setItem(STORED, "flow-1"));

  it("is another one once it has reported a Save, or it would for a later one", async () => {
    await open(flow(PROFILE, { state: "success" }));
    expect(sessionStorage.getItem(STORED)).toBeNull();
  });

  it("is the same after a Save nobody answered, to say whether it was made", async () => {
    await open(flow(PROFILE));
    withholdAnswers(SUBMIT);
    press("profile");
    await screen.findByText(TITLE);
    expect(sessionStorage.getItem(STORED)).toBe("flow-1");
  });
});
