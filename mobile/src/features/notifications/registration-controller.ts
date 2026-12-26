import { withinTimeLimit } from "../../common/time-limit";
import type { SessionAlerts } from "./session-alerts";

export type NotificationRegistrationState =
  | "checking"
  | "unconfigured"
  | "unavailable"
  | "disabled"
  | "denied"
  | "revoked"
  | "enabling"
  | "enabled"
  | "offline"
  | "error";

export type PermissionState = "granted" | "denied" | "undetermined";

export interface NotificationNativeAdapter {
  permission(): Promise<PermissionState>;
  requestPermission(): Promise<PermissionState>;
  ensureAndroidChannel(): Promise<void>;
  expoToken(projectId: string): Promise<string>;
}

export interface DeviceSubscriptionClient {
  /** Reports whether the server has push delivery configured (availability
   * gate). The registered-device list is not consumed by the client. */
  list(): Promise<{ available: boolean }>;
  register(input: {
    deviceId: string;
    sessionId: string;
    provider: "expo";
    platform: "ios" | "android";
    token: string;
  }): Promise<void>;
  unregister(deviceId: string): Promise<void>;
}

export type NotificationBinding = {
  subject: string;
  sessionId: string;
  workspaceId: string;
};

export interface RegistrationPreference {
  wasEnabled(): Promise<boolean>;
  setEnabled(value: boolean): Promise<void>;
}

/**
 * What an Enable asked the system, until a controller has dealt with the
 * answer. The app is not active while the system's dialog is shown, which ends
 * the controller that asked: the next one of the same workspace and session
 * goes on with that Enable.
 */
export type PermissionRequest = { answer: Promise<PermissionState> | null };

export class NotificationRegistrationController {
  state: NotificationRegistrationState = "checking";
  private active = true;
  private registering = false;
  private optOuts = 0;

  constructor(
    private readonly projectId: string | null,
    private readonly platform: "ios" | "android",
    private readonly native: NotificationNativeAdapter,
    private readonly subscriptions: DeviceSubscriptionClient,
    private readonly installationId: () => Promise<string>,
    private readonly preference: RegistrationPreference,
    private readonly online: () => boolean,
    private readonly signedIn: () => boolean,
    private readonly onState: (
      state: NotificationRegistrationState,
    ) => void = () => {},
    private readonly binding: () => NotificationBinding = () => ({
      subject: "test-subject",
      sessionId: "test-session",
      workspaceId: "test-workspace",
    }),
    /**
     * Registrations and opt-outs of this phone, one at a time: those of an
     * earlier controller or session too.
     */
    private readonly alerts: Pick<SessionAlerts, "register" | "unregister">,
    private readonly request: PermissionRequest = { answer: null },
  ) {}

  async inspectAndRepair(): Promise<void> {
    if (!this.projectId) return this.setState("unconfigured");
    if (!this.current() || !this.online()) return this.setState("offline");
    const current = this.untilOptOut();
    const { answer } = this.request;
    if (answer) {
      this.setState("enabling");
      // The system's settings have the last word: they may have been changed
      // since, and Android loses the answer if it builds the app's screen anew.
      const permission = withinTimeLimit(() => answer)
        .catch(() => undefined)
        .then(() => this.native.permission());
      return this.finishEnable(permission, current);
    }
    if (!(await this.pushAvailable(current))) return;
    const permission = await this.native.permission();
    if (!current()) return;
    const wasEnabled = await this.preference.wasEnabled();
    if (!current()) return;
    if (permission === "undetermined") return this.setState("disabled");
    if (permission === "denied") {
      return this.setState(wasEnabled ? "revoked" : "denied");
    }
    if (!wasEnabled) return this.setState("disabled");
    await this.registerCurrent(current);
  }

  async enableFromUserGesture(): Promise<void> {
    if (!this.projectId) return this.setState("unconfigured");
    this.setState("enabling");
    try {
      if (!this.current() || !this.online()) return this.setState("offline");
      const current = this.untilOptOut();
      if (!(await this.pushAvailable(current))) return;
      await this.native.ensureAndroidChannel();
      if (!current()) return;
      this.request.answer = this.native.requestPermission();
      await this.finishEnable(this.request.answer, current);
    } catch {
      this.setState("error");
    }
  }

  async repairAfterTokenRotation(): Promise<void> {
    // A registration reads the token, which the system reports as a new one too.
    if (this.registering || !this.current() || !this.online()) return;
    const current = this.untilOptOut();
    try {
      if ((await this.native.permission()) !== "granted" || !current()) return;
      if (!(await this.preference.wasEnabled()) || !current()) return;
      if (!(await this.pushAvailable(current))) return;
      await this.registerCurrent(current);
    } catch {
      // Rotation repair is deliberately best-effort; reconnect also repairs.
    }
  }

  async unregisterCurrent(): Promise<void> {
    // Remote unregister must succeed before the local preference flips: doing it
    // the other way round leaves the server-side device row bound to this
    // subject forever on a failure, while the local "disabled" state makes
    // inspectAndRepair refuse to ever re-register it (w4/029.md #15).
    if (!this.current()) return;
    this.optOuts += 1;
    this.request.answer = null;
    await this.alerts.unregister(async () => {
      if (!this.current()) return;
      const deviceId = await this.installationId();
      if (!this.current()) return;
      await this.subscriptions.unregister(deviceId);
      // The account's choice, whatever became of this workspace meanwhile.
      await this.preference.setEnabled(false).catch(() => undefined);
      if (this.current()) this.setState("disabled");
    });
  }

  dispose(): void {
    this.active = false;
  }

  private async finishEnable(
    answer: Promise<PermissionState>,
    current: () => boolean,
  ): Promise<void> {
    const permission = await answer.finally(() => {
      // Else it is left to the next controller.
      if (current()) this.request.answer = null;
    });
    if (!current()) return;
    if (permission !== "granted") {
      return this.setState(permission === "denied" ? "denied" : "disabled");
    }
    await this.registerCurrent(current, true);
  }

  /** `asked`: the person tapped Enable, so alerts may have been off. */
  private async registerCurrent(
    current: () => boolean,
    asked = false,
  ): Promise<void> {
    if (!this.projectId || !current()) return;
    const binding = this.binding();
    const projectId = this.projectId;
    this.registering = true;
    const registered = await this.alerts
      .register(async (beforeToken) => {
        if (!current()) return false;
        // Read in the turn: an opt-out may have had the one before.
        const wasEnabled = await this.preference.wasEnabled();
        if (!current()) return false;
        if (!wasEnabled && !asked) {
          this.setState("disabled");
          return false;
        }
        await this.native.ensureAndroidChannel();
        if (!current()) return false;
        await beforeToken(!wasEnabled);
        const token = await this.native.expoToken(projectId);
        if (!current()) return false;
        const deviceId = await this.installationId();
        if (!current()) return false;
        await this.subscriptions.register({
          deviceId,
          sessionId: binding.sessionId,
          provider: "expo",
          platform: this.platform,
          token,
        });
        // The account's choice, whatever became of this workspace meanwhile.
        await this.preference.setEnabled(true);
        return true;
      })
      .finally(() => {
        this.registering = false;
      });
    if (registered && current()) this.setState("enabled");
  }

  private async pushAvailable(current: () => boolean): Promise<boolean> {
    const availability = await this.subscriptions.list();
    if (!current()) return false;
    if (availability.available) return true;
    this.setState("unavailable");
    return false;
  }

  private current(): boolean {
    return this.active && this.signedIn();
  }

  /** `current`, for work that a Disable tapped after this call ends. */
  private untilOptOut(): () => boolean {
    const { optOuts } = this;
    return () => this.current() && this.optOuts === optOuts;
  }

  private setState(state: NotificationRegistrationState): void {
    if (!this.active) return;
    this.state = state;
    this.onState(state);
  }
}
