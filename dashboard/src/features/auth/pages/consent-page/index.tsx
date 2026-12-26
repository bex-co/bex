import { useEffect, useState, type ComponentProps } from "react";
import { getRouteApi } from "@tanstack/react-router";
import {
  AlertTriangle,
  AppWindow,
  KeyRound,
  Loader2,
  LogOut,
} from "lucide-react";
import { EmailText } from "@/common/components/email-address";
import { Alert, AlertDescription } from "@/common/components/ui/alert";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { useIsHydrated } from "@/common/hooks/use-is-hydrated";
import { useSignOutTo } from "@/common/hooks/use-sign-out";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils.ts";
import { AuthPageShell } from "@/features/auth/components/auth-page-shell";
import { useDeviceCode } from "@/features/auth/lib/device-code";
import { UserAvatar } from "@/features/avatars/components/avatar";
import {
  SCOPE_DESCRIPTION_KEYS,
  SCOPE_SENSITIVE,
  SCOPE_CLOUD_AGENTS,
  SCOPE_WRITE,
} from "@/common/lib/oauth-scopes";
import type {
  ConsentErrorResult,
  ConsentView,
} from "@/common/server-fn/hydra-consent";

const route = getRouteApi("/auth/consent");

/** Title/subtitle for a recoverable consent failure (w10/m8 t002).
 * `not_configured` and the unavailable ones share the same "try again shortly"
 * copy, distinct from the POST decision's own `retryAfterFailure` banner (which
 * still renders the full consent card so a human can retry their own
 * approve/deny). */
function consentErrorCopy(
  error: ConsentErrorResult | null,
  t: ReturnType<typeof useTranslations>["t"],
): { title: string; subtitle: string } {
  switch (error?.errorCode) {
    case "pkce_required":
      return {
        title: t("auth.consentInvalidRequestTitle"),
        subtitle: t("auth.consentPkceRequiredSubtitle"),
      };
    case "scope_required":
      return {
        title: t("auth.consentInvalidRequestTitle"),
        subtitle: t("auth.consentScopeRequiredSubtitle", {
          scopes: (error.requiredScopes ?? []).join(", "),
        }),
      };
    case "not_configured":
    case "session_unavailable":
    case "provider_unavailable":
      return {
        title: t("auth.consentUnavailableTitle"),
        subtitle: t("auth.consentUnavailableSubtitle"),
      };
    case "wrong_user":
      return {
        title: t("auth.consentWrongUserTitle"),
        subtitle: t("auth.consentWrongUserSubtitle"),
      };
    case "expired":
    default:
      return {
        title: t("auth.consentExpiredTitle"),
        subtitle: t("auth.consentExpiredSubtitle"),
      };
  }
}

/** useSignOutTo for the buttons here, which need the page's script, unlike the
 * decision's form: until it runs they are disabled, so that no tap is lost. */
function useSwitchAccount(url: string | undefined) {
  const { signOut, signingOut } = useSignOutTo(url);
  const hydrated = useIsHydrated();
  return { signOut, signingOut, disabled: signingOut || !hydrated };
}

function UseAnotherAccountButton({
  signOut,
  signingOut,
  disabled,
  variant,
}: ReturnType<typeof useSwitchAccount> &
  Pick<ComponentProps<typeof Button>, "variant">) {
  const { t } = useTranslations();
  return (
    <Button
      type="button"
      variant={variant}
      aria-busy={signingOut}
      disabled={disabled}
      onClick={signOut}
    >
      {signingOut && <Loader2 className="animate-spin" />}
      {t("auth.consentUseAnotherAccount")}
    </Button>
  );
}

/**
 * The account that grants the access, as Render's consent page shows it, with
 * its "Sign out and use a different account" button beside it.
 */
function ConsentAccount({
  account,
  switchAccountUrl,
}: Pick<ConsentView, "account" | "switchAccountUrl">) {
  const { t } = useTranslations();
  const { signOut, signingOut, disabled } = useSwitchAccount(switchAccountUrl);
  const label = t("auth.consentSwitchAccount");
  return (
    <div className="flex items-center justify-between gap-3 rounded-lg border p-3">
      <div className="flex min-w-0 items-center gap-3">
        <UserAvatar email={account.email} />
        <div className="min-w-0 text-sm">
          {account.name && (
            <p className="truncate font-medium">
              <EmailText>{account.name}</EmailText>
            </p>
          )}
          <p
            className={cn(
              "break-all",
              account.name ? "text-muted-foreground" : "font-medium",
            )}
          >
            <EmailText>{account.email ?? ""}</EmailText>
          </p>
        </div>
      </div>
      {switchAccountUrl && (
        <Tooltip>
          <TooltipTrigger asChild>
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label={label}
              aria-busy={signingOut}
              disabled={disabled}
              onClick={signOut}
            >
              {signingOut ? <Loader2 className="animate-spin" /> : <LogOut />}
            </Button>
          </TooltipTrigger>
          <TooltipContent>{label}</TooltipContent>
        </Tooltip>
      )}
    </div>
  );
}

/**
 * Which account goes on, for a client that asked (`screen_hint=select_account`).
 * The mobile app asks on the first sign-in after its Log out: that ends the
 * app's own session and leaves the browser's, which would otherwise offer the
 * previous account's Approve at once.
 */
function ChooseAccount({
  consent,
  onContinue,
}: {
  consent: ConsentView;
  onContinue: () => void;
}) {
  const { t } = useTranslations();
  const switchAccount = useSwitchAccount(consent.switchAccountUrl);
  return (
    <AuthPageShell
      title={t("auth.consentChooseAccountTitle")}
      subtitle={t("auth.consentChooseAccountSubtitle", {
        client: consent.clientName,
      })}
    >
      <div className="grid gap-3">
        <Button
          type="button"
          className="h-auto min-h-9 whitespace-normal break-all"
          disabled={switchAccount.disabled}
          onClick={onContinue}
        >
          <EmailText>
            {t("auth.consentContinueAs", {
              email: consent.account.email ?? "",
            })}
          </EmailText>
        </Button>
        <UseAnotherAccountButton {...switchAccount} variant="outline" />
      </div>
    </AuthPageShell>
  );
}

/** A request the page cannot decide on (`error`), or one that has no view yet
 * because the document is about to load again (`loading`). */
function ConsentError({
  error,
  loading,
}: {
  error: ConsentErrorResult | null;
  loading: boolean;
}) {
  const { t } = useTranslations();
  const switchAccount = useSwitchAccount(error?.switchAccountUrl);
  const { title, subtitle } = consentErrorCopy(error, t);
  // The challenge may still be live, so the same URL can answer.
  const canRetry =
    error?.errorCode === "session_unavailable" ||
    error?.errorCode === "provider_unavailable";
  return (
    <AuthPageShell title={title} subtitle={subtitle}>
      {!loading && (
        <div className="flex flex-wrap justify-center gap-3">
          <Button asChild variant="outline">
            <a href="/">{t("common.goHome")}</a>
          </Button>
          {canRetry && (
            <Button onClick={() => window.location.reload()}>
              {t("common.tryAgain")}
            </Button>
          )}
          {error?.switchAccountUrl && (
            <UseAnotherAccountButton {...switchAccount} />
          )}
        </div>
      )}
    </AuthPageShell>
  );
}

/**
 * OAuth2 consent screen (docs/ADR012-auth.md §7, w4/m16). Reached only when the
 * route's GET handler decided a third-party client needs a human: it hands the
 * safe-to-render subset of Hydra's consent request down as loader data. The
 * decision goes back as a plain form POST to this same URL — no client-side
 * fetch, so an approval is always a real, same-origin, user-initiated
 * submission carrying the challenge-bound CSRF token.
 */
export default function ConsentPage() {
  // The answer this document was served with, kept as the device page keeps its
  // own: a reload here could cut off a decision being sent.
  const loaderData = route.useLoaderData();
  const [{ consent, consentError }] = useState(loaderData);
  const { consent_challenge: challenge } = route.useSearch();
  const { t } = useTranslations();
  const [submitting, setSubmitting] = useState(false);
  const [accountChosen, setAccountChosen] = useState(false);
  const deviceCode = useDeviceCode();

  // Only a document request runs the server handler that produces `consent`.
  // Landing here by client-side navigation — which is how the login-first bounce
  // returns (login-page navigates to `next`) — leaves the page with a challenge
  // and no view: reload it as a document so the handler can answer. Terminates
  // after one hop: the document response either renders the view or redirects.
  // A recovered error means the handler already answered — never re-trigger
  // the reload loop for it.
  const needsDocumentLoad = !consent && !consentError && !!challenge;
  useEffect(() => {
    if (needsDocumentLoad) window.location.replace(window.location.href);
  }, [needsDocumentLoad]);

  // Back can restore this page from the browser's cache as it was left, which
  // after a decision is with its buttons spent. The handler knows what became of
  // the request.
  useEffect(() => {
    const onShow = (event: PageTransitionEvent) => {
      if (event.persisted) window.location.reload();
    };
    window.addEventListener("pageshow", onShow);
    return () => window.removeEventListener("pageshow", onShow);
  }, []);

  if (!consent) {
    return <ConsentError error={consentError} loading={needsDocumentLoad} />;
  }

  // A page that comes back after a failed decision was past this step.
  if (
    consent.chooseAccount &&
    !accountChosen &&
    !consent.retryAfterFailure &&
    consent.account.email &&
    consent.switchAccountUrl
  ) {
    return (
      <ChooseAccount
        consent={consent}
        onContinue={() => setAccountChosen(true)}
      />
    );
  }

  // Without the code there is nothing to compare, and the page asks as it does
  // for the platform's other apps.
  const showsDeviceCode = consent.deviceLogin && deviceCode !== null;

  return (
    <AuthPageShell
      title={t("auth.consentTitle")}
      subtitle={t("auth.consentSubtitle", { client: consent.clientName })}
    >
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2">
            {/* No shield or check mark: nothing here is verified. */}
            <AppWindow className="size-5 text-muted-foreground" />
            {consent.clientName}
          </CardTitle>
          <CardDescription className="space-y-2">
            <span className="block font-medium text-amber-700 dark:text-amber-400">
              {showsDeviceCode
                ? t("auth.consentDeviceLogin")
                : consent.platformClient
                  ? t("auth.consentPlatformClient")
                  : t("auth.consentThirdPartyClient", {
                      client: consent.clientName,
                    })}
            </span>
            {consent.clientUri && (
              <a
                href={consent.clientUri}
                rel="noreferrer noopener"
                target="_blank"
                className="block underline underline-offset-4"
              >
                {consent.clientUri}
              </a>
            )}
            <span className="block">
              {t("auth.consentClientId")}:{" "}
              <span className="font-mono text-xs">{consent.clientId}</span>
            </span>
            <span className="block">
              {t("auth.consentRedirectOrigin")}:{" "}
              <span className="font-mono text-xs">
                {consent.redirectOrigin ?? t("auth.consentNoRedirectOrigin")}
              </span>
            </span>
          </CardDescription>
        </CardHeader>

        <CardContent className="space-y-4">
          {consent.account.email && (
            <ConsentAccount
              account={consent.account}
              switchAccountUrl={consent.switchAccountUrl}
            />
          )}

          {showsDeviceCode && (
            <div className="space-y-1">
              <p className="text-sm font-medium">
                {t("auth.consentDeviceCode")}
              </p>
              <p className="rounded-lg border bg-muted/40 px-3 py-3 text-center font-mono text-lg tracking-[0.3em] break-all">
                {deviceCode ?? "\u00a0"}
              </p>
            </div>
          )}

          {consent.retryAfterFailure && (
            <Alert variant="destructive">
              <AlertTriangle />
              <AlertDescription>{t("auth.consentFailed")}</AlertDescription>
            </Alert>
          )}

          <div className="space-y-2">
            <p className="text-sm font-medium">
              {t("auth.consentScopesTitle")}
            </p>
            <ul className="space-y-2">
              {consent.scopes.map((scope) => (
                <li key={scope} className="flex items-start gap-2 text-sm">
                  <KeyRound className="size-4 mt-0.5 text-muted-foreground shrink-0" />
                  <span>
                    <span className="font-mono text-xs">{scope}</span>
                    {SCOPE_DESCRIPTION_KEYS[scope] && (
                      <span
                        className={
                          scope === SCOPE_WRITE ||
                          scope === SCOPE_SENSITIVE ||
                          scope === SCOPE_CLOUD_AGENTS
                            ? "block text-amber-700 dark:text-amber-400"
                            : "block text-muted-foreground"
                        }
                      >
                        {t(SCOPE_DESCRIPTION_KEYS[scope])}
                      </span>
                    )}
                  </span>
                </li>
              ))}
            </ul>
          </div>

          {consent.audiences.length > 0 && (
            <div className="space-y-1">
              <p className="text-sm font-medium">
                {t("auth.consentAudienceTitle")}
              </p>
              <p className="font-mono text-xs text-muted-foreground break-all">
                {consent.audiences.join(", ")}
              </p>
            </div>
          )}

          {consent.remembered && (
            <p className="text-xs text-muted-foreground">
              {t("auth.consentRememberHint")}
            </p>
          )}
        </CardContent>

        <CardFooter>
          <form
            method="post"
            // The challenge is in the address too: without a session the server
            // answers before it reads the body, and leads back to this page.
            action={`/auth/consent?consent_challenge=${encodeURIComponent(consent.challenge)}`}
            // The decision rides on the submit button that was pressed, and the
            // browser builds this form's entry list *after* this handler returns
            // — so the buttons must NOT be `disabled` while submitting: React's
            // synchronous re-render would disable the submitter before the entry
            // list is built, a disabled control is excluded from it, and the POST
            // would arrive with no `decision` at all (a 400 for every real
            // browser, invisible to a scripted client that posts the fields
            // itself). Guard the double-submit without touching the controls.
            className={cn(
              "flex w-full gap-3",
              submitting && "pointer-events-none opacity-70",
            )}
            aria-busy={submitting}
            onSubmit={(event) => {
              if (submitting) event.preventDefault();
              setSubmitting(true);
            }}
          >
            <input
              type="hidden"
              name="consent_challenge"
              value={consent.challenge}
            />
            <input type="hidden" name="csrf_token" value={consent.csrfToken} />
            <Button
              type="submit"
              name="decision"
              value="deny"
              variant="outline"
              className="flex-1"
            >
              {t("auth.consentDeny")}
            </Button>
            <Button
              type="submit"
              name="decision"
              value="approve"
              className="flex-1"
            >
              {t("auth.consentApprove")}
            </Button>
          </form>
        </CardFooter>
      </Card>
    </AuthPageShell>
  );
}
