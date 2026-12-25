type ShellSectionId =
  "description" | "web-terminal" | "sample-terminal" | "ssh-connection";

/**
 * A service's Shell page, top to bottom: its description, then Render's sample
 * terminal on Free (`upgrade`, w1/m693), the "Shell access isn't available"
 * card for a service with no shell, or the Web Shell, which stands in until
 * the service is known (null). The page and its loading frame draw this one
 * list (w27/m1141).
 */
export function shellSections(
  access: { eligible: boolean; upgrade?: boolean } | null,
): readonly ShellSectionId[] {
  return [
    "description",
    access?.upgrade
      ? "sample-terminal"
      : access && !access.eligible
        ? "ssh-connection"
        : "web-terminal",
  ];
}
