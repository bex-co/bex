const koWorkspaces: Record<string, string> = {
  "workspaces.idCopied": "워크스페이스 ID를 복사했습니다",
  "workspaces.idCopyFailed": "워크스페이스 ID를 복사하지 못했습니다",
  "workspaces.switcherEmpty": "워크스페이스 선택",
  "workspaces.switcherLabel": "워크스페이스",
  "workspaces.switcherBilling": "결제",
  "workspaces.switcherSettings": "워크스페이스 설정",
  "workspaces.switcherNew": "+ 새 워크스페이스",
  "workspaces.newTitle": "새 워크스페이스",
  "workspaces.planPickerLabel": "요금제",
  "workspaces.planHobbyName": "Hobby",
  "workspaces.planHobbyBilling": "$0/월",
  "workspaces.planHobbyDescription": "시작하는 개인을 위한 요금제입니다.",
  "workspaces.planHobbyBulletMembers": "멤버 1명",
  "workspaces.planHobbyBulletServices": "서비스 최대 25개",
  "workspaces.planHobbyBulletWorkspaces": "사용자당 Hobby 워크스페이스 5개",
  "workspaces.planProName": "Pro",
  "workspaces.planProBilling": "$17.50/월",
  "workspaces.planProDescription":
    "함께 개발하고 배포하는 소규모 팀을 위한 요금제입니다.",
  "workspaces.planProBulletMembers": "멤버 무제한",
  "workspaces.planProBulletServices": "서비스 무제한",
  "workspaces.planScaleName": "Scale",
  "workspaces.planScaleBilling": "조직당 $349.30/월",
  "workspaces.planScaleDescription":
    "추가 역할이 필요한 성장하는 팀을 위한 요금제입니다.",
  "workspaces.planScaleBulletMembers": "멤버 무제한",
  "workspaces.planScaleBulletServices": "서비스 무제한",
  "workspaces.planScaleBulletRoles": "추가 역할(기여자, 뷰어, 결제 담당자)",
  "workspaces.planEnterpriseName": "Enterprise",
  "workspaces.planEnterpriseBilling": "조직당 맞춤 조건",
  "workspaces.planEnterpriseDescription": "맞춤 한도와 지원을 제공합니다.",
  "workspaces.planEnterpriseBulletLimits": "맞춤 한도",
  "workspaces.planEnterpriseBulletSupport": "맞춤 지원",
  "workspaces.planSelect": "요금제 선택",
  "workspaces.planSelected": "선택된 요금제",
  "workspaces.planUsageBillingNote":
    "서비스와 데이터스토어 사용량은 리소스 등급별로 별도 청구됩니다.",
  "workspaces.createTitle": "워크스페이스 만들기",
  "workspaces.createDescription":
    "세부 정보, 결제 담당자, 요금제, 결제 수단을 선택하세요.",
  "workspaces.detailsTitle": "워크스페이스 세부 정보",
  "workspaces.billingEmail": "결제 이메일",
  "workspaces.billingEmailHelp":
    "이 워크스페이스의 영수증과 결제 안내가 이 주소로 전송됩니다.",
  "workspaces.billingEmailHobbyHelp":
    "Hobby 워크스페이스의 결제 이메일은 계정 이메일입니다.",
  "workspaces.billingEmailError": "올바른 결제 이메일을 입력하세요.",
  "workspaces.fieldSlug": "워크스페이스 슬러그",
  "workspaces.fieldSlugHelp":
    "CLI와 API에서 사용하는 고유 키입니다. 소문자, 숫자, 하이픈으로 1~30자.",
  "workspaces.fieldSlugError":
    "소문자, 숫자, 하이픈만 사용할 수 있으며 1~30자여야 하고 하이픈으로 시작하거나 끝날 수 없습니다.",
  "workspaces.paymentTitle": "결제 수단",
  "workspaces.paymentDescription":
    "결제는 워크스페이스마다 별도입니다. 이 결제 수단은 새 워크스페이스에만 적용됩니다.",
  "workspaces.paymentRequired": "이 워크스페이스에는 결제 수단이 필요합니다.",
  "workspaces.paymentOptional":
    "지금 결제 수단을 추가하거나 추가하지 않고 계속하세요.",
  "workspaces.paymentSelfHosted":
    "이 셀프 호스팅 설치에서는 결제 수금이 비활성화되어 있습니다.",
  "workspaces.paymentAdd": "결제 수단 추가",
  "workspaces.paymentSave": "결제 수단 저장",
  "workspaces.paymentAdded": "이 워크스페이스의 결제 수단을 확인했습니다.",
  "workspaces.paymentError":
    "해당 결제 수단을 확인하지 못했습니다. 다시 시도하세요.",
  "workspaces.fieldName": "이름",
  "workspaces.fieldDisplayNamePlaceholder": "예: Acme Staging",
  "workspaces.fieldNamePlaceholder": "예: acme-staging",
  "workspaces.fieldNameError": "줄 바꿈 없이 1~100자의 이름을 입력하세요.",
  "workspaces.fieldPlan": "요금제",
  "workspaces.createErrorTitle": "워크스페이스를 만들지 못했습니다",
  "workspaces.createCancel": "취소",
  "workspaces.createCancelError":
    "워크스페이스 생성을 취소하지 못했습니다. 다시 시도하세요.",
  "workspaces.createSubmit": "워크스페이스 만들기",
  "workspaces.createSuccess": "{name} 생성됨",
  "workspaces.createError": "워크스페이스를 만들지 못했습니다",
  "workspaces.creationLoadError":
    "워크스페이스 설정을 불러오지 못했습니다. 페이지를 새로 고쳐 다시 시도하세요.",
  "workspaces.settingsTitle": "워크스페이스 설정",
  "workspaces.settingsDescription":
    "이 워크스페이스의 이름을 바꾸거나 요금제와 메타데이터를 확인합니다.",
  "workspaces.settingsEmpty": "선택된 워크스페이스가 없습니다.",
  "workspaces.settingsNavigation": "설정 섹션",
  "workspaces.fieldEmail": "이메일",
  "workspaces.fieldEmailHelp":
    "시스템 알림 등 워크스페이스 소식을 받을 이메일 주소입니다.",
  "workspaces.fieldEmailVerified":
    "알림은 워크스페이스 멤버가 인증한 주소로만 전송됩니다.",
  "workspaces.emailNoPermission":
    "워크스페이스 관리자만 워크스페이스 이메일을 변경할 수 있습니다.",
  "workspaces.emailSaved": "워크스페이스 이메일을 {email}(으)로 설정했습니다",
  "workspaces.emailError": "워크스페이스 이메일을 업데이트할 수 없습니다",
  "workspaces.emailUnreadable": "워크스페이스 이메일을 불러올 수 없습니다.",
  "workspaces.renameSubmit": "저장",
  "workspaces.renameErrorTitle": "워크스페이스 이름을 변경하지 못했습니다",
  "workspaces.renameSuccess": "이름을 {name}(으)로 변경했습니다",
  "workspaces.renameError": "워크스페이스 이름을 변경하지 못했습니다",
  "workspaces.fieldId": "워크스페이스 ID",
  "workspaces.fieldCreatedAt": "생성일",
  "workspaces.dangerZoneTitle": "위험 영역",
  "workspaces.dangerZoneDescription":
    "워크스페이스의 모든 리소스와 데이터가 삭제됩니다. 모든 서비스, 데이터스토어, 환경 변수가 사라지며 이 작업은 되돌릴 수 없습니다.",
  "workspaces.deleteConfirmLabel":
    "확인하려면 아래에 다음을 입력하세요: {phrase}",
  "workspaces.deleteErrorTitle": "워크스페이스를 삭제하지 못했습니다",
  "workspaces.deleteSubmit": "워크스페이스 삭제",
  "workspaces.deleteNoPermission":
    "워크스페이스 관리자만 이 워크스페이스를 삭제할 수 있습니다.",
  "workspaces.deletePrimaryWorkspace":
    "조직의 기본 워크스페이스는 삭제할 수 없습니다. 먼저 다운그레이드하세요.",
  "workspaces.deleteOnlyWorkspace":
    "유일한 워크스페이스는 삭제할 수 없습니다. 계정을 삭제하려면 계정 설정으로 이동하세요.",
  "workspaces.deleteSuccess": "{name} 삭제됨",
  "workspaces.deleteError": "워크스페이스를 삭제하지 못했습니다",
  "workspaces.changePlanTrigger": "요금제 변경",
  "workspaces.generalTitle": "일반",
  "workspaces.networkAccessTitle": "네트워크 액세스",
  "workspaces.networkAccessDescription":
    "bex에서 호스팅되는 인프라의 네트워크 액세스를 관리합니다.",
  "workspaces.networkAccessReadDocs": "문서 보기",
  "workspaces.ipRulesTitle": "인바운드 IP 규칙",
  "workspaces.ipRulesDescription":
    "이 워크스페이스의 모든 Web Service, Static Site, Postgres 데이터베이스, Key Value 인스턴스에 접근할 수 있는 IP 주소를 선택합니다. 이 규칙은 환경 및 서비스 규칙 위에 추가로 적용되므로, 소스는 각 단계에서 모두 허용되어야 합니다. Private Service, Background Worker, Cron Job에는 영향을 주지 않습니다.",
  "workspaces.ipRulesHint":
    "CIDR 블록(예: 203.0.113.0/24)을 입력하고 소스 추가를 누르세요. 규칙이 없으면 모든 인바운드 트래픽이 차단되며, 0.0.0.0/0과 ::/0은 모든 IPv4 및 IPv6 소스를 허용합니다.",
  "workspaces.ipRulesBlocked":
    "규칙 없음: 이 워크스페이스의 서비스와 데이터스토어로 들어오는 모든 인바운드 트래픽이 차단됩니다. 모든 소스를 허용하려면 0.0.0.0/0과 ::/0을 추가하세요.",
  "workspaces.ipRulesOpen": "모든 소스 IP에 열려 있음",
  "workspaces.ipRulesScalePlanOnly":
    "워크스페이스 인바운드 IP 규칙은 Scale 요금제 이상에서 사용할 수 있습니다. 이미 설정된 규칙은 계속 적용되며 모두 허용으로 초기화할 수 있습니다.",
  "workspaces.ipRulesAdminOnly":
    "워크스페이스 관리자만 이 규칙을 변경할 수 있습니다.",
  "workspaces.ipRulesPlanRefused":
    "이 워크스페이스의 요금제에는 인바운드 IP 규칙이 포함되어 있지 않습니다. 트래픽을 제한하려면 Scale 이상으로 업그레이드하세요. 규칙을 모두 허용으로 초기화하는 것은 언제든 가능합니다.",
  "workspaces.ipRulesUnreadable":
    "이 워크스페이스의 인바운드 IP 규칙을 불러오지 못했습니다.",
  "workspaces.ipRulesResetAllowAll": "모두 허용으로 초기화",
  "workspaces.ipRulesCIDR": "새 CIDR 블록",
  "workspaces.ipRulesCIDRRule": "규칙 {number}의 CIDR 블록",
  "workspaces.ipRulesDescriptionLabel": "새 규칙 설명",
  "workspaces.ipRulesDescriptionRule": "규칙 {number}의 설명",
  "workspaces.ipRulesDescriptionPlaceholder": "설명(선택 사항)",
  "workspaces.ipRulesAdd": "소스 추가",
  "workspaces.ipRulesCancel": "취소",
  "workspaces.ipRulesSave": "규칙 저장",
  "workspaces.ipRulesInvalid":
    "중복되지 않는 올바른 IPv4 또는 IPv6 CIDR 블록을 입력하세요.",
  "workspaces.ipRulesRemove": "{cidr} 제거",
  "workspaces.ipRulesMoveUp": "{cidr} 위로 이동",
  "workspaces.ipRulesMoveDown": "{cidr} 아래로 이동",
  "workspaces.ipRulesSaved": "인바운드 IP 규칙을 저장했습니다",
  "workspaces.ipRulesSaveErrorTitle": "인바운드 IP 규칙을 저장하지 못했습니다",
  "workspaces.ipRulesSaveError":
    "인바운드 IP 규칙을 저장하지 못했습니다. 다시 시도하세요.",
  "workspaces.twoFactorTitle": "2단계 인증",
  "workspaces.twoFactorDescription":
    "2단계 인증(2FA)을 사용하지 않는 멤버는 사용 설정하기 전에는 이 워크스페이스의 리소스나 설정에 접근할 수 없습니다. 그때까지 해당 멤버의 API 키와 SSH 키도 차단됩니다.",
  "workspaces.twoFactorSwitchLabel": "2단계 인증(2FA) 강제",
  "workspaces.loginRequirementStatusRequired": "필수",
  "workspaces.loginRequirementStatusNotRequired": "필수 아님",
  "workspaces.loginRequirementAdminOnly":
    "워크스페이스 관리자만 이 설정을 변경할 수 있습니다.",
  "workspaces.twoFactorProPlanOnly":
    "2단계 인증 강제는 Pro 요금제 이상에서 사용할 수 있습니다. 이미 강제하고 있는 워크스페이스는 관리자가 끌 때까지 계속 적용됩니다.",
  "workspaces.twoFactorErrorTitle": "2단계 인증 설정을 변경하지 못했습니다",
  "workspaces.twoFactorError":
    "2단계 인증 설정을 변경하지 못했습니다. 다시 시도하세요.",
  "workspaces.twoFactorUnenforceError":
    "죄송합니다. 이 팀의 2단계 인증 요구를 해제하지 못했습니다. 다시 시도하시겠습니까?",
  "workspaces.twoFactorErrorUnavailable":
    "이 설치에서는 2단계 인증 강제를 사용할 수 없어 켤 수 없습니다.",
  "workspaces.googleLoginTitle": "Google 로그인",
  "workspaces.googleLoginDescription":
    "bex 이메일 주소의 Google 계정으로 로그인하지 않은 멤버는 이 워크스페이스의 리소스나 설정에 접근할 수 없습니다. 다른 방법으로 로그인한 상태에서 만든 API 키와 SSH 키도 차단됩니다.",
  "workspaces.googleLoginSwitchLabel": "Google 로그인 강제",
  "workspaces.googleLoginProPlanOnly":
    "Google 로그인 강제는 Pro 요금제 이상에서 사용할 수 있습니다. 이미 강제하고 있는 워크스페이스는 관리자가 끌 때까지 계속 적용됩니다.",
  "workspaces.googleLoginErrorTitle":
    "Google 로그인 설정을 변경하지 못했습니다",
  "workspaces.googleLoginError":
    "Google 로그인 설정을 변경하지 못했습니다. 다시 시도하세요.",
  "workspaces.googleLoginUnenforceError":
    "Google 로그인 요구를 해제하지 못했습니다. 다시 시도하세요.",
  "workspaces.googleLoginErrorUnavailable":
    "이 설치에서는 Google 로그인 강제를 사용할 수 없어 켤 수 없습니다.",
  "workspaces.googleLoginSignIn": "Google로 로그인",
  "workspaces.googleLoginSignInError":
    "Google 로그인을 시작하지 못했습니다. 다시 시도하세요.",
  "workspaces.loginPreconditionTitleTwoFactor": "2단계 인증을 켜지 않았습니다",
  "workspaces.loginPreconditionBodyTwoFactor":
    "직접 2단계 인증을 켜기 전에는 팀에 2단계 인증을 요구할 수 없습니다.",
  "workspaces.loginPreconditionActionTwoFactor": "설정으로 이동",
  "workspaces.loginPreconditionTitleGoogleLogin":
    "Google로 로그인하지 않았습니다",
  "workspaces.loginPreconditionBodyGoogleLogin":
    "Google로 로그인하기 전에는 팀에 싱글 사인온을 요구할 수 없습니다.",
  "workspaces.loginEnforceTitleTwoFactor": "팀 전체 2단계 인증 요구 확인",
  "workspaces.loginEnforceTitleGoogleLogin":
    "팀 전체 Google 싱글 사인온 요구 확인",
  "workspaces.loginEnforceLoseTwoFactor":
    "2단계 인증을 켜지 않은 멤버는 워크스페이스와 그 리소스에 대한 {loseAccess}.",
  "workspaces.loginEnforceLoseGoogleLogin":
    "Google로 로그인하지 않은 멤버는 워크스페이스와 그 리소스에 대한 {loseAccess}.",
  "workspaces.loginEnforceLoseAccess": "접근 권한을 잃습니다",
  "workspaces.loginEnforceForwardTwoFactor":
    "앞으로 멤버는 이 팀과 그 리소스에 접근하려면 2단계 인증을 켜야 합니다.",
  "workspaces.loginEnforceForwardGoogleLogin":
    "앞으로 멤버는 이 팀과 그 리소스에 접근하려면 Google로 로그인해야 합니다.",
  "workspaces.loginEnforceLosing_other":
    "멤버 {count}명이 이 워크스페이스에 대한 접근 권한을 잃게 됩니다",
  "workspaces.loginEnforceErrorTwoFactor":
    "죄송합니다. 이 팀에 2단계 인증을 요구하지 못했습니다. 다시 시도하시겠습니까?",
  "workspaces.loginEnforceErrorGoogleLogin":
    "죄송합니다. 이 팀에 Google 싱글 사인온을 요구하지 못했습니다. 다시 시도하시겠습니까?",
  "workspaces.loginEnforceAction": "확인 후 적용",
  "workspaces.loginImpactRegionLabel": "접근 권한을 잃게 될 사용자",
  "workspaces.loginImpactChecking": "접근 권한을 잃게 될 사용자를 확인하는 중…",
  "workspaces.loginImpactError":
    "접근 권한을 잃게 될 사용자를 확인하지 못했습니다. 그래도 켤 수 있습니다.",
  "workspaces.loginImpactNobody":
    "접근 권한을 잃는 사람이 없습니다. 모든 멤버가 이 요구 사항을 충족하며, 작동을 멈추는 API 키나 SSH 키도 없습니다.",
  "workspaces.loginImpactMembersTwoFactor":
    "목록의 각 멤버는 2단계 인증을 켤 때까지 접근 권한을 잃습니다. 목록의 각 API 키와 SSH 키는 소유자가 2단계 인증을 켤 때까지 작동하지 않습니다.",
  "workspaces.loginImpactMembersGoogleLogin":
    "목록의 각 멤버는 bex 이메일 주소의 Google 계정으로 로그인할 때까지 접근 권한을 잃습니다. 목록의 각 API 키와 SSH 키는 작동을 멈추며, 소유자는 Google로 로그인한 상태에서 새 키를 만들 수 있습니다.",
  "workspaces.loginImpactLosesAccess": "접근 권한 상실",
  "workspaces.loginImpactKeepsAccess": "접근 권한 유지",
  "workspaces.loginImpactApiKey": "API 키 {name}",
  "workspaces.loginImpactApiKeyInWorkspace": "{workspace}의 API 키 {name}",
  "workspaces.loginImpactSshKey": "SSH 키 {name}",
  "workspaces.loginImpactUnattributed":
    "생성자 기록이 없거나 생성자가 더 이상 멤버가 아닌 API 키는 작동을 멈춥니다:",
  "workspaces.loginImpactGoogleSessions":
    "요구 사항을 충족하지만 현재 다른 방법으로 로그인한 멤버는 Google로 로그인하라는 요청을 받습니다.",
  "workspaces.loginNoticeMembers_other": "멤버 {count}명",
  "workspaces.loginNoticeTwoFactor_other":
    "팀의 {members}이 아직 2단계 인증을 켜지 않았습니다.",
  "workspaces.loginNoticeGoogleLogin_other":
    "팀의 {members}이 아직 Google로 로그인하지 않았습니다.",
  "workspaces.loginNoticeViewMembers_other": "멤버 보기",
  "workspaces.loginNoticeAllMembers": "모든 멤버",
  "workspaces.loginNoticeAllTwoFactor":
    "팀의 {members}가 2단계 인증을 켰습니다!",
  "workspaces.loginNoticeAllGoogleLogin":
    "팀의 {members}가 Google로 로그인했습니다!",
  "workspaces.loginMembersTitleTwoFactor": "2단계 인증을 사용하지 않는 멤버",
  "workspaces.loginMembersTitleGoogleLogin": "Google로 로그인하지 않은 멤버",
  "workspaces.loginMembersDescription_other":
    "목록의 멤버는 현재 이 팀 워크스페이스와 그 안의 리소스에 접근할 수 없습니다.",
  "workspaces.twoFactorRemindTitle_other": "2FA를 켜도록 알림을 보낼까요?",
  "workspaces.twoFactorRemindBody_other": "이메일로 알림을 보냅니다.",
  "workspaces.twoFactorRemindAction_other": "알림 보내기",
  "workspaces.twoFactorRemindError":
    "죄송합니다. 이 팀 멤버들에게 알림을 보내지 못했습니다. 다시 시도하시겠습니까?",
  "workspaces.twoFactorRemindSentToast":
    "2단계 인증을 사용하지 않는 멤버에게 이메일 알림을 보냈습니다!",
  "workspaces.twoFactorRemindLimitTitle": "알림 한도에 도달했습니다!",
  "workspaces.twoFactorRemindLimitBody":
    "오늘은 이미 알림을 보냈습니다. 내일 다시 알림을 보낼 수 있습니다.",
  "workspaces.twoFactorConfirmReminder_other":
    "목록의 멤버에게 2FA를 켜라는 알림이 전송됩니다.",
  "workspaces.overlappingDeployPolicyTitle": "중복 배포 정책",
  "workspaces.overlappingDeployPolicyDescription":
    "서비스의 다른 배포가 진행 중일 때 새 배포가 트리거되면 어떻게 할지 선택하세요.",
  "workspaces.overlappingDeployPolicyWait": "대기",
  "workspaces.overlappingDeployPolicyWaitDescription":
    "진행 중인 배포가 끝나도록 둔 다음, 가장 최근에 트리거된 배포로 바로 넘어갑니다.",
  "workspaces.overlappingDeployPolicyOverride": "덮어쓰기",
  "workspaces.overlappingDeployPolicyOverrideDescription":
    "진행 중인 배포를 즉시 취소하고 새 배포를 시작합니다.",
  "workspaces.overlappingDeployPolicySave": "저장",
  "workspaces.overlappingDeployPolicySaving": "저장하는 중…",
  "workspaces.overlappingDeployPolicySaved": "중복 배포 정책을 저장했습니다",
  "workspaces.overlappingDeployPolicyError":
    "중복 배포 정책을 저장하지 못했습니다. 다시 시도하세요.",
  "workspaces.overlappingDeployPolicyAdminOnly":
    "워크스페이스 관리자만 이 정책을 변경할 수 있습니다.",
  "workspaces.orgDowngradePersonRole": "{person} ({role})",
  "workspaces.orgDowngradeIpRuleWorkspace": "이 워크스페이스",
  "workspaces.orgDowngradeIpRuleEnvironment": "환경 {name}",
  "workspaces.orgDowngradeIpRuleService": "서비스 {name}",
  "workspaces.orgPlanOnPrimaryError":
    "이 워크스페이스의 요금제는 조직의 요금제입니다. 조직의 기본 워크스페이스에서 변경하세요.",
  "workspaces.orgPlanSecondaryNote":
    "조직 요금제에 포함되어 있습니다. 조직의 기본 워크스페이스에서 요금제와 결제를 관리합니다.",
  "workspaces.orgPlanPrimarySettingsLink": "기본 워크스페이스로 이동",
  "workspaces.orgPlanPrimaryBillingLink": "기본 워크스페이스 결제로 이동",
  "workspaces.privacyTitle": "워크스페이스 공개 범위",
  "workspaces.privacyDescription":
    "조직에서 누가 이 워크스페이스에 참여할 수 있는지 선택하세요.",
  "workspaces.privacyPublic": "공개",
  "workspaces.privacyPublicDescription":
    "조직의 모든 멤버가 이 워크스페이스에 직접 참여할 수 있습니다.",
  "workspaces.privacyInviteOnly": "초대 전용",
  "workspaces.privacyInviteOnlyDescription":
    "워크스페이스 관리자만 이 워크스페이스에 사람을 초대할 수 있습니다.",
  "workspaces.privacySave": "저장",
  "workspaces.privacySaving": "저장하는 중…",
  "workspaces.privacySaved": "워크스페이스 공개 범위를 저장했습니다",
  "workspaces.privacyError":
    "워크스페이스 공개 범위를 저장하지 못했습니다. 다시 시도하세요.",
  "workspaces.loginRequirementRequiredByOrganization":
    "{organization}의 모든 워크스페이스에서 필수입니다.",
  "workspaces.loginRequirementOrganizationSettingsLink":
    "조직 설정에서 변경하세요",
  "workspaces.loginMethodRequiredByOrganization":
    "{organization}에서 모든 워크스페이스에 {methods} 로그인을 요구합니다.",
  "workspaces.loginMethodRequiredTitle":
    "이 팀에 접근하려면 {methods}로 로그인하세요",
  "workspaces.loginMethodRequiredBody":
    "이 팀은 {methods}로 로그인해야 합니다. 올바른 방법으로 로그인하기 전까지는 이 팀에 접근할 수 없습니다.",
  "workspaces.requiredDialogSettings": "설정으로 이동",
  "workspaces.loginMethodRequiredSignOut": "로그아웃 후 다시 로그인",
  "workspaces.twoFactorRequiredTitle": "이 팀에 접근하려면 2단계 인증을 켜세요",
  "workspaces.twoFactorRequiredBody":
    "이 팀은 2단계 인증이 필요합니다. 개인 계정에서 2단계 인증을 켜기 전까지는 이 팀에 접근할 수 없습니다.",
  "workspaces.twoFactorSetupTitle": "이제 계정에 2단계 인증을 설정할 때입니다",
  "workspaces.twoFactorSetupBodyOne":
    "이제 소속 팀에서 2단계 인증을 요구합니다. 2FA를 켜기 전까지는 해당 팀과 팀의 리소스에 접근할 수 없습니다.",
  "workspaces.twoFactorSetupBodyMany":
    "이제 소속 팀들에서 2단계 인증을 요구합니다. 2FA를 켜기 전까지는 이 팀들과 팀의 리소스에 접근할 수 없습니다.",
  "workspaces.loginMethodNamePassword": "이메일과 비밀번호",
  "workspaces.loginMethodNameGoogle": "Google",
  "workspaces.updatePlanPageTitle": "플랜 변경",
  "workspaces.updatePlanTitle": "{name}의 플랜 변경",
  "workspaces.updatePlanConfirmTitle": "{name}의 플랜 변경",
  "workspaces.updatePlanBack": "뒤로",
  "workspaces.updatePlanSelectTitle": "플랜 선택",
  "workspaces.updatePlanCompare":
    "플랜에 대해 자세히 알아보거나 비교하려면 {link}를 방문하세요.",
  "workspaces.updatePlanPricingLink": "요금 페이지",
  "workspaces.updatePlanPaymentTitle": "결제 수단",
  "workspaces.updatePlanCardRequired":
    "이 워크스페이스 플랜은 유료 서비스와 컴퓨팅을 위해 카드가 필요합니다.",
  "workspaces.updatePlanHowBillingWorks": "결제 방식 안내",
  "workspaces.updatePlanWorkspaceBillingTitle": "워크스페이스 결제",
  "workspaces.updatePlanWorkspaceBillingBody":
    "결제는 워크스페이스마다 별도로 이루어집니다. 이 워크스페이스의 유료 서비스나 컴퓨팅 요금이 카드로 청구됩니다.",
  "workspaces.updatePlanErrorsSummary":
    "선택한 항목에 오류가 있습니다. 계속하려면 확인 후 수정하세요.",
  "workspaces.updatePlanErrorPrefix": "오류가 발생했습니다. {message}",
  "workspaces.updatePlanPaymentRequired":
    "유료 플랜으로 업그레이드하려면 유효한 카드를 추가하세요.",
  "workspaces.updatePlanServerError":
    "제출 중 서버 오류가 발생했습니다. 다시 시도하세요",
  "workspaces.updatePlanSubmit": "플랜 선택",
  "workspaces.updatePlanCancel": "취소",
  "workspaces.updatePlanNoPermission":
    "내 역할로는 이 워크스페이스의 플랜을 변경할 수 없습니다. 워크스페이스 관리자에게 요청하세요.",
  "workspaces.planCurrentBadge": "현재 플랜",
  "workspaces.planNewBadge": "새 플랜",
  "workspaces.planContact": "문의하기",
  "workspaces.updatePlanSummaryTitle": "새 플랜 요약",
  "workspaces.updatePlanConfirmDowngradeTitle": "다운그레이드 확인",
  "workspaces.updatePlanConfirmChangesIncluding":
    "다음을 포함한 플랜 변경을 시작하려면:",
  "workspaces.updatePlanConfirmTypeAfterList":
    "텍스트 상자에 {phrase}를 입력하고 확인 버튼을 클릭하세요.",
  "workspaces.updatePlanConfirmType":
    "플랜 변경을 시작하려면 텍스트 상자에 {phrase}를 입력하고 확인 버튼을 클릭하세요.",
  "workspaces.updatePlanConfirmSubmit": "확인",
  "workspaces.updatePlanErrorTitle": "오류가 발생했습니다.",
  "workspaces.updatePlanError": "플랜을 업데이트하는 중 오류가 발생했습니다.",
  "workspaces.updatePlanRemovesOrganization": "조직이 삭제됩니다.",
  "workspaces.updatePlanRemovesOrganizationDetail":
    "조직 수준 기능이 종료되며, 이 워크스페이스는 독립 워크스페이스로 계속 유지됩니다.",
  "workspaces.planEffectItemsAndMore_other": "{items} 외 {count}개",
  "workspaces.planEffectOrgLoginEnforcementLead":
    "조직 수준의 로그인 강제 설정이 제거됩니다.",
  "workspaces.planEffectOrgLoginEnforcementDetail":
    "팀원은 워크스페이스의 로그인 강제 설정에 따라 다른 로그인 방식을 사용할 수 있습니다.",
  "workspaces.planEffectLoginEnforcementLead":
    "워크스페이스의 로그인 강제 설정이 해제됩니다.",
  "workspaces.planEffectLoginEnforcementDetail":
    "멤버는 {list} 없이 로그인할 수 있습니다.",
  "workspaces.planEffectLoginEnforcementTwoFactor": "2단계 인증",
  "workspaces.planEffectLoginEnforcementGoogleLogin": "Google 로그인",
  "workspaces.planEffectPitrRetentionLead":
    "특정 시점 복구(PITR) 보존 기간이 {from}일에서 {to}일로 줄어듭니다.",
  "workspaces.planEffectPitrRetentionDetail":
    "유료 Postgres 데이터베이스는 최근 {to}일 이내로만 복구할 수 있습니다.",
  "workspaces.planEffectPitrRetentionAffectedDetail_other":
    "데이터베이스 {count}개({list})에 영향을 줍니다.",
  "workspaces.planEffectLogsMetricsRetentionLead":
    "로그 및 지표 보존 기간이 {from}일에서 {to}일로 줄어듭니다.",
  "workspaces.planEffectLogsMetricsRetentionDetail":
    "{to}일이 지난 로그와 지표는 더 이상 확인할 수 없습니다.",
  "workspaces.planEffectKeptBuildsLead":
    "즉시 롤백용으로 보존되는 빌드 수가 {from}개에서 {to}개로 줄어듭니다.",
  "workspaces.planEffectKeptBuildsDetail":
    "서비스당 최근 {to}개를 초과하는 오래된 빌드는 정리됩니다.",
  "workspaces.planEffectAutoscalingActiveLead": "자동 확장이 비활성화됩니다",
  "workspaces.planEffectAutoscalingActiveDetail_other":
    "대상은 활성 서비스 {count}개({list})입니다. 각 서비스는 수동으로 설정한 인스턴스 수로 돌아갑니다.",
  "workspaces.planEffectAutoscalingUnavailableLead":
    "오토스케일링을 사용할 수 없게 됩니다.",
  "workspaces.planEffectAutoscalingUnavailableDetail":
    "앞으로는 인스턴스 수를 수동으로 설정할 수 있습니다.",
  "workspaces.planEffectWebhooksExistingLead":
    "새 웹훅을 추가할 수 없게 됩니다.",
  "workspaces.planEffectWebhooksExistingDetail":
    "기존 웹훅({list})은 계속 전송되지만 새로 추가할 수는 없습니다.",
  "workspaces.planEffectWebhooksUnavailableLead":
    "웹훅을 사용할 수 없게 됩니다.",
  "workspaces.planEffectWebhooksUnavailableDetail":
    "Hobby 워크스페이스에서는 웹훅 대상을 추가할 수 없습니다.",
  "workspaces.planEffectWebhooksLimitLead":
    "웹훅 대상 한도가 {from}개에서 {to}개로 줄어듭니다.",
  "workspaces.planEffectWebhooksLimitExistingDetail":
    "기존 웹훅({list})은 계속 전송되지만 {to}개 미만이 될 때까지 추가할 수 없습니다.",
  "workspaces.planEffectWebhooksLimitOneDetail":
    "최대 {to}개의 웹훅 대상을 구성할 수 있습니다.",
  "workspaces.planEffectWebhooksLimitManyDetail":
    "최대 {to}개의 웹훅 대상을 구성할 수 있습니다.",
  "workspaces.planEffectRequestLogsLead":
    "HTTP 요청 로그와 응답 지연 시간 지표를 사용할 수 없게 됩니다.",
  "workspaces.planEffectRequestLogsDetail":
    "Hobby 워크스페이스에는 기본 애플리케이션 로그와 리소스 지표만 포함됩니다.",
  "workspaces.planEffectAuditLogsLead":
    "워크스페이스 감사 로그를 사용할 수 없게 됩니다.",
  "workspaces.planEffectAuditLogsDetail":
    "나중에 다시 업그레이드하면 업그레이드 날짜부터 새 감사 로그 기록이 시작됩니다.",
  "workspaces.planEffectManagedOidcLead":
    "관리형 OIDC 토큰 마운트가 중지됩니다",
  "workspaces.planEffectManagedOidcDetail_other":
    "({count}개 서비스의 다음 배포 시: {list}).",
  "workspaces.planEffectBillingEmailLead":
    "사용자 지정 청구 이메일이 초기화됩니다.",
  "workspaces.planEffectBillingEmailDetail":
    "청구서와 결제 알림은 워크스페이스 소유자의 계정 이메일로 전송됩니다.",
  "workspaces.planEffectCustomDomainsLead":
    "{to}개를 초과하는 사용자 지정 도메인에는 요금이 부과됩니다.",
  "workspaces.planEffectCustomDomainsDetail":
    "이 워크스페이스에는 현재 사용자 지정 도메인 {from}개가 있으며, 포함된 {to}개를 초과하는 도메인은 월 도메인당 {price}가 청구됩니다.",
  "workspaces.planEffectCustomDomainsWorkspacesDetail_other":
    "{count}개 워크스페이스({list})가 포함된 사용자 지정 도메인 {to}개를 초과합니다. 워크스페이스당 {to}개를 초과하는 도메인은 월 도메인당 {price}가 청구됩니다.",
  "workspaces.planEffectAgentIdleTimeoutLead":
    "사용자 지정 에이전트 세션 유휴 시간 제한을 사용할 수 없게 됩니다.",
  "workspaces.planEffectAgentIdleTimeoutDetail":
    "새 에이전트 세션은 기본 5분 유휴 시간 제한을 사용합니다.",
  "workspaces.planUpdated": "이제 워크스페이스가 {plan} 플랜을 사용합니다.",
  "workspaces.planUpdatedWelcome": "{plan} 플랜에 오신 것을 환영합니다.",
  "workspaces.planComparisonCurrent": "현재 플랜",
  "workspaces.planComparisonNew": "새 플랜",
  "workspaces.planComparisonHighlights": "주요 내용",
  "workspaces.planComparisonMissing": "포함되지 않음:",
  "workspaces.planHighlightJustForMe": "나만 사용",
  "workspaces.planHighlightUnlimitedMembers": "팀원 무제한",
  "workspaces.planHighlightIncludedDomains":
    "사용자 지정 도메인 {included}개 포함, 이후 도메인당 {price}",
  "workspaces.planHighlightUnlimitedDomains": "사용자 지정 도메인 무제한",
  "workspaces.planHighlightTwoEnvironments": "프로젝트당 환경 2개",
  "workspaces.planHighlightUnlimitedEnvironments": "프로젝트와 환경 무제한",
  "workspaces.planHighlightRetention": "로그 및 메트릭 {days}일 보관",
  "workspaces.planHighlightBasicLogs": "기본 로그 및 메트릭",
  "workspaces.planHighlightRequestLogs": "HTTP 요청 로그 및 응답 시간 메트릭",
  "workspaces.planHighlightKeptBuilds": "즉시 롤백용 빌드 {builds}개 보관",
  "workspaces.planHighlightAuditLogs": "워크스페이스 감사 로그",
  "workspaces.planHighlightOrganization":
    "조직(추가 워크스페이스, 추가 역할, 인바운드 IP 규칙)",
  "workspaces.planBlockerMemberLimitTitle": "팀 사용자가 너무 많습니다.",
  "workspaces.planBlockerMemberLimitOne":
    "{plan} 워크스페이스에는 사용자 1명만 둘 수 있습니다.",
  "workspaces.planBlockerMemberLimitMany":
    "{plan} 워크스페이스에는 사용자를 최대 {limit}명까지 둘 수 있습니다.",
  "workspaces.planBlockerUpdateTeamMembers": "팀원 업데이트",
  "workspaces.planBlockerServiceLimitTitle":
    "워크스페이스에 서비스가 너무 많습니다.",
  "workspaces.planBlockerServiceLimit":
    "{plan} 워크스페이스에는 서비스를 최대 {limit}개까지 둘 수 있습니다.",
  "workspaces.planBlockerUpdateServices": "서비스 업데이트",
  "workspaces.planBlockerWorkspaceLimitTitle":
    "Hobby 워크스페이스가 너무 많습니다.",
  "workspaces.planBlockerWorkspaceLimit":
    "Hobby 워크스페이스는 {limit}개를 넘을 수 없습니다. 업그레이드하거나 다른 Hobby 워크스페이스를 삭제하세요.",
  "workspaces.planBlockerWorkspaceLimitsDocs": "워크스페이스 한도",
  "workspaces.planBlockerWorkspacesTitle": "워크스페이스가 너무 많습니다.",
  "workspaces.planBlockerWorkspaces":
    "{plan}은(는) 워크스페이스를 2개 이상 지원하지 않습니다.",
  "workspaces.planBlockerUpdateWorkspaces": "워크스페이스 업데이트",
  "workspaces.planBlockerOwnerTitle":
    "소유자만 조직의 요금제를 변경할 수 있습니다.",
  "workspaces.planBlockerOwner":
    "이 워크스페이스의 요금제는 조직의 요금제입니다. 조직 소유자에게 변경을 요청하세요.",
  "workspaces.planBlockerViewOrgMembers": "조직 멤버 보기",
  "workspaces.planBlockerRolesTitle":
    "사용할 수 없는 역할을 쓰는 동안에는 다운그레이드할 수 없습니다",
  "workspaces.planBlockerRolesOne":
    "{plan}은(는) {roles} 역할을 지원하지 않습니다. 워크스페이스를 다운그레이드하려면 먼저 해당 팀원과 대기 중인 초대를 Developer 또는 Admin으로 변경하세요.",
  "workspaces.planBlockerRolesMany":
    "{plan}은(는) {roles} 역할을 지원하지 않습니다. 워크스페이스를 다운그레이드하려면 먼저 해당 팀원과 대기 중인 초대를 Developer 또는 Admin으로 변경하세요.",
  "workspaces.planBlockerIpRulesTitle":
    "다운그레이드하기 전에 IP 허용 목록을 삭제해야 합니다.",
  "workspaces.planBlockerIpRules":
    "플랜을 변경하기 전에 워크스페이스, 환경, 서비스의 IP 허용 목록 구성을 모두 삭제하세요.",
  "workspaces.planBlockerUpdateIpRules": "인바운드 IP 규칙 업데이트",
  "workspaces.planBlockerOtherTitle": "이 플랜은 아직 선택할 수 없습니다.",
  "workspaces.planBlockerOther":
    "이 워크스페이스는 아직 {plan} 플랜의 한도를 충족하지 않습니다.",
  "workspaces.paywallUpgrade": "업그레이드",
  "workspaces.paywallLearnMore": "자세히 알아보기",
};

export default koWorkspaces;
