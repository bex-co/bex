import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import { CreateServiceDocument } from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  isFreeInstanceHoursExhausted,
  isNameConflictError,
  mutationErrorMessage,
  workspaceCapMessage,
} from "@/common/lib/graphql-error";
import { usePaymentRequiredGate } from "@/features/usage/context/payment-required-context";
import { isPaymentOnboardingCancelled } from "@/features/usage/context/payment-required-error";
import { placementErrorMessage } from "@/features/environments/lib/placement";
import {
  isRepoRefusal,
  type RefusedRepo,
} from "@/features/services/hooks/use-repo-refusal";

export interface EnvVarEntry {
  key: string;
  value: string;
}

export interface SecretFileEntry {
  name: string;
  content: string;
}

export interface CreateServiceInput {
  name: string;
  type?: string;
  environmentId?: string;
  repo?: string;
  image?: string;
  buildSourceId?: string;
  registryCredentialId?: string;
  branch?: string;
  rootDir?: string;
  runtime?:
    "docker" | "elixir" | "go" | "image" | "node" | "python" | "ruby" | "rust";
  buildCommand?: string;
  startCommand?: string;
  dockerCommand?: string;
  dockerfilePath?: string;
  /** Render's Docker Build Context Directory, relative to the Root Directory (w8/m128). */
  dockerContext?: string;
  /** Render's Build Filters (glob paths/ignoredPaths) gating git-push auto-deploys. */
  buildFilter?: { paths: string[]; ignoredPaths: string[] };
  plan?: string;
  autoDeploy?: boolean;
  schedule?: string;
  command?: string;
  publishPath?: string;
  /** Render's Health Check Path (spec.healthCheckPath): web services only. */
  healthCheckPath?: string;
  /**
   * Render's Pre-Deploy Command (spec.preDeployCommand, w1/m33): paid web
   * services, private services and background workers only.
   */
  preDeployCommand?: string;
  /**
   * Render's create-time persistent disk (serviceDetails.disk, w4/m652): paid
   * web services, private services and background workers only.
   */
  disk?: { name: string; mountPath: string; sizeGB: number };
  /**
   * Render's Linked Environment Groups at create (w4/731): the groups' `evg-`
   * ids, linked before the first deploy. GraphQL only, as on Render.
   */
  envGroups?: string[];
  envVars?: EnvVarEntry[];
  secretFiles?: SecretFileEntry[];
}

export interface CreateServiceResult {
  id: string;
  /** First deploy id — only present for git-sourced services (w3/m14). */
  deployId?: string;
}

export interface UseCreateServiceResult {
  create: (input: CreateServiceInput) => Promise<CreateServiceResult | null>;
  /**
   * The same create as a dry run: bex-api runs its checks, payment included,
   * and writes nothing. Rejects with its refusal, which nothing shows; a
   * workspace's first create asks it before making its project (w1/192).
   */
  dryRun: (input: CreateServiceInput) => Promise<unknown>;
  busy: boolean;
  /**
   * The workspace's service cap was hit. Carries the backend's exact message
   * so the create form can show it inline with an upgrade CTA (w7/m9). Null
   * when the last attempt failed for another reason (toasted) or hasn't failed.
   */
  capLimit: string | null;
  /**
   * The workspace's Free instance hours for the month are spent, so a Free
   * web service cannot be created (w4/m725). The create form shows Render's
   * form-level sentence for it rather than a toast. False when the last
   * attempt failed for another reason or hasn't failed.
   */
  freeHoursExhausted: boolean;
  /**
   * The name was already in use in the target workspace (w4/m19) — the race
   * window between the debounced availability check and submit (someone else
   * claimed it in between, or the check hadn't settled yet). Shown inline,
   * same shape as the live check, rather than a generic toast. Null when the
   * last attempt failed for another reason (toasted) or hasn't failed.
   */
  nameConflict: boolean;
  /** Clears nameConflict — call when the user edits the name away from it. */
  clearNameConflict: () => void;
  /**
   * The server's refusal of the submitted image, in its own words, so the
   * create form can show it under the Image URL field (w4/406). Null when
   * the last attempt did not fail over the image.
   */
  imageRefusal: string | null;
  /** Clears imageRefusal — call when the user edits the image. */
  clearImageRefusal: () => void;
  /**
   * The repository bex-api refused on the last attempt, for the form to say so
   * at its own (`useRepoRefusal`). Null when it failed for another reason or
   * hasn't failed.
   */
  refusedRepo: RefusedRepo | null;
}

function wireVariables(input: CreateServiceInput, ownerId: string) {
  return {
    ...input,
    ownerId,
    // An empty list is "no rows staged", not "clear them" — the create
    // editors' blank placeholder row must not reach the wire.
    envVars: input.envVars?.length ? input.envVars : undefined,
    secretFiles: input.secretFiles?.length ? input.secretFiles : undefined,
  };
}

/**
 * Wires the create wizard to bex-api's `createService`, scoped to the switcher's
 * selected workspace (w6/m14): `ownerId` names the workspace the service is
 * created in, mirroring `useServices`'s list read. As there the selection is the
 * gate — a create is refused (never sent with a null ownerId, which the backend
 * would silently route to the caller's default workspace) until the workspace
 * list resolves; that's the list hooks' `skip` in mutation form.
 */
export function useCreateService(): UseCreateServiceResult {
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const [mutate, { loading: busy }] = useMutation(CreateServiceDocument);
  const [capLimit, setCapLimit] = useState<string | null>(null);
  const [freeHoursExhausted, setFreeHoursExhausted] = useState(false);
  const [nameConflict, setNameConflict] = useState(false);
  const [imageRefusal, setImageRefusal] = useState<string | null>(null);
  const [refusedRepo, setRefusedRepo] = useState<RefusedRepo | null>(null);
  const paymentGate = usePaymentRequiredGate();

  const create = useCallback(
    async (input: CreateServiceInput) => {
      if (currentWorkspaceId == null) {
        toast.error(t("services.createError", { name: input.name }));
        return null;
      }
      setCapLimit(null);
      setFreeHoursExhausted(false);
      setNameConflict(false);
      setImageRefusal(null);
      setRefusedRepo(null);
      try {
        const res = await paymentGate.run(() =>
          mutate({ variables: wireVariables(input, currentWorkspaceId) }),
        );
        const svc = res.data?.createService;
        const id = svc?.id;
        if (!id) throw new Error("createService returned no id");
        const deployId = svc?.latestDeployId ?? undefined;
        toast.success(t("services.createSuccess", { name: input.name }));
        return { id, deployId };
      } catch (err) {
        if (isPaymentOnboardingCancelled(err)) return null;
        // "workspace is limited to N services" — surface inline with upgrade CTA
        // rather than a toast that leaves the user with nowhere to go (w7/m9).
        // A name conflict (w4/m19; w6/m49 moved the detection off message
        // text) — a raced duplicate the debounced check missed; same inline
        // treatment, not a toast. Any other refusal is toasted in the server's
        // own words, since only it says what to fix (w1/m145).
        // Spent Free instance hours are Render's form-level error: "select
        // a paid compute plan to continue" (w4/m725).
        const capMessage = workspaceCapMessage(err);
        if (capMessage !== null) {
          setCapLimit(capMessage);
        } else if (isFreeInstanceHoursExhausted(err)) {
          setFreeHoursExhausted(true);
        } else if (isNameConflictError(err)) {
          setNameConflict(true);
        } else if (input.repo && isRepoRefusal(err)) {
          setRefusedRepo({ repo: input.repo });
        } else if (
          input.image &&
          /image/i.test(err instanceof Error ? err.message : "")
        ) {
          // An image refusal is shown under the field it names, with the
          // server's own wording (w4/406); the toast would leave the user
          // hunting for the field to fix.
          setImageRefusal(
            mutationErrorMessage(
              err,
              t("services.createError", { name: input.name }),
            ),
          );
        } else {
          toast.error(
            placementErrorMessage(
              err,
              t("services.createError", { name: input.name }),
              t,
            ),
          );
        }
        return null;
      }
    },
    [mutate, paymentGate, t, currentWorkspaceId],
  );

  const dryRun = useCallback(
    async (input: CreateServiceInput) => {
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

  const clearNameConflict = useCallback(() => setNameConflict(false), []);
  const clearImageRefusal = useCallback(() => setImageRefusal(null), []);

  return {
    create,
    dryRun,
    busy,
    capLimit,
    freeHoursExhausted,
    nameConflict,
    clearNameConflict,
    imageRefusal,
    clearImageRefusal,
    refusedRepo,
  };
}
