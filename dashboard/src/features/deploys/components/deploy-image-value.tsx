import { Container } from "lucide-react";
import { Fragment } from "react";
import { CopyButton } from "@/common/components/copy-button";
import { GithubIcon } from "@/common/components/github-icon";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";
import {
  imageRegistryLink,
  type ImageRegistry,
} from "@/features/deploys/lib/image-registry-link";

/** "sha256:" plus the first 12 hex digits, Docker's short image id length. */
function shortDigest(digest: string): string {
  const [algorithm, hex] = digest.split(":");
  return hex ? `${algorithm}:${hex.slice(0, 12)}` : digest;
}

const LINK_CLASS =
  "underline decoration-muted-foreground/60 underline-offset-2 hover:decoration-foreground";

/**
 * The deploy header's Image fact value: the reference the deploy ran, whole,
 * then the digest it resolved to in short form with a copy button. Render's
 * image.sha (w8/m122): unknown => omitted, not faked.
 *
 * `reserved` draws the same boxes, invisibly, for the page's frame (w1/179),
 * which lays out the cached deploy's reference so a reference that wraps (a
 * digest-pinned one takes several lines on a phone) takes the room it will take
 * once the page lands: the link becomes a span and the copy button a spacer
 * of its size, which grows to the 44px touch target where the button does.
 */
export function DeployImageValue({
  image,
  imageSha,
  reserved = false,
}: {
  image: string;
  imageSha: string;
  reserved?: boolean;
}) {
  const { t } = useTranslations();
  return (
    <span
      className={cn(
        "flex min-w-0 flex-wrap items-center gap-x-2 font-mono",
        reserved && "invisible",
      )}
    >
      <ImageReference image={image} imageSha={imageSha} reserved={reserved} />
      {imageSha ? (
        <span className="inline-flex shrink-0 items-center gap-1 text-muted-foreground">
          <span title={reserved ? undefined : imageSha}>
            {shortDigest(imageSha)}
          </span>
          {reserved ? (
            <span
              className="size-8 shrink-0"
              data-touch-spacer
              data-skeleton-item="copy"
            />
          ) : (
            <CopyButton
              value={imageSha}
              label={t("deploys.imageDigestCopy")}
              successText={t("deploys.imageDigestCopied")}
              errorText={t("deploys.imageDigestCopyError")}
            />
          )}
        </span>
      ) : null}
    </span>
  );
}

/**
 * An image reference, whole: where the line is too narrow it breaks after a
 * slash ("registry.example.com/" over "eden-cms-v2:a1b2c3d"), never inside a
 * name, and is never cut — the registry, name and tag each tell two images
 * apart. On a registry Render links (w1/166) it is a link to the image's
 * page there, in a new tab, behind the registry's mark.
 */
function ImageReference({
  image,
  imageSha,
  reserved,
}: {
  image: string;
  imageSha: string;
  reserved: boolean;
}) {
  const link = imageRegistryLink(image, imageSha);
  const parts = image.split("/").map((part, i) => (
    <Fragment key={i}>
      {i > 0 ? (
        <>
          /<wbr />
        </>
      ) : null}
      {part}
    </Fragment>
  ));
  return (
    <span className="min-w-0 [overflow-wrap:anywhere]">
      {link && reserved ? (
        <span className={LINK_CLASS}>
          <RegistryMark registry={link.registry} />
          {parts}
        </span>
      ) : link ? (
        <a
          href={link.url}
          target="_blank"
          rel="noopener noreferrer"
          data-registry={link.registry}
          className={LINK_CLASS}
        >
          <RegistryMark registry={link.registry} />
          {parts}
        </a>
      ) : (
        parts
      )}
    </span>
  );
}

/**
 * The registry's mark, inline at the reference's start: GitHub's for its
 * registry, and lucide's container for the others, whose marks the
 * dashboard does not carry.
 */
function RegistryMark({ registry }: { registry: ImageRegistry }) {
  const Mark = registry === "GITHUB" ? GithubIcon : Container;
  return (
    <Mark
      aria-hidden
      className="mr-1.5 inline-block size-3.5 align-[-2px] text-muted-foreground"
    />
  );
}
