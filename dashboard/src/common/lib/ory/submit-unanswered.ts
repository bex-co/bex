import type { Session, UiText } from "@ory/client-fetch";
import { appSignInPath } from "@/common/lib/auth/auth";
import { sessionTraitEmail } from "@/features/onboarding/lib/email-verification";
import { isFlow, refusedSubmit, submitOf, type Flow } from "./flow-submit";
import { parseBody, readJson } from "./json-body";

/**
 * A submit nobody answers ends, and the form says so. Kratos v26.2.0 asks Hydra
 * before it answers a sign-in or sign-up that an app began: about 3 s of tries
 * and a 500 while Hydra refuses connections, 93 s and no answer at all while
 * Hydra takes them and stays silent, with no setting for either. Ory Elements
 * shows nothing for any of these, nor for a network that is down.
 *
 * The submit may have done its work all the same, so the form never says that it
 * failed, and what it offers holds either way:
 *
 * - A sign-in, a request for a code: sent again, it starts over.
 * - A sign-up's code: sent again, Kratos says that it took it before, and the
 *   form says that the account exists (sign-up-code.ts).
 * - Kratos signs the browser in before it asks Hydra, and its 500 carries that
 *   session. The page then goes to the login page's address for the app's
 *   request, which needs no password from someone signed in, and which says so
 *   when Hydra's time for the request is over.
 * - A Save in Account Settings: its toast says that nobody knows, as every
 *   other change in the dashboard does (ory-toast.tsx).
 *
 * Kratos can also answer with an error in place of the form. Ory Elements takes
 * every 400 for a form, and shows nothing for one without. Kratos v26.2.0 has
 * two of them:
 *
 * - Hydra's time for the app's request is over. A wrong code or password gets
 *   it, and a request for a code: the page goes to the same address, which says
 *   so.
 * - The browser was signed in since the form was drawn, in another tab. A
 *   sign-up's code gets it, however right it is: the form says so, and the
 *   page then names the account and the ways on.
 *
 * A sign-in gets that second error on its form, as a sentence for developers
 * under the id of any refusal without one of its own. Who is signed in tells
 * which refusal it is. When it is the account of the email just typed, the
 * page goes on to where the sign-in was for; for any other the form says so,
 * as a sign-up's does.
 *
 * The form goes on with the flow it shows, not with one read back: to give a
 * flow that an app began, Kratos asks Hydra too.
 */

/** bex's id for the message (see SUBMIT_THROTTLED_MESSAGE_ID). */
export const SUBMIT_UNANSWERED_MESSAGE_ID = 4100008;

const unansweredMessage: UiText = {
  id: SUBMIT_UNANSWERED_MESSAGE_ID,
  type: "error",
  text: "No answer came back. Please try again in a moment.",
};

/** bex's id for the message (see SUBMIT_THROTTLED_MESSAGE_ID). */
export const SIGNED_IN_MEANWHILE_MESSAGE_ID = 4100009;

const signedInMeanwhileMessage: UiText = {
  id: SIGNED_IN_MEANWHILE_MESSAGE_ID,
  type: "error",
  text: "This browser is already signed in. Please reload the page.",
};

/** Kratos's id for a refusal that has none of its own. */
const GENERAL_REFUSAL_MESSAGE_ID = 4000001;

/** Whether Kratos gave this sign-in its general refusal. Everyone signed in
 *  gets that, unless Kratos asked them for the password again (`refresh`). */
function refusedInGeneral({ refresh, ui }: Flow): boolean {
  return (
    !refresh &&
    !!ui.messages?.some(({ id }) => id === GENERAL_REFUSAL_MESSAGE_ID)
  );
}

/** Whether the password form was sent for the session's own account. Kratos
 *  finds an account by its email in this way too. */
function isOwnSignIn(
  session: unknown,
  submittedBody: BodyInit | null | undefined,
): boolean {
  const { method, identifier } = (parseBody(submittedBody) ?? {}) as {
    method?: unknown;
    identifier?: unknown;
  };
  return (
    method === "password" &&
    typeof identifier === "string" &&
    identifier.trim().toLowerCase() ===
      sessionTraitEmail(session as Session | undefined)?.toLowerCase()
  );
}

/**
 * How long a submit may take, a sign-up's two for the email step together. It
 * runs Kratos's password hash and web hooks as well, and an answer cut off here
 * can cost a new account its session, so it is twice what the form itself gets
 * (CHALLENGE_DEADLINE_MS, use-ory-flow.ts).
 */
const SUBMIT_DEADLINE_MS = 20_000;

/** Kratos's way to send the browser elsewhere, which Ory Elements follows. */
function sendTo(url: string): Response {
  return Response.json(
    {
      error: { id: "browser_location_change_required" },
      redirect_browser_to: url,
    },
    { status: 422 },
  );
}

/** The error that Kratos gave in place of the form. */
type FlowlessError = { id?: string; details?: { status_code?: number } };

/** Whether Hydra answered Kratos that it does not take the app's request: the
 *  error then has Hydra's status, a 5xx or none when Hydra is down. */
function refusedByHydra({ details }: FlowlessError): boolean {
  const status = details?.status_code ?? 0;
  return status >= 400 && status < 500;
}

/** `onAnswer` is called for each submit that did get one, with its flow kind. */
export function createUnansweredSubmitFetch(
  fetchFn: typeof fetch,
  onAnswer?: (kind: string, answer: unknown) => void,
): typeof fetch {
  let shown: Flow | undefined;

  const whoami = (origin: string, init: RequestInit | undefined) =>
    fetchFn(`${origin}/sessions/whoami`, {
      headers: { Accept: "application/json" },
      credentials: init?.credentials,
      signal: init?.signal,
    }).catch(() => undefined);

  return async (input, init) => {
    const submit = submitOf(input, init);
    const limited = submit
      ? { ...init, signal: AbortSignal.timeout(SUBMIT_DEADLINE_MS) }
      : init;
    let response: Response | undefined;
    let failure: unknown;
    try {
      response = await fetchFn(input, limited);
    } catch (err) {
      failure = err;
    }
    const answer = response && (await readJson(response));
    const form = submit && shown?.id === submit.flowId ? shown : undefined;
    const challenge = form?.oauth2_login_challenge;
    const error = (answer as { error?: FlowlessError } | null)?.error ?? {};
    if (challenge && refusedByHydra(error))
      return sendTo(appSignInPath(challenge));
    if (form && error.id === "session_already_available")
      return refusedSubmit(form, init?.body, signedInMeanwhileMessage);
    if (
      submit?.kind === "login" &&
      isFlow(answer) &&
      refusedInGeneral(answer)
    ) {
      const session = await whoami(submit.origin, limited);
      if (session?.ok && isOwnSignIn(await readJson(session), init?.body)) {
        const app = answer.oauth2_login_challenge;
        return sendTo(app ? appSignInPath(app) : (answer.return_to ?? "/"));
      }
      // A 403 is a session that owes its second factor. Only the form that asks
      // for that factor still goes on with one.
      if (
        session?.ok ||
        (session?.status === 403 && answer.requested_aal !== "aal2")
      )
        return refusedSubmit(answer, init?.body, signedInMeanwhileMessage);
    }
    if (response && response.status < 500) {
      // The login page's loader reads an `api` flow, on the server too.
      if (isFlow(answer) && answer.type === "browser") shown = answer;
      if (submit) onAnswer?.(submit.kind, answer);
      return response;
    }
    if (!submit || !form) {
      if (response) return response;
      throw failure;
    }
    // A `refresh` asks someone signed in for the password again, so there a
    // session says nothing about the submit.
    if (response && challenge && !form.refresh) {
      const session = await whoami(submit.origin, limited);
      if (session?.ok) return sendTo(appSignInPath(challenge));
    }
    return refusedSubmit(form, init?.body, unansweredMessage);
  };
}
