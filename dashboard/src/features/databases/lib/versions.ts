// The PostgreSQL majors a new database may run, newest first, as the create
// form lists them. Keep in step with Database.spec.version's CRD enum
// (lego/types/v1alpha1/database_types.go), which versions.test.ts reads.
export const POSTGRES_VERSIONS = [
  "19",
  "18",
  "17",
  "16",
  "15",
  "14",
  "13",
] as const;

// The major a new database gets unless another is chosen, and the form's
// preselected one. It is not the newest: PostgreSQL 19 is offered while 18
// stays the default, as on Render, whose form preselects the version its API
// marks `default` (bex-api's appv1alpha1.DefaultPostgresVersion, w3/m748). An
// in-place upgrade targets this major too (bex-api's versionUpgradeAvailable).
export const DEFAULT_POSTGRES_VERSION: (typeof POSTGRES_VERSIONS)[number] =
  "18";
