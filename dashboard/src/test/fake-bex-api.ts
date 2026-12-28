import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { act } from "@testing-library/react";
import {
  Kind,
  type DocumentNode,
  type FragmentDefinitionNode,
  type SelectionSetNode,
} from "graphql";
import { Observable } from "rxjs";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { apolloDefaultOptions } from "@/common/apollo/default-options";
import { codedGraphQLError } from "@/test/mocks/apollo";

/** An operation's answers by field path from its root ("deploy.status"). */
export type Answers = Record<string, unknown>;

/**
 * A response to the operation's whole selection: every field null unless
 * answers names it by its path from the root ("deploy.status"), so the cache
 * holds a complete result for exactly the query that was asked.
 */
export function respond(doc: DocumentNode, answers: Answers): unknown {
  const fragments = new Map<string, FragmentDefinitionNode>();
  for (const def of doc.definitions) {
    if (def.kind === Kind.FRAGMENT_DEFINITION) {
      fragments.set(def.name.value, def);
    }
  }
  const fill = (set: SelectionSetNode, path: string): Answers => {
    const out: Answers = {};
    for (const sel of set.selections) {
      if (sel.kind === Kind.FIELD) {
        const key = sel.alias?.value ?? sel.name.value;
        const at = path ? `${path}.${key}` : key;
        const given = answers[at];
        if (given === undefined || given === null || !sel.selectionSet) {
          out[key] = given ?? null;
        } else if (Array.isArray(given)) {
          out[key] = given.map((item: Answers) => ({
            ...fill(sel.selectionSet!, `${at}[]`),
            ...item,
          }));
        } else {
          out[key] = { ...fill(sel.selectionSet, at), ...(given as Answers) };
        }
      } else {
        const inner =
          sel.kind === Kind.INLINE_FRAGMENT
            ? sel.selectionSet
            : fragments.get(sel.name.value)!.selectionSet;
        Object.assign(out, fill(inner, path));
      }
    }
    return out;
  };
  const op = doc.definitions.find(
    (def) => def.kind === Kind.OPERATION_DEFINITION,
  );
  return op && "selectionSet" in op ? fill(op.selectionSet, "") : null;
}

/** One read the fake bex-api answered. */
export interface Read {
  name: string;
  variables: Record<string, unknown>;
}

/**
 * A real Apollo client (the dashboard's cache config and defaults) over a fake bex-api that
 * records every operation it is sent. An operation answers with `respond` from
 * its entry in `answers` (`{}` for all-null fields); one without an entry, or
 * marked "fail", fails in transport. One marked "refuse" answers as bex-api
 * refuses a read: its fields null beside a FORBIDDEN error. An error stands for
 * itself: GraphQL errors arrive that same way, any other fails the transport.
 */
export function fakeBexApi(
  answers: Record<string, Answers | "fail" | "refuse" | Error>,
) {
  const asked: Read[] = [];
  const link = new ApolloLink(
    (op) =>
      new Observable((sub) => {
        const name = op.operationName ?? "";
        asked.push({ name, variables: op.variables });
        const given = answers[name];
        if (given === undefined || given === "fail") {
          sub.error(new Error(`no answer for ${name}`));
          return;
        }
        const answer =
          given === "refuse" ? codedGraphQLError("FORBIDDEN") : given;
        if (CombinedGraphQLErrors.is(answer)) {
          sub.next({
            data: respond(op.query, {}) as Answers,
            errors: answer.errors,
          });
          sub.complete();
          return;
        }
        if (answer instanceof Error) {
          sub.error(answer);
          return;
        }
        sub.next({ data: respond(op.query, answer) as Answers });
        sub.complete();
      }),
  );
  const client = new ApolloClient({
    link,
    cache: new InMemoryCache(apolloCacheConfig),
    defaultOptions: apolloDefaultOptions,
  });
  return { client, asked, names: () => asked.map((r) => r.name) };
}

/** Lets mounted reads send their requests and their answers land. */
export async function settle(): Promise<void> {
  await act(() => new Promise<void>((resolve) => setTimeout(resolve, 20)));
}
