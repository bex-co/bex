const ko: Record<string, string> = {
  "connectedAgents.title": "연결된 에이전트",
  "connectedAgents.description":
    '회원님을 대신하여 작업하도록 승인한 OAuth 클라이언트입니다. 클라이언트를 취소하면 해당 액세스 토큰이 즉시 무효화됩니다. 2026년 12월 24일 또는 그 이전의 승인은 여기에 표시되지 않을 수 있으며, "모두 연결 해제"를 사용하면 함께 종료됩니다.',
  "connectedAgents.colClient": "클라이언트",
  "connectedAgents.colScopes": "스코프",
  "connectedAgents.colGranted": "승인일",
  "connectedAgents.emptyTitle": "표시할 에이전트가 없습니다",
  "connectedAgents.emptyBody": "승인한 에이전트와 앱이 여기에 표시됩니다.",
  "connectedAgents.errorTitle": "연결된 에이전트를 불러오지 못했습니다",
  "connectedAgents.errorBody": "문제가 발생했습니다. 잠시 후 다시 시도하세요.",
  "connectedAgents.revoke": "취소",
  "connectedAgents.revokeNamed": "연결된 에이전트 {name} 취소",
  "connectedAgents.revokeConfirmTitle":
    '"{name}" 접근 권한을 취소하시겠습니까?',
  "connectedAgents.revokeConfirmBody":
    "이 클라이언트가 가진 모든 액세스 토큰이 즉시 무효화됩니다. 다시 회원님으로 작업하려면 재승인이 필요합니다.",
  "connectedAgents.revokeCancel": "취소",
  "connectedAgents.revokeSuccess": '"{name}" 접근 권한을 취소했습니다',
  "connectedAgents.revokeError": '"{name}" 접근 권한을 취소하지 못했습니다',
  "connectedAgents.disconnectAll": "모두 연결 해제",
  "connectedAgents.disconnectAllConfirmTitle":
    "모든 에이전트와 앱의 연결을 해제할까요?",
  "connectedAgents.disconnectAllConfirmBody":
    "여기에 표시되지 않은 것을 포함하여 승인한 모든 에이전트와 앱이 즉시 회원님의 계정에 접근할 수 없게 됩니다. 모든 기기에서 bex CLI와 bex 데스크톱 및 모바일 앱에서도 로그아웃됩니다. API 키와 브라우저 세션은 계속 작동합니다.",
  "connectedAgents.disconnectAllSuccess":
    "모든 에이전트와 앱의 연결을 해제했습니다",
  "connectedAgents.disconnectAllError":
    "모두 연결 해제하지 못했습니다. 다시 시도하세요.",
};

export default ko;
