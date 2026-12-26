import { useEffect, useId, useRef, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { LabelError } from "@/common/components/label-error";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import { useCardRadioGroup } from "@/common/hooks/use-card-radio-group";
import { useIsHydrated } from "@/common/hooks/use-is-hydrated";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  MAX_LABEL_LENGTH,
  isInvalidLabel,
  isValidLabel,
} from "@/common/lib/utils/resource-label";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  DEFAULT_WORKSPACE_PRIVACY,
  WORKSPACE_PRIVACY_OPTIONS,
  workspacePlanNameKey,
  type WorkspacePrivacy,
} from "@/features/workspaces/types";
import { WorkspacePrivacyOption } from "@/features/workspaces/components/workspace-privacy-card-skeleton";
import { useOrganization } from "@/features/organizations/hooks/use-organization";
import { useOrganizationLoginCheck } from "@/features/organizations/hooks/use-organization-login-check";
import { useCreateOrganizationWorkspace } from "@/features/organizations/hooks/use-organization-workspace-actions";
import { LoginRefusalDialog } from "@/features/workspaces/components/login-refusal-dialog";
import {
  OrganizationCreateWorkspaceForbidden,
  OrganizationNewWorkspaceFormSkeleton,
} from "@/features/organizations/components/organization-route-skeletons";
import { OrganizationUnavailable } from "@/features/organizations/components/organization-unavailable";
import type { Organization } from "@/features/organizations/types";
import { failureTitle } from "@/common/lib/graphql-error";

/**
 * `/organization/$orgId/new/workspace` (w3/157): Render's New Workspace page
 * with the organization chosen. An Owner enters a name and chooses Invite-only
 * (default) or Public; the workspace takes the org's plan with no plan picker,
 * billing email, or payment step (ADR115 D2/D3).
 */
export function OrganizationNewWorkspacePage({
  organizationId,
}: {
  organizationId: string;
}) {
  const { t } = useTranslations();
  const { organization, role, loading, notFound } =
    useOrganization(organizationId);
  const block = useOrganizationLoginCheck(organizationId, organization);

  return (
    <DashboardLayout>
      <PageFrame
        header={
          <PageHeader
            title={t("workspaces.createTitle")}
            description={t("organizations.createDescription")}
          />
        }
      >
        {block ? (
          <LoginRefusalDialog block={block} owner={block.organization} />
        ) : loading ? (
          <OrganizationNewWorkspaceFormSkeleton
            organizationId={organizationId}
          />
        ) : !organization ? (
          <OrganizationUnavailable notFound={notFound} />
        ) : role !== "OWNER" ? (
          <OrganizationCreateWorkspaceForbidden
            organizationId={organizationId}
          />
        ) : (
          <OrganizationNewWorkspaceForm organization={organization} />
        )}
      </PageFrame>
    </DashboardLayout>
  );
}

function OrganizationNewWorkspaceForm({
  organization,
}: {
  organization: Organization;
}) {
  const { t } = useTranslations();
  const hydrated = useIsHydrated();
  const navigate = useNavigate();
  const { setCurrentWorkspaceId } = useWorkspace();
  const nameRef = useRef<HTMLInputElement>(null);
  const detailsHeadingId = useId();
  const nameId = useId();
  const orgId = useId();
  const privacyLabelId = useId();
  const messageId = useId();

  // The server HTML's native autofocus cannot land on the name while it is
  // disabled for hydration, so hand focus over once it enables — unless the
  // visitor has already focused something else.
  useEffect(() => {
    if (hydrated && document.activeElement === document.body) {
      nameRef.current?.focus({ preventScroll: true });
    }
  }, [hydrated]);

  const { create, busy, refusal, clearRefusal } =
    useCreateOrganizationWorkspace(organization.id);
  const [name, setName] = useState("");
  const [privacy, setPrivacy] = useState<WorkspacePrivacy>(
    DEFAULT_WORKSPACE_PRIVACY,
  );
  const choose = (option: WorkspacePrivacy) => {
    setPrivacy(option);
    clearRefusal();
  };
  const radio = useCardRadioGroup(WORKSPACE_PRIVACY_OPTIONS, privacy, choose);
  const nameInvalid = isInvalidLabel(name);
  const planKey = workspacePlanNameKey(organization.plan);
  const canSubmit = hydrated && isValidLabel(name) && !busy;

  async function submit() {
    if (!canSubmit) return;
    const createdId = await create(name.trim(), privacy);
    if (!createdId) return;
    setCurrentWorkspaceId(createdId);
    await navigate({ to: "/", replace: true });
  }

  return (
    <form
      className="space-y-8"
      onSubmit={(event) => {
        event.preventDefault();
        void submit();
      }}
    >
      <section className="space-y-4" aria-labelledby={detailsHeadingId}>
        <h2 id={detailsHeadingId} className="text-lg font-semibold">
          {t("workspaces.detailsTitle")}
        </h2>
        <div className="space-y-2">
          <Label htmlFor={nameId}>{t("organizations.fieldName")}</Label>
          <Input
            ref={nameRef}
            id={nameId}
            value={name}
            placeholder={t("workspaces.fieldDisplayNamePlaceholder")}
            maxLength={MAX_LABEL_LENGTH}
            autoComplete="off"
            autoFocus
            disabled={!hydrated || busy}
            aria-invalid={nameInvalid || undefined}
            aria-describedby={nameInvalid ? messageId : undefined}
            onChange={(event) => {
              setName(event.target.value);
              clearRefusal();
            }}
          />
          <LabelError id={messageId} value={name} />
        </div>

        <div className="space-y-2">
          <Label htmlFor={orgId}>{t("organizations.fieldOrganization")}</Label>
          <Input
            id={orgId}
            value={organization.name}
            readOnly
            aria-readonly="true"
          />
        </div>

        <div className="space-y-2">
          <p id={privacyLabelId} className="text-sm font-medium">
            {t("organizations.fieldPrivacy")}
          </p>
          <div
            role="radiogroup"
            aria-labelledby={privacyLabelId}
            className="grid grid-cols-1 gap-2"
          >
            {WORKSPACE_PRIVACY_OPTIONS.map((option) => {
              const { ref, ...keyboard } = radio(option);
              return (
                <WorkspacePrivacyOption
                  key={option}
                  {...keyboard}
                  buttonRef={ref}
                  privacy={option}
                  checked={option === privacy}
                  onClick={() => choose(option)}
                />
              );
            })}
          </div>
        </div>
      </section>

      <div
        className="rounded-md border bg-muted/40 p-3 text-sm"
        data-testid="organization-plan-included"
      >
        <p className="font-medium">{t("organizations.planIncluded")}</p>
        <p className="text-muted-foreground">
          {t("organizations.planIncludedDetail", {
            plan: planKey ? t(planKey) : organization.plan,
          })}
        </p>
      </div>

      {refusal ? (
        <Alert variant="destructive">
          <AlertTitle>
            {failureTitle(t("workspaces.createErrorTitle"), refusal)}
          </AlertTitle>
          <AlertDescription>{refusal}</AlertDescription>
        </Alert>
      ) : null}

      <div className="flex justify-end gap-2 border-t pt-4">
        <Button
          type="button"
          variant="outline"
          disabled={busy}
          onClick={() =>
            void navigate({
              to: "/org/$orgId/workspaces",
              params: { orgId: organization.id },
            })
          }
        >
          {t("organizations.cancel")}
        </Button>
        <Button type="submit" disabled={!canSubmit} loading={busy}>
          {t("organizations.createSubmit")}
        </Button>
      </div>
    </form>
  );
}
