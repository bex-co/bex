import { AuthStateScreen } from "@/features/auth/auth-screen";
import { backToStatus } from "./open-page";

export function InvalidDeepLinkScreen() {
  return (
    <AuthStateScreen
      titleKey="deepLink.invalidTitle"
      bodyKey="deepLink.invalidBody"
      actionKey="common.backToStatus"
      onAction={backToStatus}
    />
  );
}
