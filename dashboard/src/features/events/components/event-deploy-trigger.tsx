import { Link } from "@tanstack/react-router";
import {
  useTranslations,
  type Translate,
} from "@/common/hooks/use-translations";
import { isViewerEmail } from "@/common/hooks/use-viewer-email";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { UserAvatar } from "@/features/avatars/components/avatar";
import type { ServiceEventView } from "@/features/events/hooks/use-service-events";
import type { ServiceBase } from "@/features/services/lib/service-base";
import { EmailText } from "@/common/components/email-address";

type Trigger = NonNullable<NonNullable<ServiceEventView["details"]>["trigger"]>;
type MessageKey = Parameters<Translate>[0];
type TriggerMessages = readonly [MessageKey, MessageKey?, MessageKey?];

const attributedMessages = {
  manual: [
    "services.eventsTriggerManual",
    "services.eventsTriggerManualByYou",
    "services.eventsTriggerManualBy",
  ],
  environment: [
    "services.eventsTriggerEnvUpdated",
    "services.eventsTriggerEnvUpdatedByYou",
    "services.eventsTriggerEnvUpdatedBy",
  ],
  property: [
    "services.eventsTriggerProperty",
    "services.eventsTriggerPropertyByYou",
    "services.eventsTriggerPropertyBy",
  ],
  rollback: [
    "services.eventsTriggerRollbackTo",
    "services.eventsTriggerRollbackToByYou",
    "services.eventsTriggerRollbackToBy",
  ],
  api: [
    "services.eventsTriggerApi",
    "services.eventsTriggerApiByYou",
    "services.eventsTriggerApiBy",
  ],
} as const;

const propertyLabels = new Map<string, MessageKey>([
  ["Plan", "services.planPickerTitle"],
  ["Runtime", "services.runtimeLabel"],
  ["Settings", "services.navSettings"],
  ["Root Directory", "services.buildDeployRootDirLabel"],
  ["Dockerfile Path", "services.dockerfilePathLabel"],
  ["Docker Build Context Directory", "services.dockerContextLabel"],
  ["Build Command", "services.buildCommandLabel"],
  ["Start Command", "services.startCommandLabel"],
  ["Docker Command", "services.dockerCommandLabel"],
  ["Command", "services.deployCommandLabel"],
  ["Pre-Deploy Command", "services.preDeployLabel"],
  ["Publish Directory", "services.createFieldPublishPath"],
  ["Port", "services.eventsTriggerPropertyPort"],
  ["Health Check Path", "services.settingsHealthCheckPath"],
  ["Max shutdown delay", "services.eventsTriggerPropertyMaxShutdownDelay"],
  ["Disk", "services.navDisk"],
]);

function triggerMessage(
  trigger: Trigger,
  serverRollback: boolean,
  usesLinkedBuild: boolean,
): TriggerMessages | null {
  if (trigger.firstBuild) return null;
  if (trigger.deployedByRender && !trigger.rollback)
    return ["services.eventsTriggerDeployedByRender"];
  if (trigger.envUpdated) return attributedMessages.environment;
  if (trigger.updatedProperty) return attributedMessages.property;
  if (trigger.newCommit)
    return [
      usesLinkedBuild
        ? "services.eventsTriggerNewBuild"
        : "services.eventsTriggerNewCommit",
    ];
  if (trigger.rollback && serverRollback)
    return trigger.rollbackTargetDeployId
      ? attributedMessages.rollback
      : ["services.eventsTriggerRollback"];
  if (trigger.manual && !trigger.deployHook) return attributedMessages.manual;
  if (trigger.withApiKey) return attributedMessages.api;
  if (trigger.deployHook) return ["services.eventsTriggerDeployHook"];
  return null;
}

export function EventDeployTrigger({
  trigger,
  serviceId,
  base = "/services",
  serverRollback,
  usesLinkedBuild,
  person,
  viewerEmail,
  avatarURL,
}: {
  trigger: Trigger;
  serviceId: string;
  base?: ServiceBase;
  serverRollback: boolean;
  usesLinkedBuild: boolean;
  person: string | null;
  viewerEmail: string | null;
  avatarURL: string | null;
}) {
  const { t } = useTranslations();
  const messages = triggerMessage(trigger, serverRollback, usesLinkedBuild);
  if (!messages) return null;

  const byYou = isViewerEmail(person, viewerEmail);
  const [withoutActor, own = withoutActor, other = withoutActor] = messages;
  const key = byYou ? own : person ? other : withoutActor;
  const actor = messages.length === 3 && !byYou ? person : null;
  const target =
    messages === attributedMessages.rollback
      ? trigger.rollbackTargetDeployId
      : null;
  const property = trigger.updatedProperty ?? "";
  const propertyKey = propertyLabels.get(property);
  const params = {
    user: actor ?? "",
    property: propertyKey ? t(propertyKey) : property,
    client: trigger.userAgent || "API",
    target: target ?? "",
  };
  const text = t(key, params);
  return (
    <span className="inline-flex max-w-full min-w-0 before:shrink-0">
      <span
        className="line-clamp-2 min-w-0 whitespace-normal wrap-anywhere"
        title={text}
      >
        {actor || target
          ? withNodes(
              {
                user: actor && (
                  <span className="inline-block max-w-full truncate align-bottom">
                    <UserAvatar
                      email={actor}
                      imageURL={avatarURL}
                      size="mini"
                      className="mr-1 inline-flex align-text-bottom"
                    />
                    <EmailText>{actor}</EmailText>
                  </span>
                ),
                target: target && (
                  <Link
                    to={`${base}/$serviceId/deploys/$deployId`}
                    params={{ serviceId, deployId: target }}
                    className="relative z-10 font-mono underline"
                  >
                    {target}
                  </Link>
                ),
              },
              (values) => t(key, { ...params, ...values }),
            )
          : text}
      </span>
    </span>
  );
}
