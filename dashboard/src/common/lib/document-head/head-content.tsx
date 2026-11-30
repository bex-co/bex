import { HeadContent, useMatches } from "@tanstack/react-router";
import { needsPendingDocumentTitle, translatedTitle } from ".";

/**
 * Renders TanStack Router's `<HeadContent />` plus a localized pending
 * `<title>` whenever the presented match prefix is pending without a title
 * from any active ancestor match.
 */
export function DashboardHeadContent() {
  const needsPendingTitle = useMatches({
    select: needsPendingDocumentTitle,
  });
  return (
    <>
      <HeadContent />
      {needsPendingTitle ? (
        <title suppressHydrationWarning>
          {translatedTitle("common.loading")}
        </title>
      ) : null}
    </>
  );
}
