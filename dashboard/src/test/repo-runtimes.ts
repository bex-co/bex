import { ApolloLink, type ApolloClient } from "@apollo/client";
import { Observable } from "rxjs";
import type { GitRuntime } from "@/features/services/lib/runtime";

/** One question a create form asked bex-api, answered when the test says. */
interface RuntimeQuestion {
  repo: string;
  branch: string | null;
  rootDir: string | null;
  /** Null: the repository could not be read, or names none. */
  answer: (runtime: GitRuntime | null) => void;
  fail: () => void;
}

/**
 * Stands in for bex-api's `repoRuntimeDetection` on `client`: the questions
 * asked, oldest first. `answers` gives a repository's runtime at once; any
 * other question waits for the test.
 */
export function holdRepoRuntimes(
  client: ApolloClient,
  answers: Record<string, GitRuntime> = {},
): RuntimeQuestion[] {
  const asked: RuntimeQuestion[] = [];
  client.setLink(
    new ApolloLink((operation) => {
      if (operation.operationName !== "RepoRuntimeDetection") {
        return new Observable((observer) => observer.complete());
      }
      return new Observable((observer) => {
        const { repo, branch, rootDir } = operation.variables;
        const question: RuntimeQuestion = {
          repo,
          branch,
          rootDir,
          answer: (runtime) => {
            observer.next({
              data: {
                repoRuntimeDetection: {
                  __typename: "RepoRuntimeDetection",
                  runtime,
                  matchedManifest: null,
                },
              },
            });
            observer.complete();
          },
          fail: () => observer.error(new Error("bex-api is out")),
        };
        asked.push(question);
        if (Object.hasOwn(answers, repo)) question.answer(answers[repo]);
      });
    }),
  );
  return asked;
}
