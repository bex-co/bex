import type { Translate } from "@/common/hooks/use-translations";
import type { en } from "@/i18n";

type MessageKey = keyof typeof en;

interface CreateFieldCopy {
  label: MessageKey;
  description: MessageKey;
  optional?: true;
}

/**
 * The New Postgres and New Key Value forms (Render's create template): their
 * page copy, and each field's, in the form's order. The form and its loading
 * frame draw this one list (w27/m1141), each row with its own label and
 * description, so both wrap alike.
 */
export const DATASTORE_CREATE = {
  database: {
    title: "databases.createTitle",
    description: "databases.createDescription",
    submit: "databases.createSubmit",
    cancel: "databases.createCancel",
    fields: {
      name: {
        label: "databases.fieldName",
        description: "databases.fieldNameDescription",
      },
      "project-environment": {
        label: "environments.assignmentTitle",
        description: "environments.assignmentDescription",
        optional: true,
      },
      "database-name": {
        label: "databases.fieldDatabaseName",
        description: "databases.fieldDatabaseNameDescription",
        optional: true,
      },
      "database-user": {
        label: "databases.fieldDatabaseUser",
        description: "databases.fieldDatabaseUserDescription",
        optional: true,
      },
      "data-center": {
        label: "common.dataCenterLabel",
        description: "common.dataCenterCreateDescription",
      },
      version: {
        label: "databases.fieldVersion",
        description: "databases.fieldVersionDescription",
      },
      // Render's Datadog API Key and Datadog Region follow the version
      // (w6/m1098).
      "datadog-key": {
        label: "databases.datadogKeyLabel",
        description: "databases.datadogKeyHelp",
        optional: true,
      },
      "datadog-region": {
        label: "databases.datadogSiteLabel",
        description: "databases.datadogSiteHelp",
        optional: true,
      },
      "plan-picker": {
        label: "databases.fieldPlan",
        description: "databases.fieldPlanDescription",
      },
      storage: {
        label: "databases.fieldDisk",
        description: "databases.fieldDiskDescription",
      },
      "disk-autoscaling": {
        label: "databases.diskAutoscalingLabel",
        description: "databases.diskAutoscalingHint",
      },
      "high-availability": {
        label: "databases.fieldHighAvailability",
        description: "databases.fieldHighAvailabilityHint",
      },
      "public-access": {
        label: "databases.fieldPublic",
        description: "databases.fieldPublicHint",
      },
      // Render's Monthly Total closes the form (w3-routine/286).
      "monthly-total": {
        label: "databases.monthlyTotalTitle",
        description: "databases.monthlyTotalDescription",
      },
    },
  },
  keyvalue: {
    title: "keyvalue.createTitle",
    description: "keyvalue.createDescription",
    submit: "keyvalue.createSubmit",
    cancel: "keyvalue.createCancel",
    fields: {
      name: {
        label: "keyvalue.fieldName",
        description: "keyvalue.fieldNameDescription",
      },
      "project-environment": {
        label: "environments.assignmentTitle",
        description: "environments.assignmentDescription",
        optional: true,
      },
      "data-center": {
        label: "common.dataCenterLabel",
        description: "common.dataCenterCreateDescription",
      },
      "memory-policy": {
        label: "keyvalue.fieldMaxmemoryPolicy",
        description: "keyvalue.fieldMaxmemoryPolicyHint",
      },
      persistence: {
        label: "keyvalue.fieldPersistenceMode",
        description: "keyvalue.fieldPersistenceModeHint",
      },
      "plan-picker": {
        label: "keyvalue.fieldPlan",
        description: "keyvalue.fieldPlanDescription",
      },
      "public-access": {
        label: "keyvalue.fieldPublic",
        description: "keyvalue.fieldPublicHint",
      },
    },
  },
} as const satisfies Record<
  string,
  Record<"title" | "description" | "submit" | "cancel", MessageKey> & {
    fields: Record<string, CreateFieldCopy>;
  }
>;

export type DatastoreCreateKind = keyof typeof DATASTORE_CREATE;
export type DatastoreCreateField<Kind extends DatastoreCreateKind> = Extract<
  keyof (typeof DATASTORE_CREATE)[Kind]["fields"],
  string
>;

/** The form's fields, top to bottom. A workspace's first resource has no
 *  Project row (w1/m686). */
export function datastoreCreateSections<Kind extends DatastoreCreateKind>(
  kind: Kind,
  { project }: { project: boolean },
): DatastoreCreateField<Kind>[] {
  const fields = Object.keys(
    DATASTORE_CREATE[kind].fields,
  ) as DatastoreCreateField<Kind>[];
  return project
    ? fields
    : fields.filter((field) => field !== "project-environment");
}

/** A field's label, description and Optional mark, for its row. */
export function datastoreCreateCopy<Kind extends DatastoreCreateKind>(
  kind: Kind,
  field: DatastoreCreateField<Kind>,
  t: Translate,
): { label: string; description: string; optional?: boolean } {
  const fields: Record<string, CreateFieldCopy> = DATASTORE_CREATE[kind].fields;
  const { label, description, optional } = fields[field];
  return { label: t(label), description: t(description), optional };
}
