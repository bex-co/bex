const koTeam: Record<string, string> = {
  "team.title": "팀",
  "team.description":
    "이 워크스페이스의 구성원과 각자가 할 수 있는 작업입니다. 이메일로 팀원을 초대하고 역할을 지정하세요. 역할은 모든 리소스에 적용됩니다.",
  "team.searchLabel": "멤버 검색",
  "team.searchPlaceholder": "멤버 검색",
  "team.emptyTitle": "아직 멤버가 없습니다",
  "team.emptyBody":
    "이 워크스페이스에서 협업을 시작하려면 누군가를 초대하세요.",
  "team.noMatchesTitle": "일치하는 결과 없음",
  "team.colMember": "멤버 이메일",
  "team.colRole": "역할",
  "team.invite": "초대",
  "team.inviteTitle": "팀원 초대",
  "team.inviteDescription": "대기 중인 초대는 7일 후 만료됩니다.",
  "team.fieldEmail": "이메일 주소",
  "team.fieldEmailPlaceholder": "sara@example.com, tom@example.com, …",
  "team.fieldEmailInvalid": "올바른 이메일 주소를 입력하세요",
  "team.fieldRole": "역할",
  "team.inviteCancel": "취소",
  "team.inviteSubmit": "초대 보내기",
  "team.inviteErrorPlanTitle": "현재 요금제에서는 이 초대를 보낼 수 없습니다",
  "team.inviteErrorPlanCta": "요금제 변경",
  "team.inviteErrorPlanLimitRole":
    "{plan} 요금제에서는 이 역할을 사용할 수 없습니다. 모든 역할을 사용하려면 업그레이드하세요.",
  "team.roleFor": "{identity}의 역할",
  "team.removeTitle": "팀 멤버를 제거할까요?",
  "team.removeSuccess": "{identity}님을 {workspace}에서 제거했습니다.",
  "team.removeError":
    "죄송합니다. 이 팀 멤버를 제거하지 못했습니다. 다시 시도하시겠어요?",
  "team.lastAdminError": "워크스페이스에는 관리자가 최소 한 명 있어야 합니다.",
  "team.roleChangeTitleSelf": "내 역할을 <b>{role}</b>(으)로 변경",
  "team.roleChangeTitleMember": "이 구성원의 역할을 <b>{role}</b>(으)로 변경",
  "team.roleChangeToAdminSelf":
    "역할을 <a>관리자</a>로 변경하면 워크스페이스의 민감한 정보에 접근할 수 있습니다.",
  "team.roleChangeToAdminMember":
    "이 구성원의 역할을 <a>관리자</a>로 변경하면 이 구성원이 워크스페이스의 민감한 정보에 접근할 수 있습니다.",
  "team.roleChangeDemoteSelf":
    "<a>{role}</a> 역할로는 더 이상 워크스페이스의 민감한 정보에 접근할 수 없습니다.",
  "team.roleChangeNoUndo": "이 작업은 되돌릴 수 없습니다.",
  "team.roleChangeConfirm": "변경",
  "team.lastAdminTitle": "워크스페이스에는 관리자가 최소 한 명 있어야 합니다",
  "team.lastAdminRoleBody":
    "내 역할을 변경하려면 먼저 다른 구성원에게 <b>관리자</b> 역할을 지정하세요.",
  "team.roleChangedSelf": "내 역할이 {role}(으)로 변경되었습니다.",
  "team.roleChangedMember":
    "{identity}님의 {workspace} 역할이 {role}(으)로 변경되었습니다.",
  "team.roleChangeErrorSelf":
    "죄송합니다. 역할을 변경하지 못했습니다. 다시 시도하시겠어요?",
  "team.roleChangeErrorMember":
    "죄송합니다. 이 구성원의 역할을 변경하지 못했습니다. 다시 시도하시겠어요?",
  "team.roleLower.VIEWER": "뷰어",
  "team.roleLower.CONTRIBUTOR": "기여자",
  "team.roleLower.DEVELOPER": "개발자",
  "team.roleLower.ADMIN": "관리자",
  "team.roleLower.BILLING": "결제 담당자",
  "team.roleWithArticle.VIEWER": "뷰어",
  "team.roleWithArticle.CONTRIBUTOR": "기여자",
  "team.roleWithArticle.DEVELOPER": "개발자",
  "team.roleWithArticle.ADMIN": "관리자",
  "team.roleWithArticle.BILLING": "결제 담당자",
  "team.resendInvite": "초대 다시 보내기",
  "team.resendInviteSuccess": "{email}로 초대를 다시 보냈습니다",
  "team.resendInviteError": "초대를 다시 보내지 못했습니다",
  "team.seatUsage": "{used}/{limit}석",
  "team.seatCount_other": "{count}석 사용 중",
  "team.mfaEnabled": "2FA",
  "team.leaveTitle": "워크스페이스를 나갈까요?",
  "team.leaveAction": "워크스페이스 나가기",
  "team.leaveError":
    "죄송합니다. 이 워크스페이스에서 나가지 못했습니다. 다시 시도하시겠어요?",
  "team.you": "나",
  "team.mfaEnabledTooltip": "2단계 인증 사용 중",
  "team.identityUnresolved": "확인 불가",
  "team.identityUnresolvedTooltip":
    "이 멤버의 계정을 조회할 수 없습니다. 관리자가 제거하기 전까지 좌석을 계속 차지합니다.",
  "team.inviteAcceptedAlready": "이미 사용된 초대입니다",
  "team.inviteAcceptExpired": "초대가 만료되었습니다. 새 초대를 요청하세요",
  "team.inviteAcceptError": "초대를 수락하지 못했습니다",
  "team.errorTitle": "팀을 불러오지 못했습니다",
  "team.errorBody":
    "이 워크스페이스의 멤버를 불러오는 중 문제가 발생했습니다. 다시 시도하세요.",
  "team.role.VIEWER": "뷰어",
  "team.role.CONTRIBUTOR": "기여자",
  "team.role.DEVELOPER": "개발자",
  "team.role.ADMIN": "관리자",
  "team.role.BILLING": "결제 담당자",
  "team.twoFactorRequiredNotEnabled": "2단계 인증 필요, 미사용",
  "team.twoFactorRequiredNotEnabledTooltip":
    "이 워크스페이스는 2단계 인증을 요구합니다. 이 멤버는 2FA를 사용 설정하기 전에는 접근할 수 없습니다.",
  "team.fieldEmailRequired": "이메일 주소를 입력하세요",
  "team.inviteSent": "초대를 보냈습니다!",
  "team.inviteErrorTitle": "오류가 발생했습니다.",
  "team.invitePartial": "다음 주소로 초대를 보내지 못했습니다: {emails}",
  "team.inviteFailed":
    "죄송합니다. 초대를 보내지 못했습니다. 다시 시도하시겠어요?",
  "team.inviteAlreadyMembers": "이 사용자는 이미 워크스페이스에 속해 있습니다.",
  "team.hobbyWall":
    "{plan} 요금제로 업그레이드하면 팀원 수 제한 없이 협업할 수 있습니다.",
  "team.inviteSeatLimit":
    "워크스페이스 좌석 한도를 초과했습니다. 업그레이드하거나 이메일 주소를 빼 주세요.",
  "team.invitePaymentInfo":
    "멤버를 초대하기 전에 이 팀의 결제 정보를 추가해 주세요.",
  "team.youSuffix": "(나)",
  "team.rowActions": "{identity} 작업",
  "team.pendingInvite": "대기 중인 초대",
  "team.inviteExpires": "{when} 만료",
  "team.inviteExpired": "{when} 만료됨",
  "team.resetSearch": "검색 초기화",
  "team.inviteSearched": "{email} 초대",
  "team.removeAction": "팀 멤버 제거",
  "team.cancelInviteAction": "초대 취소",
  "team.cancelInviteTitle": "초대를 취소할까요?",
  "team.cancelInviteBody":
    "초대를 취소하면 <b>{email}</b>님은 더 이상 워크스페이스에 참여할 수 없습니다.",
  "team.cancelInviteSuccess":
    "{email}님의 {workspace} 참여 초대를 취소했습니다.",
  "team.cancelInviteError":
    "죄송합니다. 초대를 취소하지 못했습니다. 다시 시도하시겠어요?",
  "team.leaveBody": "이 워크스페이스의 리소스에 더 이상 액세스할 수 없습니다.",
  "team.leaveSuccess": "{workspace}에서 나갔습니다.",
  "team.removeBody":
    "이 멤버는 이 워크스페이스의 리소스에 더 이상 액세스할 수 없습니다.",
  "team.removeKeysBody":
    "<b>{identity}</b>님의 Git 자격 증명이나 API 키를 사용하는 서비스나 워크플로를 반드시 업데이트하세요.",
  "team.lastAdminLeaveBody":
    "워크스페이스를 나가려면 먼저 다른 구성원에게 <b>관리자</b> 역할을 지정하세요.",
  "team.fieldRoleHelp": "<a>멤버 역할</a>에 대해 자세히 알아보세요.",
  "team.roleDescription.VIEWER": "워크스페이스 리소스를 보기만 할 수 있습니다",
  "team.roleDescription.CONTRIBUTOR":
    "기존 리소스에 대한 제한된 관리 권한이 있습니다",
  "team.roleDescription.DEVELOPER":
    "워크스페이스 리소스에 대한 전체 액세스 권한이 있습니다(보호된 환경 제외)",
  "team.roleDescription.ADMIN":
    "모든 워크스페이스 리소스, 설정, 결제에 대한 전체 액세스 권한이 있습니다",
  "team.roleDescription.BILLING":
    "워크스페이스의 청구 및 결제 정보를 관리합니다",
};

export default koTeam;
