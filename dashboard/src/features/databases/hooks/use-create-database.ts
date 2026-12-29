import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import { CreateDatabaseDocument } from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  freeInstanceMessage,
  graphQLErrorExtensions,
  workspaceCapMessage,
} from "@/common/lib/graphql-error";
import { usePaymentRequiredGate } from "@/features/usage/context/payment-required-context";
import { isPaymentOnboardingCancelled } from "@/features/usage/context/payment-required-error";
import { placementErrorMessage } from "@/features/environments/lib/placement";
import {
  reservedRoleMessageKey,
  reservedRoleOwner,
} from "@/features/databases/lib/identifiers";

/** The create form's collected values (Render's create-form subset bex serves). */
export interface CreateDatabaseInput {
  name: string;
  /** Optional create-time physical PostgreSQL database. */
  databaseName: string;
  /** Optional create-time physical PostgreSQL owner role. */
  databaseUser: string;
  plan: string;
  /** PostgreSQL major version, or "" to let the operator pick its default. */
  version: string;
  diskSizeGB: number;
  /** Render's enableDiskAutoscaling, on the plans that support it. */
  diskAutoscaling?: boolean;
  public: boolean;
  /**
   * Render's enableHighAvailability: a standby on another node. Only a plan
   * with at least 1 CPU offers it (w2/m171); the form never sends it otherwise.
   */
  highAvailability?: boolean;
  /** Optional Environment; the server also joins its parent Project. */
  environmentId?: string;
  /**
   * Render's datadogAPIKey and datadogSite (w2/130): a key sends the new
   * database's metrics to that Datadog account. Empty or absent sends neither.
   */
  datadogApiKey?: string;
  datadogSite?: string;
}

export interface UseCreateDatabaseResult {
  /** Fires createDatabase; resolves the new id on success, null on failure. */
  create: (input: CreateDatabaseInput) => Promise<string | null>;
  /**
   * The same create as a dry run: bex-api runs its checks, payment included,
   * and writes nothing. Rejects with its refusal, which nothing shows; a
   * workspace's first create asks it before making its project (w1/192).
   */
  dryRun: (input: CreateDatabaseInput) => Promise<unknown>;
  busy: boolean;
  /** Workspace Postgres cap hit — show inline with upgrade CTA (w7/m9). */
  capLimit: string | null;
  /** False for the one-free-instance limit, which no upgrade lifts (w4/m241). */
  capLimitUpgrade: boolean;
}

function wireVariables(input: CreateDatabaseInput, ownerId: string) {
  return {
    name: input.name,
    databaseName: input.databaseName || undefined,
    databaseUser: input.databaseUser || undefined,
    ownerId,
    environmentId: input.environmentId,
    plan: input.plan || undefined,
    version: input.version || undefined,
    diskSizeGB: input.diskSizeGB > 0 ? input.diskSizeGB : undefined,
    public: input.public,
    // Omitted unless asked for, like Render's create body.
    enableDiskAutoscaling: input.diskAutoscaling || undefined,
    enableHighAvailability: input.highAvailability || undefined,
    // The site means nothing without a key, so neither is sent without one.
    datadogAPIKey: input.datadogApiKey || undefined,
    datadogSite: input.datadogApiKey ? input.datadogSite : undefined,
  };
}

/**
 * Wires the create dialog to bex-api's `createDatabase`. The mutation returns as
 * soon as the Database CR is written (status "creating"); the operator then
 * provisions the CNPG cluster, so the toast says the DB is being created rather
 * than implying it's instantly ready — the list/detail poll it to Available.
 * Empty optional fields are omitted so the operator applies its own defaults.
 *
 * Scoped to the switcher's selected workspace (w6/m14): `ownerId` names the
 * workspace the database is created in, mirroring `useDatabases`'s list read.
 * A create is refused (never sent with a null ownerId, which the backend would
 * silently route to the caller's default workspace) until the workspace list
 * resolves — the list hooks' `skip` in mutation form.
 */
export function useCreateDatabase(): UseCreateDatabaseResult {
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const [mutate] = useMutation(CreateDatabaseDocument);
  const [busy, setBusy] = useState(false);
  const [capLimit, setCapLimit] = useState<string | null>(null);
  const [capLimitUpgrade, setCapLimitUpgrade] = useState(true);
  const paymentGate = usePaymentRequiredGate();

  const create = useCallback(
    async (input: CreateDatabaseInput) => {
      if (currentWorkspaceId == null) {
        toast.error(t("databases.createError", { name: input.name }));
        return null;
      }
      setBusy(true);
      setCapLimit(null);
      try {
        const res = await paymentGate.run(() =>
          mutate({ variables: wireVariables(input, currentWorkspaceId) }),
        );
        const id = res.data?.createDatabase?.id;
        if (!id) throw new Error("createDatabase returned no id");
        toast.success(t("databases.createSuccess", { name: input.name }));
        return id;
      } catch (err) {
        if (isPaymentOnboardingCancelled(err)) return null;
        // A reserved name is refused by code, whichever field held it
        // (w5/m118), and worded in the user's language for whoever reserves
        // it: PostgreSQL, or Datadog monitoring for datadog (w6/290).
        const reserved = graphQLErrorExtensions(
          err,
          "POSTGRES_IDENTIFIER_RESERVED",
        );
        const freeMessage = freeInstanceMessage(err);
        const capMessage = freeMessage ?? workspaceCapMessage(err);
        if (capMessage !== null) {
          setCapLimitUpgrade(freeMessage === null);
          setCapLimit(capMessage);
        } else if (reserved) {
          const user = reserved["field"] !== "databaseName";
          const name = user ? input.databaseUser : input.databaseName;
          const by = (user && reservedRoleOwner(name, "owner")) || "postgres";
          toast.error(t(reservedRoleMessageKey[by], { name }));
        } else {
          toast.error(
            placementErrorMessage(
              err,
              t("databases.createError", { name: input.name }),
              t,
            ),
          );
        }
        return null;
      } finally {
        setBusy(false);
      }
    },
    [mutate, paymentGate, t, currentWorkspaceId],
  );

  const dryRun = useCallback(
    async (input: CreateDatabaseInput) => {
      if (currentWorkspaceId == null) return;
      await mutate({
        variables: {
          ...wireVariables(input, currentWorkspaceId),
          dryRun: true,
        },
        fetchPolicy: "no-cache",
      });
    },
    [mutate, currentWorkspaceId],
  );

  return { create, dryRun, busy, capLimit, capLimitUpgrade };
}
