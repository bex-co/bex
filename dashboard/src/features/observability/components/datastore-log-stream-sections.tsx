import { LogStreamSection } from "@/features/observability/components/log-stream-section";
import { DATASTORE_LOG_STREAM_ANCHOR } from "@/features/observability/lib/log-stream-anchors";
import { useLogStreams } from "@/features/observability/hooks/use-log-streams";

/**
 * The Log Stream section of a Postgres's, a read replica's or a Key Value's
 * Info page, after its Networking card as Render places it (w2/m1102). A read
 * replica's is on the replica's own Info, as Render draws it (w6/m1158), and
 * follows its Postgres's override while it has none of its own
 * (`inheritFrom`, ADR129 D8c). Like a service's, it exists only for a
 * workspace whose plan allows an override (Pro and Scale), so a Hobby
 * workspace has none, and nothing is offered until the plan answers.
 */
export function DatastoreLogStreamSections({
  id,
  name,
  inheritFrom,
}: {
  id: string;
  name: string;
  /** A read replica's Postgres. */
  inheritFrom?: string;
}) {
  const streams = useLogStreams();
  const { canDrop, canRedirect } = streams.eligibility;
  if (streams.loading || !(canDrop || canRedirect)) return null;
  return (
    <section id={DATASTORE_LOG_STREAM_ANCHOR} className="scroll-mt-6">
      <LogStreamSection
        resourceId={id}
        resourceName={name}
        inheritFrom={inheritFrom}
        streams={streams}
      />
    </section>
  );
}
