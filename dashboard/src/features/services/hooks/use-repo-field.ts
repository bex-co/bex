import { useCallback, useState } from "react";
import { parseDockerImageRef } from "@/common/lib/utils/docker-image";
import { parseGitHubPage } from "@/common/lib/utils/git-url";
import { canonicalRegistryHost } from "@/features/registry-credentials/lib/credential-fields";
import type { SourceTab } from "@/features/services/components/service-source-picker";
import type { RepoView } from "@/features/services/hooks/use-repos";
import { sameRepo } from "@/features/services/lib/repo";

/** Where a create form's code comes from. A field that only a repository has
 *  leaves the image and the Build Source out. */
export interface FormSource {
  tab: SourceTab;
  selectedRepo: RepoView | null;
  gitUrl: string;
  /** The URL was a link to a branch or folder, and which part of it names the
   *  branch is still being read. */
  linkReading?: boolean;
  image?: string;
  /** Whether the image's registry said that it can be deployed; left out by a
   *  form that does not ask. */
  imageDeployable?: boolean;
  buildSourceId?: string;
}

/** What a field holds, and the source it holds it for. */
interface Draft<T> {
  /** As `originOf` names it; empty for a value set before the form had one. */
  origin: string;
  value: T;
  /** The customer's own, which nothing the form reads replaces. */
  typed: boolean;
}

/** Each tab's own, one per source and the last set first: leaving a tab and
 *  coming back changes none. */
type Drafts<T> = Partial<Record<SourceTab, Draft<T>[]>>;

const TABS: SourceTab[] = ["github", "git", "image", "build-source"];

/** The repository, image or Build Source a form is on; empty while its open
 *  tab names none. */
function originOf(source: FormSource): string {
  switch (source.tab) {
    case "github":
      return source.selectedRepo?.cloneUrl ?? "";
    case "git": {
      const url = source.gitUrl.trim();
      return sameRepo(url, url) ? url : "";
    }
    case "image":
      return imageName(source.image ?? "");
    case "build-source":
      return source.buildSourceId ?? "";
  }
}

/** An image without its tag or digest, which name a version of it, and in one
 *  spelling: `nginx:1.27` is `docker.io/library/nginx`. */
function imageName(image: string): string {
  const ref = parseDockerImageRef(image);
  if (!ref) return "";
  const host = canonicalRegistryHost(ref.host);
  const official = host === "docker.io" && ref.path.length === 1;
  return [host, ...(official ? ["library"] : []), ...ref.path].join("/");
}

/** The repository a pasted link to one of its branches or folders names. */
function linkedRepo({ tab, gitUrl }: FormSource): string {
  const page = tab === "git" ? parseGitHubPage(gitUrl) : null;
  return page?.file === false ? page.repo : "";
}

function isFor({ origin }: Draft<unknown>, other: string): boolean {
  return origin === "" || origin === other || sameRepo(origin, other);
}

/** The tab whose drafts `tab` uses: its own, or else one set on another tab
 *  before the form had a source, which the first one takes. */
function holderOf(drafts: Drafts<unknown>, tab: SourceTab): SourceTab {
  if (drafts[tab]?.length) return tab;
  return TABS.find((other) => drafts[other]?.[0]?.origin === "") ?? tab;
}

/** The draft a source shows. A URL or an image that names none, as one being
 *  retyped, still shows the last one's. */
function shownDraft<T>(
  drafts: Drafts<T>,
  tab: SourceTab,
  origin: string,
): Draft<T> | undefined {
  const held = drafts[holderOf(drafts, tab)];
  return origin === "" ? held?.[0] : held?.find((d) => isFor(d, origin));
}

/** `draft` in place of `old`, beside the tab's other sources' own. */
function withDraft<T>(
  drafts: Drafts<T>,
  tab: SourceTab,
  old: Draft<T> | undefined,
  draft: Draft<T> | undefined,
): Drafts<T> {
  const holder = holderOf(drafts, tab);
  const others = (drafts[holder] ?? []).filter((d) => d !== old);
  return {
    ...drafts,
    [holder]: undefined,
    [tab]: draft ? [draft, ...others] : others,
  };
}

/** The drafts once the form is on `source`: the same ones when it moves none. */
function draftsOn<T>(
  drafts: Drafts<T>,
  source: FormSource,
  namedByLink: boolean,
): Drafts<T> {
  const { tab } = source;
  const origin = originOf(source);
  const holder = holderOf(drafts, tab);
  const held = drafts[holder]?.[0];
  if (!held) return drafts;

  const picked = tab === "github" || tab === "build-source";
  const deployable = tab === "image" && source.imageDeployable;
  if (
    origin !== "" &&
    held.origin !== origin &&
    (picked || (held.origin === "" && deployable))
  ) {
    // The first source takes what was set before it. Picking another from a
    // list then drops the last one's value for good, and typing one only hides
    // it: ".git" passes through other repositories' names.
    return {
      ...drafts,
      [holder]: undefined,
      [tab]: held.origin === "" ? [{ ...held, origin }] : undefined,
    };
  }

  // A link to a branch or folder starts its own repository afresh as well: the
  // key of Render's forms holds the link's branch too.
  const link = linkedRepo(source);
  const relinked =
    link === ""
      ? undefined
      : drafts[holder]?.find((d) =>
          d.origin === "" ? namedByLink : sameRepo(d.origin, link),
        );
  if (relinked) return withDraft(drafts, tab, relinked, undefined);

  // The one shown last is the one a cleared URL still shows.
  const shown = shownDraft(drafts, tab, origin);
  return shown && shown !== held
    ? withDraft(drafts, tab, shown, shown)
    : drafts;
}

/**
 * A create form's field, or group of fields, that belongs to the chosen
 * repository, image or Build Source. Another one starts it afresh, as Render's
 * forms do (it keys them by source), and what was set for this one stays while
 * it does, however it is spelled and whichever tab was open in between.
 *
 * Another tag is the same image. An image that cannot be deployed is no source
 * yet, as Render opens its form only on one that can be: what is set beside a
 * mistyped image goes with the corrected one.
 */
export function useRepoField<T>(
  source: FormSource,
  {
    start,
    linked,
    namedByLink = false,
  }: {
    /** What the field holds until it is set. */
    start: T;
    /** What the page's own address gives for its `gitUrl`. */
    linked?: T;
    /** A pasted link to a branch or folder says what the field holds. */
    namedByLink?: boolean;
  },
) {
  const { tab } = source;
  const origin = originOf(source);
  const imageDeployable = tab === "image" ? source.imageDeployable : undefined;
  const [drafts, setDrafts] = useState<Drafts<T>>(() =>
    linked === undefined
      ? {}
      : { git: [{ origin: source.gitUrl, value: linked, typed: false }] },
  );

  // Adjusted during render (React's "storing information from previous
  // renders"), so no commit shows one source's value on another.
  const adjusted = draftsOn(drafts, source, namedByLink);
  if (adjusted !== drafts) setDrafts(adjusted);

  /** The customer changed the field, to nothing included. */
  const update = useCallback(
    (next: (value: T) => T) => {
      setDrafts((current) => {
        const draft = shownDraft(current, tab, origin);
        const value = next(draft ? draft.value : start);
        const owner =
          origin === "" || imageDeployable === false
            ? (draft?.origin ?? "")
            : origin;
        return withDraft(
          current,
          tab,
          draft,
          owner === "" && value === start
            ? undefined
            : { origin: owner, value, typed: true },
        );
      });
    },
    [tab, origin, imageDeployable, start],
  );

  /** The form read a value for a repository of one of the Git tabs. What the
   *  customer set stays, for this repository and for any other. */
  const fill = useCallback(
    (readRepo: string, value: T, gitTab: "github" | "git" = "git") => {
      setDrafts((current) => {
        const own = shownDraft(current, gitTab, readRepo);
        return own?.typed
          ? current
          : withDraft(current, gitTab, own, {
              origin: readRepo,
              value,
              typed: false,
            });
      });
    },
    [],
  );

  const shown = shownDraft(drafts, tab, origin);
  return {
    value: shown ? shown.value : start,
    /** The value is the customer's own, which `fill` leaves. */
    typed: shown?.typed ?? false,
    /** The source the open tab names; empty while it names none. */
    origin,
    update,
    fill,
  };
}
