import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { failureTitle } from "@/common/lib/graphql-error";

/**
 * Render's inline "An error occurred." under an invite dialog's fields
 * (w10/m1105): the addresses a partial send missed, or why nothing went out,
 * one sentence a line. Long addresses wrap rather than widen the dialog.
 */
export function InviteErrorAlert({
  title,
  lines,
}: {
  title: string;
  lines: readonly string[];
}) {
  return (
    <Alert variant="destructive">
      <AlertTitle>{failureTitle(title, lines[0] ?? "")}</AlertTitle>
      <AlertDescription className="[overflow-wrap:anywhere]">
        {lines.length === 1 ? (
          <p>{lines[0]}</p>
        ) : (
          <ul className="list-disc space-y-1 pl-4">
            {lines.map((line, index) => (
              <li key={index}>{line}</li>
            ))}
          </ul>
        )}
      </AlertDescription>
    </Alert>
  );
}
