import type { Session, UiNode, UiText } from "@ory/client-fetch";
import {
  forgetOAuthContinue,
  passwordSetupPath,
  passwordSetupRequired,
  rememberOAuthContinue,
} from "@/features/onboarding/lib/password-setup";
import { csrfToken } from "@/common/lib/ory/csrf-token";
import { isFlow, type Flow } from "@/common/lib/ory/flow-submit";
import { parseBody, readJson, rebuildJson } from "@/common/lib/ory/json-body";

/**
 * Sign-up is the email, then the emailed code, then the password (ADR075 D8).
 * Kratos has the parts, as its code method and its settings flow, but words
 * them as a choice of methods, so this shapes its answers into those steps
 * before Ory Elements draws them:
 *
 * - the email step's answer, a choice of methods, becomes the code step: when
 *   Kratos offers a code, it is asked for at once;
 * - "back" on the code step goes to the email, not to the choice;
 * - a sign-up refused because its provider has not verified the email is the
 *   email step again, with the reason, so the person can use the email instead;
 * - a code sent again after Kratos took it says that the account exists;
 * - an accepted code goes to the password step, and a sign-in that a client
 *   (the CLI, an agent) began waits in the tab until the password is set;
 * - sign-in never offers a code.
 *
 * A Kratos that offers no code answers as it always did, and passes through.
 */

const FLOW_PATH =
  /\/self-service\/(login|registration)(?:\/(?:browser|api|flows))?$/;

type Answer = Partial<Flow> & {
  session?: Session;
  continue_with?: { action?: string; redirect_browser_to?: string }[];
};

function flowKind(input: RequestInfo | URL): string | undefined {
  try {
    const url = new URL(input instanceof Request ? input.url : String(input));
    return FLOW_PATH.exec(url.pathname)?.[1];
  } catch {
    return undefined;
  }
}

/** The node's input name and value, when it is an input. */
function input(node: UiNode): { name?: string; value?: unknown } {
  return node.attributes as { name?: string; value?: unknown };
}

const isCode = (node: UiNode) => node.group === "code";
const isEmailStep = (node: UiNode) =>
  node.group === "profile" &&
  input(node).name === "method" &&
  input(node).value === "profile";

/** bex-api's refusal of a provider that has not verified the account's email
 *  (lego/backend/internal/settingsguard/signup.go). */
export const PROVIDER_UNVERIFIED_MESSAGE_ID = 4100007;

/** The email step's submit, which Kratos leaves out after a provider's refusal
 *  and still takes. */
const emailStepSubmit: UiNode = {
  type: "input",
  group: "profile",
  attributes: {
    node_type: "input",
    name: "method",
    type: "submit",
    value: "profile",
    disabled: false,
  },
  messages: [],
  meta: { label: { id: 1040001, type: "info", text: "Sign up" } },
};

/** Kratos: an account with this email exists already. */
export const ACCOUNT_EXISTS_MESSAGE_ID = 4000007;

const accountExists: UiText = {
  id: ACCOUNT_EXISTS_MESSAGE_ID,
  type: "error",
  text: "An account with the same identifier (email, phone, username, ...) exists already.",
};

/** Kratos: "Could not find a strategy to sign you up with." */
const NO_STRATEGY_MESSAGE_ID = 4010003;

/** Whether this answers a code that Kratos took before: the account exists,
 *  and the browser did not get the answer that signed it in. */
const codeTakenBefore = ({ state, ui }: Flow) =>
  state === "passed_challenge" &&
  ui.messages?.some((m) => m.id === NO_STRATEGY_MESSAGE_ID);

/** Kratos's sign-up flow as the steps above, or the same object when it is
 *  that already. */
function signUpSteps(flow: Flow): Flow {
  let { nodes, messages } = flow.ui;
  if (codeTakenBefore(flow)) messages = [accountExists];
  if (messages?.some((m) => m.id === PROVIDER_UNVERIFIED_MESSAGE_ID)) {
    nodes = [...nodes.filter((node) => !isEmailStep(node)), emailStepSubmit];
  }
  if (nodes.some(isCode)) {
    nodes = nodes
      .filter((node) => node.group !== "password")
      .map((node) =>
        input(node).name === "screen" &&
        input(node).value === "credential-selection"
          ? ({
              ...node,
              attributes: { ...node.attributes, value: "previous" },
            } as UiNode)
          : node,
      );
  }
  // Back on the email step, Kratos still calls the last method active, and
  // Elements would draw that method's card.
  const active = nodes.some(isEmailStep) ? undefined : flow.active;
  if (
    nodes === flow.ui.nodes &&
    messages === flow.ui.messages &&
    active === flow.active
  ) {
    return flow;
  }
  return { ...flow, active, ui: { ...flow.ui, nodes, messages } };
}

/** Sends the browser to the password step instead of where Kratos names. */
function toPasswordStep(answer: Answer): Answer {
  const { origin } = window.location;
  forgetOAuthContinue(); // an earlier sign-up's in this tab
  const to = answer.continue_with?.find(
    ({ action }) => action === "redirect_browser_to",
  )?.redirect_browser_to;
  let next: string | undefined;
  try {
    const url = new URL(to ?? "/", origin);
    if (url.origin === origin) next = `${url.pathname}${url.search}${url.hash}`;
    else rememberOAuthContinue(url.toString(), answer.session?.id);
  } catch {
    // Not a URL: the password step goes on without one.
  }
  return {
    ...answer,
    continue_with: [
      {
        action: "redirect_browser_to",
        redirect_browser_to: `${origin}${passwordSetupPath(next)}`,
      },
    ],
  };
}

const read = (response: Response) =>
  readJson(response) as Promise<Answer | null | undefined>;

/** The body asking for the code, when `answer` to the email step offers one. */
function codeRequest(
  init: RequestInit | undefined,
  answer: Answer | null | undefined,
): string | null {
  if (!answer || !isFlow(answer) || !answer.ui.nodes.some(isCode)) return null;
  const sent = parseBody(init?.body) as Record<string, unknown> | undefined;
  if (sent?.method !== "profile" || sent.screen === "previous") return null;
  return JSON.stringify({
    ...sent,
    csrf_token: csrfToken(answer) ?? sent.csrf_token,
    method: "code",
  });
}

export function createSignUpCodeFetch(fetchFn: typeof fetch): typeof fetch {
  return async (request, init) => {
    const kind = flowKind(request);
    let response = await fetchFn(request, init);
    if (!kind) return response;
    let answer = await read(response);
    if (kind === "login") {
      if (!answer || !isFlow(answer) || !answer.ui.nodes.some(isCode)) {
        return response;
      }
      const nodes = answer.ui.nodes.filter((node) => !isCode(node));
      return rebuildJson(response, { ...answer, ui: { ...answer.ui, nodes } });
    }
    const askForCode = codeRequest(init, answer);
    if (askForCode) {
      response = await fetchFn(request, { ...init, body: askForCode });
      answer = await read(response);
    }
    if (!answer) return response;
    if (isFlow(answer)) {
      const steps = signUpSteps(answer);
      return steps === answer ? response : rebuildJson(response, steps);
    }
    if (passwordSetupRequired(answer.session)) {
      return rebuildJson(response, toPasswordStep(answer));
    }
    return response;
  };
}
