import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import {
  AUTO_DEPLOY_DISABLED_REASONS,
  autoDeployDisabledReasonKey,
  eventReasonKey,
  evictionReason,
  healthCheckResult,
  restartExitKey,
  UNHEALTHY_WITHOUT_RESULT,
} from "@/features/services/lib/event-reason";
import en from "@/features/services/locales/en";
import zh from "@/features/services/locales/zh";

// w8/m158: a running service's process that crashes, is killed for memory or
// ends on its own is an Instance Failed event with that cause. The existing
// strings for those codes say "The run …" and belong to a cron run.
describe("eventReasonKey", () => {
  it("words a service's exits as the instance's, and a cron run's as the run's", () => {
    expect(eventReasonKey("server_failed", "non_zero_exit")).toBe(
      "services.eventsReason.instance.non_zero_exit",
    );
    // Only a running service ends early, so that code has one sentence.
    expect(eventReasonKey("server_failed", "early_exit")).toBe(
      "services.eventsReason.early_exit",
    );
    expect(eventReasonKey("cron_job_run_ended", "non_zero_exit")).toBe(
      "services.eventsReason.non_zero_exit",
    );
    // A failed health check is not an exit.
    expect(eventReasonKey("server_failed", "readiness_failed")).toBe(
      "services.eventsReason.readiness_failed",
    );
  });

  it("names the memory limit only when it is known", () => {
    expect(eventReasonKey("server_failed", "oom_killed", "512Mi")).toBe(
      "services.eventsReason.instance.oom_killed",
    );
    expect(eventReasonKey("server_failed", "oom_killed", null)).toBe(
      "services.eventsReason.instance.oom_killed_no_limit",
    );
  });

  // w33/m590: a build that ran out of memory is the build's, not a cron
  // run's or an instance's.
  it("words a build that ran out of memory as the build's", () => {
    expect(eventReasonKey("build_ended", "oom_killed", "8G")).toBe(
      "services.eventsReason.build.oom_killed",
    );
    expect(eventReasonKey("build_ended", "oom_killed", null)).toBe(
      "services.eventsReason.build.oom_killed_no_limit",
    );
    expect(en["services.eventsReason.build.oom_killed"].message).toContain(
      "{memory}",
    );
  });

  it("has every key it can return in both locales", () => {
    const keys = [
      eventReasonKey("server_failed", "non_zero_exit"),
      eventReasonKey("server_failed", "oom_killed", "512Mi"),
      eventReasonKey("server_failed", "oom_killed"),
      eventReasonKey("server_failed", "early_exit"),
      eventReasonKey("build_ended", "oom_killed", "8G"),
      eventReasonKey("build_ended", "oom_killed"),
    ];
    for (const key of keys) {
      expect(en).toHaveProperty([key]);
      expect(zh).toHaveProperty([key]);
    }
  });
});

// w6/m634: a failed health check names what it got back, in Render's words;
// the API's generic sentence for one that recorded nothing adds nothing to
// the event's own.
describe("healthCheckResult", () => {
  const result = "HTTP health check failed with status code 503";

  it("reads a server_failed health check's recorded result", () => {
    expect(healthCheckResult("server_failed", "readiness_failed", result)).toBe(
      result,
    );
    expect(
      eventReasonKey("server_failed", "readiness_failed", null, result),
    ).toBe("services.eventsReason.instance.readiness_failed_result");
  });

  it("reads nothing without a recorded result", () => {
    for (const unhealthy of [null, undefined, "", UNHEALTHY_WITHOUT_RESULT]) {
      expect(
        healthCheckResult("server_failed", "readiness_failed", unhealthy),
      ).toBeNull();
    }
    expect(healthCheckResult("server_failed", "non_zero_exit", result)).toBe(
      null,
    );
    expect(
      healthCheckResult("postgres_unavailable", "readiness_failed", result),
    ).toBeNull();
  });

  it("knows the API's sentence for no result", () => {
    const rest = readFileSync(
      `${process.cwd()}/../lego/backend/internal/events/rest.go`,
      "utf8",
    );
    expect(rest).toContain(
      `const unhealthyMessage = "${UNHEALTHY_WITHOUT_RESULT}"`,
    );
  });

  it("has its sentence in both locales", () => {
    const key = eventReasonKey(
      "server_failed",
      "readiness_failed",
      null,
      result,
    );
    expect(en).toHaveProperty([key]);
    expect(zh).toHaveProperty([key]);
  });
});

// w10/m780: an evicted instance says so, and why, in Render's words; a cron
// run's eviction keeps the run's sentence.
describe("evictionReason", () => {
  const reason = "Size of ephemeral filesystem exceeded the limit of 1GB.";

  it("reads a server_failed eviction's reason and words it as the instance's", () => {
    expect(evictionReason("server_failed", "evicted", reason)).toBe(reason);
    expect(eventReasonKey("server_failed", "evicted", null, reason)).toBe(
      "services.eventsReason.instance.evicted_reason",
    );
    expect(eventReasonKey("server_failed", "evicted")).toBe(
      "services.eventsReason.instance.evicted",
    );
    expect(eventReasonKey("cron_job_run_ended", "evicted")).toBe(
      "services.eventsReason.evicted",
    );
  });

  it("reads nothing from another event or without a reason", () => {
    for (const r of [null, undefined, ""]) {
      expect(evictionReason("server_failed", "evicted", r)).toBeNull();
    }
    expect(evictionReason("server_failed", "readiness_failed", reason)).toBe(
      null,
    );
    expect(evictionReason("cron_job_run_ended", "evicted", reason)).toBe(null);
  });

  it("has its sentences in every locale", async () => {
    const keys = [
      eventReasonKey("server_failed", "evicted"),
      eventReasonKey("server_failed", "evicted", null, reason),
    ];
    for (const locale of ["de", "en", "es", "ja", "ko", "pt", "ru", "zh"]) {
      const catalog = (await import(`@/features/services/locales/${locale}.ts`))
        .default;
      for (const key of keys) {
        expect(catalog, `${locale} ${key}`).toHaveProperty([key]);
      }
    }
  });
});

// w5/m816: an instance the platform restarted for its failing health check
// says so, with what the check got back, and how the process answered the
// restart; 137 reads as Render's troubleshooting page explains it.
describe("a health-check restart", () => {
  const result = "HTTP health check failed with status code 500";

  it("words the restart, naming the check's result when there is one", () => {
    expect(
      healthCheckResult("server_failed", "health_check_restart", result),
    ).toBe(result);
    expect(
      healthCheckResult(
        "server_failed",
        "health_check_restart",
        UNHEALTHY_WITHOUT_RESULT,
      ),
    ).toBeNull();
    expect(
      eventReasonKey("server_failed", "health_check_restart", null, result),
    ).toBe("services.eventsReason.instance.health_check_restart_result");
    expect(eventReasonKey("server_failed", "health_check_restart")).toBe(
      "services.eventsReason.health_check_restart",
    );
  });

  it("explains 137 and names any other status the restart ended with", () => {
    expect(restartExitKey("server_failed", "health_check_restart", 137)).toBe(
      "services.eventsReason.instance.health_check_restart_137",
    );
    expect(restartExitKey("server_failed", "health_check_restart", 143)).toBe(
      "services.eventsReason.instance.health_check_restart_exit",
    );
    for (const code of [0, null, undefined]) {
      expect(
        restartExitKey("server_failed", "health_check_restart", code),
      ).toBeNull();
    }
    // A crash's status is in its own sentence already.
    expect(restartExitKey("server_failed", "non_zero_exit", 137)).toBeNull();
  });

  it("has its sentences in every locale", async () => {
    const keys = [
      eventReasonKey("server_failed", "health_check_restart"),
      eventReasonKey("server_failed", "health_check_restart", null, result),
      restartExitKey("server_failed", "health_check_restart", 137)!,
      restartExitKey("server_failed", "health_check_restart", 143)!,
    ];
    for (const locale of ["de", "en", "es", "ja", "ko", "pt", "ru", "zh"]) {
      const catalog = (await import(`@/features/services/locales/${locale}.ts`))
        .default;
      for (const key of keys) {
        expect(catalog, `${locale} ${key}`).toHaveProperty([key]);
      }
    }
  });
});

// A service a failed disk restore left stopped is named as that in every
// language, never as a failed health check with a last result.
describe("disk_restore_failed", () => {
  const sentence =
    "Restoring the disk from a snapshot failed, so the service is stopped";

  it("has its own sentence and no health-check result", async () => {
    expect(
      healthCheckResult("server_failed", "disk_restore_failed", sentence),
    ).toBeNull();
    const key = eventReasonKey("server_failed", "disk_restore_failed");
    expect(key).toBe("services.eventsReason.disk_restore_failed");
    for (const locale of ["de", "en", "es", "ja", "ko", "pt", "ru", "zh"]) {
      const catalog = (await import(`@/features/services/locales/${locale}.ts`))
        .default;
      expect(catalog, locale).toHaveProperty([key]);
    }
  });
});

// w4/m431: every reason the API can send has a sentence in every shipped
// language. Read from the Go constants, so a new backend reason without
// dashboard wording fails here rather than rendering a bare title.
describe("autoDeployDisabledReasonKey", () => {
  const audit = readFileSync(
    `${process.cwd()}/../lego/backend/internal/core/audit.go`,
    "utf8",
  );
  const backendReasons = [
    ...audit.matchAll(/^\s*AutoDeployReason[A-Za-z]+\s*=\s*"([^"]+)"/gm),
  ].map(([, value]) => value);

  it("covers exactly the reasons the backend writes", () => {
    expect(backendReasons).toContain("manual_deploy");
    expect([...AUTO_DEPLOY_DISABLED_REASONS].sort()).toEqual(
      [...backendReasons].sort(),
    );
  });

  it("has a sentence for each reason in en and zh, and none for an unknown one", () => {
    for (const reason of AUTO_DEPLOY_DISABLED_REASONS) {
      const key = autoDeployDisabledReasonKey(reason);
      expect(key, reason).not.toBeNull();
      expect(en[key as keyof typeof en], reason).toBeDefined();
      expect(zh[key as keyof typeof zh], reason).toBeDefined();
    }
    expect(autoDeployDisabledReasonKey("some_new_reason")).toBeNull();
    expect(autoDeployDisabledReasonKey(null)).toBeNull();
  });
});

// w38/m1052: a failed one-off job names its exit status, OOM memory limit,
// eviction reason, or 30-day deadline (never cron's 12-hour limit) across all
// 8 shipped locales.
describe("job_run_ended failure reasons (w38/m1052)", () => {
  const evict = "Size of ephemeral filesystem exceeded the limit of 1GB.";

  it("maps all four job_run_ended failure variants to job-specific keys", () => {
    expect(eventReasonKey("job_run_ended", "non_zero_exit")).toBe(
      "services.eventsReason.job.non_zero_exit",
    );
    expect(eventReasonKey("job_run_ended", "oom_killed", "512Mi")).toBe(
      "services.eventsReason.job.oom_killed",
    );
    expect(eventReasonKey("job_run_ended", "oom_killed", null)).toBe(
      "services.eventsReason.job.oom_killed_no_limit",
    );
    expect(evictionReason("job_run_ended", "evicted", evict)).toBe(evict);
    expect(eventReasonKey("job_run_ended", "evicted", null, evict)).toBe(
      "services.eventsReason.job.evicted_reason",
    );
    expect(eventReasonKey("job_run_ended", "evicted")).toBe(
      "services.eventsReason.job.evicted",
    );
    expect(eventReasonKey("job_run_ended", "timed_out")).toBe(
      "services.eventsReason.job.timed_out",
    );
    // Cron runs keep their own 12-hour timeout key.
    expect(eventReasonKey("cron_job_run_ended", "timed_out")).toBe(
      "services.eventsReason.timed_out",
    );
    expect(en["services.eventsReason.job.timed_out"].message).toContain(
      "30-day",
    );
    expect(en["services.eventsReason.job.timed_out"].message).not.toContain(
      "12-hour",
    );
    expect(en["services.eventsReason.timed_out"].message).toContain("12-hour");
  });

  it("reads no eviction reason for job_run_ended without a reason or non-evicted code", () => {
    for (const r of [null, undefined, ""]) {
      expect(evictionReason("job_run_ended", "evicted", r)).toBeNull();
    }
    expect(evictionReason("job_run_ended", "oom_killed", evict)).toBeNull();
  });

  it("has all job_run_ended failure keys in all 8 locales", async () => {
    const keys = [
      eventReasonKey("job_run_ended", "non_zero_exit"),
      eventReasonKey("job_run_ended", "oom_killed", "512Mi"),
      eventReasonKey("job_run_ended", "oom_killed"),
      eventReasonKey("job_run_ended", "evicted"),
      eventReasonKey("job_run_ended", "evicted", null, evict),
      eventReasonKey("job_run_ended", "timed_out"),
    ];
    for (const locale of ["de", "en", "es", "ja", "ko", "pt", "ru", "zh"]) {
      const catalog = (await import(`@/features/services/locales/${locale}.ts`))
        .default;
      for (const key of keys) {
        expect(catalog, `${locale} ${key}`).toHaveProperty([key]);
      }
    }
  });
});
