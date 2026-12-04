import { UndeployableImageFailureCode } from "@/graphql/schema-types";
import {
  dockerImageProblem,
  type DockerImageProblem,
} from "@/common/lib/utils/docker-image";
import type { ImageCheck } from "@/features/services/hooks/use-image-check";

/**
 * Where the image field sits. The create form shows Render's helper line and
 * only the failures; Settings' Update source also says why a deployable image
 * is deployable, as Render's Update Image dialog does
 * (docs/render-artifacts/new-service-wizard.md § The image check).
 */
export type ImageCheckMessages = "create" | "update";

export type ImageFieldMessage = {
  text: string;
  tone: "muted" | "success" | "error";
};

const FAILURE_KEYS: Record<UndeployableImageFailureCode, string> = {
  [UndeployableImageFailureCode.DoesNotExist]:
    "services.imageCheckDoesNotExist",
  [UndeployableImageFailureCode.InvalidInputUrl]:
    "services.imageCheckInvalidUrl",
  [UndeployableImageFailureCode.InvalidRegistryCredential]:
    "services.imageCheckInvalidCredential",
  [UndeployableImageFailureCode.UnsupportedPlatform]:
    "services.imageCheckUnsupportedPlatform",
  [UndeployableImageFailureCode.ImageTooLarge]: "services.imageCheckTooLarge",
};

/**
 * A reference the field refuses before any check (w4/406), in Render's words
 * (w1/173): a path its client cannot parse reads its own sentence, and one
 * bex-api refuses for its length or its registry host reads what the check
 * would answer for it (invalid_input_url).
 */
const PROBLEM_KEYS: Record<DockerImageProblem, string> = {
  malformed: "services.imageCheckFullName",
  tooLong: "services.imageCheckInvalidUrl",
  privateHost: "services.imageCheckInvalidUrl",
};

const GIT_REPOSITORY_KEY = "services.imageCheckGitRepository";

// Render's test, as its bundle writes it (unescaped dot, any case).
const GIT_REPOSITORY_RE = /^(git@)?git(hub|lab).com(\/|:)/i;

/**
 * Whether a refused image looks like a GitHub or GitLab repository. Render
 * tests the path its parser keeps, and a value with no "/", or one ending in
 * "/" or ":", becomes a docker.io path that never matches.
 */
function looksLikeGitRepository(raw: string): boolean {
  const value = raw.trim();
  return (
    value.includes("/") && !/[/:]$/.test(value) && GIT_REPOSITORY_RE.test(value)
  );
}

function failureKey(check: ImageCheck): string {
  if (check.failureCode === null) return "services.imageCheckError";
  if (
    check.failureCode === UndeployableImageFailureCode.DoesNotExist &&
    check.withCredential
  ) {
    return "services.imageCheckDoesNotExistWithCredential";
  }
  return FAILURE_KEYS[check.failureCode];
}

/** The check's sentence for the field's message line, or null for none. */
function imageCheckMessage(
  t: (key: string) => string,
  check: ImageCheck,
  messages: ImageCheckMessages,
): ImageFieldMessage | null {
  if (check.status === "failed") {
    return { text: t(failureKey(check)), tone: "error" };
  }
  if (messages === "create") {
    return { text: t("services.imageCheckHelper"), tone: "muted" };
  }
  if (check.status === "deployable") {
    return {
      text: t(
        check.withCredential
          ? "services.imageCheckAuthorized"
          : "services.imageCheckPublic",
      ),
      tone: "success",
    };
  }
  return null;
}

/**
 * The field's message line: the field's own refusal first, then the server's
 * refusal of a submit, then the registry check's answer (w1/m673). For a URL
 * that looks like a GitHub or GitLab repository, Render's Update Image dialog
 * says its Git-repository hint instead of its own refusal or the check's
 * (w1/173).
 */
export function imageFieldMessage(
  t: (key: string) => string,
  {
    value,
    serverError,
    check,
  }: {
    value: string;
    serverError?: string | null;
    check?: { state: ImageCheck; messages: ImageCheckMessages };
  },
): ImageFieldMessage | null {
  const problem = dockerImageProblem(value);
  if (problem === null && serverError) {
    return { text: serverError, tone: "error" };
  }
  const message: ImageFieldMessage | null =
    problem !== null
      ? { text: t(PROBLEM_KEYS[problem]), tone: "error" }
      : check
        ? imageCheckMessage(t, check.state, check.messages)
        : null;
  if (
    message?.tone === "error" &&
    check?.messages === "update" &&
    looksLikeGitRepository(value)
  ) {
    return { text: t(GIT_REPOSITORY_KEY), tone: "error" };
  }
  return message;
}

/**
 * Every sentence the message line can hold. The line is a grid cell holding
 * them all, invisible, so it is as tall as the longest at the field's width
 * in the current language: checking, an answer, and a different answer never
 * move the rows below.
 */
export function imageMessageSizerKeys(messages: ImageCheckMessages): string[] {
  return [
    ...new Set([
      ...(messages === "create"
        ? ["services.imageCheckHelper"]
        : [
            "services.imageCheckPublic",
            "services.imageCheckAuthorized",
            GIT_REPOSITORY_KEY,
          ]),
      ...Object.values(FAILURE_KEYS),
      ...Object.values(PROBLEM_KEYS),
      "services.imageCheckDoesNotExistWithCredential",
      "services.imageCheckError",
    ]),
  ];
}

export const MESSAGE_TONE_CLASS: Record<ImageFieldMessage["tone"], string> = {
  muted: "text-muted-foreground",
  success: "text-green-700 dark:text-green-500",
  error: "text-destructive",
};
