import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { useTranslations } from "@/common/hooks/use-translations";
import { isViewerEmail, useViewerEmail } from "@/common/hooks/use-viewer-email";
import { UserAvatar } from "@/features/avatars/components/avatar";
import {
  deployTriggerActions,
  deployTriggerLabel,
} from "@/features/deploys/lib/deploy-status";
import type {
  DeployTriggerUser,
  DeployView,
} from "@/features/deploys/hooks/use-deploy";

/**
 * The deploy page's Trigger value in Render's three forms (w1/m756,
 * DeployDetailsHeader's Trigger fact): someone else's deploy is their avatar
 * at `small` (20 px) and their email, with what they did in a tooltip that
 * opens on hover and on focus ("Manually deployed via Dashboard"); the
 * viewer's own reads "Manually deployed by you via Dashboard"; a deploy no
 * person triggered keeps the trigger's label. Every form is one 20 px line,
 * so the fact keeps its height whichever it is and when the Gravatar answers.
 */
export function DeployTriggerValue({
  deploy,
}: {
  deploy: Pick<DeployView, "trigger" | "rollbackOf" | "triggerUser">;
}) {
  const { t } = useTranslations();
  const actions = deployTriggerActions(deploy.trigger, deploy.rollbackOf, t);
  if (!deploy.triggerUser || !actions) {
    return <>{deployTriggerLabel(deploy.trigger, deploy.rollbackOf, t)}</>;
  }
  return <TriggeredBy user={deploy.triggerUser} actions={actions} />;
}

/** A person's trigger: "… by you …" for the viewer, else their avatar and
 *  email with what they did in a tooltip. */
function TriggeredBy({
  user,
  actions,
}: {
  user: DeployTriggerUser;
  actions: { other: string; you: string };
}) {
  const viewerEmail = useViewerEmail();
  if (isViewerEmail(user.email, viewerEmail)) {
    return <>{actions.you}</>;
  }
  const action = actions.other;
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span
          // eslint-disable-next-line jsx-a11y-x/no-noninteractive-tabindex -- focusable tooltip trigger, so the keyboard opens what the person did as hover does
          tabIndex={0}
          className="inline-flex max-w-full min-w-0 items-center gap-x-1 rounded-sm align-top outline-none focus-visible:ring-2 focus-visible:ring-ring"
          data-testid="deploy-trigger-user"
        >
          <UserAvatar
            email={user.email}
            imageURL={user.avatarURL}
            size="small"
          />
          <span className="truncate">{user.email}</span>
          <span className="sr-only">{action}</span>
        </span>
      </TooltipTrigger>
      <TooltipContent side="top">{action}</TooltipContent>
    </Tooltip>
  );
}
