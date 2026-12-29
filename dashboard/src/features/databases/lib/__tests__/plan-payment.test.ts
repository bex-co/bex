import { describe, expect, it } from "vitest";
import { BillingStatus } from "@/graphql/schema-types";
import {
  planPaymentNotice,
  upgradeNeedsCard,
} from "@/features/databases/lib/plan-payment";
import type { DatabaseDetailView } from "@/features/databases/types";

const NOW = Date.parse("2026-12-28T12:00:00Z");

const RUNNING: DatabaseDetailView = {
  id: "dpg-shop",
  name: "shop",
  status: "available",
  plan: "basic-1gb",
  version: "18",
  diskSizeGB: 10,
  createdAt: null,
  public: false,
  suspended: "not_suspended",
  billingSuspended: false,
  expiresAt: null,
  databaseName: "shop",
  databaseUser: "shop_user",
  highAvailabilityEnabled: false,
  diskAutoscalingEnabled: false,
  poolerEnabled: false,
  readReplicas: [],
  externalHost: null,
  backupsEnabled: false,
};
// bex-api's one "billing" suspender for each of its two holds.
const ENFORCED = {
  ...RUNNING,
  suspended: "suspended",
  billingSuspended: true,
};
const EXPIRED_FREE = {
  ...ENFORCED,
  plan: "free",
  expiresAt: "2026-12-20T00:00:00Z",
};
const USER_SUSPENDED = { ...RUNNING, suspended: "suspended" };

const REFUSING = [
  BillingStatus.PaymentMethodRequired,
  BillingStatus.PaymentMethodRemoved,
  BillingStatus.Suspended,
];

function notice(
  database: DatabaseDetailView,
  billingStatus: BillingStatus | null,
  mayEdit = true,
) {
  return planPaymentNotice({ database, billingStatus, mayEdit, now: NOW });
}

describe("planPaymentNotice", () => {
  // The rule the warning keeps with bex-api: it asks for a card only while
  // the plan gate refuses a paid upgrade, whatever the database's state.
  it("never warns while the gate would accept an upgrade, or while it is unknown", () => {
    for (const database of [RUNNING, ENFORCED, EXPIRED_FREE, USER_SUSPENDED]) {
      expect(notice(database, BillingStatus.Active)).toBeNull();
      expect(notice(database, null)).toBeNull();
    }
  });

  it("never warns a user who may not change the plan", () => {
    for (const status of REFUSING) {
      expect(notice(ENFORCED, status, false)).toBeNull();
      expect(notice(RUNNING, status, false)).toBeNull();
    }
  });

  it("warns on a running database only while the workspace's card is not valid", () => {
    expect(notice(RUNNING, BillingStatus.Suspended)).toEqual({
      update: true,
      heldByBilling: false,
    });
    // A workspace without a card: Render keeps the Free note and asks at Save.
    expect(notice(RUNNING, BillingStatus.PaymentMethodRequired)).toBeNull();
    expect(notice(RUNNING, BillingStatus.PaymentMethodRemoved)).toBeNull();
  });

  it("tells a database billing holds from one an upgrade resumes", () => {
    expect(notice(ENFORCED, BillingStatus.Suspended)).toEqual({
      update: true,
      heldByBilling: true,
    });
    expect(notice(ENFORCED, BillingStatus.PaymentMethodRemoved)).toEqual({
      update: false,
      heldByBilling: true,
    });
    expect(notice(EXPIRED_FREE, BillingStatus.PaymentMethodRequired)).toEqual({
      update: false,
      heldByBilling: false,
    });
    expect(notice(EXPIRED_FREE, BillingStatus.Suspended)).toEqual({
      update: true,
      heldByBilling: false,
    });
  });

  it("says nothing about a suspension an upgrade does not lift", () => {
    for (const status of REFUSING) {
      expect(notice(USER_SUSPENDED, status)).toBeNull();
    }
  });
});

// w37/079: Render's Save asks for the card before the review exactly while
// the plan gate refuses a paid upgrade of a database whose plan may change.
describe("upgradeNeedsCard", () => {
  const needs = (
    database: DatabaseDetailView,
    billingStatus: BillingStatus | null,
    mayEdit = true,
  ) => upgradeNeedsCard({ database, billingStatus, mayEdit });

  it("asks for a card while the gate refuses, a workspace without one included", () => {
    for (const status of REFUSING) {
      for (const database of [RUNNING, ENFORCED, EXPIRED_FREE]) {
        expect(needs(database, status)).toBe(true);
      }
    }
  });

  it("never asks while the gate would accept or is unknown", () => {
    for (const database of [RUNNING, ENFORCED, EXPIRED_FREE, USER_SUSPENDED]) {
      expect(needs(database, BillingStatus.Active)).toBe(false);
      expect(needs(database, null)).toBe(false);
    }
  });

  it("never asks a user who may not change the plan, or for a suspension an upgrade does not lift", () => {
    for (const status of REFUSING) {
      expect(needs(RUNNING, status, false)).toBe(false);
      expect(needs(USER_SUSPENDED, status)).toBe(false);
    }
  });
});
