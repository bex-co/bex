import { Link } from "@tanstack/react-router";
import { Plus } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { PageHeader } from "@/common/components/page-frame";
import { useTranslations } from "@/common/hooks/use-translations";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useWorkspace } from "@/features/workspaces/context";
import { proFeaturesPlan } from "@/features/workspaces/types";

/**
 * The `/webhooks` page header: title, the plan-aware description and the
 * Create action (Render's create flow is a page, not a dialog, w1/m49/t003).
 *
 * Lives in its own pure presentation module so `route-skeletons.tsx` can
 * render the pending header without pulling `WebhooksPanel` and its GraphQL /
 * table / row dependency graph into the client entry chunk (w36/m1146 t003).
 */
export function WebhooksPageHeader({
  pending = false,
}: {
  /** In the route's pending frame: the same action, inert and linkless. */
  pending?: boolean;
}) {
  const { t } = useTranslations();
  const { canManage } = useCapabilities();
  const { currentWorkspace } = useWorkspace();
  const proPlan = proFeaturesPlan(currentWorkspace?.plan);
  return (
    <PageHeader
      title={t("webhooks.title")}
      description={proPlan ? t("webhooks.description") : t("webhooks.proOnly")}
      actions={
        canManage && proPlan ? <CreateWebhookButton pending={pending} /> : null
      }
    />
  );
}

/** In a pending frame the router's Link cannot render, so the button is inert. */
export function CreateWebhookButton({
  pending = false,
}: {
  pending?: boolean;
}) {
  const { t } = useTranslations();
  const label = (
    <>
      <Plus /> {t("webhooks.create")}
    </>
  );
  return pending ? (
    <Button size="sm" disabled>
      {label}
    </Button>
  ) : (
    <Button size="sm" asChild>
      <Link to="/webhooks/new">{label}</Link>
    </Button>
  );
}
