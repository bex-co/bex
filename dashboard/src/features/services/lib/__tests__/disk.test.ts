import { describe, expect, it } from "vitest";
import { diskMountPathError } from "@/features/services/lib/disk";

describe("diskMountPathError", () => {
  it.each([
    ["", "services.diskMountPathRequired"],
    ["data", "services.diskMountPathAbsolute"],
    [`/${"a".repeat(255)}`, "services.diskMountPathTooLong"],
    ["/", "services.diskMountPathNotRoot"],
    ["/var/data/", "services.diskMountPathNotRoot"],
    ["/data:bad", "services.diskMountPathInvalidChars"],
    ["/data\nfoo", "services.diskMountPathInvalidChars"],
    ["/data\x00foo", "services.diskMountPathInvalidChars"],
    ["/data\x7ffoo", "services.diskMountPathInvalidChars"],
    ["/bex-health/..", "services.diskMountPathNotRoot"],
    ["/..", "services.diskMountPathNotRoot"],
    ["/.", "services.diskMountPathNotRoot"],
    ["/etc/secrets", "services.diskMountPathReserved"],
    ["/etc//secrets", "services.diskMountPathReserved"],
    ["/etc/./secrets", "services.diskMountPathReserved"],
    ["/data/../etc/secrets", "services.diskMountPathReserved"],
    ["/bex-health/.", "services.diskMountPathReserved"],
    ["/var//data", "services.diskMountPathNotCanonical"],
    ["/var/./data", "services.diskMountPathNotCanonical"],
    ["/var/a/../data", "services.diskMountPathNotCanonical"],
  ] as const)("rejects %j with %s", (mountPath, reason) => {
    expect(diskMountPathError(mountPath)).toBe(reason);
  });

  it.each([
    "/var/data",
    "/etc/secrets/sub",
    "/opt/render/project/src/uploads",
    "/var/.hidden",
    "/var/a..b",
  ])("accepts valid canonical path %j", (mountPath) => {
    expect(diskMountPathError(mountPath)).toBeNull();
  });
});
