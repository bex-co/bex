import { useTranslations } from "@/common/hooks/use-translations";
import { MetadataList } from "@/common/components/metadata-list";
import { dataCenterLabel } from "@/common/lib/data-center";
import { StatusWithReason } from "@/common/components/status-with-reason";
import { RelativeAge } from "@/common/components/relative-time";
import { KeyValueNameRow } from "@/features/keyvalue/components/key-value-name-row";
import {
  closedNoteLabel,
  statusLabel,
  statusReasonLabel,
} from "@/features/keyvalue/lib/labels";
import { useKeyValueInstanceTypes } from "@/features/keyvalue/hooks/use-key-value-instance-types";
import { deriveStatus } from "@/features/keyvalue/lib/status";
import type { KeyValueView } from "@/features/keyvalue/types";

/**
 * The detail page's Details card. It lives beside the store's other building
 * blocks (name row, status badge, panels) rather than inline in the route, so
 * it can be rendered on its own in a test — mirrors databases'
 * DatabaseMetadataCard.
 */
export function KeyValueMetadataCard({
  keyValue,
  onRenamed,
}: {
  keyValue: KeyValueView;
  onRenamed: () => void;
}) {
  const { t, i18n } = useTranslations();
  const { instanceTypes } = useKeyValueInstanceTypes();
  // The catalog is cache-first and may be empty on first paint; fall back to
  // the plan id rather than showing nothing.
  const planType = instanceTypes.find((it) => it.id === keyValue.plan);
  const planName = planType?.name ?? keyValue.plan;
  // Render's Key Value Instance card shows the plan's connection limit beside
  // its name (w6/m459); "—" until the catalog says it.
  const connectionLimit = planType?.connectionLimit;
  // Only beside "Unavailable": the list query refreshes the cached status
  // without the reason, so a recovered store could still hold a stale one.
  const reasonKey = statusReasonLabel(keyValue.statusReasonCode);
  const reason =
    deriveStatus(keyValue).key === "unavailable"
      ? reasonKey
        ? t(reasonKey)
        : keyValue.statusReason
      : null;
  return (
    <MetadataList
      title={t("keyvalue.metaTitle")}
      lead={<KeyValueNameRow keyValue={keyValue} onRenamed={onRenamed} />}
      rows={[
        {
          label: t("keyvalue.metaId"),
          value: (
            <code className="font-mono text-xs break-all">{keyValue.id}</code>
          ),
        },
        // The same label the header badge shows: a suspended store still
        // reports status "available", so printing the wire value made this row
        // contradict the badge beside it (w1/m159, from w1/085).
        {
          label: t("keyvalue.metaStatus"),
          value: (
            <StatusWithReason
              status={t(statusLabel(keyValue))}
              reason={reason}
            />
          ),
        },
        { label: t("keyvalue.metaPlan"), value: planName ?? "—" },
        {
          label: t("keyvalue.metaConnectionLimit"),
          value:
            connectionLimit != null
              ? new Intl.NumberFormat(i18n.language).format(connectionLimit)
              : "—",
        },
        {
          label: t("keyvalue.metaVersion"),
          value: keyValue.version ? `Valkey ${keyValue.version}` : "—",
        },
        {
          label: t("keyvalue.metaPublic"),
          value: t(publicAccessLabel(keyValue)),
        },
        // Render shows external connection details only when public access is
        // on; the backend sends "" (not null) for a private store (w6/052), so
        // gate on truthiness and omit the row entirely — the data-center-row
        // pattern below.
        ...(keyValue.externalHost
          ? [
              {
                label: t("keyvalue.metaExternalHost"),
                value: keyValue.externalHost,
              },
            ]
          : []),
        // Where it runs (ADR128), in place of Render's Region row: every
        // region maps to bex's one data center (w10/m1021).
        ...(keyValue.dataCenter
          ? [
              {
                label: t("common.dataCenterLabel"),
                value: dataCenterLabel(keyValue.dataCenter, t),
              },
            ]
          : []),
        {
          label: t("keyvalue.metaCreated"),
          value: <RelativeAge value={keyValue.createdAt} />,
        },
      ]}
    />
  );
}

/**
 * Public access is "Yes" only once the external endpoint is open: a public
 * store has no external TLS listener until its publicly trusted certificate
 * is issued (ADR021), so a pending or failed one is qualified (w4/m357).
 * A suspended or restarting store runs no listener, so its certificate reads
 * pending even once issued: the Status row above says why nothing connects.
 */
function publicAccessLabel(keyValue: KeyValueView) {
  if (!keyValue.public) return "keyvalue.no";
  if (closedNoteLabel(keyValue)) return "keyvalue.yes";
  if (keyValue.externalCertificate === "pending")
    return "keyvalue.publicPending";
  if (keyValue.externalCertificate === "failed") return "keyvalue.publicFailed";
  return "keyvalue.yes";
}
