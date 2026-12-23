import type * as React from "react";
import { Card, CardContent } from "@/common/components/ui/card";
import { Skeleton } from "@/common/components/ui/skeleton";
import {
  ReservedOryButton,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import { PendingFrame, Region } from "@/common/components/skeleton-frame";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";

function AuthFeatureRailSkeleton() {
  return (
    <Region
      name="feature-rail"
      className="hidden flex-1 items-center justify-center bg-muted/30 px-4 py-12 sm:px-6 lg:flex lg:px-8"
    >
      <div className="w-full max-w-md space-y-8">
        {Array.from({ length: 3 }, (_, index) => (
          <div key={index} className="space-y-4">
            <Skeleton className="size-16 rounded-full" />
            <div className="space-y-2">
              <Skeleton className="h-6 w-48" />
              <Skeleton className="h-4 w-full" />
              <Skeleton className="h-4 w-4/5" />
            </div>
          </div>
        ))}
      </div>
    </Region>
  );
}

/** The flows whose Ory card has a loading frame. */
export type OryCardFlow =
  "login" | "registration" | "recovery" | "verification";

/** Ory's "a, b or c" (`joinWithCommaOr` in its theme). */
function joinWithOr(parts: readonly string[], or: string): string {
  if (parts.length < 2) return parts[0] ?? "";
  return `${parts.slice(0, -1).join(", ")} ${or} ${parts.at(-1)}`;
}

/**
 * The words Ory's card draws for a flow's first step, in the page's language
 * from the mirrored catalog (`ory-copy/keys.ts`, w7/092): the header
 * (`useCardHeaderText` in `@ory/elements-react`'s theme) and, on login and
 * sign-up, the footer's link to the other one. Login's subtitle names the
 * e-mail and password (Ory passes the literal "email" in every language),
 * sign-up's the e-mail field by the label the forms give it (`useOryConfig`),
 * and both add "a social provider" when the card offers one, in Ory's order.
 */
function useOryCardCopy(
  flow: OryCardFlow,
  hasSso: boolean,
): { title: string; subtitle: string; footer?: string } {
  const { t } = useTranslations();
  const sso = hasSso ? [t("oryCard.oidcPart")] : [];
  switch (flow) {
    case "login":
      return {
        title: t("oryCard.loginTitle"),
        subtitle: t("oryCard.loginSubtitle", {
          parts: joinWithOr(
            [t("oryCard.passwordPart", { identifierLabel: "email" }), ...sso],
            t("oryCard.or"),
          ),
        }),
        footer: `${t("oryCard.loginFooterLabel")} ${t("oryCard.loginFooterLink")}`,
      };
    case "registration":
      return {
        title: t("oryCard.registrationTitle"),
        subtitle: t("oryCard.registrationSubtitle", {
          parts: joinWithOr(
            [
              ...sso,
              t("oryCard.identifierPart", {
                identifierLabel: t("auth.profileEmailLabel"),
              }),
            ],
            t("oryCard.or"),
          ),
        }),
        footer: `${t("oryCard.registrationFooterLabel")} ${t("oryCard.registrationFooterLink")}`,
      };
    case "recovery":
      return {
        title: t("oryCard.recoveryTitle"),
        subtitle: t("oryCard.recoverySubtitle"),
      };
    case "verification":
      return {
        title: t("oryCard.verificationTitle"),
        subtitle: t("oryCard.verificationSubtitle"),
      };
  }
}

/**
 * Ory's flow card while its flow loads, at the ready card's geometry under the
 * dashboard's overrides (`style.css`): the header, the card's parts 24 px
 * apart, and the footer link when the card has one. The header and footer
 * reserve Ory's own words in its font and type scale, so they wrap to as many
 * lines as the card's do at any width and in every language (w7/092). Below
 * `sm` Ory's card is square with only its bottom border.
 */
export function OryCardSkeleton({
  flow,
  hasSso = false,
  children,
}: {
  flow: OryCardFlow;
  hasSso?: boolean;
  children: React.ReactNode;
}) {
  const { title, subtitle, footer } = useOryCardCopy(flow, hasSso);
  return (
    <Region
      name="auth-widget"
      className="grid gap-6 border-b bg-card p-6 shadow-sm [font-family:var(--font-sans-default)] sm:rounded-xl sm:border sm:p-8"
    >
      <div data-skeleton-card-header className="flex flex-col gap-2">
        <span className="relative w-fit max-w-full text-lg leading-normal font-semibold">
          <ReservedText>{title}</ReservedText>
        </span>
        <span className="relative w-fit max-w-full text-base leading-normal">
          <ReservedText>{subtitle}</ReservedText>
        </span>
      </div>
      {children}
      {footer ? (
        <span
          data-skeleton-card-footer
          className="relative w-fit max-w-full text-base leading-normal"
        >
          <ReservedText>{footer}</ReservedText>
        </span>
      ) : null}
    </Region>
  );
}

/**
 * A labelled field as Ory's `DefaultLabel` draws it: the label's words and the
 * link Ory sets beside them (login's "Recover Account") at the row's two ends
 * in its 16 px type, then the h-9 input. The words are reserved, so at phone
 * width the row wraps to the lines the card's does (w7/093).
 */
export function FieldSkeleton({
  label,
  action,
  inputClassName = "h-9",
}: {
  label: string;
  action?: string;
  inputClassName?: string;
}) {
  return (
    <div className="flex flex-col gap-1">
      <span className="flex items-start justify-between text-base leading-normal">
        <span data-skeleton-field-label className="relative">
          <ReservedText>{label}</ReservedText>
        </span>
        {action ? (
          <span data-skeleton-field-action className="relative">
            <ReservedText>{action}</ReservedText>
          </span>
        ) : null}
      </span>
      <Skeleton className={cn("w-full", inputClassName)} />
    </div>
  );
}

/** The recovery and verification cards: the e-mail field and "Continue", 32 px
 *  apart, and no footer. */
export function AuthWidgetSkeleton({
  flow,
}: {
  flow: "recovery" | "verification";
}) {
  const { t } = useTranslations();
  return (
    <OryCardSkeleton flow={flow}>
      <div className="grid gap-8">
        <FieldSkeleton label={t("oryCard.emailLabel")} />
        <ReservedOryButton afterInput data-skeleton-submit>
          {t("oryCard.continue")}
        </ReservedOryButton>
      </div>
    </OryCardSkeleton>
  );
}

export function AuthRouteSkeleton({
  route,
  featureRail = false,
  children,
}: {
  route: string;
  featureRail?: boolean;
  children: React.ReactNode;
}) {
  return (
    <PendingFrame
      route={route}
      className="relative flex min-h-screen bg-background"
    >
      <Region name="language-action" className="absolute right-4 top-4 z-10">
        <Skeleton className="h-9 w-24" />
      </Region>
      {/* min-w-0: the page header bars must not widen the column past a
          narrow viewport. */}
      <div className="flex min-w-0 flex-1 items-center justify-center px-6 py-12 lg:px-8">
        <div className="w-full max-w-[30rem] space-y-8">
          <Region name="page-header" className="space-y-2">
            <Skeleton className="h-9 w-64 max-w-full" />
            <Skeleton className="h-5 w-96 max-w-full" />
          </Region>
          {children}
        </div>
      </div>
      {featureRail ? <AuthFeatureRailSkeleton /> : null}
    </PendingFrame>
  );
}

/** `/setup/password`: one card with the password field and its button. */
export function PasswordSetupRouteSkeleton() {
  const { t } = useTranslations();
  return (
    <AuthRouteSkeleton route="password-setup">
      <Region name="password-setup-card">
        <Card>
          <CardContent className="space-y-6">
            <div className="space-y-2">
              <span className="relative block w-fit text-sm leading-none font-medium">
                <ReservedText>{t("orySettings.passwordLabel")}</ReservedText>
              </span>
              <Skeleton className="h-9 w-full" />
            </div>
            <Skeleton className="h-9 w-full" />
          </CardContent>
        </Card>
      </Region>
    </AuthRouteSkeleton>
  );
}

export function VerificationRouteSkeleton() {
  return (
    <AuthRouteSkeleton route="auth-verification">
      <AuthWidgetSkeleton flow="verification" />
    </AuthRouteSkeleton>
  );
}
