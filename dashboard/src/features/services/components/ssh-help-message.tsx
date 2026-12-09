import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";
import type { ShellHeaderReason } from "@/features/services/components/shell-header";
import { AddSshKeyLink } from "@/features/ssh-keys/components/add-ssh-key-cta";

export function SshHelpMessage({
  reason,
  returnTo,
  surface,
  includeIntro = false,
}: {
  reason: ShellHeaderReason | "services.shellHeaderNeedsKey";
  returnTo?: string;
  surface?: string;
  includeIntro?: boolean;
}) {
  const { t } = useTranslations();
  const linkClass = "text-foreground underline underline-offset-2";
  const link =
    reason === "services.shellHeaderNeedsKey" ? (
      <AddSshKeyLink
        returnTo={returnTo}
        surface={surface}
        className={linkClass}
      >
        {t("services.shellHeaderAddKeyLink")}
      </AddSshKeyLink>
    ) : (
      <a
        href="https://bex.co/docs/platform/ssh"
        target="_blank"
        rel="noreferrer"
        className={linkClass}
      >
        SSH
      </a>
    );
  const intro = includeIntro ? t("services.shellHeaderWithoutSsh") : "";
  return withNodes({ link }, (values) =>
    t(reason, { ...values, intro }).trim(),
  );
}
