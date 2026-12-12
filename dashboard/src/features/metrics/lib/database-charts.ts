const SLOT_KEYWORDS = ["logical replication", "CDC", "WAL"] as const;

// Panel, chart picker, and pending frame share the Database Metrics order.
export const DATABASE_CHARTS = [
  { id: "active-connections", title: "metrics.connectionsTitle" },
  { id: "replication-lag", title: "metrics.replicationLagTitle" },
  {
    id: "replication-slot-lag",
    title: "metrics.replicationSlotLagTitle",
    description: "metrics.replicationSlotLagDescription",
    keywords: SLOT_KEYWORDS,
  },
  {
    id: "replication-slot-retained-wal",
    title: "metrics.replicationSlotRetainedWalTitle",
    description: "metrics.replicationSlotRetainedWalDescription",
    keywords: SLOT_KEYWORDS,
  },
  {
    id: "transaction-exhaustion",
    title: "metrics.transactionExhaustionTitle",
    description: "metrics.transactionExhaustionDescription",
    keywords: ["wraparound", "XID"],
  },
  {
    id: "transaction-volume",
    title: "metrics.transactionVolumeTitle",
    legend: true,
  },
  {
    id: "lock-delayed-queries",
    title: "metrics.lockDelayedQueriesTitle",
    legend: true,
    keywords: ["locks"],
  },
  { id: "database-size", title: "metrics.databaseSizeTitle" },
] as const;

export type DatabaseChart = (typeof DATABASE_CHARTS)[number];
export type DatabaseChartId = DatabaseChart["id"];
