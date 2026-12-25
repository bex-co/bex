const koGit: Record<string, string> = {
  "git.title": "GitHub 연결",
  "git.description":
    "GitHub 계정을 연결하면 비공개 저장소를 배포하고, 설치된 모든 저장소에서 별도 설정 없이 푸시 즉시 배포할 수 있습니다.",
  "git.connectedBadge": "연결됨",
  "git.disconnectedBody":
    "이 워크스페이스가 배포에 사용하는 GitHub 계정과 조직을 연결하세요. GitHub로 이동합니다.",
  "git.connectButton": "GitHub 계정 연결",
  "git.connectAnotherButton": "다른 계정 연결",
  "git.installAnotherButton": "다른 GitHub 계정에 설치",
  "git.connectedAs": "연결된 계정",
  "git.manageAccess": "GitHub에서 저장소 액세스 관리",
  "git.disconnectButton": "연결 해제",
  "git.disconnectConfirmTitle": "GitHub 연결을 해제할까요?",
  "git.disconnectConfirmBody":
    "다시 연결하기 전까지 비공개 저장소 배포와 자동 푸시 배포가 중단됩니다. 앱 설치는 GitHub에서 직접 제거하기 전까지 남아 있습니다.",
  "git.cancel": "취소",
  "git.unavailableTitle": "GitHub 연동이 구성되지 않았습니다",
  "git.unavailableBody":
    "이 bex 배포에는 GitHub 앱이 설정되어 있지 않습니다. 플랫폼 운영자에게 BEX_GITHUB_APP_ID, BEX_GITHUB_APP_PRIVATE_KEY, BEX_GITHUB_APP_SLUG를 구성해 달라고 요청하세요.",
  "git.errorTitle": "GitHub 연결을 불러오지 못했습니다",
  "git.errorBody": "문제가 발생했습니다. 잠시 후 다시 시도하세요.",
  "git.connectError": "GitHub 연결을 시작하지 못했습니다.",
  "git.callbackErrorTitle": "GitHub 연결이 완료되지 않았습니다",
  "git.callbackErrorExpired":
    "이 연결 요청이 만료되었습니다. GitHub 계정 연결을 선택하여 다시 시도하세요.",
  "git.callbackErrorExpiredInstalled":
    "GitHub에 앱이 설치되었지만 연결을 마치기 전에 이 연결 요청이 만료되었습니다. GitHub 계정 연결을 선택한 다음 해당 계정을 골라 연결을 완료하세요.",
  "git.callbackErrorInvalid":
    "이 연결 요청을 확인할 수 없습니다. GitHub 계정 연결을 선택하여 다시 시도하세요.",
  "git.callbackErrorLoginRequired":
    "이 워크스페이스에서 허용하는 로그인 방법으로 bex에 다시 로그인한 다음 GitHub 계정 연결을 선택하여 다시 시도하세요.",
  "git.callbackErrorMissing":
    "이 GitHub 설치는 아직 워크스페이스에 연결되지 않았습니다. 이미 앱이 설치된 계정에서는 GitHub가 설치 과정을 완료할 수 없습니다. GitHub 계정 연결을 선택한 다음 해당 계정을 고르세요.",
  "git.callbackErrorNoClaimable":
    "관리 중인 GitHub 계정을 찾을 수 없습니다. 올바른 GitHub 사용자로 승인했는지 확인하거나, 먼저 해당 계정에 bex GitHub 앱을 설치하세요.",
  "git.callbackErrorAmbiguous":
    "관리 중인 GitHub 계정이 여러 개 발견되었으며 선택 내용을 기록하지 못했습니다. GitHub 계정 연결을 선택하여 처음부터 다시 시작하세요.",
  "git.claimSelectionTitle": "연결할 GitHub 계정 선택",
  "git.claimSelectionBody":
    "다음 GitHub 계정에는 bex GitHub 앱이 설치되어 있으며 내가 관리하는 계정입니다. 이 워크스페이스에 연결할 계정을 선택하거나 다른 계정에 앱을 설치하세요.",
  "git.claimSelectionEmpty":
    "내가 관리하는 GitHub 계정 중 아직 bex GitHub 앱이 설치된 계정이 없습니다. 연결하려면 계정에 앱을 설치하세요.",
  "git.claimSelectionGoneTitle": "이 선택이 만료되었습니다",
  "git.claimSelectionGoneBody":
    "GitHub 계정 연결을 선택하여 처음부터 다시 시작하세요.",
  "git.selectClaimError": "해당 GitHub 계정을 연결하지 못했습니다.",
  "git.claimConnectedToast":
    "{account}이(가) 이 워크스페이스에 연결되었습니다.",
  "git.callbackErrorGeneric":
    "GitHub에서 연결을 완료하지 못했습니다. GitHub 계정 연결을 선택하여 다시 시도하세요.",
  "git.callbackErrorInstallRequested":
    "bex GitHub 앱 설치 요청을 조직 소유자에게 보냈습니다. 소유자 중 한 명이 승인하면 다시 연결하세요.",
  "git.disconnectSuccess": "GitHub 연결을 해제했습니다.",
  "git.disconnectError": "GitHub 연결을 해제하지 못했습니다.",
  "git.credentialsTrigger": "자격 증명 ({count})",
  "git.credentialsMenuLabel": "자격 증명",
  "git.credentialsAccountsHeading": "계정 및 조직",
  "git.repoCount_other": "저장소 {count}개",
  "git.openInGitHub": "GitHub에서 열기",
  "git.configureInGitHub": "GitHub에서 구성",
  "git.disconnectAccount": "{account} 연결 해제",
  "git.branchNotFound":
    "이 저장소에서 브랜치를 찾을 수 없습니다. 다른 브랜치를 선택하세요.",
  "git.branchLookupFailed":
    "해당 브랜치를 확인할 수 없습니다. 다시 시도하세요.",
};

export default koGit;
