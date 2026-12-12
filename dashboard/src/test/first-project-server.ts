import {
  ApolloClient,
  ApolloLink,
  InMemoryCache,
  Observable,
} from "@apollo/client";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { apolloDefaultOptions } from "@/common/apollo/default-options";
import { codedGraphQLError } from "@/test/mocks/apollo";

/**
 * bex-api as a workspace's first resource meets it (w1/m686): its record of
 * having created one, its projects and their environments, with a project
 * name unique in the workspace. Every read and write takes a turn of the event
 * loop, so two clients interleave. `client()` is one browser tab.
 */
export class FirstProjectServer {
  completed = false;
  /** The workspace must add a payment method before this create (w1/192). */
  paymentRequired = false;
  projects: { id: string; name: string }[] = [];
  environments: { id: string; projectId: string; name: string }[] = [];
  /** The operations served, in order. */
  log: string[] = [];
  /** Operations to fail once each, by name, with a GraphQL or a network error. */
  failOnce = new Map<string, CombinedGraphQLErrors | "network">();
  /** Operations that are served, but whose answer never arrives, once each. */
  loseAnswerOnce = new Set<string>();
  /** What someone else does just before an operation is served, once each. */
  beforeOnce = new Map<string, () => void>();
  readonly ownerId: string;

  constructor(ownerId: string) {
    this.ownerId = ownerId;
  }

  addProject(name: string, environments: string[] = []) {
    const id = `prj-${this.projects.length + 1}`;
    this.projects.push({ id, name });
    for (const environment of environments) {
      this.environments.push({
        id: `evm-${this.environments.length + 1}`,
        projectId: id,
        name: environment,
      });
    }
    return id;
  }

  count(operation: string) {
    return this.log.filter((name) => name === operation).length;
  }

  /**
   * The resource's create as a dry run, logged as `DryRun`: it writes nothing,
   * and bex-api refuses it for payment exactly as it would the create (w8/045).
   */
  async dryRun(): Promise<void> {
    await new Promise((resolve) => setTimeout(resolve, 0));
    this.log.push("DryRun");
    if (this.paymentRequired) {
      throw codedGraphQLError(
        "payment_info_required",
        {},
        "payment required: add a payment method to continue",
      );
    }
  }

  private serve(name: string, variables: Record<string, unknown>) {
    switch (name) {
      case "FirstServiceCreationCompleted":
        return { firstServiceCreationCompleted: this.completed };
      case "Projects":
        return { projects: this.projects.map(({ id }) => this.project(id)) };
      case "Environments":
        return {
          environments: this.environments
            .filter(({ projectId }) => projectId === variables["projectId"])
            .map((environment) => ({
              __typename: "Environment",
              ownerId: this.ownerId,
              createdAt: null,
              serviceIds: [],
              databaseIds: [],
              keyValueIds: [],
              envGroupIds: [],
              protectedStatus: "unprotected",
              networkIsolationEnabled: false,
              ipAllowList: null,
              ipAllowListEntries: null,
              ipAllowListProxiedDomains: null,
              ...environment,
            })),
        };
      case "CreateProject": {
        const project = variables["name"] as string;
        if (this.projects.some(({ name }) => name === project)) {
          return codedGraphQLError(
            "CONFLICT",
            {},
            `conflict: a project named "${project}" already exists in this workspace`,
          );
        }
        const environments = variables["environments"] as { name: string }[];
        const id = this.addProject(
          project,
          environments.map(({ name }) => name),
        );
        return { createProject: this.project(id) };
      }
      // Where a new resource runs, which the create pages state (w10/m1021).
      case "DefaultDataCenter":
        return {
          defaultDataCenter: {
            __typename: "DataCenter",
            id: "fsn1",
            name: "Falkenstein, Germany",
          },
        };
      default:
        throw new Error(`unexpected operation ${name}`);
    }
  }

  private project(id: string) {
    return {
      __typename: "Project",
      ownerId: this.ownerId,
      createdAt: null,
      serviceIds: [],
      databaseIds: [],
      keyValueIds: [],
      ...this.projects.find((project) => project.id === id),
    };
  }

  client(): ApolloClient {
    const link = new ApolloLink(
      ({ operationName = "", variables }) =>
        new Observable((observer) => {
          setTimeout(() => {
            const failure = this.failOnce.get(operationName);
            this.failOnce.delete(operationName);
            if (failure === "network") {
              observer.error(new TypeError("Failed to fetch"));
              return;
            }
            this.log.push(operationName);
            this.beforeOnce.get(operationName)?.();
            this.beforeOnce.delete(operationName);
            const answer = failure ?? this.serve(operationName, variables);
            if (this.loseAnswerOnce.delete(operationName)) {
              observer.error(new TypeError("Failed to fetch"));
              return;
            }
            observer.next(
              CombinedGraphQLErrors.is(answer)
                ? { data: null, errors: answer.errors }
                : { data: answer },
            );
            observer.complete();
          }, 0);
        }),
    );
    return new ApolloClient({
      link,
      cache: new InMemoryCache(apolloCacheConfig),
      defaultOptions: apolloDefaultOptions,
    });
  }
}
