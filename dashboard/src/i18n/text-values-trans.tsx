import type { ComponentProps } from "react";
import { Trans } from "react-i18next";

/**
 * `<Trans>` for a message whose values are other people's text: a workspace
 * name, an inviter, a member's email. Each value is escaped before the
 * message's tags are read, so it is never read as a tag or as a tag's
 * attributes, and `shouldUnescape` then shows it exactly as it was typed.
 */
export function TextValuesTrans(props: ComponentProps<typeof Trans>) {
  return (
    <Trans
      {...props}
      tOptions={{
        ...props.tOptions,
        interpolation: { ...props.tOptions?.interpolation, escapeValue: true },
      }}
      shouldUnescape
    />
  );
}
