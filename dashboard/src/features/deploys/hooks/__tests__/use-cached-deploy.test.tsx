import { describe, expect, it } from "vitest";
import { renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { apolloCacheConfig } from "@/common/apollo/cache";
import {
  DeployBuildAvailabilityDocument,
  DeployDocument,
  DeploysDocument,
  LinkedServiceRunningBuildDocument,
} from "@/graphql/definitions";
import { useCachedDeploy } from "../use-cached-deploy";

// w1/172: the deploy page's frame lays out the cached deploy's title, which
// its Deploys list, its Events feed (w1/238) or its own page wrote under the
// deploy's id. Partial writes, as the reads leave them: only the fields the
// frame reads matter.

function setup(seed: (cache: InMemoryCache) => void) {
  const cache = new InMemoryCache(apolloCacheConfig);
  seed(cache);
  const client = new ApolloClient({ cache, link: ApolloLink.empty() });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ApolloProvider client={client}>{children}</ApolloProvider>
  );
  return (id: string) =>
    renderHook(() => useCachedDeploy(id), { wrapper }).result.current;
}

function writeList(cache: InMemoryCache, deploys: Array<object>) {
  cache.writeQuery({
    query: DeploysDocument,
    variables: { serviceId: "srv-1", limit: 20 },
    data: {
      deploys: deploys.map((deploy) => ({ __typename: "Deploy", ...deploy })),
    } as never,
  });
}

const LONG =
  "feat(dashboard): the deploy page's frame lays out the cached commit title so a subject that wraps takes its own lines";

describe("useCachedDeploy (w1/172)", () => {
  it("reads the title from the Deploys list's row: the commit's subject", () => {
    const read = setup((cache) =>
      writeList(cache, [
        {
          id: "dep-1",
          status: "deactivated",
          buildAvailable: true,
          commitMessage: `${LONG}\n\nThe body is not the title.`,
        },
      ]),
    );
    expect(read("dep-1")).toEqual({
      title: LONG,
      subject: true,
      status: "deactivated",
      buildAvailable: true,
      runtimeChanged: null,
      settingsAvailable: null,
      image: "",
      imageSha: "",
      commitId: "",
      commitCreatedAt: null,
      createdAt: null,
    });
  });

  // w1/237: the frame holds the room of the Deployed and Source times.
  it("reads the commit and the instants whose room the frame holds", () => {
    const read = setup((cache) =>
      writeList(cache, [
        {
          id: "dep-1",
          status: "live",
          buildAvailable: true,
          commitMessage: "fix: short",
          commitId: "abc1234def5678",
          commitCreatedAt: "2026-07-13T23:58:00Z",
          createdAt: "2026-07-14T00:00:00Z",
        },
      ]),
    );
    expect(read("dep-1")).toMatchObject({
      commitId: "abc1234def5678",
      commitCreatedAt: "2026-07-13T23:58:00Z",
      createdAt: "2026-07-14T00:00:00Z",
    });
  });

  // w1/179: the frame lays out the Image fact's reference and digest too.
  it("reads the image reference and its digest from the row", () => {
    const image = `traefik/whoami@sha256:${"a".repeat(64)}`;
    const imageSha = `sha256:${"a".repeat(64)}`;
    const read = setup((cache) =>
      writeList(cache, [
        {
          id: "dep-pin",
          status: "live",
          buildAvailable: true,
          commitMessage: "",
          image,
          imageSha,
        },
        {
          id: "dep-git",
          status: "live",
          buildAvailable: true,
          commitMessage: "fix: a repo-built deploy",
          image: null,
          imageSha: null,
        },
      ]),
    );
    expect(read("dep-pin")).toMatchObject({ image, imageSha });
    expect(read("dep-git")).toMatchObject({ image: "", imageSha: "" });
  });

  it("reads the deploy's own page read the same way", () => {
    const read = setup((cache) =>
      cache.writeQuery({
        query: DeployDocument,
        variables: { serviceId: "srv-1", deployId: "dep-2" },
        data: {
          deploy: {
            __typename: "Deploy",
            id: "dep-2",
            status: "build_in_progress",
            buildAvailable: null,
            commitMessage: "fix: short",
          },
        } as never,
      }),
    );
    expect(read("dep-2")).toMatchObject({
      title: "fix: short",
      subject: true,
      status: "build_in_progress",
      buildAvailable: null,
    });
  });

  // w1/238: a static site lists its deploys on its Events feed, whose build
  // read is the only one that names them there.
  it("reads the Events feed's build read the same way", () => {
    const read = setup((cache) =>
      cache.writeQuery({
        query: DeployBuildAvailabilityDocument,
        variables: { serviceId: "srv-1" },
        data: {
          deploys: [
            {
              __typename: "Deploy",
              id: "dep-feed",
              status: "deactivated",
              buildAvailable: true,
              runtimeChanged: false,
              settingsAvailable: true,
              commitMessage: `${LONG}\n\nThe body is not the title.`,
              commitId: "abc1234def5678",
              commitCreatedAt: "2026-07-13T23:58:00Z",
              createdAt: "2026-07-14T00:00:00Z",
              image: null,
              imageSha: null,
            },
          ],
        },
      }),
    );
    expect(read("dep-feed")).toEqual({
      title: LONG,
      subject: true,
      status: "deactivated",
      buildAvailable: true,
      runtimeChanged: false,
      settingsAvailable: true,
      image: "",
      imageSha: "",
      commitId: "abc1234def5678",
      commitCreatedAt: "2026-07-13T23:58:00Z",
      createdAt: "2026-07-14T00:00:00Z",
    });
  });

  it("titles an image-backed deploy by its id, as the ready header does", () => {
    const read = setup((cache) =>
      writeList(cache, [
        {
          id: "dep-img",
          status: "live",
          buildAvailable: true,
          commitMessage: "",
        },
        {
          id: "dep-null",
          status: "live",
          buildAvailable: true,
          commitMessage: null,
        },
      ]),
    );
    expect(read("dep-img")).toMatchObject({ title: "dep-img", subject: false });
    expect(read("dep-null")).toMatchObject({
      title: "dep-null",
      subject: false,
    });
  });

  it("is null on a cold cache, and where no cached read named the commit", () => {
    const read = setup((cache) =>
      cache.writeQuery({
        query: LinkedServiceRunningBuildDocument,
        variables: { serviceId: "srv-1" },
        data: {
          deploys: [{ __typename: "Deploy", id: "dep-3", buildId: "bld-3" }],
        },
      }),
    );
    expect(read("dep-3")).toBeNull();
    expect(read("dep-unknown")).toBeNull();
    expect(read("")).toBeNull();
  });
});
