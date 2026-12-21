import { useId, type ComponentType, type SVGProps } from "react";
import { Box } from "lucide-react";
import { GithubLogo, GitlabLogo } from "@/common/components/sso-provider-logos";
import type { RenderRegistry } from "@/features/registry-credentials/lib/registries";

type MarkProps = SVGProps<SVGSVGElement>;

/**
 * Each registry's mark at the size Render's `RegistryIcon` chunk draws it
 * (read 2026-12-21, w4/857): GitHub 17 px, GitLab 15, Docker 18 wide, Google
 * Artifact 18 and AWS ECR 17. GitHub's and GitLab's are the sign-in buttons'
 * marks; Docker's whale, Google Cloud's Artifact Registry icon and the AWS
 * ECR architecture icon are the vendors' own, as Render's bundle carries them.
 */
const REGISTRY_MARKS: Record<RenderRegistry, ComponentType<MarkProps>> = {
  GITHUB: (props) => <GithubLogo size={17} {...props} />,
  GITLAB: (props) => <GitlabLogo size={15} {...props} />,
  DOCKER: DockerMark,
  GOOGLE_ARTIFACT: GoogleArtifactMark,
  AWS_ECR: AwsEcrMark,
};

/**
 * A credential's registry as Render's list draws it: the registry's mark, or,
 * for a self-hosted registry Render's enum cannot name, the generic registry
 * box Render's `RegistryIcon` falls back to, in the secondary text colour.
 */
export function RegistryIcon({
  registry,
}: {
  registry: RenderRegistry | null;
}) {
  if (registry === null) {
    return (
      <Box
        aria-hidden="true"
        data-registry-icon="generic"
        className="text-muted-foreground size-4"
      />
    );
  }
  const Mark = REGISTRY_MARKS[registry];
  return <Mark aria-hidden="true" data-registry-icon={registry} />;
}

function DockerMark(props: MarkProps) {
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 23 18"
      width={18}
      height={14}
      fill="none"
      {...props}
    >
      <path
        fill="#0DB7ED"
        d="M22.338 5.987c-.066-.044-.616-.473-1.804-.473-.308 0-.616.033-.924.088-.231-1.54-1.518-2.32-1.573-2.354l-.32-.187-.197.297a3.636 3.636 0 0 0-.561 1.31c-.22.88-.088 1.715.363 2.43-.54.308-1.42.385-1.606.385H1.229a.688.688 0 0 0-.682.693c0 1.265.198 2.53.638 3.718.495 1.31 1.243 2.277 2.2 2.871 1.078.66 2.849 1.034 4.862 1.034a14.7 14.7 0 0 0 2.662-.242c1.232-.22 2.42-.649 3.509-1.276a9.13 9.13 0 0 0 2.387-1.969c1.155-1.287 1.837-2.75 2.332-4.015h.209c1.254 0 2.035-.506 2.464-.935.286-.264.495-.583.649-.957l.088-.264-.21-.154ZM2.582 7.077h1.936a.18.18 0 0 0 .176-.177V5.162a.18.18 0 0 0-.176-.176H2.582a.174.174 0 0 0-.176.176V6.9c.01.1.077.176.176.176Zm2.673 0H7.19a.18.18 0 0 0 .176-.177V5.162a.18.18 0 0 0-.176-.176H5.255a.174.174 0 0 0-.176.176V6.9c.01.1.077.176.176.176Zm2.717 0h1.925c.11 0 .187-.078.187-.177V5.162c0-.088-.066-.176-.187-.176H7.972c-.088 0-.165.077-.165.176V6.9c0 .1.066.176.165.176Zm2.684 0h1.947c.088 0 .165-.078.165-.177V5.162c0-.088-.066-.176-.165-.176h-1.947c-.088 0-.165.077-.165.176V6.9c0 .1.077.176.165.176ZM5.255 4.611H7.19c.088 0 .176-.099.176-.198V2.687a.174.174 0 0 0-.176-.176H5.255c-.1 0-.176.066-.176.176v1.727c.01.1.077.198.176.198Zm2.717 0h1.925c.11 0 .187-.099.187-.198V2.687c0-.099-.066-.176-.187-.176H7.972c-.088 0-.165.066-.165.176v1.727c0 .1.066.198.165.198Zm2.684 0h1.947c.088 0 .165-.099.165-.198V2.687c0-.099-.077-.176-.165-.176h-1.947c-.088 0-.165.066-.165.176v1.727c0 .1.077.198.165.198Zm0-2.508h1.947c.088 0 .165-.077.165-.176V.212c0-.11-.077-.187-.165-.187h-1.947c-.088 0-.165.066-.165.187v1.716c0 .088.077.176.165.176Zm2.706 4.972h1.936a.174.174 0 0 0 .176-.176V5.162a.18.18 0 0 0-.176-.176h-1.936c-.088 0-.165.077-.165.176V6.9c0 .1.077.176.165.176Z"
      />
    </svg>
  );
}

function GoogleArtifactMark(props: MarkProps) {
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 24 24"
      width={18}
      height={18}
      {...props}
    >
      <path
        fill="#5C85DE"
        fillRule="evenodd"
        d="m6 2.4-5.2 3v13.7l5.2 3v-2.6l-3-1.7V6.7L6 5z"
      />
      <path fill="#3367D6" fillRule="evenodd" d="M.8 8v8.5L3 17.8V6.7z" />
      <path fill="#3367D6" fillRule="evenodd" d="M.8 8 3 7.5v-.8z" />
      <path
        fill="#5C85DE"
        fillRule="evenodd"
        d="M18 2.4V5l3 1.7v11.1l-3 1.7v2.6l5.2-3V5.4z"
      />
      <path fill="#3367D6" fillRule="evenodd" d="m21 17.8 2.2-1.3V8L21 6.7z" />
      <path
        fill="#3367D6"
        fillRule="evenodd"
        d="m21 7.5 2.2.5L21 6.7zM21 17.1v.7l2.2-1.3z"
      />
      <g fillRule="evenodd">
        <path fill="#5C85DE" d="M12 5.5 9 7.1l3 1.6 3-1.6z" />
        <path
          fill="#3367D6"
          d="m12.4 12.4 2.9-1.6V7.7l-2.9 1.6zM11.7 9.3l-3-1.6v3.1l3 1.6z"
        />
        <path fill="#5C85DE" d="m8.56 11.376-2.9 1.6 2.9 1.6 2.8-1.6z" />
        <path
          fill="#3367D6"
          d="m8.76 18.276 2.9-1.6v-3.2l-2.9 1.6zM8.26 15.076l-2.9-1.6v3.2l2.9 1.6z"
        />
        <path fill="#5C85DE" d="m15.52 11.376-2.9 1.6 2.9 1.6 2.9-1.6z" />
        <path
          fill="#3367D6"
          d="m15.82 18.276 2.9-1.6v-3.2l-2.9 1.6zM15.22 15.076l-2.9-1.6v3.2l2.9 1.6z"
        />
      </g>
    </svg>
  );
}

function AwsEcrMark(props: MarkProps) {
  // Ids are document-global: each instance names its own gradient.
  const gradient = useId();
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 80 80"
      width={17}
      height={17}
      {...props}
    >
      <defs>
        <linearGradient id={gradient} x1="0%" x2="100%" y1="100%" y2="0%">
          <stop offset="0%" stopColor="#C8511B" />
          <stop offset="100%" stopColor="#F90" />
        </linearGradient>
      </defs>
      <g fill="none" fillRule="evenodd">
        <path fill={`url(#${gradient})`} d="M0 0h80v80H0z" />
        <path
          fill="#FFF"
          d="M38.788 37.578a1.62 1.62 0 0 0-.802 1.396V66.72L16.999 54.984V27.708l23.558-13.65 20.928 10.37-22.697 13.15ZM63.92 24.402c0-.574-.307-1.11-.86-1.427l-21.714-10.76a1.606 1.606 0 0 0-1.606 0L15.802 26.085A1.62 1.62 0 0 0 15 27.48v27.736c0 .573.308 1.108.817 1.404l21.757 12.165a1.607 1.607 0 0 0 2.41-1.396V39.201l23.134-13.403c.495-.287.802-.821.802-1.396Zm.05 30.645L44.98 66.661v-10.4l9.901-6.388.068-.449c.018-.117.025-.117.025-.658l.03-12.406L64 31.148l-.03 23.9Zm1.227-25.975a1.598 1.598 0 0 0-1.608 0l-9.575 5.546c-.3.164-1.006.548-1.006 1.34l-.032 12.76-9.125 5.888c-.545.325-.869.84-.869 1.383v11.32c0 .566.305 1.082.816 1.378.267.154.564.232.86.232.29 0 .581-.074.844-.227l19.666-12.028c.494-.288.8-.822.8-1.393L66 30.466c0-.573-.308-1.108-.803-1.394Z"
        />
      </g>
    </svg>
  );
}
