import type { TranslationEntry } from "@/i18n";

const ko: Record<string, TranslationEntry> = {
  "connectedAgents.title": {
    message: "연결된 에이전트",
    description: "Connected Agents settings card title",
  },
  "connectedAgents.description": {
    message:
      '회원님을 대신하여 작업하도록 승인한 OAuth 클라이언트입니다. 클라이언트를 취소하면 해당 액세스 토큰이 즉시 무효화됩니다. 2026년 12월 24일 또는 그 이전의 승인은 여기에 표시되지 않을 수 있으며, "모두 연결 해제"를 사용하면 함께 종료됩니다.',
    description:
      "Connected Agents settings card description. Hydra does not list some approvals from that date or earlier; Disconnect all is connectedAgents.disconnectAll",
  },
  "connectedAgents.colClient": {
    message: "클라이언트",
    description: "Connected Agents table column: client name",
  },
  "connectedAgents.colScopes": {
    message: "스코프",
    description: "Connected Agents table column: granted scopes",
  },
  "connectedAgents.colGranted": {
    message: "승인일",
    description: "Connected Agents table column: grant date",
  },
  "connectedAgents.emptyTitle": {
    message: "표시할 에이전트가 없습니다",
    description:
      "Connected Agents empty state title: the list is empty, which does not mean nothing has access",
  },
  "connectedAgents.emptyBody": {
    message: "승인한 에이전트와 앱이 여기에 표시됩니다.",
    description: "Connected Agents empty state body",
  },
  "connectedAgents.errorTitle": {
    message: "연결된 에이전트를 불러오지 못했습니다",
    description: "Connected Agents generic error state title",
  },
  "connectedAgents.errorBody": {
    message: "문제가 발생했습니다. 잠시 후 다시 시도하세요.",
    description: "Connected Agents generic error state body",
  },
  "connectedAgents.revoke": {
    message: "취소",
    description: "Connected Agents row revoke confirmation button",
  },
  "connectedAgents.revokeNamed": {
    message: "연결된 에이전트 {name} 취소",
    description:
      "Connected Agents row revoke button aria-label identifying the client",
  },
  "connectedAgents.revokeConfirmTitle": {
    message: '"{name}" 접근 권한을 취소하시겠습니까?',
    description: "Connected Agents revoke confirmation dialog title",
  },
  "connectedAgents.revokeConfirmBody": {
    message:
      "이 클라이언트가 가진 모든 액세스 토큰이 즉시 무효화됩니다. 다시 회원님으로 작업하려면 재승인이 필요합니다.",
    description: "Connected Agents revoke confirmation dialog body",
  },
  "connectedAgents.revokeCancel": {
    message: "취소",
    description: "Connected Agents revoke confirmation dialog cancel button",
  },
  "connectedAgents.revokeSuccess": {
    message: '"{name}" 접근 권한을 취소했습니다',
    description: "Connected Agents revoke success toast",
  },
  "connectedAgents.revokeError": {
    message: '"{name}" 접근 권한을 취소하지 못했습니다',
    description: "Connected Agents revoke failure toast",
  },
  "connectedAgents.disconnectAll": {
    message: "모두 연결 해제",
    description:
      "Connected Agents button, and its confirmation button, that ends every OAuth client's access at once",
  },
  "connectedAgents.disconnectAllConfirmTitle": {
    message: "모든 에이전트와 앱의 연결을 해제할까요?",
    description: "Connected Agents disconnect-all confirmation dialog title",
  },
  "connectedAgents.disconnectAllConfirmBody": {
    message:
      "여기에 표시되지 않은 것을 포함하여 승인한 모든 에이전트와 앱이 즉시 회원님의 계정에 접근할 수 없게 됩니다. 모든 기기에서 bex CLI와 bex 데스크톱 및 모바일 앱에서도 로그아웃됩니다. API 키와 브라우저 세션은 계속 작동합니다.",
    description: "Connected Agents disconnect-all confirmation dialog body",
  },
  "connectedAgents.disconnectAllSuccess": {
    message: "모든 에이전트와 앱의 연결을 해제했습니다",
    description: "Connected Agents disconnect-all success toast",
  },
  "connectedAgents.disconnectAllError": {
    message: "모두 연결 해제하지 못했습니다. 다시 시도하세요.",
    description: "Connected Agents disconnect-all failure toast",
  },
};

export default ko;
