import {
  RESOURCE_STATE_TITLE_OPTIONS,
  resourcePageHead,
  type StateTitleOptions,
} from "@/common/lib/document-head";

/** State-title options for sandbox group routes: "Sandbox group not found" / "An error occurred". */
export const SANDBOX_GROUP_STATE_TITLE_OPTIONS: StateTitleOptions = {
  ...RESOURCE_STATE_TITLE_OPTIONS,
  notFoundKey: "common.sandboxGroupNotFoundTitle",
};

/** A sandbox group page's title: the page, the group, "Sandbox group". */
export function sandboxGroupPageHead(labelKey: string) {
  return resourcePageHead(
    "/sandbox-groups_/$sandboxGroupId",
    "sandboxGroups.resourceType",
    labelKey,
    SANDBOX_GROUP_STATE_TITLE_OPTIONS,
  );
}
