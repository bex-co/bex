import ts from "typescript";
import { describe, expect, it } from "vitest";
import { apolloDefaultOptions } from "@/common/apollo/default-options";
import { titleLoaderFetchPolicy } from "@/common/lib/document-head";
import {
  listFetchPolicy,
  PRIMED_FETCH_POLICY,
  PRIMED_WORKSPACE_READ,
  workspaceReadPolicy,
} from "@/common/lib/fetch-policy";
import {
  localConstants,
  parseSource,
  readSources,
  unwrap,
  type Locals,
} from "@/test/source-tree";

const SEARCH_REFRESH =
  "⌘K alone passes refresh: it reads the list once per opening over the cached rows, so a status is as of opening it (w39/m8)";

/**
 * A route loader's read is thrown away when the page's hook reads the same
 * document again on mount (w36/m1149): `cache-and-network` and `network-only`
 * always ask bex-api, so hover-intent and SSR prefetches paid twice. This
 * guard reads the syntax tree of every route loader, every `lib/` module the
 * routes reach, and every `useQuery`, and holds two rules for each document a
 * loader reads from the network (`titleLoaderFetchPolicy` or `network-only`):
 *
 * 1. At least one reader takes it from the cache (`cache-first`, the default,
 *    or `cache-only`): otherwise the prefetch is wasted outright.
 * 2. Every reader that would ask again on mount is listed in ALLOWED with the
 *    reason: a reader some routes prime and others do not
 *    (`workspaceReadPolicy`), or one that must read afresh by design.
 *
 * Whether a reader's variables match the loader's is beyond a syntax tree:
 * primed-reads.test.tsx mounts each primed page's hooks after its loader.
 */
const ALLOWED: Record<string, string> = {
  "features/blueprints/hooks/use-blueprints.ts: BlueprintsDocument":
    SEARCH_REFRESH,
  "features/databases/hooks/use-databases.ts: DatabasesDocument":
    SEARCH_REFRESH,
  "features/env-groups/hooks/use-env-groups.ts: EnvGroupsDocument":
    SEARCH_REFRESH,
  "features/keyvalue/hooks/use-key-values.ts: KeyValuesDocument":
    SEARCH_REFRESH,
  "features/services/hooks/use-services.ts: ServicesDocument": SEARCH_REFRESH,
  "features/webhooks/hooks/use-webhooks.ts: WebhookEndpointsDocument":
    SEARCH_REFRESH,
  "features/agent-sessions/hooks/use-composer-sessions.ts: AgentSessionsDocument":
    "the mention picker reads the workspace's sessions afresh once per opening, beside the rail's page (w35/m1143)",
  "features/build-sources/hooks/use-build-sources-list.ts: BuildSourcesDocument":
    "primed only on /build-sources; ⌘K, a Blueprint's resources, a project's Build Sources and the pickers read it afresh",
  "features/build-sources/hooks/use-build-source.ts: BuildSourceDocument":
    "primed on the Build Source's own pages; a service's settings, source card and deploys read it afresh",
  "features/databases/components/database-version-upgrade.tsx: DatabaseRecoveryInfoDocument":
    "the Version Upgrade page has no loader read of it, and waits on its recovery window",
  "features/deploys/components/deploy-notices.tsx: BuildSourceBuildDocument":
    "the deploy page warms it cache-first, and the notice reads it again on mount: the cache may hold the build from while it still ran",
  "features/environments/hooks/use-environments.ts: EnvironmentsDocument":
    "a polling list page reads its environments afresh; the chrome's poll: false readers take the loader's read",
  "features/environments/hooks/use-workspace-placement.ts: EnvGroupScopeIndexDocument":
    "the caller picks: the env-group pages pass cache-first after their loader, the placement pickers read afresh",
  "features/git/hooks/use-git-connection.ts: GitConnectionsDocument":
    "primed on the create pages' source picker; Settings' Connect GitHub card, the Getting Started card and the composer read it afresh",
  "features/notifications/hooks/use-owner-notification-settings.ts: OwnerNotificationSettingsDocument":
    "primed on Workspace Settings; a service's notifications row reads it afresh",
  "features/agent-environment/hooks/use-agent-environment.ts: AgentEnvironmentDocument":
    "primed on Workspace Settings; the composer, the session settings and the automation forms read it afresh",
  "features/observability/hooks/use-log-streams.ts: LogStreamEligibilityDocument":
    "primed on /observability; a service's and a datastore's settings read it afresh",
  "features/observability/hooks/use-log-streams.ts: LogStreamSettingsDocument":
    "primed on /observability; a service's and a datastore's settings read it afresh",
  "features/registry-credentials/hooks/use-registry-credentials.ts: RegistryCredentialsWithCreatorsDocument":
    "primed on Workspace Settings, its one reader with creators",
  SandboxDetailsDocument:
    "the group page's loader reads an open drawer's sandbox for the server render to paint it (w1/m757); the drawer reads it again in the browser",
  "features/sandbox-group-pages/hooks/use-group-pages.ts: SandboxDetailsDocument":
    "a drawer opened in the page has no loader read, and the cache may hold the sandbox as an earlier opening left it",
  "features/sandbox-groups/hooks/use-sandbox-groups.ts: SandboxGroupsDocument":
    "primed on /sandbox-groups and the overview; a project's environment cards and ⌘K read it afresh",
  "features/team/hooks/use-team.ts: WorkspaceMembersDocument":
    "primed on Workspace Settings; the Getting Started card reads it afresh",
  "features/workspaces/hooks/use-workspace-ip-allow-list.ts: WorkspaceIpAllowListDocument":
    "the caller picks: Network Access passes cache-first after its loader, the other readers read afresh",
};

const DOCUMENT = /^[A-Z]\w*Document$/;
const POLICIES = [
  "cache-first",
  "cache-only",
  "cache-and-network",
  "network-only",
  "no-cache",
  "standby",
] as const;
type Policy = (typeof POLICIES)[number] | "unknown";
const POLICY_TEXT = new RegExp(`"(${POLICIES.join("|")})"`, "g");
/**
 * What the shared policies evaluate to, read from their own exports: a
 * policy constant, a call that returns a policy, a read's spread options,
 * and a call that returns those.
 */
const POLICY_CONSTANTS: Record<string, Policy[]> = {
  PRIMED_FETCH_POLICY: [PRIMED_FETCH_POLICY as Policy],
};
const POLICY_CALLS: Record<string, Policy[]> = {
  titleLoaderFetchPolicy: (["preload", "enter", "stay"] as const).map(
    titleLoaderFetchPolicy,
  ),
  listFetchPolicy: [false, true].map(
    (refresh) => listFetchPolicy(refresh) as Policy,
  ),
};
const READ_CONSTANTS: Record<string, Policy[]> = {
  PRIMED_WORKSPACE_READ: [PRIMED_WORKSPACE_READ.fetchPolicy as Policy],
};
const READ_CALLS: Record<string, Policy[]> = {
  workspaceReadPolicy: [true, false].map(
    (primed) => workspaceReadPolicy(primed).fetchPolicy as Policy,
  ),
};

/** The callee's name when it is a plain identifier. */
const calleeName = (node: ts.Expression) =>
  ts.isCallExpression(node) && ts.isIdentifier(node.expression)
    ? node.expression.text
    : undefined;

/** A reader that answers from the cache, so a prefetch serves it. */
const FROM_CACHE: Policy[] = ["cache-first", "cache-only"];
/** A reader that asks bex-api on mount whatever the cache holds. */
const ASKS_AGAIN: Policy[] = [
  "cache-and-network",
  "network-only",
  "no-cache",
  "unknown",
];

/** The policies a parameter or destructured option names in its type or default. */
function declaredPolicies(name: string, from: ts.Node): Set<Policy> {
  for (let node: ts.Node | undefined = from; node; node = node.parent) {
    if (!ts.isFunctionLike(node)) continue;
    for (const parameter of node.parameters) {
      if (!new RegExp(`\\b${name}\\b`).test(parameter.name.getText())) {
        continue;
      }
      const found = [...parameter.getText().matchAll(POLICY_TEXT)].map(
        ([, policy]) => policy as Policy,
      );
      if (found.length) return new Set(found);
    }
  }
  return new Set(["unknown"]);
}

/** The fetch policies an expression may evaluate to. */
function policiesOf(
  node: ts.Expression,
  locals: Locals,
  seen = new Set<string>(),
): Set<Policy> {
  const expression = unwrap(node);
  if (ts.isStringLiteral(expression)) {
    return new Set([expression.text as Policy]);
  }
  if (ts.isConditionalExpression(expression)) {
    return new Set([
      ...policiesOf(expression.whenTrue, locals, seen),
      ...policiesOf(expression.whenFalse, locals, seen),
    ]);
  }
  const call = POLICY_CALLS[calleeName(expression) ?? ""];
  if (call) return new Set(call);
  if (ts.isIdentifier(expression)) {
    const constant = POLICY_CONSTANTS[expression.text];
    if (constant) return new Set(constant);
    const local = locals.get(expression.text);
    if (local && !seen.has(expression.text)) {
      return policiesOf(local, locals, new Set([...seen, expression.text]));
    }
    return declaredPolicies(expression.text, expression);
  }
  return new Set(["unknown"]);
}

/**
 * The fetch policies an options object gives its read, following spreads of
 * the shared read policies (fetch-policy.ts) and of file-local objects. No
 * `fetchPolicy` is Apollo's `cache-first`.
 */
function optionPolicies(
  node: ts.Expression | undefined,
  locals: Locals,
): Set<Policy> {
  const found = new Set<Policy>();
  let named = false;
  const add = (policies: Set<Policy>) => {
    named = true;
    for (const policy of policies) found.add(policy);
  };
  const visit = (options: ts.Expression, seen: Set<string>) => {
    const expression = unwrap(options);
    if (ts.isIdentifier(expression)) {
      const read = READ_CONSTANTS[expression.text];
      if (read) {
        add(new Set(read));
        return;
      }
      const local = locals.get(expression.text);
      if (!local || seen.has(expression.text)) {
        add(new Set(["unknown"]));
        return;
      }
      visit(local, new Set([...seen, expression.text]));
      return;
    }
    if (ts.isConditionalExpression(expression)) {
      visit(expression.whenTrue, seen);
      visit(expression.whenFalse, seen);
      return;
    }
    const call = READ_CALLS[calleeName(expression) ?? ""];
    if (call) {
      add(new Set(call));
      return;
    }
    if (!ts.isObjectLiteralExpression(expression)) {
      add(new Set(["unknown"]));
      return;
    }
    for (const property of expression.properties) {
      if (ts.isSpreadAssignment(property)) {
        visit(property.expression, seen);
      } else if (
        (ts.isPropertyAssignment(property) ||
          ts.isShorthandPropertyAssignment(property)) &&
        property.name.getText() === "fetchPolicy"
      ) {
        add(
          policiesOf(
            ts.isPropertyAssignment(property)
              ? property.initializer
              : property.name,
            locals,
          ),
        );
      }
    }
  };
  if (node) visit(node, new Set());
  return named ? found : new Set(["cache-first"]);
}

/** The document identifiers an expression names: one, or a ternary's. */
function documentsOf(node: ts.Expression | undefined): string[] {
  if (!node) return [];
  const expression = unwrap(node);
  if (ts.isIdentifier(expression)) {
    return DOCUMENT.test(expression.text) ? [expression.text] : [];
  }
  if (ts.isConditionalExpression(expression)) {
    return [
      ...documentsOf(expression.whenTrue),
      ...documentsOf(expression.whenFalse),
    ];
  }
  return [];
}

/** A `client.query(…)` call. */
function isQueryCall(node: ts.Node): boolean {
  return (
    ts.isCallExpression(node) &&
    ts.isPropertyAccessExpression(node.expression) &&
    node.expression.name.text === "query"
  );
}

/**
 * A document identifier passed as an argument to a call other than a
 * `.query(…)` (`read(XDocument, …)`, `prefetchCreatePage(…, { catalog:
 * XDocument })`): what a loader's own helper reads on its behalf.
 */
function documentArguments(source: ts.SourceFile, callees?: Set<string>) {
  const found: string[] = [];
  const visit = (node: ts.Node) => {
    if (
      ts.isCallExpression(node) &&
      !isQueryCall(node) &&
      (!callees ||
        (ts.isIdentifier(node.expression) && callees.has(node.expression.text)))
    ) {
      const collect = (child: ts.Node) => {
        if (isQueryCall(child) || ts.isFunctionLike(child)) return;
        if (ts.isIdentifier(child) && DOCUMENT.test(child.text)) {
          const parent = child.parent;
          const named =
            (ts.isPropertyAssignment(parent) && parent.name === child) ||
            (ts.isPropertyAccessExpression(parent) && parent.name === child);
          if (!named) found.push(child.text);
        }
        ts.forEachChild(child, collect);
      };
      node.arguments.forEach(collect);
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return found;
}

/** The `@/…` modules a file imports, statically or with `import(…)`. */
function imports(source: ts.SourceFile, sources: Map<string, string>) {
  const specifiers: string[] = [];
  const visit = (node: ts.Node) => {
    if (
      ts.isImportDeclaration(node) &&
      ts.isStringLiteral(node.moduleSpecifier)
    ) {
      specifiers.push(node.moduleSpecifier.text);
    } else if (
      ts.isCallExpression(node) &&
      node.expression.kind === ts.SyntaxKind.ImportKeyword &&
      node.arguments[0] &&
      ts.isStringLiteral(node.arguments[0])
    ) {
      specifiers.push(node.arguments[0].text);
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return specifiers.flatMap((specifier) => {
    if (!specifier.startsWith("@/")) return [];
    const base = specifier.slice(2);
    const path = [`${base}.ts`, `${base}.tsx`, `${base}/index.ts`].find((p) =>
      sources.has(p),
    );
    return path ? [path] : [];
  });
}

/**
 * The documents a route loader reads from the network: in the route files
 * and in every `lib/` module they reach (the loaders' helpers), each
 * `.query(…)` whose policy may be `network-only`. A helper that reads a
 * document it was handed reads the documents its callers hand it.
 */
function networkPrefetches(sources: Map<string, string>): Set<string> {
  const parsed = new Map<string, ts.SourceFile>();
  const parse = (path: string) => {
    let source = parsed.get(path);
    if (!source) {
      source = parseSource(path, sources.get(path) ?? "");
      parsed.set(path, source);
    }
    return source;
  };
  const loaders = [...sources.keys()].filter((path) =>
    /^routes[\\/][^\\/]+\.tsx?$/.test(path),
  );
  for (let i = 0; i < loaders.length; i++) {
    for (const path of imports(parse(loaders[i]), sources)) {
      if (path.split(/[\\/]/).includes("lib") && !loaders.includes(path)) {
        loaders.push(path);
      }
    }
  }

  const documents = new Set<string>();
  const handed = new Set<string>();
  for (const path of loaders) {
    const source = parse(path);
    if (!source.text.includes(".query(")) continue;
    const locals = localConstants(source);
    let readsHanded = false;
    const visit = (node: ts.Node) => {
      if (
        ts.isCallExpression(node) &&
        isQueryCall(node) &&
        node.arguments.length === 1
      ) {
        const options = unwrap(node.arguments[0]);
        if (ts.isObjectLiteralExpression(options)) {
          const query = options.properties.find(
            (property) => property.name?.getText() === "query",
          );
          const value =
            query && ts.isPropertyAssignment(query)
              ? query.initializer
              : query && ts.isShorthandPropertyAssignment(query)
                ? query.name
                : undefined;
          if (value && optionPolicies(options, locals).has("network-only")) {
            const named = documentsOf(value);
            if (named.length) named.forEach((d) => documents.add(d));
            else readsHanded = true;
          }
        }
      }
      ts.forEachChild(node, visit);
    };
    visit(source);
    if (readsHanded) {
      documentArguments(source).forEach((d) => documents.add(d));
      for (const statement of source.statements) {
        if (
          ts.isFunctionDeclaration(statement) &&
          statement.name &&
          statement.modifiers?.some(
            (m) => m.kind === ts.SyntaxKind.ExportKeyword,
          )
        ) {
          handed.add(statement.name.text);
        }
      }
    }
  }
  if (handed.size) {
    for (const path of loaders) {
      documentArguments(parse(path), handed).forEach((d) => documents.add(d));
    }
  }
  return documents;
}

interface Reader {
  path: string;
  line: number;
  policies: Set<Policy>;
}

/** Every `useQuery` of a document, with the policies it may mount with. */
function readers(sources: Map<string, string>): Map<string, Reader[]> {
  const byDocument = new Map<string, Reader[]>();
  for (const [path, text] of sources) {
    if (!text.includes("useQuery(")) continue;
    const source = parseSource(path, text);
    const locals = localConstants(source);
    const visit = (node: ts.Node) => {
      if (
        ts.isCallExpression(node) &&
        ts.isIdentifier(node.expression) &&
        node.expression.text === "useQuery"
      ) {
        const policies = optionPolicies(node.arguments[1], locals);
        const { line } = source.getLineAndCharacterOfPosition(node.getStart());
        for (const document of documentsOf(node.arguments[0])) {
          const list = byDocument.get(document) ?? [];
          list.push({ path, line: line + 1, policies });
          byDocument.set(document, list);
        }
      }
      ts.forEachChild(node, visit);
    };
    visit(source);
  }
  return byDocument;
}

/** Each rule broken, and each ALLOWED entry no longer needed. */
function violations(
  sources: Map<string, string>,
  allowed: Record<string, string>,
): string[] {
  const prefetched = networkPrefetches(sources);
  const byDocument = readers(sources);
  const used = new Set<string>();
  const offenders: string[] = [];
  for (const document of [...prefetched].sort()) {
    const list = byDocument.get(document) ?? [];
    if (
      list.length > 0 &&
      !list.some((r) => FROM_CACHE.some((p) => r.policies.has(p)))
    ) {
      if (document in allowed) used.add(document);
      else {
        offenders.push(
          `${document}: a loader reads it, and every reader asks again on mount`,
        );
      }
    }
    for (const reader of list) {
      if (!ASKS_AGAIN.some((p) => reader.policies.has(p))) continue;
      const key = `${reader.path}: ${document}`;
      if (key in allowed) used.add(key);
      else {
        offenders.push(
          `${reader.path}:${reader.line} reads ${document} ${[...reader.policies].join(" | ")} after a loader read it`,
        );
      }
    }
  }
  for (const key of Object.keys(allowed)) {
    if (!used.has(key)) offenders.push(`${key}: ALLOWED, but nothing needs it`);
  }
  return offenders;
}

describe("a loader's read is not thrown away by its page (w36/m1149)", () => {
  it("reads with no fetchPolicy as cache-first", () => {
    expect(apolloDefaultOptions.watchQuery).not.toHaveProperty("fetchPolicy");
  });

  it("finds the loaders' reads", () => {
    const prefetched = networkPrefetches(readSources());
    // Direct, through a lib helper, behind import(), and handed to a helper.
    for (const document of [
      "SandboxGroupsDocument",
      "ServicesDocument",
      "OtelIntegrationDocument",
      "GitConnectionsDocument",
      "InstanceTypesDocument",
      "WorkspaceMembersDocument",
      "DatabaseRecoveryInfoDocument",
    ]) {
      expect(prefetched).toContain(document);
    }
    // Read cache-first, or with no-cache, a loader primes nothing.
    expect(prefetched).not.toContain("WorkspacesDocument");
    expect(prefetched).not.toContain("DefaultDataCenterDocument");
  });

  it("has no unexplained reader that reads a loader's read again", () => {
    expect(violations(readSources(), ALLOWED)).toEqual([]);
  });

  describe("the guard itself", () => {
    const route = (body: string) => `
      export const Route = createFileRoute("/x")({
        loader: ({ context, cause }) =>
          context.client.query({
            query: XDocument,
            variables: { ownerId: "tea-1" },
            fetchPolicy: titleLoaderFetchPolicy(cause),
          }),
      });
      ${body}`;
    const check = (hook: string, allowed: Record<string, string> = {}) =>
      violations(
        new Map([
          ["routes/x.tsx", route("")],
          ["features/x/hooks/use-x.ts", hook],
        ]),
        allowed,
      );

    it("passes a reader that takes the prefetch from the cache", () => {
      expect(check(`useQuery(XDocument, { variables });`)).toEqual([]);
      expect(
        check(`useQuery(XDocument, { fetchPolicy: PRIMED_FETCH_POLICY });`),
      ).toEqual([]);
      expect(
        check(`useQuery(XDocument, { ...PRIMED_WORKSPACE_READ, variables });`),
      ).toEqual([]);
    });

    it("flags a prefetch every reader asks for again", () => {
      expect(
        check(`useQuery(XDocument, { fetchPolicy: "cache-and-network" });`),
      ).toEqual([
        "XDocument: a loader reads it, and every reader asks again on mount",
        "features/x/hooks/use-x.ts:1 reads XDocument cache-and-network after a loader read it",
      ]);
    });

    it("asks a reader some routes prime to say why the others read afresh", () => {
      const hook = `useQuery(XDocument, { ...workspaceReadPolicy(primed) });`;
      expect(check(hook)).toEqual([
        "features/x/hooks/use-x.ts:1 reads XDocument cache-first | cache-and-network after a loader read it",
      ]);
      expect(
        check(hook, { "features/x/hooks/use-x.ts: XDocument": "why" }),
      ).toEqual([]);
    });

    it("follows a policy through a local, a ternary and a parameter", () => {
      expect(
        check(`
          const fetchPolicy = poll ? "cache-and-network" : PRIMED_FETCH_POLICY;
          useQuery(XDocument, { fetchPolicy });`),
      ).toHaveLength(1);
      expect(
        check(`
          function useX(fetchPolicy: "cache-first" | "network-only" = "network-only") {
            return useQuery(XDocument, { fetchPolicy });
          }`),
      ).toHaveLength(1);
    });

    it("flags an ALLOWED entry nothing needs", () => {
      expect(
        check(`useQuery(XDocument, {});`, {
          "features/x/hooks/use-x.ts: XDocument": "stale",
        }),
      ).toEqual([
        "features/x/hooks/use-x.ts: XDocument: ALLOWED, but nothing needs it",
      ]);
    });

    it("ignores a loader read that primes nothing", () => {
      const sources = new Map([
        [
          "routes/x.tsx",
          `loader: ({ context }) => context.client.query({ query: XDocument, fetchPolicy: "cache-first" })`,
        ],
        [
          "features/x/hooks/use-x.ts",
          `useQuery(XDocument, { fetchPolicy: "cache-and-network" });`,
        ],
      ]);
      expect(violations(sources, {})).toEqual([]);
    });

    it("reads the documents a loader hands its helper", () => {
      const sources = new Map([
        [
          "routes/x.tsx",
          `import { prefetchX } from "@/features/x/lib/prefetch";
           loader: (args) => prefetchX(args, { catalog: YDocument })`,
        ],
        [
          "features/x/lib/prefetch.ts",
          `export function prefetchX({ context, cause }, { catalog }) {
             const fetchPolicy = titleLoaderFetchPolicy(cause);
             const read = (document) => () =>
               context.client.query({ query: document, fetchPolicy });
             return prefetchInParallel([read(catalog), read(ZDocument)]);
           }`,
        ],
      ]);
      expect([...networkPrefetches(sources)].sort()).toEqual([
        "YDocument",
        "ZDocument",
      ]);
    });
  });
});
