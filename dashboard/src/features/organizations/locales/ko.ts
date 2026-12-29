const koOrganizations: Record<string, string> = {
  "organizations.switcherOrganization": "조직",
  "organizations.navLabel": "조직 페이지",
  "organizations.navWorkspaces": "워크스페이스",
  "organizations.navMembers": "멤버",
  "organizations.navSettings": "설정",
  "organizations.untitled": "조직",
  "organizations.workspacesTitle": "조직 워크스페이스",
  "organizations.membersTitle": "조직 멤버",
  "organizations.settingsTitle": "조직 설정",
  "organizations.workspacesDescription":
    "조직에는 워크스페이스를 무제한으로 둘 수 있으며, 각 워크스페이스는 추가 비용 없이 조직의 플랜을 사용합니다.",
  "organizations.membersDescription":
    "소유자는 조직을 관리하고, 멤버는 조직의 워크스페이스에 참여하며, 게스트는 하나의 워크스페이스에만 접근합니다.",
  "organizations.settingsDescription": "조직의 이름과 감사 로그입니다.",
  "organizations.roleOwner": "소유자",
  "organizations.roleMember": "멤버",
  "organizations.roleGuest": "게스트",
  "organizations.notFoundTitle": "조직을 찾을 수 없습니다",
  "organizations.notFoundBody": "존재하지 않거나, 이 조직의 멤버가 아닙니다.",
  "organizations.errorTitle": "조직을 불러오지 못했습니다",
  "organizations.errorBody": "잠시 후 다시 시도하세요.",

  "organizations.workspacesCardTitle": "워크스페이스",
  "organizations.workspacesCardDescription":
    "모든 멤버가 공개 워크스페이스에 참여할 수 있습니다. 초대 전용 워크스페이스는 관리자의 초대가 필요합니다.",
  "organizations.colWorkspace": "워크스페이스",
  "organizations.colPrivacy": "공개 범위",
  "organizations.primary": "기본",
  "organizations.workspacesEmptyTitle": "표시할 워크스페이스가 없습니다",
  "organizations.workspacesEmptyBody":
    "이 조직에서 볼 수 있는 워크스페이스가 여기에 표시됩니다.",
  "organizations.open": "열기",
  "organizations.join": "참여",
  "organizations.joinAsAdmin": "관리자로 참여",
  "organizations.joined": "{workspace}에 참여했습니다.",
  "organizations.joinedAsAdmin": "이제 {workspace}의 관리자입니다.",
  "organizations.joinFailed": "{workspace}에 참여하지 못했습니다.",
  "organizations.newWorkspace": "새 워크스페이스",
  "organizations.createDescription":
    "첫 번째 관리자가 되며 바로 서비스를 만들 수 있습니다.",
  "organizations.fieldName": "이름",
  "organizations.fieldOrganization": "조직",
  "organizations.fieldPrivacy": "공개 범위",
  "organizations.planIncluded": "조직 플랜에 포함됨",
  "organizations.planIncludedDetail": "{plan} 플랜, 추가 비용 없음",
  "organizations.createSubmit": "워크스페이스 만들기",
  "organizations.createOwnerOnlyTitle":
    "소유자만 워크스페이스를 만들 수 있습니다",
  "organizations.createOwnerOnlyBody":
    "조직 소유자에게 이 조직의 워크스페이스 생성을 요청하세요.",
  "organizations.backToWorkspaces": "워크스페이스로 돌아가기",
  "organizations.cancel": "취소",
  "organizations.workspaceCreated": "{workspace}을(를) 만들었습니다.",
  "organizations.createFailed": "워크스페이스를 만들지 못했습니다.",

  "organizations.membersCardTitle": "멤버",
  "organizations.membersCardDescription":
    "조직의 모든 사람과 그들의 조직 역할입니다. 워크스페이스 역할은 각 워크스페이스에서 설정합니다.",
  "organizations.colMemberEmail": "멤버 이메일",
  "organizations.colWorkspaces": "워크스페이스",
  "organizations.removeTitle": "이 멤버를 제거할까요?",
  "organizations.removed": "{identity}님을 이 조직에서 제거했습니다.",
  "organizations.removeFailed":
    "{identity}님을 이 조직에서 제거하지 못했습니다. 다시 시도하시겠어요?",
  "organizations.roleChanged": "{identity}의 역할이 이제 {role}입니다.",
  "organizations.roleChangeFailed": "역할을 변경하지 못했습니다.",
  "organizations.membersForbiddenTitle":
    "게스트에게는 멤버 목록이 표시되지 않습니다",
  "organizations.membersForbiddenBody":
    "조직의 소유자와 멤버만 조직에 누가 속해 있는지 볼 수 있습니다.",
  "organizations.membersErrorTitle": "멤버를 불러오지 못했습니다",
  "organizations.invite": "초대",
  "organizations.inviteTitle": "{organization}에 팀원 초대",
  "organizations.inviteDescription": "대기 중인 초대는 7일 후 만료됩니다.",
  "organizations.fieldEmail": "이메일 주소",
  "organizations.fieldEmailInvalid": "올바른 이메일 주소를 입력하세요",
  "organizations.inviteSubmit": "초대 보내기",
  "organizations.inviteFailed":
    "죄송합니다. 초대를 보내지 못했습니다. 다시 시도하시겠어요?",
  "organizations.pendingTitle": "대기 중인 초대",
  "organizations.colEmail": "이메일",

  "organizations.nameTitle": "조직 이름",
  "organizations.nameDescription":
    "조직의 모든 사람에게 워크스페이스 드롭다운에 표시됩니다.",
  "organizations.nameSaved": "조직 이름을 {name}(으)로 변경했습니다.",
  "organizations.renameFailed": "조직 이름을 변경하지 못했습니다.",
  "organizations.nameOwnerOnly": "소유자만 조직 이름을 변경할 수 있습니다.",
  "organizations.nameEdit": "조직 이름 편집",
  "organizations.auditTitle": "감사 로그",
  "organizations.auditDescription":
    "멤버, 워크스페이스, 설정 등 조직 자체의 이벤트를 CSV로 내보냅니다. 이 이벤트는 어떤 워크스페이스 로그에도 없으며, 한 번에 최대 {days}일까지 내보낼 수 있습니다.",

  "organizations.errorNotFound":
    "이 조직이 존재하지 않거나, 이 조직의 멤버가 아닙니다.",
  "organizations.errorForbidden": "이 조직에서 해당 작업을 할 권한이 없습니다.",
  "organizations.errorLastOwner":
    "조직에는 소유자가 최소 한 명 있어야 합니다. 먼저 다른 사람을 소유자로 지정하세요.",
  "organizations.errorMemberLastAdmin":
    "{workspace}의 마지막 관리자입니다. 먼저 다른 사람을 관리자로 지정하세요.",
  "organizations.errorAlreadyMember": "이 사람은 이미 조직에 속해 있습니다.",
  "organizations.errorGuestSingleWorkspace":
    "게스트는 조직의 워크스페이스 하나에만 속합니다. 더 많은 워크스페이스에 추가하려면 멤버로 지정하세요.",
  "organizations.errorOwnRole":
    "자신의 조직 역할은 변경할 수 없습니다. 다른 소유자에게 변경을 요청하세요.",
  "organizations.errorRemoveSelf": "자신을 조직에서 제거할 수 없습니다.",
  "organizations.errorInvalidPrivacy": "공개 또는 초대 전용을 선택하세요.",
  "organizations.securityTitle": "보안",
  "organizations.securityDescription":
    "이 조직의 모든 멤버에 대한 추가 보안 조치를 구성합니다.",
  "organizations.securityOwnerOnly": "소유자만 이 설정을 변경할 수 있습니다.",
  "organizations.securityEdit": "편집",
  "organizations.securitySave": "저장",
  "organizations.loginMethodTitle": "로그인 방법 강제",
  "organizations.loginMethodDescription":
    "멤버가 선택한 방법 중 하나로 로그인하도록 요구합니다.",
  "organizations.loginMethodsLabel": "로그인 방법",
  "organizations.loginMethodOptionPassword": "이메일 및 비밀번호",
  "organizations.loginMethodOptionGoogle": "Google로 로그인",
  "organizations.loginMethodLabelNone": "사용 설정된 모든 로그인 방법",
  "organizations.loginMethodLabelPassword": "이메일 및 비밀번호",
  "organizations.loginMethodLabelGoogle": "Google",
  "organizations.loginMethodLabelPasswordGoogle": "비밀번호 또는 Google",
  "organizations.loginMethodRequireTitle": "{label} 로그인 요구",
  "organizations.loginMethodRequireImpact":
    "{label} 로그인을 요구하면 일부 멤버가 조직에 대한 접근 권한을 잃게 됩니다.",
  "organizations.loginMethodRequireImpactKeys":
    "해당 멤버의 API 키도 비활성화되어, 이 키에 의존하는 서비스가 중단됩니다.",
  "organizations.loginMethodRequireNoImpact":
    "조직의 멤버는 {label} 로그인을 사용해야 합니다.",
  "organizations.loginMethodImpactSummary": "요약",
  "organizations.loginMethodImpactMembersTab": "멤버({total})",
  "organizations.loginMethodImpactApiKeysTab": "API 키({total})",
  "organizations.loginMethodImpactSshKeysTab": "SSH 키({total})",
  "organizations.loginMethodImpactHeading": "{label} 로그인 강제의 영향",
  "organizations.loginMethodImpactReauth": "멤버는 SSO로 다시 인증해야 합니다",
  "organizations.loginMethodImpactApiKeys":
    "API 키가 <critical>비활성화됩니다</critical>",
  "organizations.loginMethodImpactSshKeys":
    "SSH 키가 <critical>비활성화됩니다</critical>",
  "organizations.loginMethodImpactKeysWarning":
    "이 API 키를 사용하는 API 호출은 키가 비활성화된 동안 실패합니다.",
  "organizations.loginMethodImpactMembersIntro":
    "이 멤버들은 조직과 그 리소스에 접근하려면 SSO로 다시 인증해야 합니다.",
  "organizations.loginMethodImpactApiKeysIntro":
    "이 API 키는 소유자가 SSO로 다시 인증할 때까지 <critical>비활성화됩니다</critical>.",
  "organizations.loginMethodImpactSshKeysIntro":
    "이 SSH 키는 소유자가 필수 방법으로 로그인한 후 다시 추가할 때까지 <critical>비활성화됩니다</critical>.",
  "organizations.loginMethodImpactColEmail": "이메일",
  "organizations.loginMethodImpactColApiKeyOwner": "API 키 소유자",
  "organizations.loginMethodImpactColSshKeyOwner": "SSH 키 소유자",
  "organizations.loginMethodImpactColLastUsed": "마지막 사용",
  "organizations.loginMethodImpactColKeyName": "이름",
  "organizations.sudoPrompt": "확인하려면 아래에 {phrase}을(를) 입력하세요.",
  "organizations.loginMethodAllowAnyTitle": "모든 로그인 방법 허용",
  "organizations.loginMethodAllowAnyBody":
    "조직의 멤버는 더 이상 {label} 로그인을 사용하지 않아도 됩니다.",
  "organizations.securityCloseModal": "대화 상자 닫기",
  "organizations.loginMethodSignInTitle": "{label}로 로그인",
  "organizations.loginMethodSignInBody":
    "{label}로 로그인하기 전에는 조직에 싱글 사인온을 요구할 수 없습니다.",
  "organizations.loginMethodRequiredToast": "이제 {label} 로그인이 필수입니다.",
  "organizations.loginMethodNoLongerRequiredToast":
    "{label} 로그인이 더 이상 필수가 아닙니다.",
  "organizations.loginMethodError":
    "조직의 필수 인증 방법을 업데이트하지 못했습니다. 다시 시도하시겠습니까?",
  "organizations.loginMethodErrorOwnerNotSignedIn":
    "이 조직에 {label} 로그인을 요구하기 전에 먼저 해당 방법으로 로그인하세요. 그렇지 않으면 본인도 접근할 수 없게 됩니다.",
  "organizations.loginMethodErrorUnavailable":
    "로그인 방법 강제를 사용할 수 없습니다. 이 설치에서는 멤버의 로그인 방식을 확인할 수 없습니다.",
  "organizations.loginMethodErrorPlan":
    "조직의 요금제에 로그인 방법 강제가 포함되어 있지 않습니다.",
  "organizations.twoFactorTitle": "2단계 인증(2FA) 강제",
  "organizations.twoFactorDescription":
    "멤버가 두 번째 인증 수단으로 로그인해야 하는지 선택합니다.",
  "organizations.twoFactorSelectLabel": "2단계 인증 요구",
  "organizations.twoFactorSelectPlaceholder": "옵션 선택",
  "organizations.twoFactorChoiceNone": "2FA 강제 안 함",
  "organizations.twoFactorChoiceEveryone": "모든 사용자에게 2FA 강제",
  "organizations.twoFactorEnforceTitle": "2단계 인증 강제",
  "organizations.twoFactorEnforceBody":
    "멤버는 2단계 인증을 켤 때까지 조직과 그 리소스에 대한 접근 권한을 잃습니다.",
  "organizations.twoFactorNeededTitle": "2단계 인증을 켜지 않았습니다",
  "organizations.twoFactorNeededBody":
    "직접 2단계 인증을 켜기 전에는 조직에 2단계 인증을 요구할 수 없습니다.",
  "organizations.twoFactorEnforcedToast": "이제 2단계 인증을 강제합니다.",
  "organizations.twoFactorAllowedToast":
    "이제 2단계 인증 없이 로그인할 수 있습니다.",
  "organizations.twoFactorError":
    "조직의 2단계 인증 설정을 업데이트하지 못했습니다. 다시 시도하시겠습니까?",
  "organizations.auditNoPermission": "이 작업을 수행할 권한이 없습니다.",
  "organizations.auditKeysTitle": "감사 로그 API 키",
  "organizations.auditKeysDescription":
    "이 조직과 모든 워크스페이스의 감사 로그를 읽기 전용으로 볼 수 있는 API 키를 만드세요.",
  "organizations.auditKeysCreate": "API 키 만들기",
  "organizations.auditKeysNoPermission":
    "이 조직의 API 키를 관리할 권한이 없습니다.",
  "organizations.auditKeysLoading": "API 키를 불러오는 중…",
  "organizations.auditKeysLoadFailed": "조직의 API 키를 불러올 수 없습니다.",
  "organizations.auditKeysRetry": "다시 시도",
  "organizations.auditKeysEmpty": "발급된 API 키가 없습니다.",
  "organizations.auditKeysColName": "이름",
  "organizations.auditKeysColKey": "키",
  "organizations.auditKeysColCreated": "생성일",
  "organizations.auditKeysColLastUsed": "마지막 사용",
  "organizations.auditKeysNeverUsed": "사용 안 함",
  "organizations.auditKeysActions": "{label} 작업",
  "organizations.auditKeysRevoke": "취소",
  "organizations.auditKeysRevokeTitle": "API 키 취소",
  "organizations.auditKeysRevokeBody":
    "“{label}” 키는 더 이상 조직의 감사 로그에 접근할 수 없습니다.",
  "organizations.auditKeysRevokeCancel": "닫기",
  "organizations.auditKeysRevokeConfirm": "API 키 취소",
  "organizations.auditKeysRevokeFailed":
    "API 키를 취소할 수 없습니다. 다시 시도하세요.",
  "organizations.auditKeysCreateTitle": "API 키 만들기",
  "organizations.auditKeysCreatedTitle": "API 키가 만들어졌습니다",
  "organizations.auditKeysCreateHint":
    "API 키에 “agent”나 “laptop”처럼 고유한 이름을 지정하세요.",
  "organizations.auditKeysNameLabel": "API 키 이름",
  "organizations.auditKeysNamePlaceholder": "이름",
  "organizations.auditKeysGenerate": "API 키 생성",
  "organizations.auditKeysClose": "닫기",
  "organizations.auditKeysDone": "완료",
  "organizations.auditKeysSaveNow":
    "지금 이 API 키를 저장하세요. 다시 볼 수 없습니다.",
  "organizations.auditKeysKeyLabel": "API 키",
  "organizations.auditKeysCopy": "API 키 복사",
  "organizations.auditKeysCopied": "복사했습니다",
  "organizations.auditKeysCopyFailed": "키를 복사할 수 없습니다.",
  "organizations.auditKeysCreateFailed":
    "API 키를 만들 수 없습니다. 다시 시도하세요.",
  "organizations.auditKeysTooMany":
    "키를 너무 많이 만들었습니다. 나중에 다시 시도하세요.",
  "organizations.memberActions": "{identity} 작업",
  "organizations.viewDetails": "세부 정보 보기",
  "organizations.removeMemberItem": "멤버 제거",
  "organizations.membersTab": "멤버",
  "organizations.colInviteExpiry": "초대 만료",
  "organizations.inviteActions": "{email} 작업",
  "organizations.cancelInvite": "초대 취소",
  "organizations.cancelInviteTitle": "초대를 취소할까요?",
  "organizations.cancelInviteBody":
    "<b>{email}</b>님에게 보낸 초대를 취소하면 더 이상 조직에 참여할 수 없습니다.",
  "organizations.inviteCanceled": "{email}님의 초대를 취소했습니다.",
  "organizations.cancelInviteFailed":
    "{email}님의 초대를 취소하지 못했습니다. 다시 시도하시겠어요?",
  "organizations.promoteItem": "소유자로 승격",
  "organizations.demoteItem": "소유자에서 강등",
  "organizations.makeGuestItem": "게스트로 변경",
  "organizations.makeMemberItem": "멤버로 변경",
  "organizations.promoteTitle": "이 멤버를 승격할까요?",
  "organizations.promoteDescription":
    "<who>{identity}</who>님을 승격할지 확인하세요",
  "organizations.promoteBody":
    "<b>{identity}</b>님을 <b>소유자</b>로 승격하면 조직의 민감한 정보에 접근할 수 있게 됩니다.",
  "organizations.promoteConfirm": "소유자로 승격",
  "organizations.promoted": "{identity}님을 소유자로 승격했습니다.",
  "organizations.promoteFailed":
    "{identity}님을 소유자로 승격하지 못했습니다. 다시 시도하시겠어요?",
  "organizations.demoted": "{identity}님을 소유자에서 강등했습니다.",
  "organizations.demoteFailed":
    "{identity}님을 소유자에서 강등하지 못했습니다. 다시 시도하시겠어요?",
  "organizations.removeDescription":
    "<who>{identity}</who>님을 제거할지 확인하세요",
  "organizations.removeBody":
    "<b>{identity}</b>님을 조직에서 제거하면 조직의 모든 워크스페이스에서도 제거됩니다:",
  "organizations.detailsOwner": "소유자",
  "organizations.detailsWorkspaces": "워크스페이스",
  "organizations.detailsNoWorkspaces": "워크스페이스 없음",
  "organizations.detailsNoWorkspacesBody":
    "이 멤버는 아직 워크스페이스에 초대되지 않았습니다.",
  "organizations.detailsLoginStatus": "로그인 및 인증 상태",
  "organizations.detailsLoginStatusLoading": "로그인 상태를 불러오는 중…",
  "organizations.loginMethodPassword": "비밀번호",
  "organizations.loginSignedIn": "로그인함",
  "organizations.loginNotSignedIn": "로그인 안 함",
  "organizations.loginTwoFactor": "2단계 인증",
  "organizations.loginTwoFactorEnabled": "사용",
  "organizations.loginTwoFactorNotEnabled": "사용 안 함",
  "organizations.detailsClose": "닫기",
  "organizations.fieldEmailPlaceholder": "sara@example.com, tom@example.com, …",
  "organizations.fieldEmailRequired": "이메일 주소를 입력하세요",
  "organizations.inviteSent": "초대를 보냈습니다!",
  "organizations.inviteErrorTitle": "오류가 발생했습니다.",
  "organizations.invitePartial":
    "다음 주소로 초대를 보내지 못했습니다: {emails}",
  "organizations.inviteAlreadyMembers": "이 사용자는 이미 조직의 멤버입니다.",
  "organizations.inviteAlreadyInvited":
    "이 사용자는 이미 조직에 초대되었습니다.",
};

export default koOrganizations;
