import { Loader2 } from "lucide-react";
import { DropdownMenuItem } from "@/common/components/ui/dropdown-menu";
import { useTranslations } from "@/common/hooks/use-translations";

/** A breadcrumb switcher's row while its list is read. */
export function SwitcherLoadingItem() {
  const { t } = useTranslations();
  return (
    <DropdownMenuItem disabled className="justify-center">
      <Loader2 aria-hidden="true" className="animate-spin" />
      {t("common.loading")}
    </DropdownMenuItem>
  );
}

/** The resource switcher's row when part of its list could not be read. */
export function SwitcherErrorItem() {
  const { t } = useTranslations();
  return (
    <DropdownMenuItem disabled>
      {t("common.topbarResourcesLoadError")}
    </DropdownMenuItem>
  );
}
