import { useState } from "react";
import type { ApolloClient } from "@apollo/client";
import { useApolloClient } from "@apollo/client/react";
import { toast } from "sonner";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  isNameConflictError,
  mutationErrorMessage,
} from "@/common/lib/graphql-error";
import { mapEnvironments } from "@/features/environments/hooks/use-environments";
import { useFirstResource } from "@/features/projects/hooks/use-first-resource";
import {
  mapProjects,
  type ProjectView,
} from "@/features/projects/hooks/use-projects";
import { usePaymentRequiredGate } from "@/features/usage/context/payment-required-context";
import { isPaymentOnboardingCancelled } from "@/features/usage/context/payment-required-error";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  CreateProjectDocument,
  EnvironmentsDocument,
  FirstServiceCreationCompletedDocument,
  ProjectsDocument,
} from "@/graphql/definitions";

/** Render's names, the same in every language: they become the project's and
 *  the environment's own names. */
const FIRST_PROJECT = "My project";
const FIRST_ENVIRONMENT = "Production";

export interface Placement {
  projectId: string;
  environmentId: string;
}

/** "My project" / "Production", when the workspace has both. */
async function findFirstPlacement(
  client: ApolloClient,
  projects: ProjectView[],
): Promise<Placement | null> {
  const project = projects.find(({ name }) => name === FIRST_PROJECT);
  if (!project) return null;
  const { data } = await client.query({
    query: EnvironmentsDocument,
    variables: { projectId: project.id },
    fetchPolicy: "network-only",
  });
  const environment = mapEnvironments(data?.environments).find(
    ({ name }) => name === FIRST_ENVIRONMENT,
  );
  return environment
    ? { projectId: project.id, environmentId: environment.id }
    : null;
}

/**
 * Where a workspace's first resource goes: "My project" / "Production", made
 * here unless they exist. They may after a try that failed, or when another
 * form made them first; a project name is unique in its workspace, so of two
 * forms submitted together one is told so and joins the other's. Null when the
 * workspace got a resource or a project some other way since the form opened:
 * nothing is made. Rejects when a read or write it needs fails.
 */
async function firstPlacement(
  client: ApolloClient,
  ownerId: string,
): Promise<Placement | null> {
  const readProjects = async () => {
    const { data } = await client.query({
      query: ProjectsDocument,
      variables: { ownerId },
      fetchPolicy: "network-only",
    });
    return mapProjects(data?.projects);
  };
  // The record is read first, in the same batch: a form that made its project
  // and its resource between the two reads then shows up in both. Projects
  // first, it would show up only in the record, and this resource would be
  // created outside its project.
  const record = client.query({
    query: FirstServiceCreationCompletedDocument,
    variables: { ownerId },
    fetchPolicy: "network-only",
  });
  record.catch(() => undefined); // awaited below, only when it decides
  const projects = await readProjects();
  if (projects.length > 0) return findFirstPlacement(client, projects);
  const { data } = await record;
  if (data?.firstServiceCreationCompleted !== false) return null;
  try {
    await client.mutate({
      mutation: CreateProjectDocument,
      variables: {
        name: FIRST_PROJECT,
        ownerId,
        environments: [{ name: FIRST_ENVIRONMENT }],
      },
    });
  } catch (error) {
    if (!isNameConflictError(error)) throw error;
  }
  return findFirstPlacement(client, await readProjects());
}

export interface FirstProject {
  /** The form leaves out its Project row. */
  hidden: boolean;
  /** A first resource's submit is running, or has succeeded and its page has
   *  yet to open. */
  busy: boolean;
  /**
   * Submits the form: `run` creates the resource in the environment it is
   * given, or in none, and resolves null when that failed. In a workspace's
   * first resource's form that is "My project" / "Production", made first;
   * when it cannot be, its error is shown and `run` is not called. Otherwise
   * it is the form's own environment.
   *
   * `dryRun` is the same create as a dry run. A first resource's form sends it
   * before it makes the project, so a create refused for payment opens the
   * payment dialog first, as Render's paywall does (w1/192).
   */
  create: <T>(
    run: (environmentId: string | undefined) => Promise<T | null>,
    dryRun: () => Promise<unknown>,
  ) => Promise<T | null>;
}

/**
 * Render's rule for a workspace's first resource, shared by the seven create
 * forms (w1/m686, docs/render-artifacts/project-environments.md): while
 * `useFirstResource` holds, the form leaves out its Project row, and its
 * submit first makes "My project" with "Production" and creates the resource
 * there. A form with a project or environment already chosen, as one opened
 * from an environment's create URL has, keeps its row and its choice.
 *
 * Payment comes first, as on Render (w1/192): the submit asks bex-api for the
 * create as a dry run, through the payment dialog, before it makes anything.
 * Closing the dialog makes nothing; paying lets the submit go on. Any other
 * refusal of the dry run is left to the create, after the project is made,
 * where Render's forms meet it too.
 *
 * A resource refused after its project was made hands `onPlaced` the
 * placement: the form then shows its row with that choice, and the next
 * submit uses it. When the placement itself failed, the row stays out and the
 * next submit looks for the project before it makes one. A reloaded form has
 * its row once the project exists. None makes a second project.
 */
export function useFirstProject({
  projectId,
  environmentId,
  onPlaced,
}: {
  projectId: string | null;
  environmentId: string | null;
  onPlaced: (placement: Placement) => void;
}): FirstProject {
  const { t } = useTranslations();
  const { currentWorkspaceId: ownerId } = useWorkspace();
  const client = useApolloClient();
  const paymentGate = usePaymentRequiredGate();
  const first = useFirstResource();
  // "unplaced": the last submit could not place its resource. It may have made
  // the project, which ends `first`, and its retry still belongs there.
  const [submit, setSubmit] = useState<"idle" | "busy" | "unplaced">("idle");
  const busy = submit === "busy";
  // The row stays out through a submit, and past a successful one, until the
  // resource's page replaces the form.
  const hidden =
    busy ||
    ((first || submit === "unplaced") &&
      projectId == null &&
      environmentId == null);

  const create: FirstProject["create"] = async (run, dryRun) => {
    const recorded = async (result: ReturnType<typeof run>) => {
      const created = await result;
      if (created != null && ownerId != null) {
        client.writeQuery({
          query: FirstServiceCreationCompletedDocument,
          variables: { ownerId },
          data: { firstServiceCreationCompleted: true },
        });
      }
      return created;
    };
    if (!hidden || ownerId == null) {
      return recorded(run(environmentId ?? undefined));
    }
    setSubmit("busy");
    try {
      await paymentGate.run(dryRun);
    } catch (error) {
      // Any other refusal is the create's to show, after the project is made,
      // as on Render. A form whose last submit made the project stays as it
      // was, so its retry still lands there.
      if (isPaymentOnboardingCancelled(error)) {
        setSubmit(submit);
        return null;
      }
    }
    let placement: Placement | null;
    try {
      placement = await firstPlacement(client, ownerId);
    } catch (error) {
      setSubmit("unplaced");
      toast.error(
        mutationErrorMessage(
          error,
          t("projects.createError", { name: FIRST_PROJECT }),
        ),
      );
      return null;
    }
    let created: Awaited<ReturnType<typeof run>> = null;
    try {
      created = await recorded(run(placement?.environmentId));
    } finally {
      if (created == null) {
        if (placement) onPlaced(placement);
        setSubmit("idle");
      }
    }
    return created;
  };

  return { hidden, busy, create };
}
