import { act, render, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import i18n, { switchLanguage } from "@/i18n/init";
import { SUPPORTED_LANGUAGES } from "@/i18n/config";
import { INVITE_TOKEN_STORAGE_KEY } from "@/common/lib/invite-token";
import {
  SignedOutOrganizationInviteDocument,
  SignedOutWorkspaceInviteDocument,
} from "@/graphql/definitions";

type QueryOptions = {
  variables: { token: string };
  skip: boolean;
  fetchPolicy: string;
  context: { credentials?: string; unbatched?: boolean };
};

const apollo = vi.hoisted(() => ({
  calls: [] as { document: unknown; options: QueryOptions }[],
  answer: (_document: unknown, _options: QueryOptions): unknown => undefined,
}));
vi.mock("@apollo/client/react", () => ({
  useQuery: (document: unknown, options: QueryOptions) => {
    apollo.calls.push({ document, options });
    return {
      data: options.skip ? undefined : apollo.answer(document, options),
    };
  },
}));
import { useSignedOutInviteName } from "../use-signed-out-invite";
import { JoinSentence } from "../join-sentence";

// A well-formed capability built by expression, so no literal looks like a key.
const INVITE_CODE = "0123456789abcdef".repeat(2);

function answering(names: { workspace?: string; organization?: string }) {
  apollo.answer = (document) =>
    document === SignedOutWorkspaceInviteDocument
      ? names.workspace && {
          workspaceInvitePreview: { workspaceName: names.workspace },
        }
      : names.organization && {
          organizationInvitePreview: { organizationName: names.organization },
        };
}

function sent(document: unknown) {
  return apollo.calls.filter((c) => c.document === document && !c.options.skip);
}

beforeEach(() => {
  apollo.calls = [];
  answering({});
  window.sessionStorage.clear();
});

// w10/m1207: the signed-out sign-up and sign-in pages name what the invite
// pending in the tab invites to, read without a credential, as Render's
// pages read teamInvite(code) and orgInvite(code).
describe("the signed-out invite's name", () => {
  it("reads a pending workspace invite's name without a credential", async () => {
    window.sessionStorage.setItem(INVITE_TOKEN_STORAGE_KEY, INVITE_CODE);
    answering({ workspace: "Acme" });
    const { result } = renderHook(() => useSignedOutInviteName());
    await waitFor(() => expect(result.current).toBe("Acme"));
    const [call] = sent(SignedOutWorkspaceInviteDocument);
    expect(call.options).toEqual({
      variables: { token: INVITE_CODE },
      skip: false,
      fetchPolicy: "no-cache",
      context: { credentials: "omit", unbatched: true },
    });
    expect(sent(SignedOutOrganizationInviteDocument)).toHaveLength(0);
  });

  it("reads a pending organization invite's name", async () => {
    window.sessionStorage.setItem(
      INVITE_TOKEN_STORAGE_KEY,
      `org:${INVITE_CODE}`,
    );
    answering({ organization: "Acme Org" });
    const { result } = renderHook(() => useSignedOutInviteName());
    await waitFor(() => expect(result.current).toBe("Acme Org"));
    expect(
      sent(SignedOutOrganizationInviteDocument)[0].options.context,
    ).toEqual({ credentials: "omit", unbatched: true });
    expect(sent(SignedOutWorkspaceInviteDocument)).toHaveLength(0);
  });

  it("with nothing pending, asks for nothing and names nothing", () => {
    const { result } = renderHook(() => useSignedOutInviteName());
    expect(result.current).toBeNull();
    expect(apollo.calls.every((c) => c.options.skip)).toBe(true);
  });

  it("a refused or failed preview names nothing and keeps the token for after sign-up", async () => {
    window.sessionStorage.setItem(INVITE_TOKEN_STORAGE_KEY, INVITE_CODE);
    const { result } = renderHook(() => useSignedOutInviteName());
    await waitFor(() =>
      expect(sent(SignedOutWorkspaceInviteDocument)).not.toHaveLength(0),
    );
    expect(result.current).toBeNull();
    expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBe(
      INVITE_CODE,
    );
  });
});

describe("Render's sentences in every language", () => {
  afterEach(async () => {
    await act(async () => {
      await i18n.changeLanguage("en");
    });
  });

  it("reads Render's English", () => {
    const signUp = render(<JoinSentence action="signUp" name="Acme" />);
    expect(signUp.container.textContent).toBe("Sign up to join Acme.");
    expect(signUp.container.querySelector("strong")?.textContent).toBe("Acme");
    const signIn = render(<JoinSentence action="signIn" name="Acme" />);
    expect(signIn.container.textContent).toBe("Sign in to join Acme.");
    expect(i18n.t("invites.useInvitedEmail")).toBe(
      "We recommend using the email address you received your invitation with.",
    );
  });

  it.each(SUPPORTED_LANGUAGES)(
    "%s names the workspace in bold in both sentences",
    async (language) => {
      await act(async () => {
        await switchLanguage(language);
      });
      const sentences = new Set<string>();
      for (const action of ["signUp", "signIn"] as const) {
        const { container, unmount } = render(
          <JoinSentence action={action} name="Acme" />,
        );
        const text = container.textContent ?? "";
        expect(container.querySelector("strong")?.textContent).toBe("Acme");
        expect(text).not.toMatch(/[<>{}]/);
        sentences.add(text);
        unmount();
      }
      expect(sentences.size).toBe(2);
      const hint = i18n.t("invites.useInvitedEmail");
      expect(hint).not.toBe("invites.useInvitedEmail");
      if (language !== "en")
        expect(hint).not.toBe(
          "We recommend using the email address you received your invitation with.",
        );
    },
  );
});
