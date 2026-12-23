import { getGlobalStartContext } from "@tanstack/react-start";

/** Filled during a document's render, read once it is ready (`src/start.ts`). */
export type DocumentStatus = { code?: number };

/**
 * Answer the document being rendered with `code`. The router knows only 500 for
 * a route that threw. A no-op in the browser and outside a document request.
 */
export function setDocumentStatus(code: number): void {
  let status: DocumentStatus | undefined;
  try {
    status = (
      getGlobalStartContext() as { documentStatus?: DocumentStatus } | undefined
    )?.documentStatus;
  } catch {
    return;
  }
  if (status) status.code = code;
}
