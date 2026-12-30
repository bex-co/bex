const koAuth: Record<string, string> = {
  "auth.loginTitle": "다시 오신 것을 환영합니다",
  "auth.loginSubtitle": "계정에 로그인하세요",
  "auth.registerTitle": "계정 만들기",
  "auth.registerSubtitle": "시작하려면 정보를 입력하세요",
  "auth.alreadySignedInTitle": "이미 로그인되어 있습니다",
  "auth.loginSignedInSubtitle":
    "이 브라우저는 {email} 계정으로 로그인되어 있어 이 로그인을 계속할 수 없습니다. 다른 계정을 사용하면 이 계정은 로그아웃되고 다시 로그인하게 됩니다.",
  "auth.registerSignedInSubtitle":
    "이 브라우저는 {email} 계정으로 로그인되어 있어 이 가입을 계속할 수 없습니다. 다른 계정을 사용하면 이 계정은 로그아웃되고 새 코드로 다시 가입하게 됩니다.",
  "auth.forgotPasswordTitle": "비밀번호 재설정",
  "auth.forgotPasswordSubtitle":
    "계정의 이메일을 입력하면 일회용 액세스 코드를 받을 수 있습니다",
  "auth.forgotPasswordSignedInSubtitle":
    "이 브라우저는 {email} 계정으로 로그인되어 있어 이 비밀번호 재설정을 계속할 수 없습니다. 먼저 로그아웃한 다음 이메일로 받은 코드로 이 계정이나 다른 계정의 비밀번호를 재설정하세요.",
  "auth.forgotPasswordSignOut": "로그아웃하고 비밀번호 재설정",
  "auth.resetPasswordTitle": "새 비밀번호 설정",
  "auth.registerResetPassword": "비밀번호 재설정 또는 설정",
  "auth.verificationTitle": "이메일 인증",
  "auth.verificationSubtitle":
    "계속하려면 계정에 연결된 이메일 주소를 입력하세요",
  "auth.verificationRequiredSubtitle":
    "bex를 계속 사용하려면 이메일 주소를 인증하세요",
  "auth.verificationWrongAccount": "내 계정이 아닌가요?",
  "auth.verificationSignOut": "로그아웃",
  "auth.settingsTitle": "설정",
  "auth.settingsSubtitle": "ID, 연동, 접근 권한, 보안을 관리하세요.",
  "auth.settingsNavigation": "설정 섹션",
  "auth.accountSection": "계정",
  "auth.accountSectionSubtitle":
    "프로필, 비밀번호, 2단계 인증을 업데이트하세요.",
  "auth.appearanceSection": "모양",
  "auth.appearanceSectionSubtitle":
    "대시보드의 모양을 선택하세요. 선택한 설정은 계정에 저장됩니다.",
  "auth.dashboardTheme": "대시보드 테마",
  "auth.dashboardThemeSystem": "시스템(기본값)",
  "auth.logExplorerTheme": "로그 탐색기 테마",
  "auth.logExplorerThemeMatch": "대시보드와 같게(기본값)",
  "auth.highContrastMode": "고대비 모드",
  "auth.highContrastModeDescription": "상호작용 요소를 더 잘 보이게 합니다.",
  "auth.highContrastEnabled": "사용",
  "auth.highContrastDisabled": "사용 안 함",
  "auth.appearanceEdit": "편집",
  "auth.appearanceCancel": "취소",
  "auth.appearanceSaveChanges": "변경 사항 저장",
  "auth.appearanceSaving": "저장하는 중",
  "auth.integrationsSection": "연동",
  "auth.integrationsSectionSubtitle": "소스 제어를 연결하세요.",
  "auth.accessSection": "접근 자격 증명",
  "auth.accessSectionSubtitle": "프로그래밍 방식 접근과 SSH ID를 관리하세요.",
  "auth.securityComplianceSection": "보안",
  "auth.securityComplianceSectionSubtitle":
    "계정 보안 제어: 연결된 에이전트와 활성 세션.",
  "auth.dangerZoneSection": "위험 구역",
  "auth.dangerZoneSectionSubtitle":
    "계정을 영구적으로 삭제하고 모든 접근 권한을 취소합니다.",
  "auth.deleteAccountTitle": "계정 삭제",
  "auth.deleteAccountDescription":
    "ID, 자격 증명, 단독 멤버인 워크스페이스가 영구적으로 삭제됩니다. 공유 워크스페이스는 다른 관리자가 계속 사용할 수 있습니다.",
  "auth.deleteAccountWillDelete": "다음 워크스페이스가 삭제됩니다",
  "auth.deleteAccountWillLeave": "다음 워크스페이스에서 나가게 됩니다",
  "auth.deleteAccountBlockedTitle": "먼저 워크스페이스 소유권을 정리하세요",
  "auth.deleteAccountBlockedDescription":
    "아래 워크스페이스에는 다른 멤버가 있지만 다른 관리자는 없습니다. 계정을 삭제하기 전에 다른 멤버를 관리자로 승격하거나, 다른 멤버를 제거하거나, 워크스페이스를 삭제하세요.",
  "auth.deleteAccountBlockedAction": "설정 열기",
  "auth.deleteAccountBlockedOrganizationPrimary":
    "아래 워크스페이스는 다른 사람이 아직 사용하는 조직의 기본 워크스페이스입니다. 계정을 삭제하기 전에 그 워크스페이스의 다른 멤버를 관리자로 승격하거나, 조직의 다른 소유자가 해당 워크스페이스에 관리자로 참여하게 하세요. 소유자가 나뿐이라면 먼저 다른 사람을 소유자로 지정하세요.",
  "auth.deleteAccountBlockedLastOrganizationOwner":
    "아래 워크스페이스의 조직에는 나 외에 다른 소유자가 없습니다. 계정을 삭제하기 전에 다른 사람을 조직 소유자로 지정하세요.",
  "auth.deleteAccountBlockedOrganizationAction": "조직 멤버 열기",
  "auth.deleteAccountConfirmLabel": "확인하려면 아래에 {phrase} 를 입력하세요.",
  "auth.deleteAccountSubmit": "내 계정 삭제",
  "auth.deleteAccountErrorTitle": "계정 삭제를 시작하지 못했습니다",
  "auth.deleteAccountError":
    "계정 삭제를 시작하지 못했습니다. 다시 시도하세요.",
  "auth.deleteAccountPreviewErrorTitle": "삭제 미리보기를 사용할 수 없습니다",
  "auth.deleteAccountPreviewError":
    "워크스페이스에 어떤 일이 일어날지 안전하게 확인하지 못했습니다. 삭제된 항목은 없습니다.",
  "auth.deleteAccountRetry": "다시 시도",
  "auth.errorTitle": "문제가 발생했습니다",
  "auth.errorSubtitle": "해당 단계를 완료하지 못했습니다.",
  "auth.errorGeneric":
    "로그인 단계가 만료되었거나 완료되지 못했습니다. 로그인 페이지에서 다시 시작하세요.",
  "auth.errorBackToSignIn": "로그인으로 돌아가기",
  "auth.errorFlowExpired":
    "로그인 단계가 너무 오래 걸려 만료되었습니다. 로그인 페이지에서 다시 시작하세요.",
  "auth.errorCsrf":
    "브라우저의 보안 검사가 일치하지 않습니다. 보통 탭을 여러 개 열었거나 쿠키를 삭제했을 때 발생합니다. 로그인 페이지에서 다시 시작하세요.",
  "auth.errorIdentityMismatch":
    "해당 단계는 현재 로그인한 계정이 아닌 다른 계정의 것입니다. 로그아웃한 후 다시 시작하세요.",
  "auth.errorReturnToForbidden": "로그인 후 돌아갈 주소가 허용되지 않습니다.",
  "auth.accountDeletedTitle": "계정 삭제가 시작되었습니다",
  "auth.accountDeletedSubtitle": "안전하게 로그아웃되었습니다.",
  "auth.accountDeletedStatus":
    "워크스페이스와 자격 증명을 제거하는 중입니다. 이 페이지를 닫아도 되며, 추가로 필요한 작업은 없습니다.",
  "auth.accountDeletedHome": "bex로 돌아가기",
  "auth.loggingOutTitle": "로그아웃하는 중...",
  "auth.loggingOutSubtitle": "세션을 종료하는 중입니다. 잠시만 기다리세요.",
  "auth.loggedOutTitle": "로그아웃되었습니다",
  "auth.loggedOutSubtitle": "로그인 페이지로 이동하는 중…",
  "auth.logoutFailedTitle": "로그아웃 실패",
  "auth.logoutFailedSubtitle":
    "세션을 종료하지 못했습니다. 아직 로그인된 상태일 수 있으니 다시 시도하세요.",
  "auth.logoutRetry": "다시 시도",
  "auth.logoutConfirmTitle": "로그아웃하시겠습니까?",
  "auth.logoutConfirmSubtitle": "세션을 종료하시겠습니까?",
  "auth.logoutConfirm": "로그아웃",
  "auth.logoutCancel": "취소",
  "auth.logoutTitle": "로그아웃",
  "auth.featureSecureTitle": "기본적으로 안전합니다",
  "auth.featureSecureDescription":
    "세션은 직접 만든 인증 시스템이 아니라 검증된 ID 인프라인 Ory Kratos가 관리합니다.",
  "auth.featureDashboardTitle": "모든 서비스를 하나의 대시보드에서",
  "auth.featureDashboardDescription":
    "bex에서 실행되는 모든 것을 한곳에서 배포, 모니터링, 관리하세요.",
  "auth.featureOpenSourceTitle": "투명하게 공개된 개발",
  "auth.featureOpenSourceDescription": "bex는 오픈 소스 Render 대안입니다.",
  "auth.consentTitle": "접근 승인",
  "auth.consentSubtitle":
    "{client} 앱이 bex에서 회원님을 대신하여 작업하도록 요청하고 있습니다.",
  "auth.consentThirdPartyClient":
    "{client} 앱은 bex가 소유하거나 운영하지 않습니다.",
  "auth.consentPlatformClient":
    "방금 이 앱에서 직접 로그인을 시작한 경우에만 승인하세요.",
  "auth.consentDeviceLogin":
    "방금 직접 bex login 또는 render login을 실행했고 이 코드가 터미널의 코드와 일치하는 경우에만 승인하세요.",
  "auth.consentDeviceCode": "이 로그인의 코드",
  "auth.consentClientId": "클라이언트 ID",
  "auth.consentRedirectOrigin": "인증 코드 전달 대상",
  "auth.consentNoRedirectOrigin": "리디렉션 없음 (디바이스 흐름)",
  "auth.consentScopesTitle": "요청하는 권한",
  "auth.consentScopeOpenid": "회원님이 누구인지 확인",
  "auth.consentScopeOfflineAccess": "다시 묻지 않고 연결 유지 (리프레시 토큰)",
  "auth.consentScopeProfile": "기본 프로필 읽기",
  "auth.consentScopeEmail": "이메일 주소 읽기",
  "auth.consentScopeRead":
    "일반 워크스페이스 리소스 읽기 (서비스, 로그, 메트릭)",
  "auth.consentScopeWrite":
    "워크스페이스 리소스 변경 (배포, 다시 시작, 생성, 삭제)",
  "auth.consentScopeSensitive":
    "시크릿과 연결 문자열 읽기 (환경 변수, 데이터베이스 URL, 파일)",
  "auth.consentScopeCloudAgents":
    "회원님을 대신하여 클라우드 코딩 에이전트 실행 (컴퓨팅, 모델 크레딧과 워크스페이스의 에이전트 시크릿을 사용하는 작업을 시작하고 브랜치를 푸시할 수 있음)",
  "auth.consentScopeApiCompat":
    "전체 컨트롤 플레인 접근 (레거시 platform-client 호환)",
  "auth.consentAudienceTitle": "토큰이 작동하는 위치",
  "auth.consentRememberHint":
    "승인은 1시간 동안 기억되며, 그 이후에는 이 에이전트가 다시 요청합니다.",
  "auth.consentApprove": "승인",
  "auth.consentDeny": "거부",
  "auth.consentFailed":
    "작업을 완료하는 중 문제가 발생했습니다. 다시 시도하세요.",
  "auth.consentExpiredTitle": "승인이 만료되었습니다",
  "auth.consentExpiredSubtitle":
    "이곳으로 연결한 앱에서 연결을 다시 시작하세요.",
  "auth.consentExpiredAccountReady":
    "계정은 준비되었지만 앱의 요청이 종료되었습니다. 이곳으로 연결한 앱에서 연결을 다시 시작하세요.",
  "auth.consentInvalidRequestTitle": "잘못된 승인 요청",
  "auth.consentPkceRequiredSubtitle":
    "이 앱의 요청에 필수 보안 매개변수가 없습니다. 앱 개발자에게 문의하세요.",
  "auth.consentScopeRequiredSubtitle":
    "이 앱은 필요한 항목을 지정하지 않고 API 접근을 요청했습니다. 다음 중 하나 이상을 요청해야 합니다: {scopes}.",
  "auth.consentUnavailableTitle": "승인을 진행할 수 없습니다",
  "auth.consentUnavailableSubtitle":
    "곧 해결될 것입니다. 잠시 후 다시 시도하세요.",
  "auth.consentSwitchAccount": "로그아웃하고 다른 계정 사용",
  "auth.consentChooseAccountTitle": "계정 선택",
  "auth.consentChooseAccountSubtitle":
    "{client}이(가) 선택한 계정에 액세스할 수 있게 됩니다.",
  "auth.consentContinueAs": "{email}(으)로 계속",
  "auth.consentUseAnotherAccount": "다른 계정 사용",
  "auth.consentWrongUserTitle": "잘못된 계정으로 로그인되어 있습니다",
  "auth.consentWrongUserSubtitle":
    "이 브라우저의 세션이 이 승인을 시작한 계정과 다른 계정에 속해 있습니다. 로그아웃한 후 다시 시도하세요.",
  "auth.deviceSuccessTitle": "디바이스가 연결되었습니다",
  "auth.deviceTitle": "디바이스 연결",
  "auth.devicePairing": "코드를 확인하는 중…",
  "auth.deviceContinue": "계속",
  "auth.deviceExpiredTitle": "디바이스 코드가 만료되었습니다",
  "auth.deviceExpiredSubtitle":
    "이 페이지에는 디바이스 코드가 필요하거나 코드가 만료되었습니다. 디바이스에서 로그인을 다시 시작하세요.",
  "auth.deviceUnavailableTitle": "디바이스 승인을 진행할 수 없습니다",
  "auth.deviceUnavailableSubtitle":
    "곧 해결될 것입니다. 잠시 후 다시 시도하세요.",
  "auth.deviceRefusedTitle": "승인이 거부되었습니다",
  "auth.deviceRefusedSubtitle":
    "이 디바이스 요청을 확인할 수 없습니다. 디바이스에서 로그인을 다시 시작하세요.",
  "auth.deviceDeniedTitle": "로그인이 승인되지 않았습니다",
  "auth.deviceDeniedSubtitle":
    "디바이스가 계정에 접근할 수 없습니다. 터미널의 명령은 코드가 만료될 때까지 기다립니다. 지금 중지하려면 Ctrl+C를 누르세요.",
  "auth.deviceSuccessSubtitle": "브라우저 승인이 완료되었습니다.",
  "auth.deviceSuccessHint": "계속하려면 로그인 중인 앱으로 돌아가세요.",
  "auth.deviceSuccessWaiting": "브라우저 승인을 기다리는 중…",
  "auth.deviceSuccessDone": "승인이 완료되었습니다. 로그인되었습니다.",
  "auth.deviceSuccessClose": "이 탭을 닫아도 됩니다.",
  "auth.deviceSuccessDashboard": "대시보드 열기",
  "auth.profileEmailLabel": "이메일",
  "auth.profileEmailPlaceholder": "이메일 입력",
  "auth.profileNameLabel": "이름",
  "auth.profileNamePlaceholder": "이름 입력",
  "auth.inputPlaceholder": "{placeholder} 입력",
  "auth.showPassword": "비밀번호 표시",
  "auth.hidePassword": "비밀번호 숨기기",
  "auth.ssoMoreOptions": "더 많은 옵션",
  "auth.ssoContinueWith": "또는 다음으로 계속",
  "auth.emailChangeOff": "현재 이메일 주소를 변경할 수 없습니다.",
  "auth.settingsGuardUnlinkRefused":
    "Google 로그인을 요구하는 워크스페이스에 속해 있는 동안에는 Google 계정의 연결을 해제할 수 없습니다. 먼저 다음 워크스페이스에서 나가세요: {workspaces}.",
  "auth.settingsGuardLinkUnverified":
    "다른 로그인 방법을 연결하기 전에 이메일 주소를 인증하세요.",
  "auth.providerEmailUnverified":
    "해당 계정의 이메일 주소가 확인되지 않았습니다. 제공업체에서 확인한 후 다시 시도하거나 이메일 주소로 가입하세요.",
  "auth.submitThrottled":
    "시도 횟수가 너무 많습니다. 몇 분 후에 다시 시도하세요.",
  "auth.submitUnanswered": "응답이 오지 않았습니다. 잠시 후 다시 시도하세요.",
  "auth.signedInMeanwhile":
    "이 브라우저는 이미 로그인되어 있습니다. 페이지를 새로고침하세요.",
  "auth.securityKeyNameMissing": "보안 키 이름을 입력하고 다시 시도하세요.",
  "auth.accountTwoFactorRequiredTitle": "2단계 인증이 필요합니다",
  "auth.accountTwoFactorRequiredBody":
    "2단계 인증을 요구하는 팀에 액세스하려면 인증을 사용 설정하세요: {teams}",
  "auth.accountTwoFactorMoreTeams": "{teams} 외 {count}개…",
  "auth.accountTwoFactorSetup": "2단계 인증 사용 설정",
};

export default koAuth;
