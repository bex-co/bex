const koAgentEnvironment: Record<string, string> = {
  "agentEnvironment.title": "에이전트",
  "agentEnvironment.description":
    "이 워크스페이스의 에이전트 세션이 네트워크에 접근하는 방식과 사용하는 모델을 설정합니다. 모든 새 세션에 적용됩니다.",
  "agentEnvironment.loadFailed": "에이전트 설정을 불러오지 못했습니다.",
  "agentEnvironment.retry": "다시 시도",
  "agentEnvironment.readOnlyNote":
    "워크스페이스 관리자만 에이전트 설정을 변경할 수 있습니다.",
  "agentEnvironment.networkTitle": "네트워크 접근",
  "agentEnvironment.networkDescription":
    "GitHub와 모델 제공업체에는 항상 접근할 수 있습니다. 에이전트 샌드박스가 그 외에 접근할 수 있는 대상을 선택하세요.",
  "agentEnvironment.tierRegistriesTitle": "패키지 레지스트리 (권장)",
  "agentEnvironment.tierRegistriesDescription":
    "에이전트가 npm, PyPI, Go, Maven, crates, RubyGems, Docker Hub, Quay, GitHub Container Registry, Alpine에서 의존성을 설치할 수 있어 코드를 빌드하고 테스트할 수 있습니다.",
  "agentEnvironment.tierCustomTitle": "사용자 지정",
  "agentEnvironment.tierCustomDescription":
    "패키지 레지스트리와 아래에 입력한 호스트 이름에 접근할 수 있습니다.",
  "agentEnvironment.tierFullTitle": "전체 인터넷",
  "agentEnvironment.tierFullDescription":
    "bex 이그레스 프록시를 통해 HTTP(S)로 모든 공개 웹사이트에 접근할 수 있습니다. 모델 제공업체 API에 대한 직접 호출은 계속 차단되며(에이전트 자체 모델은 정상 작동), SSH와 그 외 비 HTTP 프로토콜은 사용할 수 없습니다.",
  "agentEnvironment.registryHostsSummary_other":
    "포함된 패키지 레지스트리 (호스트 {count}개)",
  "agentEnvironment.hostsLabel": "추가 호스트 이름",
  "agentEnvironment.hostsHelp":
    "한 줄에 호스트 이름 하나, 최대 {max}개. 정확한 이름만 입력하세요. 스킴, 포트, 경로, 와일드카드는 사용할 수 없습니다.",
  "agentEnvironment.hostsError.too_many_entries":
    "호스트 이름은 최대 {max}개까지 입력할 수 있습니다.",
  "agentEnvironment.hostsError.empty": "호스트 이름은 비워 둘 수 없습니다.",
  "agentEnvironment.hostsError.whitespace": '"{entry}" 앞뒤에 공백이 있습니다.',
  "agentEnvironment.hostsError.not_a_hostname":
    '"{entry}" 항목은 정확한 호스트 이름이 아닙니다. 스킴, 포트, 경로, 와일드카드 없이 api.example.com 같은 이름을 사용하세요.',
  "agentEnvironment.hostsError.ip_literal":
    '"{entry}" 항목은 IP 주소입니다. 대신 호스트 이름을 사용하세요.',
  "agentEnvironment.hostsError.private_name":
    '"{entry}" 항목은 프라이빗 또는 클러스터 로컬 이름이므로 허용할 수 없습니다.',
  "agentEnvironment.hostsError.already_baseline":
    '"{entry}" 항목은 이미 접근할 수 있습니다(또는 모델 프록시를 통해서만 접근 가능). 목록에서 제거하세요.',
  "agentEnvironment.hostsError.duplicate":
    '"{entry}" 항목이 두 번 이상 나열되어 있습니다.',
  "agentEnvironment.hostsError.invalid":
    "호스트 이름 목록이 올바르지 않습니다.",
  "agentEnvironment.modelLabel": "기본 모델",
  "agentEnvironment.modelPlaceholder": "제공업체 기본값",
  "agentEnvironment.modelHelp":
    "새 세션이 사용할 모델 ID입니다(예: claude-sonnet-4-5). 비워 두면 제공업체 기본값을 사용합니다.",
  "agentEnvironment.modelPlatformDefault": "플랫폼 기본값 ({model})",
  "agentEnvironment.modelCatalogHelp":
    "모델을 지정하지 않은 새 세션과 자동화는 이 모델을 사용합니다. 멤버는 세션마다 플랫폼 카탈로그의 다른 모델을 선택할 수 있습니다.",
  "agentEnvironment.modelInvalid":
    "공백이 없는 모델 ID를 사용하세요(최대 255자).",
  "agentEnvironment.modelNotOfferedError":
    "플랫폼 모델은 {model}을(를) 제공하지 않습니다. 목록에서 선택하세요.",
  "agentEnvironment.templateLabel": "기본 샌드박스",
  "agentEnvironment.templateHelp":
    "샌드박스를 지정하지 않은 새 세션과 자동화는 이 샌드박스에서 실행됩니다. 이후에 시작하는 세션에 적용되며, 멤버는 세션마다 다른 샌드박스를 고를 수도 있습니다.",
  "agentEnvironment.templateInvalidError":
    "{template}은(는) 샌드박스 템플릿이 아닙니다. 다음 중 하나를 고르세요: {templates}",
  "agentEnvironment.tierInvalid": "지원하지 않는 네트워크 접근 옵션입니다.",
  "agentEnvironment.forbidden":
    "워크스페이스 관리자만 에이전트 설정을 변경할 수 있습니다.",
  "agentEnvironment.saveFailed":
    "에이전트 설정을 저장하지 못했습니다. 다시 시도하세요.",
  "agentEnvironment.saveFailedReason":
    "에이전트 설정을 저장하지 못했습니다: {reason}",
  "agentEnvironment.save": "저장",
  "agentEnvironment.saved": "에이전트 설정을 저장했습니다",
  "agentEnvironment.modelKeyTitle": "모델 제공업체",
  "agentEnvironment.modelKeyDescription":
    "워크스페이스에서 자체 제공업체 키를 추가하지 않으면 에이전트 세션은 bex가 제공하는 모델을 사용합니다. 자체 키를 사용하면 세션이 제공업체를 직접 호출하며 bex는 샌드박스 컴퓨팅 비용만 청구합니다.",
  "agentEnvironment.modelSourceLabel": "모델 소스:",
  "agentEnvironment.modelSourcePlatform":
    "bex 제공 (모델 제공업체 비용 + 30%로 청구)",
  "agentEnvironment.modelSourceByo": "자체 키 (bex의 토큰 요금 없음)",
  "agentEnvironment.modelSourceNone":
    "없음: 에이전트 세션을 시작하려면 제공업체 키를 추가하세요",
  "agentEnvironment.modelKeyLabel": "제공업체 API 키",
  "agentEnvironment.modelKeyReplaceLabel": "제공업체 API 키 교체",
  "agentEnvironment.modelKeyPlaceholder": "sk-ant-…",
  "agentEnvironment.modelKeyPlaceholderSet":
    "키가 저장되어 있습니다. 교체하려면 새 키를 입력하세요",
  "agentEnvironment.modelKeyHelp":
    "쓰기 전용: 키는 안전하게 저장되며 다시 표시되지 않습니다.",
  "agentEnvironment.modelKeySave": "키 저장",
  "agentEnvironment.modelKeyClear": "키 제거",
  "agentEnvironment.modelKeyClearTitle": "모델 제공업체 키를 제거하시겠습니까?",
  "agentEnvironment.modelKeyClearBody":
    "에이전트 세션은 다음 모델 요청부터 이 키를 사용하지 않습니다. 키는 다시 표시할 수 없으므로 복원하려면 직접 붙여넣어야 합니다.",
  "agentEnvironment.modelKeyClearConfirm": "키 제거",
  "agentEnvironment.modelKeySaved": "모델 키를 저장했습니다",
  "agentEnvironment.modelKeyCleared": "모델 키를 제거했습니다",
  "agentEnvironment.modelKeyInvalid":
    "공백 없이 키를 입력하세요(최대 4,096자).",
  "agentEnvironment.modelKeySaveFailed":
    "모델 키를 저장하지 못했습니다. 다시 시도하세요.",
  "agentEnvironment.spendTitle": "에이전트 모델 지출",
  "agentEnvironment.spendPricing":
    "모델 제공업체 비용 + 30%로 청구됩니다. 한도에 도달하면 이번 달 남은 기간 동안 새 모델 요청이 중단됩니다.",
  "agentEnvironment.spendSummary": "이번 달 {cap} 중 {used} 사용",
  "agentEnvironment.spendSummaryCeiling":
    "결제 크레딧 초과 지출 {cap} 중 {used}, 이번 달 총 {total}",
  "agentEnvironment.spendMeterValue": "{cap} 중 {used}",
  "agentEnvironment.spendUnavailable": "현재 지출 정보를 확인할 수 없습니다.",
  "agentEnvironment.spendTierNextCharge":
    "신뢰 등급 {tier}: 결제 크레딧이 에이전트 모델 지출을 먼저 충당하며, 남은 지출이 {amount}에 도달하면 카드로 청구됩니다.",
  "agentEnvironment.spendTierNextChargeCredit":
    "신뢰 등급 {tier}: 이번 결제 기간의 에이전트 모델 지출 중 처음 {credit}은 결제 크레딧이 충당하며, 그 초과분이 {amount}에 도달하면 카드로 청구됩니다.",
  "agentEnvironment.spendTierMonthEnd":
    "신뢰 등급 {tier}: 에이전트 모델 지출은 월말에 청구됩니다.",
  "agentEnvironment.spendTierNoCharge":
    "신뢰 등급 {tier}: 에이전트 모델 지출은 월 중간에 카드로 청구되지 않습니다.",
  "agentEnvironment.spendTierNew":
    "새 워크스페이스는 결제 크레딧을 제외한 에이전트 모델 지출이 {amount}에 도달하면 청구됩니다. 도달하는 즉시 카드가 청구되고, 결제에 성공하면 세션이 계속 실행되며 한도는 요금제의 상한까지 올라갑니다.",
  "agentEnvironment.spendTierLocked":
    "결제 실패 또는 분쟁으로 이 워크스페이스가 제한되었습니다. 결제에서 해결하면 제한이 해제됩니다.",
  "agentEnvironment.spendCapLabel": "월 지출 한도 (USD)",
  "agentEnvironment.spendCapSave": "한도 저장",
  "agentEnvironment.spendCapReset": "요금제 기본값으로 재설정",
  "agentEnvironment.spendCapHelp":
    "요금제 기본값 {plan}. 관리자는 최대 {max}까지 설정할 수 있습니다.",
  "agentEnvironment.spendCapInvalid":
    "$0보다 크고 {max} 이하인 금액을 입력하세요.",
  "agentEnvironment.spendCapSaved": "지출 한도를 저장했습니다",
  "agentEnvironment.spendCapResetDone":
    "지출 한도를 요금제 기본값으로 재설정했습니다",
  "agentEnvironment.spendCapSaveFailed":
    "지출 한도를 저장하지 못했습니다. 다시 시도하세요.",
  "agentEnvironment.secrets.title": "에이전트 시크릿",
  "agentEnvironment.secrets.description":
    "세션에 환경 변수로 제공할 수 있는 API 키와 토큰입니다. 값은 쓰기 전용이라 다시 읽을 수 없으며, 대화 기록에서는 가려집니다.",
  "agentEnvironment.secrets.loadFailed":
    "에이전트 시크릿을 불러오지 못했습니다.",
  "agentEnvironment.secrets.empty": "아직 에이전트 시크릿이 없습니다.",
  "agentEnvironment.secrets.deleteLabel": "{name} 삭제",
  "agentEnvironment.secrets.deleteTitle": "{name} 시크릿을 삭제하시겠습니까?",
  "agentEnvironment.secrets.deleteBody":
    "이 시크릿을 사용하는 세션은 다시 설정할 때까지 다음 턴에서 실패합니다.",
  "agentEnvironment.secrets.deleteConfirm": "시크릿 삭제",
  "agentEnvironment.secrets.nameLabel": "시크릿 이름",
  "agentEnvironment.secrets.namePlaceholder": "STRIPE_API_KEY",
  "agentEnvironment.secrets.valueLabel": "시크릿 값",
  "agentEnvironment.secrets.valuePlaceholder": "값",
  "agentEnvironment.secrets.save": "저장",
  "agentEnvironment.secrets.help":
    "기존 이름으로 저장하면 값이 교체됩니다. 세션은 다음 턴부터 변경 사항을 반영합니다.",
  "agentEnvironment.secrets.readOnly":
    "워크스페이스 관리자만 에이전트 시크릿을 추가, 변경, 삭제할 수 있습니다.",
  "agentEnvironment.secrets.saved": "{name} 시크릿을 저장했습니다",
  "agentEnvironment.secrets.deleted": "{name} 시크릿을 삭제했습니다",
  "agentEnvironment.secrets.nameInvalid":
    "문자, 숫자, _만 사용하고 문자 또는 _로 시작하세요(최대 128자).",
  "agentEnvironment.secrets.nameReserved":
    "bex가 직접 설정하는 환경 변수이므로 시크릿 이름으로 사용할 수 없습니다.",
  "agentEnvironment.secrets.valueRequired": "값을 입력하세요.",
  "agentEnvironment.secrets.valueInvalid": "값은 최대 32 KiB까지 가능합니다.",
  "agentEnvironment.secrets.limitExceeded":
    "에이전트 시크릿 한도에 도달했습니다.",
  "agentEnvironment.secrets.notFound":
    "이 시크릿이 더 이상 존재하지 않습니다. 다른 사람이 방금 삭제했을 수 있습니다.",
  "agentEnvironment.secrets.unavailable":
    "이 배포에서는 에이전트 시크릿을 사용할 수 없습니다.",
  "agentEnvironment.secrets.forbidden":
    "워크스페이스 관리자만 에이전트 시크릿을 변경할 수 있습니다.",
  "agentEnvironment.secrets.saveFailed":
    "변경 사항을 저장하지 못했습니다. 다시 시도하세요.",
  "agentEnvironment.secrets.valueKeepPlaceholder": "현재 값 유지",
  "agentEnvironment.secrets.editLabel": "{name} 편집",
  "agentEnvironment.secrets.scopeLabel": "범위",
  "agentEnvironment.secrets.scopeWorkspace": "모든 세션",
  "agentEnvironment.secrets.scopeRepo": "저장소 하나",
  "agentEnvironment.secrets.scopeExplicit": "선택한 경우에만",
  "agentEnvironment.secrets.scopeBadgeRepo": "저장소: {repo}",
  "agentEnvironment.secrets.repoLabel": "저장소",
  "agentEnvironment.secrets.repoPlaceholder": "owner/name",
  "agentEnvironment.secrets.repoEmpty": "일치하는 연결된 저장소가 없습니다.",
  "agentEnvironment.secrets.repoInvalid":
    "저장소를 owner/name 형식으로 입력하세요.",
  "agentEnvironment.repoEnvs.title": "저장소 환경",
  "agentEnvironment.repoEnvs.description":
    "에이전트 세션이 각 저장소를 준비하는 방식입니다. 설정 단계는 각 세션의 에이전트가 시작되기 전에 저장소 루트에서 세션의 시크릿과 함께 순서대로 실행됩니다. 검사는 에이전트가 결과물을 전달하기 전에 실행하는 lint, test 같은 명령입니다.",
  "agentEnvironment.repoEnvs.loadFailed": "저장소 환경을 불러오지 못했습니다.",
  "agentEnvironment.repoEnvs.emptyList": "아직 저장소 환경이 없습니다.",
  "agentEnvironment.repoEnvs.setupSummary": "설정: {names}",
  "agentEnvironment.repoEnvs.checksSummary": "검사: {names}",
  "agentEnvironment.repoEnvs.noSetup": "설정 단계 없음",
  "agentEnvironment.repoEnvs.noChecks": "검사 없음",
  "agentEnvironment.repoEnvs.noEnvironmentSummary":
    "환경 없음 · 세션은 이 저장소의 클론에서 시작됩니다",
  "agentEnvironment.repoEnvs.editLabel": "{repo} 편집",
  "agentEnvironment.repoEnvs.viewLabel": "{repo} 보기",
  "agentEnvironment.repoEnvs.deleteLabel": "{repo} 환경 삭제",
  "agentEnvironment.repoEnvs.deleteTitle": "{repo} 환경을 삭제하시겠습니까?",
  "agentEnvironment.repoEnvs.deleteBody":
    "다음 턴부터 이 저장소의 세션은 설정 단계와 검사 없이 시작됩니다.",
  "agentEnvironment.repoEnvs.deleteConfirm": "환경 삭제",
  "agentEnvironment.repoEnvs.add": "환경 추가",
  "agentEnvironment.repoEnvs.help":
    "저장하면 저장소의 환경 전체가 교체됩니다. 세션은 다음 턴부터 변경 사항을 반영합니다.",
  "agentEnvironment.repoEnvs.readOnly":
    "워크스페이스 관리자만 저장소 환경을 추가, 변경, 삭제할 수 있습니다.",
  "agentEnvironment.repoEnvs.saved": "{repo} 환경을 저장했습니다",
  "agentEnvironment.repoEnvs.deleted": "{repo} 환경을 삭제했습니다",
  "agentEnvironment.repoEnvs.createTitle": "저장소 환경 추가",
  "agentEnvironment.repoEnvs.editTitle": "{repo} 편집",
  "agentEnvironment.repoEnvs.dialogDescription":
    "설정 단계는 각 세션의 에이전트가 시작되기 전에 저장소 루트에서 세션의 시크릿과 함께 순서대로 실행됩니다. 단계가 실패하면 에이전트가 시작되기 전에 턴이 종료됩니다. 검사는 에이전트가 결과물을 전달하기 전에 실행하는 명령입니다.",
  "agentEnvironment.repoEnvs.repoLabel": "저장소",
  "agentEnvironment.repoEnvs.repoPlaceholder": "owner/name",
  "agentEnvironment.repoEnvs.repoEmpty": "일치하는 연결된 저장소가 없습니다.",
  "agentEnvironment.repoEnvs.setupTitle": "설정 단계",
  "agentEnvironment.repoEnvs.setupHint":
    "도구와 의존성을 설치합니다. 각 단계는 bash로 순서대로 실행되며, 최대 10단계, 단계당 10분입니다.",
  "agentEnvironment.repoEnvs.checksTitle": "검사",
  "agentEnvironment.repoEnvs.checksHint":
    "lint, test, build 같은 명령입니다. 에이전트가 결과물을 전달하기 전에 저장소 루트에서 각 명령을 실행하고 결과를 보고하며, bex가 직접 실행하지는 않습니다. 최대 10개.",
  "agentEnvironment.repoEnvs.addSetup": "설정 단계 추가",
  "agentEnvironment.repoEnvs.addCheck": "검사 추가",
  "agentEnvironment.repoEnvs.setupNameLabel": "설정 단계 {position} 이름",
  "agentEnvironment.repoEnvs.setupRunLabel": "설정 단계 {position} 명령",
  "agentEnvironment.repoEnvs.setupMoveUp": "설정 단계 {position} 위로 이동",
  "agentEnvironment.repoEnvs.setupMoveDown": "설정 단계 {position} 아래로 이동",
  "agentEnvironment.repoEnvs.setupRemove": "설정 단계 {position} 제거",
  "agentEnvironment.repoEnvs.checkNameLabel": "검사 {position} 이름",
  "agentEnvironment.repoEnvs.checkRunLabel": "검사 {position} 명령",
  "agentEnvironment.repoEnvs.checkMoveUp": "검사 {position} 위로 이동",
  "agentEnvironment.repoEnvs.checkMoveDown": "검사 {position} 아래로 이동",
  "agentEnvironment.repoEnvs.checkRemove": "검사 {position} 제거",
  "agentEnvironment.repoEnvs.setupNamePlaceholder": "deps",
  "agentEnvironment.repoEnvs.setupRunPlaceholder": "npm ci",
  "agentEnvironment.repoEnvs.checkNamePlaceholder": "test",
  "agentEnvironment.repoEnvs.checkRunPlaceholder": "npm test",
  "agentEnvironment.repoEnvs.close": "닫기",
  "agentEnvironment.repoEnvs.cancel": "취소",
  "agentEnvironment.repoEnvs.save": "저장",
  "agentEnvironment.repoEnvs.nameRequired": "이름을 입력하세요.",
  "agentEnvironment.repoEnvs.nameInvalid":
    "이름은 문자 또는 숫자로 시작해야 하며 문자, 숫자, 공백, '.', '_', '-'만 사용할 수 있습니다(최대 64자).",
  "agentEnvironment.repoEnvs.nameDuplicate":
    "이 목록의 다른 행이 이미 이 이름을 사용하고 있습니다.",
  "agentEnvironment.repoEnvs.runRequired": "명령을 입력하세요.",
  "agentEnvironment.repoEnvs.setupRunTooLong":
    "설정 명령은 최대 8 KiB까지 가능합니다.",
  "agentEnvironment.repoEnvs.checkRunTooLong":
    "검사 명령은 최대 2 KiB까지 가능합니다.",
  "agentEnvironment.repoEnvs.setupTooMany":
    "환경에는 설정 단계를 최대 10개까지 둘 수 있습니다.",
  "agentEnvironment.repoEnvs.checksTooMany":
    "환경에는 검사를 최대 10개까지 둘 수 있습니다.",
  "agentEnvironment.repoEnvs.environmentEmpty":
    "설정 단계나 검사를 하나 이상 추가하세요. 모두 제거하려면 대신 환경을 삭제하세요.",
  "agentEnvironment.repoEnvs.environmentTooLarge":
    "환경의 명령은 합쳐서 최대 64 KiB까지 가능합니다. 명령을 줄여서 저장하세요.",
  "agentEnvironment.repoEnvs.repoInvalid":
    "저장소를 owner/name 형식으로 입력하세요.",
  "agentEnvironment.repoEnvs.repoExists":
    "이 저장소에는 이미 환경이 있습니다. 목록에서 편집하세요.",
  "agentEnvironment.repoEnvs.setupRefused":
    "설정 단계가 거부되었습니다. 각 이름이 올바르고 고유한지, 각 명령이 8 KiB 이하인지 확인하세요.",
  "agentEnvironment.repoEnvs.checksRefused":
    "검사가 거부되었습니다. 각 이름이 올바르고 고유한지, 각 명령이 2 KiB 이하인지 확인하세요.",
  "agentEnvironment.repoEnvs.invalid":
    "이 환경이 거부되었습니다. 저장소, 설정 단계, 검사를 확인하세요.",
  "agentEnvironment.repoEnvs.limitExceeded":
    "이 워크스페이스가 저장소 환경 50개 한도에 도달했습니다. 하나를 삭제한 후 추가하세요.",
  "agentEnvironment.repoEnvs.notFound":
    "이 저장소에 더 이상 환경이 없습니다. 다른 사람이 방금 삭제했을 수 있습니다.",
  "agentEnvironment.repoEnvs.unavailable":
    "이 배포에서는 저장소 환경을 사용할 수 없습니다.",
  "agentEnvironment.repoEnvs.forbidden":
    "워크스페이스 관리자만 저장소 환경을 변경할 수 있습니다.",
  "agentEnvironment.repoEnvs.saveFailed":
    "변경 사항을 저장하지 못했습니다. 다시 시도하세요.",
  "agentEnvironment.repoEnvs.builds.status.queued": "대기 중",
  "agentEnvironment.repoEnvs.builds.status.building": "빌드 중",
  "agentEnvironment.repoEnvs.builds.status.success": "준비됨",
  "agentEnvironment.repoEnvs.builds.status.failed": "실패",
  "agentEnvironment.repoEnvs.builds.status.cancelled": "취소됨",
  "agentEnvironment.repoEnvs.builds.trigger.environmentSaved":
    "설정 단계 변경됨",
  "agentEnvironment.repoEnvs.builds.trigger.secretChanged":
    "저장소 시크릿 변경됨",
  "agentEnvironment.repoEnvs.builds.trigger.manual": "수동 빌드",
  "agentEnvironment.repoEnvs.builds.trigger.refresh": "매일 새로 고침",
  "agentEnvironment.repoEnvs.builds.trigger.firstUse": "첫 세션",
  "agentEnvironment.repoEnvs.builds.failure.setupFailed":
    "설정 단계가 실패했습니다.",
  "agentEnvironment.repoEnvs.builds.failure.stepTimeout":
    "설정 단계가 3시간 제한을 초과했습니다.",
  "agentEnvironment.repoEnvs.builds.failure.buildTimeout":
    "빌드가 3시간 제한을 초과했습니다.",
  "agentEnvironment.repoEnvs.builds.failure.checkoutFailed":
    "저장소의 기본 브랜치를 체크아웃하지 못했습니다.",
  "agentEnvironment.repoEnvs.builds.failure.storageLimitReached":
    "스냅샷이 이 워크스페이스의 샌드박스 스토리지 한도를 초과하게 됩니다.",
  "agentEnvironment.repoEnvs.builds.failure.internalError":
    "bex 측에서 빌드를 완료하지 못했습니다. 다시 시도하세요.",
  "agentEnvironment.repoEnvs.builds.failure.unknown": "빌드에 실패했습니다.",
  "agentEnvironment.repoEnvs.builds.title": "{repo}의 빌드",
  "agentEnvironment.repoEnvs.builds.openLabel": "{repo}의 빌드",
  "agentEnvironment.repoEnvs.builds.description":
    "세션은 설정 단계가 현재와 일치하는 가장 최근의 성공한 빌드에서 시작됩니다. 일치하는 빌드가 없으면 각 턴을 시작할 때 설정 단계를 대신 실행합니다.",
  "agentEnvironment.repoEnvs.builds.buildNow": "지금 빌드",
  "agentEnvironment.repoEnvs.builds.snapshotNote":
    "설정 단계가 쓰는 파일은 스냅샷에 보관되므로 자격 증명을 파일에 쓰지 마세요. 시크릿은 환경 변수로 각 단계에 전달되며 보관되지 않습니다.",
  "agentEnvironment.repoEnvs.builds.readOnly":
    "워크스페이스 관리자만 빌드를 시작할 수 있습니다.",
  "agentEnvironment.repoEnvs.builds.forbidden":
    "워크스페이스 관리자만 빌드를 시작할 수 있습니다.",
  "agentEnvironment.repoEnvs.builds.queued":
    "{repo}의 빌드를 대기열에 추가했습니다",
  "agentEnvironment.repoEnvs.builds.rateLimited":
    "이 저장소는 최근 24시간 동안 이미 12번 빌드를 시작했습니다. 나중에 다시 시도하세요.",
  "agentEnvironment.repoEnvs.builds.rateLimitedUntil":
    "이 저장소는 최근 24시간 동안 이미 12번 빌드를 시작했습니다. 다음 빌드는 {time}에 시작할 수 있습니다.",
  "agentEnvironment.repoEnvs.builds.unavailable":
    "이 배포에서는 환경 빌드를 사용할 수 없습니다.",
  "agentEnvironment.repoEnvs.builds.buildFailed":
    "빌드를 시작하지 못했습니다. 다시 시도하세요.",
  "agentEnvironment.repoEnvs.builds.loadFailed": "빌드를 불러오지 못했습니다.",
  "agentEnvironment.repoEnvs.builds.none": "아직 빌드가 없습니다.",
  "agentEnvironment.repoEnvs.builds.noneLog":
    "이 저장소는 아직 빌드된 적이 없습니다. 지금 빌드를 실행하면 저장소를 클론하고, 설정 단계가 있으면 실행한 뒤 그 결과를 스냅샷으로 보관합니다.",
  "agentEnvironment.repoEnvs.builds.historyLabel": "빌드 기록",
  "agentEnvironment.repoEnvs.builds.logTitle": "빌드 로그",
  "agentEnvironment.repoEnvs.builds.logFailed":
    "이 빌드의 로그를 불러오지 못했습니다.",
  "agentEnvironment.repoEnvs.builds.took": "{duration} 소요",
  "agentEnvironment.repoEnvs.builds.imageRemoved": "스냅샷 삭제됨",
  "agentEnvironment.repoEnvs.builds.notBuilt": "아직 빌드되지 않음",
  "agentEnvironment.repoEnvs.builds.noSteps.queued":
    "이 빌드는 시작을 기다리고 있습니다. 빌드는 워크스페이스의 에이전트 샌드박스 한도를 세션과 공유합니다.",
  "agentEnvironment.repoEnvs.builds.noSteps.building":
    "설정 단계를 실행 중입니다. 빌드가 끝나면 로그가 여기에 표시됩니다.",
  "agentEnvironment.repoEnvs.builds.noSteps.success":
    "이 빌드는 설정 단계를 실행하지 않았습니다. 스냅샷은 저장소의 클론입니다.",
  "agentEnvironment.repoEnvs.builds.noSteps.cancelled":
    "이 빌드는 취소되었습니다. 더 새로운 빌드로 대체되었거나, 해당 환경이 삭제되었거나 설정 단계가 없어졌습니다.",
  "agentEnvironment.repoEnvs.builds.noSteps.failed":
    "실행된 설정 단계가 없습니다.",
  "agentEnvironment.repoEnvs.builds.noSteps.other":
    "이 빌드에는 기록된 단계가 없습니다.",
  "agentEnvironment.repoEnvs.builds.stepExit": "종료 {code}",
  "agentEnvironment.repoEnvs.builds.stepKilled": "중지됨",
  "agentEnvironment.repoEnvs.builds.noOutput": "출력 없음.",
  "agentEnvironment.skills.title": "에이전트 스킬",
  "agentEnvironment.skills.description":
    "이 워크스페이스의 모든 에이전트 세션이 SKILL.md 파일로 받는 재사용 가능한 지침입니다. 에이전트는 작업에 맞을 때 또는 요청받았을 때만 스킬을 적용합니다.",
  "agentEnvironment.skills.loadFailed": "에이전트 스킬을 불러오지 못했습니다.",
  "agentEnvironment.skills.empty": "아직 에이전트 스킬이 없습니다.",
  "agentEnvironment.skills.onlyWhenAsked": "요청 시에만",
  "agentEnvironment.skills.enabledLabel": "{name} 사용",
  "agentEnvironment.skills.editLabel": "{name} 편집",
  "agentEnvironment.skills.viewLabel": "{name} 보기",
  "agentEnvironment.skills.exportLabel": "{name} 다운로드 (SKILL.md)",
  "agentEnvironment.skills.deleteLabel": "{name} 삭제",
  "agentEnvironment.skills.deleteTitle": "{name} 스킬을 삭제하시겠습니까?",
  "agentEnvironment.skills.deleteBody":
    "새 에이전트 턴부터 이 스킬을 받지 않습니다. 이미 실행된 세션의 대화 기록은 유지됩니다.",
  "agentEnvironment.skills.deleteConfirm": "스킬 삭제",
  "agentEnvironment.skills.new": "새 스킬",
  "agentEnvironment.skills.import": "SKILL.md 가져오기",
  "agentEnvironment.skills.help":
    "멤버는 스킬을 사용할 수 있으며, 관리자만 추가하거나 변경할 수 있습니다.",
  "agentEnvironment.skills.readOnly":
    "워크스페이스 관리자만 에이전트 스킬을 추가하거나 변경할 수 있습니다.",
  "agentEnvironment.skills.createTitle": "새 스킬",
  "agentEnvironment.skills.editTitle": "{name} 편집",
  "agentEnvironment.skills.viewTitle": "{name}",
  "agentEnvironment.skills.dialogDescription":
    "에이전트는 설명을 읽고 스킬을 적용할 시점을 판단하며, 적용할 때 지침을 따릅니다.",
  "agentEnvironment.skills.nameLabel": "이름",
  "agentEnvironment.skills.namePlaceholder": "run-integration-tests",
  "agentEnvironment.skills.descriptionLabel": "설명",
  "agentEnvironment.skills.descriptionPlaceholder":
    "이 스킬을 사용할 시점을 한 줄로 입력하세요",
  "agentEnvironment.skills.onlyWhenAskedLabel": "내가 요청할 때만",
  "agentEnvironment.skills.onlyWhenAskedHint":
    "작성 창에서 호출하거나 프롬프트에 @skills:name을 입력하세요.",
  "agentEnvironment.skills.bodyLabel": "지침",
  "agentEnvironment.skills.bodyPlaceholder":
    "에이전트가 따를 단계를 Markdown으로 작성하세요.",
  "agentEnvironment.skills.contentLabel": "SKILL.md",
  "agentEnvironment.skills.editAsFile": "SKILL.md로 편집",
  "agentEnvironment.skills.editAsFields": "필드로 편집",
  "agentEnvironment.skills.history.tab": "버전 기록",
  "agentEnvironment.skills.history.editTab": "편집",
  "agentEnvironment.skills.history.current": "현재",
  "agentEnvironment.skills.history.changes": "변경 사항",
  "agentEnvironment.skills.history.content": "내용",
  "agentEnvironment.skills.history.load": "편집기로 불러오기",
  "agentEnvironment.skills.history.loadMore": "더 보기",
  "agentEnvironment.skills.history.noChanges":
    "이 버전은 변경된 내용이 없습니다.",
  "agentEnvironment.skills.history.loadFailed":
    "버전 기록을 불러오지 못했습니다.",
  "agentEnvironment.skills.history.versionFailed":
    "이 버전을 불러오지 못했습니다.",
  "agentEnvironment.skills.history.loadedNotice":
    "불러온 버전: {version}. 저장하면 새 버전으로 보관됩니다.",
  "agentEnvironment.skills.viewTab": "미리보기",
  "agentEnvironment.skills.save": "스킬 저장",
  "agentEnvironment.skills.cancel": "취소",
  "agentEnvironment.skills.close": "닫기",
  "agentEnvironment.skills.saved": "{name} 스킬을 저장했습니다",
  "agentEnvironment.skills.deleted": "{name} 스킬을 삭제했습니다",
  "agentEnvironment.skills.readFailed":
    "스킬을 열지 못했습니다. 다시 시도하세요.",
  "agentEnvironment.skills.importFailed": "해당 파일을 읽지 못했습니다.",
  "agentEnvironment.skills.nameRequired": "이름을 입력하세요.",
  "agentEnvironment.skills.nameInvalid":
    "소문자, 숫자, 단일 하이픈만 사용할 수 있으며 최대 64자입니다.",
  "agentEnvironment.skills.descriptionRequired": "한 줄 설명을 입력하세요.",
  "agentEnvironment.skills.descriptionInvalid":
    "설명은 최대 1,024자의 한 줄로 작성하세요.",
  "agentEnvironment.skills.bodyInvalid": "지침은 64 KiB로 제한됩니다.",
  "agentEnvironment.skills.invalid":
    "스킬이 올바르지 않습니다. 이름, 설명, 지침을 확인하세요.",
  "agentEnvironment.skills.limitExceeded":
    "에이전트 스킬 한도에 도달했습니다(워크스페이스당 100개, 활성화된 스킬 합계 1 MiB).",
  "agentEnvironment.skills.conflict":
    "스킬을 연 이후 내용이 변경되었거나 이미 사용 중인 이름입니다. 닫았다가 다시 열어 최신 내용을 확인하세요.",
  "agentEnvironment.skills.notFound": "해당 스킬이 더 이상 존재하지 않습니다.",
  "agentEnvironment.skills.unavailable":
    "이 배포에서는 에이전트 스킬을 사용할 수 없습니다.",
  "agentEnvironment.skills.forbidden":
    "워크스페이스 관리자만 에이전트 스킬을 변경할 수 있습니다.",
  "agentEnvironment.skills.saveFailed":
    "변경 사항을 저장하지 못했습니다. 다시 시도하세요.",
  "agentEnvironment.agentsTitle": "사용 가능한 에이전트",
  "agentEnvironment.agentsDescription":
    "멤버가 세션을 시작할 때 사용할 수 있는 에이전트를 선택합니다. 에이전트를 꺼도 실행 중인 세션은 계속 실행됩니다.",
  "agentEnvironment.agentsDataUseNote":
    "모델 제공업체가 세션에서 전송된 내용을 학습에 사용할 수 있습니다.",
  "agentEnvironment.agentsDataUseTitle": "{agent} 에이전트를 켜시겠습니까?",
  "agentEnvironment.agentsDataUseBody":
    "이 에이전트의 모델 제공업체는 세션이 전송하는 프롬프트, 코드, 파일, 컨텍스트와 그에 대한 응답을 모델 학습에 사용할 수 있습니다. 켜면 관리자인 회원님이 워크스페이스를 대신하여 이를 인정한다는 사실이 기록됩니다.",
  "agentEnvironment.agentsDataUseConfirm": "확인하고 켜기",
  "agentEnvironment.agentsSaved": "사용 가능한 에이전트를 업데이트했습니다",
  "agentEnvironment.agentsSaveFailed":
    "사용 가능한 에이전트를 업데이트하지 못했습니다. 다시 시도하세요.",
  "agentEnvironment.githubCliLabel": "GitHub CLI (gh)",
  "agentEnvironment.githubCliHelp":
    "끄면 이 워크스페이스의 모든 에이전트 세션(실행 중인 세션 포함)에서 gh를 사용할 수 없습니다. 세션 브랜치로의 Git 푸시와 bex의 풀 리퀘스트 도구는 계속 작동합니다.",
  "agentEnvironment.githubCliTurnedOn": "에이전트 세션의 GitHub CLI를 켰습니다",
  "agentEnvironment.githubCliTurnedOff":
    "에이전트 세션의 GitHub CLI를 껐습니다",
  "agentEnvironment.githubCliSaveFailed":
    "GitHub CLI 설정을 변경하지 못했습니다. 다시 시도하세요.",
  "agentEnvironment.githubCliMandatoryLabel": "끄기를 필수로 설정",
  "agentEnvironment.githubCliMandatoryHelp":
    "GitHub CLI가 꺼져 있는 동안 적용됩니다. 이때는 어떤 자동화나 세션도 gh를 다시 켤 수 없습니다.",
  "agentEnvironment.githubCliMandatoryTurnedOn":
    "GitHub CLI 끄기를 필수로 설정했습니다",
  "agentEnvironment.githubCliMandatoryTurnedOff":
    "GitHub CLI 끄기 필수 설정을 해제했습니다",
  "agentEnvironment.githubCliMandatorySaveFailed":
    "GitHub CLI 끄기 필수 설정을 변경하지 못했습니다. 다시 시도하세요.",
  "agentEnvironment.githubCliAutomationsLabel": "자동화의 GitHub CLI",
  "agentEnvironment.githubCliAutomationsHelp":
    "자동화가 시작하는 세션의 gh입니다. 자동화에서 따로 설정하지 않으면 이 값을 사용합니다. 상속은 위 스위치를 따릅니다.",
  "agentEnvironment.githubCliAutomationsInherited":
    "이제 자동화가 GitHub CLI 설정을 상속합니다",
  "agentEnvironment.githubCliAutomationsTurnedOn":
    "자동화의 GitHub CLI를 켰습니다",
  "agentEnvironment.githubCliAutomationsTurnedOff":
    "자동화의 GitHub CLI를 껐습니다",
  "agentEnvironment.githubCliAutomationsSaveFailed":
    "자동화의 GitHub CLI를 변경하지 못했습니다. 다시 시도하세요.",
  "agentEnvironment.githubCliAutomationsLocked":
    "GitHub CLI 끄기가 필수이므로 자동화에서 gh를 켤 수 없습니다.",
  "agentEnvironment.modelsTitle": "멤버가 선택할 수 있는 모델",
  "agentEnvironment.modelsDescription":
    "멤버가 세션, 메시지, 자동화에서 선택할 수 있는 플랫폼 모델을 고릅니다. 전체 모델을 허용하거나, 모델별 또는 제공업체별로 일부만 허용할 수 있습니다. 끈 모델을 이미 사용 중인 세션이나 자동화는 다음 턴부터 기본 모델로 실행됩니다.",
  "agentEnvironment.modelsDefaultLocked":
    "세션이 대신 사용하는 모델이므로 플랫폼 기본 모델은 항상 켜져 있습니다.",
  "agentEnvironment.modelsNew": "카탈로그에 새로 추가됨",
  "agentEnvironment.modelsTurnedOn": "멤버용 {model} 모델을 켰습니다",
  "agentEnvironment.modelsTurnedOff": "멤버용 {model} 모델을 껐습니다",
  "agentEnvironment.modelsInvalid":
    "모델을 업데이트하지 못했습니다. 플랫폼 기본 모델은 켜져 있어야 하며, 목록에는 플랫폼 카탈로그의 모델만 넣을 수 있습니다. 페이지를 새로고침해 현재 카탈로그를 확인하세요.",
  "agentEnvironment.modelsSaveFailed":
    "멤버가 선택할 수 있는 모델을 업데이트하지 못했습니다. 다시 시도하세요.",
  "agentEnvironment.modelsFilterLabel": "멤버가 선택할 수 있는 모델 필터 방식",
  "agentEnvironment.modelsAll": "전체 모델",
  "agentEnvironment.modelsByModel": "모델별",
  "agentEnvironment.modelsByProvider": "제공업체별",
  "agentEnvironment.modelsAllHelp":
    "멤버는 이후 플랫폼에 추가되는 모델을 포함해 모든 플랫폼 모델을 선택할 수 있습니다. 모델을 끄려면 모델별 또는 제공업체별로 필터링하세요.",
  "agentEnvironment.modelsByModelHelp":
    "멤버는 여기에서 켠 모델만 선택할 수 있습니다. 이후 플랫폼에 추가되는 모델은 여기의 모든 모델이 켜져 있어도 직접 켤 때까지 꺼진 상태로 유지됩니다.",
  "agentEnvironment.modelsByProviderHelp":
    "멤버는 허용한 제공업체의 모든 모델을 선택할 수 있으며, 이후 플랫폼에 추가되는 모델도 포함됩니다. 다른 제공업체의 모델은 꺼진 상태로 유지됩니다.",
  "agentEnvironment.modelsProviderDefault": "{model} (기본 모델, 항상 켜짐)",
  "agentEnvironment.modelsProviderLastLocked":
    "제공업체는 최소 하나 이상 허용되어야 합니다. 기본 모델만 제공하려면 모델별로 필터링하세요.",
  "agentEnvironment.modelsProviderTurnedOn":
    "멤버용 {provider} 모델을 켰습니다",
  "agentEnvironment.modelsProviderTurnedOff":
    "멤버용 {provider} 모델을 껐습니다",
  "agentEnvironment.modelsAllowedAll":
    "이제 멤버는 이후 플랫폼에 추가되는 모델을 포함해 모든 모델 중에서 선택합니다",
  "agentEnvironment.modelsFilteredByProvider":
    "이제 멤버는 허용한 제공업체의 모델 중에서 선택합니다",
  "agentEnvironment.modelsFilteredByModel":
    "이제 멤버는 허용한 모델 중에서 선택합니다",
  "agentEnvironment.modelsProvidersInvalid":
    "제공업체를 업데이트하지 못했습니다. 목록에는 플랫폼 카탈로그의 제공업체가 하나 이상 있어야 합니다. 페이지를 새로고침해 현재 카탈로그를 확인하세요.",
  "agentEnvironment.modelsAllowAllInvalid":
    "멤버가 선택할 수 있는 모델을 변경하지 못했습니다. 이 워크스페이스는 더 이상 플랫폼 모델 카탈로그를 사용하지 않습니다. 페이지를 새로고침해 현재 설정을 확인하세요.",
  "agentEnvironment.modelOffOption": "{model} (꺼짐)",
  "agentEnvironment.modelDefaultOffNote":
    "{model} 모델이 꺼져 있으므로, 모델을 지정하지 않은 세션과 자동화는 관리자가 켜진 모델을 선택하거나 {model} 모델을 다시 켤 때까지 플랫폼 기본 모델인 {fallback} 모델을 사용합니다.",
  "agentEnvironment.modelDefaultRetiredNote":
    "{model} 모델이 더 이상 플랫폼 카탈로그에 없으므로, 모델을 지정하지 않은 세션과 자동화는 관리자가 다른 모델을 선택할 때까지 플랫폼 기본 모델인 {fallback} 모델을 사용합니다.",
  "agentEnvironment.idleTimeoutTitle": "유휴 시간 제한",
  "agentEnvironment.idleTimeoutDescription":
    "턴이 끝나거나 마지막 편집기 연결이 끊긴 뒤 세션의 샌드박스가 유지되는 시간입니다. 닫힌 세션에 메시지를 보내면 대화를 이어 가는 새 샌드박스가 시작됩니다. 자동화의 세션과 다른 세션이 시작한 세션의 샌드박스는 턴이 끝나는 즉시 닫힙니다.",
  "agentEnvironment.idleTimeoutLabel": "분",
  "agentEnvironment.idleTimeoutSave": "시간 제한 저장",
  "agentEnvironment.idleTimeoutHelp":
    "{min}~{max}분. 설정하지 않은 워크스페이스는 {min}분을 사용합니다.",
  "agentEnvironment.idleTimeoutInvalid":
    "{min}에서 {max} 사이의 정수 분을 입력하세요.",
  "agentEnvironment.idleTimeoutEnterpriseOnly":
    "Enterprise 워크스페이스만 유휴 시간 제한을 변경할 수 있습니다.",
  "agentEnvironment.idleTimeoutSaved":
    "유휴 시간 제한을 {minutes}분으로 설정했습니다",
  "agentEnvironment.idleTimeoutSaveFailed":
    "유휴 시간 제한을 저장하지 못했습니다. 다시 시도하세요.",
};

export default koAgentEnvironment;
