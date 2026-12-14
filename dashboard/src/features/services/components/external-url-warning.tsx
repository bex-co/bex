import { useState } from "react";
import { TriangleAlert, WandSparkles } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { DiffLines } from "@/features/deploys/components/rollback-comparison";
import { useExternalUrlFix } from "@/features/services/hooks/use-external-url-fix";
import {
  externalUrlKind,
  type ExternalUrlScope,
} from "@/features/services/lib/external-url";

/**
 * Where "services outside" goes: the section of bex's docs on each
 * datastore's external connections, as the Connect menus link it. Render's
 * links its own `#external-connections` and `#enabling-external-connections`.
 */
const EXTERNAL_DOCS = {
  postgres:
    "https://bex.co/docs/platform/postgres#restrict-access-and-manage-capacity",
  keyvalue:
    "https://bex.co/docs/platform/key-value#access-storage-and-lifecycle",
} as const;

/**
 * Render's ExternalUrlWarning (w1/m699): under a variable whose value holds
 * the External URL of a datastore in the service's workspace, whatever region
 * either names (w10/066), its warning and Use Internal URL, which opens
 * "Review fix" with the old and new values. Update hands the new value to the
 * draft; the editor's own Save writes it, through the usual env var update
 * and its checks. Renders nothing until the value matches, so a row without
 * one keeps its height.
 */
export function ExternalUrlWarning({
  envKey,
  value,
  scope,
  onUpdate,
}: {
  envKey: string;
  value: string;
  scope: ExternalUrlScope;
  onUpdate: (value: string) => void;
}) {
  const { t } = useTranslations();
  const fix = useExternalUrlFix(value, scope);
  const [reviewing, setReviewing] = useState(false);
  const kind = externalUrlKind(value);
  if (!fix || !kind) return null;
  const row = (rowValue: string) => (
    <span className="grid grid-cols-[minmax(6rem,1fr)_minmax(0,2fr)] gap-3">
      <span className="min-w-0 break-all">{envKey}</span>
      <span className="min-w-0 break-all">{rowValue}</span>
    </span>
  );
  return (
    <div className="col-span-2 flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2 @2xl/page:col-span-full @2xl/page:mt-2">
      <p className="flex min-w-0 flex-1 basis-64 items-start gap-2 text-sm text-amber-700 max-md:text-base dark:text-amber-400">
        <TriangleAlert aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
        <span className="min-w-0">
          {withNodes(
            {
              link: (
                <a
                  href={EXTERNAL_DOCS[kind]}
                  target="_blank"
                  rel="noreferrer"
                  className="underline underline-offset-2"
                >
                  {t("services.envExternalUrlOutside")}
                </a>
              ),
            },
            (values) => t("services.envExternalUrlWarning", values),
          )}
        </span>
      </p>
      <Button
        type="button"
        size="sm"
        variant="outline"
        className="shrink-0"
        onClick={() => setReviewing(true)}
      >
        <WandSparkles /> {t("services.envUseInternalUrl")}
      </Button>
      <Dialog open={reviewing} onOpenChange={setReviewing}>
        <DialogContent aria-describedby={undefined} className="sm:max-w-xl">
          <DialogHeader>
            <DialogTitle>{t("services.envReviewFixTitle")}</DialogTitle>
          </DialogHeader>
          <div role="table" className="min-w-0 text-xs">
            <div
              role="row"
              className="mb-1 grid grid-cols-[minmax(6rem,1fr)_minmax(0,2fr)] gap-3 pl-6 font-mono text-[11px] tracking-wide text-muted-foreground uppercase"
            >
              <span role="columnheader">{t("services.envColKey")}</span>
              <span role="columnheader">{t("services.envColValue")}</span>
            </div>
            <div role="rowgroup">
              <div role="row">
                <div role="cell">
                  <DiffLines oldValue={row(value)} newValue={row(fix)} />
                </div>
              </div>
            </div>
          </div>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => setReviewing(false)}
            >
              {t("services.envCancel")}
            </Button>
            <Button
              type="button"
              onClick={() => {
                onUpdate(fix);
                setReviewing(false);
              }}
            >
              {t("services.envReviewFixUpdate")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
