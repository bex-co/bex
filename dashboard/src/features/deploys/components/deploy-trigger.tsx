import type { ReactNode } from "react";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  PLACEHOLDER_SENTINEL,
  aroundPlaceholder,
} from "@/common/lib/i18n-placeholder";
import { cn } from "@/common/lib/utils/utils";
import { isViewerEmail, useViewerEmail } from "@/common/hooks/use-viewer-email";
import { UserAvatar } from "@/features/avatars/components/avatar";
import {
  apiTriggerClient,
  deployTriggerActions,
  deployTriggerLabel,
} from "@/features/deploys/lib/deploy-status";
import type {
  DeployUser,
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
 * An API deploy names the client that sent it ("Deployed via curl/8.7.1",
 * w1/m805), whose User-Agent can run long: a line that names it truncates
 * with its full text as the title, and the tooltip wraps it.
 */
export function DeployTriggerValue({
  deploy,
}: {
  deploy: Pick<
    DeployView,
    | "trigger"
    | "rollbackOf"
    | "triggerUser"
    | "triggerType"
    | "triggerUserAgent"
  >;
}) {
  const { t } = useTranslations();
  const actions = deployTriggerActions(deploy, t);
  const namesClient = apiTriggerClient(deploy) !== null;
  if (!deploy.triggerUser || !actions) {
    return (
      <TriggerWords
        text={deployTriggerLabel(deploy, t)}
        oneLine={namesClient}
      />
    );
  }
  return (
    <TriggeredBy
      user={deploy.triggerUser}
      actions={actions}
      namesClient={namesClient}
    />
  );
}

/** Words that name a client, which can run long, keep to one line, cut with
 *  their full text in the title, so the fact keeps its height. */
function TriggerWords({ text, oneLine }: { text: string; oneLine: boolean }) {
  return oneLine ? (
    <span className="block truncate" title={text}>
      {text}
    </span>
  ) : (
    text
  );
}

/**
 * Who triggered a deploy, after its time in a Deploys list row (w1/220,
 * Render's row byline in `index-*.js`): "by you" for the viewer, else "by",
 * their avatar at `small` (20 px) and their email, in the language's order. A
 * direct item of the row's meta line (SeparatedMeta), reading on from the
 * time with no separator.
 *
 * It never adds a line to the row, so the list keeps its loading frame's
 * height. Its own width never counts where the meta line wraps (`basis-0`):
 * it takes the room the time leaves on its line, up to its own width. Inside,
 * the email takes what is left after "by" and the avatar and truncates. Where
 * even those do not fit (a phone row beside its Rollback), they wrap onto a
 * second line that the box clips, so the byline is left out whole rather than
 * cut; it stays in the row's text for assistive tech. The 20 px avatar sits
 * on the 16 px meta line by the box's negative margin.
 */
export function DeployRowTriggeredBy({
  user,
  viewerEmail,
}: {
  user: DeployUser;
  viewerEmail: string | null;
}) {
  const { t } = useTranslations();
  let phrase: ReactNode;
  if (isViewerEmail(user.email, viewerEmail)) {
    phrase = <span className="pl-1">{t("deploys.listTriggeredByYou")}</span>;
  } else {
    const [before, after] = aroundPlaceholder(
      t("deploys.listTriggeredBy", { user: PLACEHOLDER_SENTINEL }),
    );
    phrase = (
      <>
        <span
          className={cn(
            "flex items-center pl-1",
            /\s$/.test(before) && "gap-x-1",
          )}
        >
          {before.trim() ? before : null}
          <UserAvatar
            email={user.email}
            imageURL={user.avatarURL}
            size="small"
          />
        </span>
        <span className="max-w-max min-w-0 grow basis-0 truncate pl-1">
          {user.email}
        </span>
        {after.trim() ? (
          <span className={cn(/^\s/.test(after) && "pl-1")}>{after}</span>
        ) : null}
      </>
    );
  }
  return (
    <span
      data-testid="deploy-row-by"
      className="-my-0.5 flex h-5 max-w-max min-w-0 grow basis-0 flex-wrap items-center overflow-hidden before:content-none!"
    >
      {/* The first item of the box's 20 px first line, so what follows can
          wrap away below it when it does not fit. */}
      <span aria-hidden="true" className="h-5 w-0" />
      {phrase}
    </span>
  );
}

/** A person's trigger: "… by you …" for the viewer, else their avatar and
 *  email with what they did in a tooltip. */
function TriggeredBy({
  user,
  actions,
  namesClient,
}: {
  user: DeployUser;
  actions: { other: string; you: string };
  /** The words name an API client (w1/m805), which can run long. */
  namesClient: boolean;
}) {
  const viewerEmail = useViewerEmail();
  if (isViewerEmail(user.email, viewerEmail)) {
    return <TriggerWords text={actions.you} oneLine={namesClient} />;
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
      <TooltipContent
        side="top"
        className={
          namesClient
            ? "max-w-[min(24rem,calc(100vw-2rem))] wrap-anywhere"
            : undefined
        }
      >
        {action}
      </TooltipContent>
    </Tooltip>
  );
}
