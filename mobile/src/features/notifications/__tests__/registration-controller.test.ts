import {
  NotificationRegistrationController,
  type DeviceSubscriptionClient,
  type NotificationNativeAdapter,
  type PermissionState,
} from "../registration-controller";

class Native implements NotificationNativeAdapter {
  current: PermissionState = "undetermined";
  requested: PermissionState = "granted";
  calls: string[] = [];
  async permission() {
    this.calls.push("permission");
    return this.current;
  }
  async requestPermission() {
    this.calls.push("request");
    return this.requested;
  }
  async ensureAndroidChannel() {
    this.calls.push("channel");
  }
  async expoToken(projectId: string) {
    this.calls.push(`token:${projectId}`);
    return "ExponentPushToken[token]";
  }
}

class Subscriptions implements DeviceSubscriptionClient {
  calls: string[] = [];
  available = true;
  registerError?: Error;
  unregisterError?: Error;
  async list() {
    this.calls.push("list");
    return { available: this.available };
  }
  async register(input: { deviceId: string; sessionId: string }) {
    this.calls.push(`register:${input.deviceId}:${input.sessionId}`);
    if (this.registerError) throw this.registerError;
  }
  async unregister(deviceId: string) {
    this.calls.push(`unregister:${deviceId}`);
    if (this.unregisterError) throw this.unregisterError;
  }
}

function setup(projectId: string | null = "project-1") {
  const native = new Native();
  const subscriptions = new Subscriptions();
  /** What each registration said before it read the token. */
  const optIns: boolean[] = [];
  const access = { ready: true };
  let enabled = false;
  const controller = new NotificationRegistrationController(
    projectId,
    "ios",
    native,
    subscriptions,
    async () => "11111111-1111-4111-8111-111111111111",
    {
      wasEnabled: async () => enabled,
      setEnabled: async (value) => {
        enabled = value;
      },
    },
    () => true,
    () => access.ready,
    () => {},
    () => ({
      subject: "identity-1",
      sessionId: "session-1",
      workspaceId: "tea-1",
    }),
    async (register) => {
      const registered = await register(async (optIn) => {
        optIns.push(optIn);
        native.calls.push("before token");
      });
      // Lost during a registration, it is back when the turn ends.
      access.ready = true;
      return registered;
    },
  );
  return {
    controller,
    native,
    subscriptions,
    optIns,
    access,
    setEnabled: (value: boolean) => {
      enabled = value;
    },
    isEnabled: () => enabled,
  };
}

describe("NotificationRegistrationController", () => {
  it("never requests permission during passive inspection", async () => {
    const { controller, native } = setup();
    await controller.inspectAndRepair();
    expect(controller.state).toBe("disabled");
    expect(native.calls).toEqual(["permission"]);
  });

  it("does not register from ambient OS permission before the in-app gesture", async () => {
    const { controller, native, subscriptions } = setup();
    native.current = "granted";
    await controller.inspectAndRepair();
    expect(controller.state).toBe("disabled");
    expect(subscriptions.calls).toEqual(["list"]);
  });

  it("requests from the user action and creates the channel before the token", async () => {
    const { controller, native, subscriptions } = setup();
    await controller.enableFromUserGesture();
    expect(controller.state).toBe("enabled");
    expect(native.calls).toEqual([
      "channel",
      "request",
      "channel",
      "before token",
      "token:project-1",
    ]);
    expect(subscriptions.calls).toEqual([
      "list",
      "register:11111111-1111-4111-8111-111111111111:session-1",
    ]);
  });

  it("reports denied, revoked, and unconfigured honestly", async () => {
    const denied = setup();
    denied.native.requested = "denied";
    await denied.controller.enableFromUserGesture();
    expect(denied.controller.state).toBe("denied");
    denied.native.current = "denied";
    denied.setEnabled(true);
    await denied.controller.inspectAndRepair();
    expect(denied.controller.state).toBe("revoked");
    const unconfigured = setup(null);
    await unconfigured.controller.enableFromUserGesture();
    expect(unconfigured.controller.state).toBe("unconfigured");
    expect(unconfigured.native.calls).toEqual([]);
  });

  it("stops before OS permission and token APIs when server push is unavailable", async () => {
    const inspected = setup();
    inspected.subscriptions.available = false;
    await inspected.controller.inspectAndRepair();
    expect(inspected.controller.state).toBe("unavailable");
    expect(inspected.native.calls).toEqual([]);
    expect(inspected.subscriptions.calls).toEqual(["list"]);

    const enabled = setup();
    enabled.subscriptions.available = false;
    await enabled.controller.enableFromUserGesture();
    expect(enabled.controller.state).toBe("unavailable");
    expect(enabled.native.calls).toEqual([]);
    expect(enabled.subscriptions.calls).toEqual(["list"]);
  });

  it("repairs a rotated token best-effort while signed in and opted in", async () => {
    const { controller, native, subscriptions, setEnabled } = setup();
    setEnabled(true);
    native.current = "granted";
    await controller.repairAfterTokenRotation();
    expect(subscriptions.calls).toEqual([
      "list",
      "register:11111111-1111-4111-8111-111111111111:session-1",
    ]);
  });

  it("does not take the token a registration asked for as a new one", async () => {
    const { controller, native, subscriptions, setEnabled } = setup();
    setEnabled(true);
    native.current = "granted";
    const read = native.expoToken.bind(native);
    let repaired: Promise<void> | undefined;
    native.expoToken = async (projectId) => {
      repaired ??= controller.repairAfterTokenRotation();
      return read(projectId);
    };
    await controller.inspectAndRepair();
    await repaired;
    expect(subscriptions.calls.length).toBe(2);
    await controller.repairAfterTokenRotation();
    expect(subscriptions.calls.length).toBe(4);
  });

  it("keeps alerts off when they could not be turned on", async () => {
    const { controller, native, subscriptions, optIns, isEnabled } = setup();
    subscriptions.registerError = new Error("PUSH_DEVICE_SUBJECT_LIMIT");
    await controller.enableFromUserGesture();
    expect(controller.state).toBe("error");
    expect(isEnabled()).toBe(false);
    native.current = "granted";
    await controller.inspectAndRepair();
    expect(controller.state).toBe("disabled");

    subscriptions.registerError = undefined;
    await controller.enableFromUserGesture();
    expect(controller.state).toBe("enabled");
    // No longer the first time.
    await controller.enableFromUserGesture();
    await controller.inspectAndRepair();
    expect(optIns).toEqual([true, true, false, false]);
  });

  it("does not say enabled for a registration that access cut off", async () => {
    const { controller, native, subscriptions, access } = setup();
    native.expoToken = async () => {
      access.ready = false;
      return "ExponentPushToken[token]";
    };
    await controller.enableFromUserGesture();
    expect(subscriptions.calls).toEqual(["list"]);
    expect(controller.state).toBe("enabling");
  });

  it("registers the captured session", async () => {
    const { controller, subscriptions } = setup();
    await controller.enableFromUserGesture();
    expect(subscriptions.calls.at(-1)).toBe(
      "register:11111111-1111-4111-8111-111111111111:session-1",
    );
  });

  it("keeps the local preference enabled when the remote unregister fails", async () => {
    const { controller, subscriptions, setEnabled, isEnabled } = setup();
    setEnabled(true);
    subscriptions.unregisterError = new Error("offline");
    let failed = false;
    try {
      await controller.unregisterCurrent();
    } catch {
      failed = true;
    }
    expect(failed).toBe(true);
    // A failed remote unregister must not flip local state to "disabled": that
    // would strand the server-side device row bound to this subject forever,
    // since inspectAndRepair only ever re-registers when wasEnabled() is true.
    expect(controller.state).not.toBe("disabled");
    expect(isEnabled()).toBe(true);
  });

  it("disables locally once the remote unregister succeeds", async () => {
    const { controller, subscriptions, setEnabled, isEnabled } = setup();
    setEnabled(true);
    await controller.unregisterCurrent();
    expect(controller.state).toBe("disabled");
    expect(isEnabled()).toBe(false);
    expect(subscriptions.calls).toEqual([
      "unregister:11111111-1111-4111-8111-111111111111",
    ]);
  });
  it("does not register after disposal during token lookup", async () => {
    const { controller, native, subscriptions, isEnabled } = setup();
    let release: (value: string) => void = () => undefined;
    let started: () => void = () => undefined;
    const waiting = new Promise<void>((resolve) => {
      started = resolve;
    });
    native.expoToken = async () => {
      started();
      return new Promise<string>((resolve) => {
        release = resolve;
      });
    };
    const enabling = controller.enableFromUserGesture();
    await waiting;
    controller.dispose();
    release("ExponentPushToken[late]");
    await enabling;
    expect(subscriptions.calls).toEqual(["list"]);
    expect(isEnabled()).toBe(false);
  });

  it("does not publish enabled state from a late registration result", async () => {
    const { controller, subscriptions, isEnabled } = setup();
    let release: () => void = () => undefined;
    let started: () => void = () => undefined;
    const waiting = new Promise<void>((resolve) => {
      started = resolve;
    });
    subscriptions.register = async () => {
      started();
      await new Promise<void>((resolve) => {
        release = resolve;
      });
    };
    const enabling = controller.enableFromUserGesture();
    await waiting;
    controller.dispose();
    release();
    await enabling;
    expect(controller.state).toBe("enabling");
    // The phone is registered, so the account's next start says so.
    expect(isEnabled()).toBe(true);
  });
});
