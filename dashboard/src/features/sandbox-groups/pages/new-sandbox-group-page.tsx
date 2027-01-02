import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { useApolloClient } from "@apollo/client/react";
import { Link, useNavigate, useRouter } from "@tanstack/react-router";
import { ArrowUpRight, Loader2 } from "lucide-react";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { CREATE_INPUT_CLASS } from "@/common/components/create-form";
import { HydrationFieldset } from "@/common/components/hydration-fieldset";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/common/components/ui/table";
import { useCreatePress } from "@/common/hooks/use-create-press";
import { useTranslations } from "@/common/hooks/use-translations";
import { ProjectEnvironmentSelector } from "@/features/environments/components/project-environment-selector";
import {
  SANDBOX_GROUP_NAME_MAX,
  useCreateSandboxGroup,
} from "@/features/sandbox-groups/hooks/use-create-sandbox-group";
import {
  useSandboxGroups,
  type SandboxGroupItem,
} from "@/features/sandbox-groups/hooks/use-sandbox-groups";
import { warmSandboxGroupLanding } from "@/features/sandbox-groups/lib/warm-group-landing";
import { SandboxGroupsDocument } from "@/graphql/definitions";

export interface NewSandboxGroupPageProps {
  /** Preselected project from `/project/<id>/sandbox-group/new` or an
   *  environment's create URL (w3/148, w1/m684, w3/156). */
  initialProjectId?: string | null;
  /** Preselected environment from `/project/<id>/environment/<envId>/sandbox-group/new`. */
  initialEnvironmentId?: string | null;
}

const DEFAULT_NAME = "My Sandboxes";

/**
 * The name Render's form opens with, in English in every language: "My
 * Sandboxes", or the first of "My Sandboxes 2", "My Sandboxes 3" and so on that
 * no group of the workspace has. Whole names count, in their case, here and in
 * the mark on a typed one: bex-api tells two names apart the same way.
 */
function firstFreeName(groups: readonly SandboxGroupItem[]): string {
  const taken = new Set(groups.map((group) => group.name));
  let name = DEFAULT_NAME;
  for (let n = 2; taken.has(name); n += 1) name = `${DEFAULT_NAME} ${n}`;
  return name;
}

const PREVIEW_ROWS = [
  {
    name: "sbx-agent-01",
    statusKey: "sandboxGroupPages.statusRunning" as const,
    variant: "default" as const,
    duration: "2m 14s",
    plan: "standard",
  },
  {
    name: "sbx-build-04",
    statusKey: "sandboxGroupPages.statusSuspended" as const,
    variant: "secondary" as const,
    duration: "5m 40s",
    plan: "standard",
  },
  {
    name: "sbx-test-09",
    statusKey: "sandboxGroupPages.statusTerminated" as const,
    variant: "outline" as const,
    duration: "1m 08s",
    plan: "starter",
  },
];

/**
 * Render's "New Sandbox Group" create page (`/sandbox-group/new`,
 * `/project/<id>/sandbox-group/new`, and
 * `/project/<id>/environment/<envId>/sandbox-group/new`, w3/156): a Name
 * field (autofocused, filled in with a free name, w3-routine/387, and marked
 * while it holds a taken one, w3-routine/388), the shared Project/Environment
 * pickers, Create Sandbox Group and Cancel actions, inline error states, and
 * from `lg` up a preview of the group's Sandboxes view beside the form. Creating
 * a group toasts "Sandbox Group Created" and lands on its Sandboxes page, as
 * Render's does (w1/170); a refused create stays here with its error inline.
 */
export function NewSandboxGroupPage({
  initialProjectId = null,
  initialEnvironmentId = null,
}: NewSandboxGroupPageProps = {}) {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const router = useRouter();
  const client = useApolloClient();
  // The landing paints the group's skeleton at once instead of a spinner.
  useEffect(() => {
    void warmSandboxGroupLanding(router);
  }, [router]);
  const { create, busy, refusal, clearRefusal } = useCreateSandboxGroup();
  // From a group's creation until the page leaves: the form stays busy, so
  // the group is not created twice while the landing gets under way.
  const [landing, setLanding] = useState(false);
  // The routes' loaders read the groups, so the page opens with the name. It
  // opens before them where that read was slow or failed, or the server did not
  // know the workspace yet: the field is then empty until they arrive. Groups
  // that cannot be read leave the first name, which bex-api refuses if taken.
  const { groups, loading: groupsLoading } = useSandboxGroups({ primed: true });
  // What the customer typed or pressed with; until then the field offers a name.
  const [ownName, setOwnName] = useState<string | null>(null);
  const name = ownName ?? (groupsLoading ? "" : firstFreeName(groups));
  // The server's HTML has the field before React does. A name typed there would
  // be replaced by the offered one at the next render, and the browser's focus
  // there puts the caret before the offered name instead of after it.
  const nameField = useRef<HTMLInputElement>(null);
  useLayoutEffect(() => {
    const field = nameField.current;
    if (!field) return;
    const { value } = field;
    if (value && value !== name) setOwnName(value);
    else if (document.activeElement === field && field.selectionEnd === 0) {
      field.setSelectionRange(value.length, value.length);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps -- as it mounts only
  }, []);
  const [projectId, setProjectId] = useState<string | null>(initialProjectId);
  const [environmentId, setEnvironmentId] = useState<string | null>(
    initialEnvironmentId,
  );

  const trimmed = name.trim();
  const working = busy || landing;
  // Not from the press until the page leaves: the new group is then among them.
  const nameTaken = !working && groups.some((group) => group.name === trimmed);
  const press = useCreatePress(trimmed !== "" && !nameTaken);
  // Render's form marks both as they are typed, with its line under the
  // buttons. A refusal is bex-api's, for a group made elsewhere meanwhile.
  const nameMissing = trimmed === "" && (ownName !== null || press.pressed);
  const nameToFix = nameMissing
    ? t("common.createRequired")
    : nameTaken
      ? t("sandboxGroups.errorNameTaken")
      : null;
  const nameError =
    nameToFix ?? (refusal?.kind === "name" ? refusal.message : null);
  const environmentRefusal =
    refusal?.kind === "environment" ? refusal.message : null;
  const limitRefusal = refusal?.kind === "limit" ? refusal.message : null;
  const paymentRefusal = refusal?.kind === "payment" ? refusal.message : null;
  const genericRefusal = refusal?.kind === "generic" ? refusal.message : null;

  async function handleSubmit() {
    if (working) return;
    // The new group takes the offered name: kept, or the field would offer the
    // next one while the page leaves.
    setOwnName(name);
    const group = await create(trimmed, environmentId);
    if (!group) return;
    setLanding(true);
    void client.refetchQueries({ include: [SandboxGroupsDocument] });
    // Submitted before the mount's warm-up finished (a deploy's first
    // visitors fetch the chunks from the origin), the landing would show
    // RoutePending's spinner until the layout's chunk, which carries its
    // skeleton, arrives (w1/170). This waits only for what is still loading.
    await warmSandboxGroupLanding(router);
    void navigate({
      to: "/sandbox-groups/$sandboxGroupId",
      params: { sandboxGroupId: group.id },
    });
  }

  function handleCancel() {
    if (initialProjectId && initialEnvironmentId) {
      void navigate({
        to: "/project/$projectId/environment/$environmentId",
        params: {
          projectId: initialProjectId,
          environmentId: initialEnvironmentId,
        },
      });
      return;
    }
    if (initialProjectId) {
      void navigate({
        to: "/project/$projectId",
        params: { projectId: initialProjectId },
      });
      return;
    }
    void navigate({ to: "/sandbox-groups" });
  }

  return (
    <DashboardLayout>
      <PageFrame
        width="wide"
        header={
          <PageHeader
            title={t("sandboxGroups.createTitle")}
            titleAddon={
              <Badge variant="secondary">{t("common.betaBadge")}</Badge>
            }
            description={t("sandboxGroups.createDescription")}
          />
        }
      >
        <div className="grid grid-cols-1 items-start gap-8 lg:grid-cols-[minmax(0,26rem)_minmax(0,1fr)]">
          <form
            noValidate
            className="@container space-y-6"
            onSubmit={(event) => {
              event.preventDefault();
              if (press.admits(event.currentTarget)) void handleSubmit();
            }}
          >
            <div className="space-y-2">
              <Label htmlFor="sandbox-group-name">
                {t("sandboxGroups.fieldName")}
              </Label>
              <Input
                ref={nameField}
                id="sandbox-group-name"
                value={name}
                maxLength={SANDBOX_GROUP_NAME_MAX}
                onChange={(e) => {
                  setOwnName(e.target.value);
                  clearRefusal();
                }}
                placeholder={t("sandboxGroups.fieldNamePlaceholder")}
                autoComplete="off"
                autoFocus
                className={CREATE_INPUT_CLASS}
                aria-invalid={nameError != null}
                aria-describedby={
                  nameError ? "sandbox-group-name-error" : undefined
                }
              />
              {nameError ? (
                <p
                  id="sandbox-group-name-error"
                  role="alert"
                  className="text-destructive text-sm"
                >
                  {nameError}
                </p>
              ) : null}
            </div>

            <ProjectEnvironmentSelector
              projectId={projectId}
              environmentId={environmentId}
              onProjectChange={(next) => {
                setProjectId(next);
                clearRefusal();
              }}
              onEnvironmentChange={(next) => {
                setEnvironmentId(next);
                clearRefusal();
              }}
              description={t("sandboxGroups.projectAssignmentDescription")}
              error={environmentRefusal}
            />

            {limitRefusal ? (
              <Alert variant="destructive">
                <AlertTitle>{t("sandboxGroups.errorLimitTitle")}</AlertTitle>
                <AlertDescription>{limitRefusal}</AlertDescription>
              </Alert>
            ) : null}

            {paymentRefusal ? (
              <Alert variant="destructive">
                <AlertTitle>{t("sandboxGroups.errorPaymentTitle")}</AlertTitle>
                <AlertDescription className="flex flex-col gap-2">
                  <span>{paymentRefusal}</span>
                  <Button
                    asChild
                    variant="outline"
                    size="sm"
                    className="self-start"
                  >
                    <Link to="/billing">
                      <ArrowUpRight className="size-3.5" aria-hidden="true" />
                      {t("sandboxGroups.addPaymentMethodAction")}
                    </Link>
                  </Button>
                </AlertDescription>
              </Alert>
            ) : null}

            {genericRefusal ? (
              <Alert variant="destructive">
                <AlertDescription>{genericRefusal}</AlertDescription>
              </Alert>
            ) : null}

            <div className="flex flex-wrap items-center gap-3 pt-2">
              <HydrationFieldset>
                <Button type="submit" disabled={working}>
                  {working ? <Loader2 className="animate-spin" /> : null}
                  {t("sandboxGroups.createSubmit")}
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  onClick={handleCancel}
                  disabled={working}
                >
                  {t("sandboxGroups.createCancel")}
                </Button>
              </HydrationFieldset>
            </div>
            {nameToFix ? (
              <p role="alert" className="text-destructive text-sm">
                {t("sandboxGroups.createFieldError")}
              </p>
            ) : null}
          </form>

          <SandboxGroupPreview name={trimmed} />
        </div>
      </PageFrame>
    </DashboardLayout>
  );
}

/**
 * Decorative preview of the group's Sandboxes view, shown beside the form from
 * `lg` up as on Render's New Sandbox Group page (w3/156). Mirrors the live
 * group name as the user types.
 */
function SandboxGroupPreview({ name }: { name: string }) {
  const { t } = useTranslations();
  return (
    <div
      data-testid="sandbox-group-preview"
      aria-hidden="true"
      className="pointer-events-none hidden select-none lg:block"
    >
      <Card className="gap-0 overflow-hidden py-0">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b px-5 py-4">
          <div className="flex min-w-0 items-center gap-2">
            <span className="truncate text-base font-semibold">
              {name || "my-sandbox-group"}
            </span>
            <Badge variant="secondary">{t("sandboxGroups.previewBadge")}</Badge>
          </div>
          <span className="text-muted-foreground font-mono text-xs">
            sbg-••••••••••••
          </span>
        </div>

        <CardContent className="space-y-4 p-5">
          <div className="text-sm font-semibold">
            {t("sandboxGroupPages.navSandboxes")}
          </div>

          <div className="grid grid-cols-3 gap-3">
            <Card className="gap-1 py-3">
              <CardHeader className="px-3.5 py-0">
                <CardDescription className="text-xs">
                  {t("sandboxGroupPages.summaryTotal")}
                </CardDescription>
                <CardTitle
                  as="div"
                  className="text-base font-semibold tabular-nums"
                >
                  12
                </CardTitle>
              </CardHeader>
            </Card>
            <Card className="gap-1 py-3">
              <CardHeader className="px-3.5 py-0">
                <CardDescription className="text-xs">
                  {t("sandboxGroupPages.summaryErrored")}
                </CardDescription>
                <CardTitle
                  as="div"
                  className="text-base font-semibold tabular-nums"
                >
                  0%
                </CardTitle>
              </CardHeader>
            </Card>
            <Card className="gap-1 py-3">
              <CardHeader className="px-3.5 py-0">
                <CardDescription className="text-xs">
                  {t("sandboxGroupPages.summaryRunning")}
                </CardDescription>
                <CardTitle
                  as="div"
                  className="text-base font-semibold tabular-nums"
                >
                  2
                </CardTitle>
              </CardHeader>
            </Card>
          </div>

          <div className="overflow-hidden rounded-lg border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t("sandboxGroupPages.colSandbox")}</TableHead>
                  <TableHead>{t("sandboxGroupPages.colStatus")}</TableHead>
                  <TableHead>{t("sandboxGroupPages.colDuration")}</TableHead>
                  <TableHead>{t("sandboxGroupPages.colPlan")}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {PREVIEW_ROWS.map((row) => (
                  <TableRow key={row.name}>
                    <TableCell className="py-2.5 font-mono text-xs">
                      {row.name}
                    </TableCell>
                    <TableCell className="py-2.5">
                      <Badge variant={row.variant}>{t(row.statusKey)}</Badge>
                    </TableCell>
                    <TableCell className="text-muted-foreground py-2.5 text-xs tabular-nums">
                      {row.duration}
                    </TableCell>
                    <TableCell className="text-muted-foreground py-2.5 text-xs">
                      {row.plan}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        </CardContent>
      </Card>
    </div>
  );
}
