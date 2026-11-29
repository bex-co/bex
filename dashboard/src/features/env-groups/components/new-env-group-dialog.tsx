import { useState } from "react";
import { Loader2, Plus } from "lucide-react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/common/components/ui/dialog";
import { Button } from "@/common/components/ui/button";
import { Checkbox } from "@/common/components/ui/checkbox";
import { Label } from "@/common/components/ui/label";
import { useTranslations } from "@/common/hooks/use-translations";
import { useEnvGroupMutations } from "@/features/env-groups/hooks/use-env-groups";
import type { ServiceView } from "@/features/services/types";
import type { ProjectView } from "@/features/projects/hooks/use-projects";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import { ScopeSelect } from "@/features/env-groups/components/scope-select";
import { useProtectedPlacement } from "@/features/environments/hooks/use-protected-placement";
import {
  scopeEnvironmentId,
  scopeValue,
  serviceMatchesScope,
} from "@/features/env-groups/lib/scope";
import {
  EnvGroupContentsFields,
  EnvGroupContentsInvalid,
} from "@/features/env-groups/components/env-group-contents-fields";
import { useEnvGroupContentsDraft } from "@/features/env-groups/hooks/use-env-group-contents-draft";

const EMPTY_SERVICE_ENVIRONMENTS: ReadonlyMap<string, string> = new Map();

export interface NewEnvGroupDialogProps {
  onCreated: (id: string) => void;
  refetch?: () => Promise<unknown>;
  services?: ServiceView[];
  servicesLoading?: boolean;
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  /** Service ids checked each time the dialog opens (service-page create path). */
  initialServiceIds?: string[];
  /**
   * Environment scope options and each service's environment — the same index
   * the detail page's link picker filters on. Callers with an unresolved index
   * must pass scopeReady=false; an empty resolved index means Workspace.
   */
  environments?: EnvironmentView[];
  /** The index's projects, naming each scope option's project (w4/215). */
  projects?: ProjectView[];
  serviceEnvironmentById?: ReadonlyMap<string, string>;
  /**
   * The scope the picker opens on: `null` is Workspace. The service-page path
   * passes the current service's environment so its pre-checked link is
   * compatible by construction (w4/m111 t002).
   */
  initialEnvironmentId?: string | null;
  /** The scope index is still loading — the picker waits rather than lying. */
  scopeLoading?: boolean;
  /** A complete index has resolved for the current workspace. */
  scopeReady?: boolean;
  scopeError?: Error;
  servicesError?: Error;
  onRetry?: () => void;
}

/** Each opening owns one draft, initialized only after its scope is known. */
export function NewEnvGroupDialog(props: NewEnvGroupDialogProps) {
  const { t } = useTranslations();
  const [openState, setOpenState] = useState(false);
  const controlled = props.open !== undefined;
  const open = props.open ?? openState;
  const onOpenChange = controlled ? props.onOpenChange : setOpenState;

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      {controlled ? null : (
        <DialogTrigger asChild>
          <Button size="sm">
            <Plus />
            {t("envGroups.newButton")}
          </Button>
        </DialogTrigger>
      )}
      <DialogContent className="max-h-[90vh] grid-cols-[minmax(0,1fr)] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{t("envGroups.createTitle")}</DialogTitle>
          <DialogDescription>
            {t("envGroups.createDescription")}
          </DialogDescription>
        </DialogHeader>
        {open ? (
          <NewEnvGroupOpening
            {...props}
            onClose={() => onOpenChange?.(false)}
          />
        ) : null}
      </DialogContent>
    </Dialog>
  );
}

function NewEnvGroupOpening(
  props: NewEnvGroupDialogProps & { onClose: () => void },
) {
  const { t } = useTranslations();
  const {
    scopeLoading = false,
    scopeReady = !scopeLoading && !props.scopeError,
    servicesLoading = false,
    services = [],
    initialServiceIds = [],
  } = props;
  const missingService =
    !servicesLoading &&
    initialServiceIds.some(
      (id) => !services.some((service) => service.id === id),
    );
  const error = Boolean(
    props.scopeError || props.servicesError || missingService,
  );
  const waiting = !scopeReady || scopeLoading || servicesLoading;
  const canInitialize = !waiting && !error;
  const [initialized, setInitialized] = useState(canInitialize);
  // Latch readiness for this opening. A later poll or retry must keep the
  // mounted form (and the user's edits); closing unmounts the whole opening.
  if (!initialized && canInitialize) setInitialized(true);

  if (!initialized) {
    return (
      <>
        <CreateScopeStatus error={error} onRetry={props.onRetry} />
        <DialogFooter>
          <Button variant="outline" onClick={props.onClose}>
            {t("envGroups.cancel")}
          </Button>
          <Button disabled>{t("envGroups.createSubmit")}</Button>
        </DialogFooter>
      </>
    );
  }
  return (
    <NewEnvGroupForm
      {...props}
      unavailable={waiting || error}
      loadError={error}
    />
  );
}

function CreateScopeStatus({
  error,
  onRetry,
}: {
  error: boolean;
  onRetry?: () => void;
}) {
  const { t } = useTranslations();
  return (
    <div className="space-y-2 text-sm" role={error ? "alert" : "status"}>
      <p className={error ? "text-destructive" : "text-muted-foreground"}>
        {t(
          error ? "envGroups.createScopeError" : "envGroups.createScopeLoading",
        )}
      </p>
      {error && onRetry ? (
        <Button variant="outline" size="sm" onClick={onRetry}>
          {t("common.tryAgain")}
        </Button>
      ) : null}
    </div>
  );
}

/** One-step workspace create: name, initial contents, and links share one mutation. */
function NewEnvGroupForm({
  onCreated,
  onClose,
  refetch,
  services = [],
  initialServiceIds = [],
  environments = [],
  projects = [],
  serviceEnvironmentById = EMPTY_SERVICE_ENVIRONMENTS,
  initialEnvironmentId = null,
  unavailable,
  loadError,
  onRetry,
}: NewEnvGroupDialogProps & {
  onClose: () => void;
  unavailable: boolean;
  loadError: boolean;
}) {
  const { t } = useTranslations();
  const { createGroup, busy } = useEnvGroupMutations(refetch);
  const placement = useProtectedPlacement();
  const draft = useEnvGroupContentsDraft();
  const { nameValid, contentsDistinct, contentsValid, setInvalid } = draft;
  const [serviceIds, setServiceIds] = useState<string[]>(initialServiceIds);
  const [scope, setScope] = useState(scopeValue(initialEnvironmentId));

  const environmentId = scopeEnvironmentId(scope);
  // bex-api refuses a link whose service lives in a different Environment than
  // the group (ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH). Offer only the links it
  // will accept rather than letting the user construct a create that cannot
  // succeed — which is what this dialog did for every in-Environment service
  // before w4/m111.
  const linkable = services.filter((service) =>
    serviceMatchesScope(serviceEnvironmentById, service.id, environmentId),
  );

  const linkableIds = new Set(linkable.map((service) => service.id));
  const selectedServiceIds = new Set(
    serviceIds.filter((id) => linkableIds.has(id)),
  );
  const scopeExists =
    environmentId === null ||
    environments.some((environment) => environment.id === environmentId);
  const canSubmit =
    nameValid && contentsDistinct && !busy && !unavailable && scopeExists;

  function changeScope(next: string) {
    setScope(next);
    // Never submit a selection the new scope has made incompatible.
    const nextEnvironmentId = scopeEnvironmentId(next);
    setServiceIds((current) =>
      current.filter((id) =>
        serviceMatchesScope(serviceEnvironmentById, id, nextEnvironmentId),
      ),
    );
  }

  function toggleService(serviceId: string, checked: boolean) {
    setServiceIds((current) =>
      checked
        ? current.includes(serviceId)
          ? current
          : [...current, serviceId]
        : current.filter((id) => id !== serviceId),
    );
  }

  async function handleSubmit() {
    if (!canSubmit) return;
    if (!contentsValid) {
      setInvalid(true);
      return;
    }
    const id = await createGroup({
      ...draft.contents(),
      serviceIds: [...selectedServiceIds],
      environmentId,
    });
    if (!id) return;
    onClose();
    onCreated(id);
  }

  return (
    <>
      <EnvGroupContentsFields draft={draft} />

      <section className="space-y-3 rounded-md border p-4">
        <div>
          <h3 className="font-medium">{t("envGroups.createServicesTitle")}</h3>
          <p className="text-sm text-muted-foreground">
            {t("envGroups.createServicesDescription")}
          </p>
        </div>
        {unavailable || !scopeExists ? (
          <CreateScopeStatus
            error={loadError || !scopeExists}
            onRetry={onRetry}
          />
        ) : null}
        <ScopeSelect
          id="env-group-create-scope"
          value={scope}
          environments={environments}
          projects={projects}
          loading={busy || unavailable}
          restricts={placement.restricts}
          restrictedReason={placement.reason}
          onValueChange={changeScope}
        />
        {linkable.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            {services.length === 0
              ? t("envGroups.noServicesToLink")
              : t("envGroups.noServicesInScope")}
          </p>
        ) : (
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
            {linkable.map((service) => {
              const checkboxId = `env-group-service-${service.id}`;
              return (
                <div
                  key={service.id}
                  className="flex items-center gap-2 rounded-md border p-3"
                >
                  <Checkbox
                    id={checkboxId}
                    checked={selectedServiceIds.has(service.id)}
                    disabled={busy || unavailable}
                    onCheckedChange={(checked) =>
                      toggleService(service.id, checked === true)
                    }
                  />
                  <Label
                    htmlFor={checkboxId}
                    className="min-w-0 flex-1 cursor-pointer flex-col items-stretch gap-1"
                  >
                    <span className="block truncate">{service.name}</span>
                    {service.name !== service.id ? (
                      <span className="block truncate font-mono text-xs text-muted-foreground">
                        {service.id}
                      </span>
                    ) : null}
                  </Label>
                </div>
              );
            })}
          </div>
        )}
      </section>

      <EnvGroupContentsInvalid draft={draft} />

      <DialogFooter>
        <Button variant="outline" onClick={onClose} disabled={busy}>
          {t("envGroups.cancel")}
        </Button>
        <Button onClick={() => void handleSubmit()} disabled={!canSubmit}>
          {busy ? <Loader2 className="animate-spin" /> : null}
          {t("envGroups.createSubmit")}
        </Button>
      </DialogFooter>
    </>
  );
}
