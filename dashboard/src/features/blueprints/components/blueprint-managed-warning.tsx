import { Link } from "@tanstack/react-router";
import { AlertTriangle } from "lucide-react";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { SkeletonText } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { useBlueprint } from "@/features/blueprints/hooks/use-blueprint";
import { canonicalBlueprintLinkId } from "@/features/blueprints/lib/link-id";

/**
 * Render's warning at the top of a service's, a Postgres database's and a Key
 * Value instance's delete dialog while a Blueprint manages the resource
 * (w1/294): the next sync would create it again. Nothing for any other.
 */
export function BlueprintManagedWarning({
  blueprintId,
}: {
  blueprintId: string | null | undefined;
}) {
  return blueprintId ? <ManagedWarning blueprintId={blueprintId} /> : null;
}

function ManagedWarning({ blueprintId }: { blueprintId: string }) {
  const { t } = useTranslations();
  const { blueprint, loading } = useBlueprint(blueprintId, { poll: false });
  const linkId = canonicalBlueprintLinkId(blueprintId);
  const link = (
    <Link
      to="/blueprints/$blueprintId"
      params={{ blueprintId: linkId }}
      className="font-medium text-foreground underline underline-offset-4"
    >
      {blueprint?.name || linkId}
    </Link>
  );
  return (
    <Alert className="border-amber-500/40 bg-amber-500/10 text-left">
      <AlertTriangle className="text-amber-500" aria-hidden="true" />
      <AlertTitle className="line-clamp-none">
        {t("blueprints.managedWarningTitle")}
      </AlertTitle>
      <AlertDescription className="min-w-0">
        <p className="min-w-0 break-words">
          {withNodes(
            {
              blueprint:
                loading && !blueprint ? (
                  <SkeletonText>{linkId}</SkeletonText>
                ) : (
                  link
                ),
            },
            (values) => t("blueprints.managedWarningBody", values),
          )}
        </p>
      </AlertDescription>
    </Alert>
  );
}
