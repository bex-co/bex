import { useState } from "react";
import { ExternalLink, Loader2 } from "lucide-react";
import { Switch } from "@/common/components/ui/switch";
import { Label } from "@/common/components/ui/label";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { SudoCommandField } from "@/common/components/sudo-command-field";
import { useTranslations } from "@/common/hooks/use-translations";
import { sudoCommandMatches } from "@/common/lib/sudo-command";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { safeHttpHref } from "@/common/lib/external-url";
import { useSubdomainPolicy } from "@/features/services/hooks/use-subdomain-policy";
import { platformUrl } from "@/features/services/lib/platform-url";
import { serviceSudoPhrase } from "@/features/services/lib/service-type";
import type { CustomDomainView, ServiceView } from "@/features/services/types";

/**
 * The platform-subdomain toggle row (URL link/note + on-off switch): bex's
 * counterpart to Render's "Render Subdomain" toggle (w7/m31,
 * renderSubdomainPolicy: enabled | disabled), letting a tenant with custom
 * domains opt the platform `.onbex.co` subdomain out. Embedded at the bottom of
 * the Custom Domains card (w5/m52); `withHeading` renders its own label +
 * description. Sourced from the same `server(id)` the settings page already loads.
 *
 * As on Render (w4/m965): the switch turns the subdomain off whenever the
 * service has any custom domain, pending or verified, and flipping it either
 * way opens Render's typed confirmation, `sudo subdomain <type words> <name>`,
 * before anything changes.
 */
export function PlatformSubdomainRow({
  serviceId,
  service,
  url,
  renderSubdomainPolicy,
  domains,
  withHeading = true,
}: {
  serviceId: string;
  /** The name and type the typed confirmation phrase is made of. */
  service: Pick<ServiceView, "name" | "type">;
  /** The address that serves, which can be a custom domain or empty; the row
   *  names the platform one (`platformUrl`). */
  url: string | null;
  renderSubdomainPolicy: string | null | undefined;
  /**
   * The service's custom domains, when the caller has them. With none, the
   * switch cannot turn the subdomain off and says so up front, in Render's
   * words, instead of a refusal toast after the click (w4/142). Absent =>
   * no pre-check. Their DNS records name the platform address.
   */
  domains?: Pick<CustomDomainView, "name" | "dnsRecord">[];
  withHeading?: boolean;
}) {
  const { t } = useTranslations();
  const { setSubdomainPolicy, busy, error } = useSubdomainPolicy();
  const { denied: createDenied, reason: createReason } =
    useCapabilityGate("canCreate");
  const enabled = (renderSubdomainPolicy ?? "enabled") === "enabled";
  // Render's switch reads only domains.length > 0 (its dashboard bundle).
  const cannotDisable = enabled && !!domains && domains.length === 0;
  const disableHint = cannotDisable
    ? t("services.platformSubdomainNeedsCustomDomain")
    : null;
  // The action the open confirmation asks about; null while it is closed.
  const [action, setAction] = useState<"enable" | "disable" | null>(null);
  const [typed, setTyped] = useState("");
  const phrase = serviceSudoPhrase("subdomain", service);
  const closeConfirmation = () => {
    setAction(null);
    setTyped("");
  };
  async function confirm() {
    if (!action || !sudoCommandMatches(typed, phrase)) return;
    await setSubdomainPolicy(
      serviceId,
      action === "enable" ? "enabled" : "disabled",
      service.name,
    );
    closeConfirmation();
  }
  const enabling = action === "enable";
  const confirmTitle = t(
    enabling
      ? "services.platformSubdomainEnableTitle"
      : "services.platformSubdomainDisableTitle",
  );
  const address = platformUrl({ url, renderSubdomainPolicy, domains });
  const shownUrl = address ?? t("services.platformSubdomainItsSubdomain");
  // Never place a non-http(s) scheme into href (codex-security target #4).
  const safeUrl = safeHttpHref(address);
  // Render shows the URL as a link in both states (w4/844).
  const reachableUrl = safeUrl ? (
    <a
      href={safeUrl}
      target="_blank"
      rel="noreferrer noopener"
      className="inline-flex items-center gap-1 font-medium break-all hover:underline"
    >
      {address}
      <ExternalLink className="text-muted-foreground size-3" />
    </a>
  ) : (
    <span className="font-medium">{shownUrl}</span>
  );

  return (
    <div className="space-y-3">
      {withHeading && (
        <div>
          <div className="text-sm font-medium">
            {t("services.platformSubdomainTitle")}
          </div>
          <p className="text-muted-foreground mt-1 text-sm">
            {t("services.platformSubdomainDescription")}
          </p>
        </div>
      )}
      <div className="flex items-center justify-between gap-4">
        <p className="text-sm break-all">
          {t(
            enabled
              ? "services.platformSubdomainReachable"
              : "services.platformSubdomainNotReachable",
            { url: "\u0000" },
          )
            .split("\u0000")
            .map((part, i) => (
              <span key={i}>
                {i > 0 && reachableUrl}
                {part}
              </span>
            ))}
        </p>
        <div className="flex items-center gap-2 shrink-0">
          <Label htmlFor="platform-subdomain-switch" className="text-sm">
            {enabled
              ? t("services.platformSubdomainEnabled")
              : t("services.platformSubdomainDisabled")}
          </Label>
          <PermissionTooltip reason={createReason}>
            <Switch
              id="platform-subdomain-switch"
              checked={enabled}
              disabled={busy || cannotDisable || createDenied}
              onCheckedChange={(checked) =>
                setAction(checked ? "enable" : "disable")
              }
              aria-label={t("services.platformSubdomainToggleLabel")}
              aria-describedby={
                disableHint ? "platform-subdomain-hint" : undefined
              }
            />
          </PermissionTooltip>
        </div>
      </div>
      {disableHint && (
        <p
          id="platform-subdomain-hint"
          className="text-muted-foreground text-sm"
        >
          {disableHint}
        </p>
      )}
      {error && (
        <p role="alert" className="text-destructive text-sm">
          {error}
        </p>
      )}
      <ConfirmDialog
        open={action !== null}
        onOpenChange={(next) => {
          if (!next) closeConfirmation();
        }}
        title={confirmTitle}
        description={t(
          enabling
            ? "services.platformSubdomainEnableBody"
            : "services.platformSubdomainDisableBody",
          { url: shownUrl },
        )}
        confirmLabel={
          <>
            {busy ? <Loader2 className="animate-spin" /> : null}
            {confirmTitle}
          </>
        }
        destructive={!enabling}
        confirmDisabled={!sudoCommandMatches(typed, phrase)}
        pending={busy}
        closeOnConfirm={false}
        onConfirm={() => void confirm()}
      >
        <SudoCommandField
          id="platform-subdomain-sudo"
          promptKey="services.platformSubdomainSudoPrompt"
          phrase={phrase}
          value={typed}
          onValueChange={setTyped}
        />
      </ConfirmDialog>
    </div>
  );
}
