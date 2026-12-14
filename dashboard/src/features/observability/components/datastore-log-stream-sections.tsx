import { LogStreamSection } from "@/features/observability/components/log-stream-section";
import {
  DATASTORE_LOG_STREAM_ANCHOR,
  replicaLogStreamAnchor,
} from "@/features/observability/lib/log-stream-anchors";
import { useLogStreams } from "@/features/observability/hooks/use-log-streams";

/**
 * The Log Stream sections of a Postgres's or Key Value's Info page, after its
 * Networking card as Render places them (w2/m1102): one for the datastore and,
 * for a Postgres, one for each read replica, which Render gives an Info page of
 * its own and bex lists on its Postgres's. Like a service's, they exist only
 * for a workspace whose plan allows an override (Pro and Scale), so a Hobby
 * workspace has none, and nothing is offered until the plan answers.
 */
export function DatastoreLogStreamSections({
  id,
  name,
  replicas = [],
}: {
  id: string;
  name: string;
  replicas?: { id: string; name: string }[];
}) {
  const streams = useLogStreams();
  const { canDrop, canRedirect } = streams.eligibility;
  if (streams.loading || !(canDrop || canRedirect)) return null;
  return (
    <>
      <section id={DATASTORE_LOG_STREAM_ANCHOR} className="scroll-mt-6">
        <LogStreamSection
          resourceId={id}
          resourceName={name}
          streams={streams}
        />
      </section>
      {replicas.map((r) => (
        <section
          key={r.id}
          id={replicaLogStreamAnchor(r.id)}
          className="scroll-mt-6 space-y-2"
        >
          <h3 className="text-sm font-medium">{r.name}</h3>
          <LogStreamSection
            resourceId={r.id}
            resourceName={r.name}
            inheritFrom={id}
            streams={streams}
          />
        </section>
      ))}
    </>
  );
}
