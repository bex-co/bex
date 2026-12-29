import { useState } from "react";
import { Loader2 } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { SECTION_NAVIGATION_TARGET_CLASS } from "@/common/components/section-navigation";
import { useTranslations } from "@/common/hooks/use-translations";
import { useUnsavedFieldWarning } from "@/common/providers/unsaved-changes-context";
import { cn } from "@/common/lib/utils/utils";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { RegistryCredentialSelect } from "@/features/services/components/registry-credential-select";
import { useRegistryCredential } from "@/features/services/hooks/use-registry-credential";

interface RegistryCredentialRowProps {
  serviceId: string;
  registryCredentialId: string | null;
  onChanged?: () => void;
}

/**
 * The Build section's Registry Credential row for a service that builds a
 * Dockerfile from a repository, where Render's Build section draws it,
 * between Root Directory and Dockerfile Path (w1/m1125). It carries the
 * `#registry-credential` anchor of the section it replaced.
 */
export function RegistryCredentialRow({
  serviceId,
  registryCredentialId,
  onChanged,
}: RegistryCredentialRowProps) {
  const { t } = useTranslations();
  const current = registryCredentialId ?? "";
  // null follows the saved credential, so a poll that brings another
  // person's change shows it. "" (no credential) is a real choice.
  const [draft, setDraft] = useState<string | null>(null);
  const value = draft ?? current;
  const { setRegistryCredential, busy } = useRegistryCredential();
  const changed = value !== current;
  useUnsavedFieldWarning(
    changed && !busy,
    t("services.createRegistryCredentialLabel"),
    "service-registry-credential",
  );
  const { denied: createDenied, reason: createReason } =
    useCapabilityGate("canCreate");

  async function save() {
    const ok = await setRegistryCredential(serviceId, value);
    if (!ok) return;
    setDraft(null);
    onChanged?.();
  }

  return (
    <div
      id="registry-credential"
      data-slot="registry-credential-row"
      className={cn("space-y-4", SECTION_NAVIGATION_TARGET_CLASS)}
    >
      <RegistryCredentialSelect
        id="service-registry-credential"
        value={value}
        onValueChange={setDraft}
        description={t("services.createRegistryCredentialDescription")}
        disabled={busy || createDenied}
      />
      {createReason ? (
        <p className="text-muted-foreground text-sm">{createReason}</p>
      ) : null}
      <PermissionTooltip reason={createReason}>
        <Button
          disabled={!changed || busy || createDenied}
          onClick={() => void save()}
        >
          {busy ? <Loader2 className="animate-spin" /> : null}
          {t("services.registryCredentialSave")}
        </Button>
      </PermissionTooltip>
    </div>
  );
}
