import { Fragment, useId, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { CircleHelp, Plus } from "lucide-react";
import { shownName } from "@/common/lib/utils/shown-name";
import { withSupport } from "@/common/lib/with-support";
import { Button } from "@/common/components/ui/button";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/common/components/ui/popover";
import { Badge } from "@/common/components/ui/badge";
import { PlanBillingLink } from "@/common/components/plan-billing-link";
import {
  useTranslations,
  type Translate,
} from "@/common/hooks/use-translations";
import { SLOT } from "@/common/lib/translation-slot";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { UpgradePlanLink } from "@/features/workspaces/components/upgrade-plan-link";
import { CustomDomainCreateEligibilityReason } from "@/graphql/definitions";
import {
  useCustomDomainCountsByService,
  type CustomDomainLimit,
} from "@/features/services/hooks/use-custom-domain-owner";

// Render's Custom Domains section, once a workspace has used every custom
// domain its plan includes (w4/m967; Render's dashboard bundle, read
// 2026-12-11): the usage line under the table with its help popover, the Add
// dialog's "Additional Charges", and, when an add would be refused, what
// replaces the Add button. Prices show only while bex charges for the domains
// beyond the plan (monthlyCostUsd, the custom-domain meter).

export const CUSTOM_DOMAINS_DOCS_URL =
  "https://bex.co/docs/platform/custom-domains";

/** The sections of the docs page Render's DNS details link, by its anchors. */
export const DOMAIN_DOCS_DNS_ANCHOR = "2-configure-dns-with-your-provider";
export const DOMAIN_DOCS_PAIRING_ANCHOR =
  "1-add-your-domain-in-the-render-dashboard";
export const DOMAIN_DOCS_CAA_ANCHOR = "caa-records";
export const DOMAIN_DOCS_PROPAGATION_ANCHOR = "speeding-up-domain-verification";

/** t()'s sentence with a node where each named placeholder was, so a link or
 *  bold figure sits wherever each language puts it. */
function richT(
  t: Translate,
  key: Parameters<Translate>[0],
  nodes: Record<string, ReactNode>,
): ReactNode {
  const marks = Object.fromEntries(
    Object.keys(nodes).map((name) => [name, `${SLOT}${name}${SLOT}`]),
  );
  return t(key, marks)
    .split(SLOT)
    .map((piece, i) =>
      i % 2 === 1 ? (
        <Fragment key={i}>{nodes[piece]}</Fragment>
      ) : (
        <Fragment key={i}>{piece}</Fragment>
      ),
    );
}

export const Strong = ({ children }: { children: ReactNode }) => (
  <strong className="font-semibold">{children}</strong>
);

/** Render's "2 / 2": the limit on both sides, the slash in normal weight. */
function UsedOfLimit({ limit }: { limit: number }) {
  return (
    <Strong>
      {limit} <span className="font-normal">/</span> {limit}
    </Strong>
  );
}

function price(limit: CustomDomainLimit): string | null {
  return limit.monthlyCostUsd ? `$${limit.monthlyCostUsd}` : null;
}

/** The owner's workspace from the switcher's list: its name heads the
 *  popover, and its plan says whether an upgrade includes more domains. */
function useOwnerWorkspace(ownerId: string) {
  const { workspaces } = useWorkspace();
  return workspaces.find((w) => w.id === ownerId) ?? null;
}

/**
 * Render's usage line: "You have used 2 / 2 custom domains included with your
 * workspace plan, plus 1 more at $0.175 per month each." Without a price
 * (the meter held) it stops at the count.
 */
export function CustomDomainsUsageBanner({
  ownerId,
  limit,
}: {
  ownerId: string;
  limit: CustomDomainLimit;
}) {
  const { t } = useTranslations();
  const extra = limit.used - limit.limit;
  const cost = price(limit);
  const nodes = {
    used: <UsedOfLimit limit={limit.limit} />,
    customDomains: (
      <a
        href={CUSTOM_DOMAINS_DOCS_URL}
        target="_blank"
        rel="noreferrer"
        className="underline underline-offset-2"
      >
        {t("services.domainLimitDocsLink")}
      </a>
    ),
    extra: <Strong>{extra}</Strong>,
    price: <Strong>{cost}</Strong>,
  };
  let key: Parameters<Translate>[0] = "services.domainLimitBanner";
  if (extra > 0) {
    key = cost
      ? "services.domainLimitBannerExtraPriced"
      : "services.domainLimitBannerExtra";
  }
  return (
    <div className="flex items-center gap-1 text-sm">
      <p>{richT(t, key, nodes)}</p>
      <DomainLimitHelp ownerId={ownerId} limit={limit} />
    </div>
  );
}

/** The usage line's help popover: which services hold the domains, what one
 *  more costs and, below Scale, that a bigger plan includes more. */
function DomainLimitHelp({
  ownerId,
  limit,
}: {
  ownerId: string;
  limit: CustomDomainLimit;
}) {
  const { t } = useTranslations();
  const plan = useOwnerWorkspace(ownerId)?.plan;
  return (
    <DomainLimitPopover
      ownerId={ownerId}
      limit={limit}
      trigger={
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={t("services.domainLimitHelp")}
        >
          <CircleHelp />
        </Button>
      }
    >
      {plan === "hobby" || plan === "pro" ? (
        <p>{t("services.domainLimitUpgrade")}</p>
      ) : null}
      <PaywallButtons>
        <Button asChild size="sm">
          <UpgradePlanLink plan={plan === "hobby" ? "pro" : "scale"}>
            {t("workspaces.paywallUpgrade")}
          </UpgradePlanLink>
        </Button>
      </PaywallButtons>
    </DomainLimitPopover>
  );
}

/** Render's paywall footer: the step the popover offers, then Learn more,
 *  its docs button. */
function PaywallButtons({ children }: { children?: ReactNode }) {
  const { t } = useTranslations();
  return (
    <div className="flex gap-2">
      {children}
      <Button asChild variant="outline" size="sm">
        <a href={CUSTOM_DOMAINS_DOCS_URL} target="_blank" rel="noreferrer">
          {t("workspaces.paywallLearnMore")}
        </a>
      </Button>
    </div>
  );
}

/** Render's paywall popover, titled with the workspace's name: the services
 *  that hold its domains and what one more costs, then `children`. */
function DomainLimitPopover({
  ownerId,
  limit,
  trigger,
  children,
}: {
  ownerId: string;
  limit: CustomDomainLimit;
  trigger: ReactNode;
  children: ReactNode;
}) {
  const { t } = useTranslations();
  const workspace = useOwnerWorkspace(ownerId);
  const titleId = useId();
  return (
    <Popover>
      <PopoverTrigger asChild>{trigger}</PopoverTrigger>
      <PopoverContent
        align="end"
        aria-labelledby={titleId}
        className="w-80 space-y-2 text-sm"
      >
        <p id={titleId} className="font-medium">
          {workspace?.name ?? t("services.domainLimitWorkspace")}
        </p>
        <ServicesWithDomains ownerId={ownerId} />
        <AdditionalDomainPrice limit={limit} />
        {children}
      </PopoverContent>
    </Popover>
  );
}

function AdditionalDomainPrice({ limit }: { limit: CustomDomainLimit }) {
  const { t } = useTranslations();
  const cost = price(limit);
  if (!cost) return null;
  return (
    <p>
      {richT(t, "services.domainLimitPrice", {
        price: <Strong>{cost}</Strong>,
      })}
    </p>
  );
}

/** "The following services have custom domains:" with each service linked
 *  and its count, ten at most and then "and more services". */
function ServicesWithDomains({ ownerId }: { ownerId: string }) {
  const { t } = useTranslations();
  const { services, hasMore } = useCustomDomainCountsByService(ownerId);
  if (services.length === 0) return null;
  return (
    <div>
      <p>{t("services.domainLimitServicesHeading")}</p>
      <ul className="mt-1 list-inside list-disc">
        {services.map((s) => (
          <li key={s.id}>
            <Link
              to="/services/$serviceId"
              params={{ serviceId: s.id }}
              className="underline underline-offset-2"
            >
              {shownName(s.name, s.id)}
            </Link>{" "}
            <span className="text-muted-foreground">
              {t("services.domainLimitServiceCount", { count: s.count })}
            </span>
          </li>
        ))}
      </ul>
      {hasMore ? (
        <p className="mt-1">{t("services.domainLimitMoreServices")}</p>
      ) : null}
    </div>
  );
}

/**
 * The Add dialog's "Additional Charges": the domain about to be added is
 * past the plan's included ones and will be charged. Nothing while bex
 * charges none.
 */
export function AdditionalCharges({ limit }: { limit: CustomDomainLimit }) {
  const { t } = useTranslations();
  const cost = price(limit);
  if (!cost) return null;
  return (
    <section className="bg-muted/40 rounded-md border p-4 text-sm">
      <h3 className="text-muted-foreground font-mono text-xs tracking-wide uppercase">
        {t("services.domainAdditionalChargesTitle")}
      </h3>
      <p className="mt-1">
        {richT(t, "services.domainAdditionalCharges", {
          used: <UsedOfLimit limit={limit.limit} />,
          price: <Strong>{cost}</Strong>,
        })}
      </p>
    </section>
  );
}

/**
 * What replaces the Add button when an add would be refused. With every
 * included domain used, Render keeps the button but it opens a popover that
 * says why, lists the services and the price, and offers a billing manager
 * the next step. Otherwise it is one line, followed by the Billing link.
 */
export function AddDomainRefused({
  ownerId,
  refusal,
  limit,
}: {
  ownerId: string;
  refusal: CustomDomainCreateEligibilityReason;
  limit: CustomDomainLimit | null;
}) {
  const { t } = useTranslations();
  const payment =
    refusal === CustomDomainCreateEligibilityReason.PaymentMethodRequired;
  if (!limit) {
    return (
      <p role="status" className="max-w-xs text-sm">
        {t(
          payment
            ? "services.domainRefusedPayment"
            : "services.domainRefusedBilling",
        )}{" "}
        <PlanBillingLink />
      </p>
    );
  }
  return <AddDomainPaywall ownerId={ownerId} payment={payment} limit={limit} />;
}

/** The refused add's next step, by reason and by who reads it. */
const PAYWALL_COPY = {
  payment: {
    admin: "services.domainRefusedPaymentAdmin",
    member: "services.domainRefusedPaymentMember",
    cta: "services.domainRefusedPaymentCta",
  },
  billing: {
    admin: "services.domainRefusedBillingAdmin",
    member: "services.domainRefusedBillingMember",
    cta: "services.domainRefusedBillingCta",
  },
} as const;

function AddDomainPaywall({
  ownerId,
  payment,
  limit,
}: {
  ownerId: string;
  payment: boolean;
  limit: CustomDomainLimit;
}) {
  const { t } = useTranslations();
  const { canManageBilling } = useCapabilities();
  const copy = PAYWALL_COPY[payment ? "payment" : "billing"];
  return (
    <DomainLimitPopover
      ownerId={ownerId}
      limit={limit}
      trigger={
        <Button variant="outline" size="sm">
          <Plus /> {t("services.domainAdd")}
          <Badge variant="secondary" className="ml-1">
            {limit.limit}/{limit.limit}
          </Badge>
        </Button>
      }
    >
      <p>
        {withSupport((values) =>
          t(canManageBilling ? copy.admin : copy.member, values),
        )}
      </p>
      <PaywallButtons>
        {canManageBilling ? (
          <Button asChild size="sm">
            <Link to="/billing">{t(copy.cta)}</Link>
          </Button>
        ) : null}
      </PaywallButtons>
    </DomainLimitPopover>
  );
}
