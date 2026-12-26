import { useFragment } from "@apollo/client/react";
import { CachedDeployFragmentDoc } from "@/graphql/definitions";
import {
  deploySubject,
  deployTitle,
} from "@/features/deploys/lib/deploy-presentation";

/** A deploy as Apollo's cache holds it, for the deploy page's frame. */
export interface CachedDeploy {
  /** The ready header's title (deployTitle): the commit's subject, else the
   *  deploy's id. */
  title: string;
  /** Titled by its commit's subject; an image-backed deploy is titled by its
   *  id, in monospace. */
  subject: boolean;
  /** Its status, whether its build and its settings are still kept and
   *  whether it was built for another runtime (w41/m5), which decide the
   *  controls beside the title. */
  status: string;
  buildAvailable: boolean | null;
  runtimeChanged: boolean | null;
  settingsAvailable: boolean | null;
  /** The image reference the ready header's Image fact prints, and the
   *  digest beside it (w1/179); "" when the deploy shows no image. */
  image: string;
  imageSha: string;
  /** The commit the Source fact prints, "" when unresolved, and the instants
   *  whose room the Deployed and Source facts hold (w1/237). */
  commitId: string;
  commitCreatedAt: string | null;
  createdAt: string | null;
}

/**
 * The deploy from the cache, without a request (w1/172): a deploy opened from
 * its Deploys list or its Events feed (w1/238), or one whose page was read
 * before, is cached under its id whichever read wrote it, so the page's frame
 * lays its title out invisibly and wraps where the ready title does (the
 * service header's precedent, useCachedServiceName, w3/m555), and its image
 * reference too (w1/179).
 * Null while no cached read has named its commit (a cold load, or a read that
 * does not select it): the frame then reserves a one-line title.
 */
export function useCachedDeploy(deployId: string): CachedDeploy | null {
  const { data } = useFragment({
    fragment: CachedDeployFragmentDoc,
    from: deployId ? { __typename: "Deploy", id: deployId } : null,
  });
  if (!data || data.commitMessage === undefined) return null;
  const subject = deploySubject(data.commitMessage);
  return {
    title: deployTitle(data.commitMessage, deployId, data.image),
    subject: subject !== "",
    status: data.status ?? "",
    buildAvailable: data.buildAvailable ?? null,
    runtimeChanged: data.runtimeChanged ?? null,
    settingsAvailable: data.settingsAvailable ?? null,
    image: data.image ?? "",
    imageSha: data.imageSha ?? "",
    commitId: data.commitId ?? "",
    commitCreatedAt: data.commitCreatedAt ?? null,
    createdAt: data.createdAt ?? null,
  };
}
