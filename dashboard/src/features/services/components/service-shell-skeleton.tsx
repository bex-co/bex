import { KeyRound } from "lucide-react";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
} from "@/common/components/ui/card";
import { MaximizeButton } from "@/common/components/maximize-button";
import { PageSectionsSkeleton } from "@/common/components/page-sections";
import {
  ReservedButton,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import {
  ShellFrame,
  ShellOverlay,
  ShellStarting,
  ShellWindow,
} from "@/common/components/shell-frame";
import { PendingFrame } from "@/common/components/skeleton-frame";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { TOUCH_TARGET_HEIGHT } from "@/common/lib/touch-target";
import { cn } from "@/common/lib/utils/utils";
import { ServiceTabDescriptionSkeleton } from "@/features/services/components/service-tab-description";
import {
  ShellHeader,
  ShellLinePending,
  ShellReasonLine,
} from "@/features/services/components/shell-header";
import { ShellRefusalPanel } from "@/features/services/components/shell-refusal";
import { shellSections } from "@/features/services/lib/shell-sections";
import type { ShellAccess } from "@/features/services/lib/ssh-remedy";

/**
 * A service's Shell page while it loads, from the page's own list: what the
 * page will draw for this service (w3/124), and for one not known yet the
 * terminal, maximized when the URL says `?mode=maximize` (w1/m763). The copy
 * is laid out invisibly, so it wraps where the ready one does.
 */
export function ServiceShellSkeleton({
  access = null,
  maximized = false,
}: {
  access?: ShellAccess | null;
  maximized?: boolean;
}) {
  const { t } = useTranslations();
  return (
    <PendingFrame route="service-shell" className="space-y-6">
      <PageSectionsSkeleton
        sections={shellSections(access)}
        draw={{
          description: (
            <ServiceTabDescriptionSkeleton>
              {t("services.shellDescription")}
            </ServiceTabDescriptionSkeleton>
          ),
          // The sample terminal's box under its upgrade dialog (w1/m693),
          // Render's 300 px. The dialog floats over the page, so the frame
          // leaves it out.
          "sample-terminal": (
            <ShellFrame size="sample">
              <Skeleton className="absolute inset-2 bg-zinc-800" />
            </ShellFrame>
          ),
          "ssh-connection": <ShellUnavailableCardSkeleton access={access} />,
          "web-terminal": (
            <WebShellSkeleton access={access} maximized={maximized} />
          ),
        }}
      />
    </PendingFrame>
  );
}

/** The unavailable card, on the ready card's reading measure: the remedy a
 *  suspended service has, else the general reason and the SSH keys link. */
function ShellUnavailableCardSkeleton({
  access,
}: {
  access: ShellAccess | null;
}) {
  const { t } = useTranslations();
  const remedy =
    access && !access.eligible && !access.upgrade && access.remedy.action
      ? access.remedy
      : null;
  return (
    <Card className="max-w-3xl">
      <CardHeader>
        <Skeleton className="h-4 w-52" />
        <CardDescription className="relative">
          <ReservedText>
            {t(remedy ? remedy.reason : "services.shellUnavailableBody")}
          </ReservedText>
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <ReservedButton variant="outline" size="sm" data-touch-spacer>
          {remedy?.action ? (
            t(remedy.action.label)
          ) : (
            <>
              <KeyRound />
              {t("services.shellManageKeys")}
            </>
          )}
        </ReservedButton>
      </CardContent>
    </Card>
  );
}

/**
 * The Web Shell on its ready geometry (w3/124): the page's own header and
 * Render's placeholder bar for its line (w1/198), as the page has until the
 * shell decision and the caller's SSH keys answer, over Render's frame
 * (w1/250). The terminal's box is measured by the page's rule, under a
 * disabled Maximize and Render's divider (w1/235), or over the whole window
 * under a disabled Minimize (w1/m763), and shows Render's starting spinner,
 * whose clock the page's carries on (w1/203). Before the service's first
 * release goes live, the shell decision can only refuse, so the Shell is the
 * page's refused one, in the page whatever the URL's `mode`: the line's
 * sentence, the empty picker row and the refusal's box (w1/201).
 */
export function WebShellSkeleton({
  access = null,
  maximized = false,
}: {
  access?: ShellAccess | null;
  maximized?: boolean;
}) {
  const { t } = useTranslations();
  const eligible = access?.eligible ? access : null;
  const reason = eligible?.unreleased
    ? eligible.cron
      ? "services.shellHeaderCronRedeploy"
      : "services.shellHeaderRedeploy"
    : eligible?.offline
      ? "services.shellHeaderOffline"
      : null;
  return (
    <>
      <ShellHeader>
        {reason ? (
          <ShellReasonLine reason={reason}>
            <div className="relative">
              <ReservedText>{t("services.shellHeaderWithoutSsh")}</ReservedText>
            </div>
          </ShellReasonLine>
        ) : (
          <ShellLinePending />
        )}
      </ShellHeader>
      {eligible?.unreleased ? (
        <ShellRefusalPanel />
      ) : (
        <ShellWindow
          controls={
            // Render's frame draws the picker alone: its words are inside the
            // button (w1/199).
            <>
              <Skeleton
                className={cn("h-8 w-[220px] min-w-0", TOUCH_TARGET_HEIGHT)}
              />
              {maximized ? null : (
                <MaximizeButton
                  surface="shell"
                  maximized={false}
                  disabled
                  className="ml-auto"
                />
              )}
            </>
          }
        >
          {/* The terminal's box as it starts, with Render's spinner and
              "Connecting…" at its first cell and no status bar, as the page
              draws it until the shell writes (w1/203). */}
          <ShellOverlay
            maximized={maximized}
            minimize={<MaximizeButton surface="shell" maximized disabled />}
          >
            <ShellFrame size={maximized ? "maximized" : "page"}>
              <ShellStarting />
            </ShellFrame>
          </ShellOverlay>
        </ShellWindow>
      )}
    </>
  );
}
