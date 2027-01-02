const koAgentAutomations: Record<string, string> = {
  "agentAutomations.pageTitle": "자동화",
  "agentAutomations.detailTitle": "자동화",
  "agentAutomations.pageDescription":
    "일정에 따라 에이전트 세션을 시작합니다. 실행할 때마다 여기에 저장한 작업과 설정이 사용됩니다.",
  "agentAutomations.create": "자동화 만들기",
  "agentAutomations.createTitle": "자동화 만들기",
  "agentAutomations.editTitle": "자동화 편집",
  "agentAutomations.createSubmit": "자동화 만들기",
  "agentAutomations.editSubmit": "변경 사항 저장",
  "agentAutomations.createDenied":
    "개발자 역할 이상의 멤버만 자동화를 만들 수 있습니다.",
  "agentAutomations.backToList": "자동화 목록으로 돌아가기",
  "agentAutomations.backToAutomation": "자동화로 돌아가기",
  "agentAutomations.tabMine": "내 자동화",
  "agentAutomations.tabAll": "전체",
  "agentAutomations.emptyMineTitle": "아직 자동화가 없습니다",
  "agentAutomations.emptyAllTitle":
    "이 워크스페이스에는 아직 자동화가 없습니다",
  "agentAutomations.emptyBody":
    "자동화는 선택한 작업, 저장소, 한도로 평일 매일 09:00 같은 일정에 따라 에이전트 세션을 시작합니다.",
  "agentAutomations.loadMore": "더 보기",
  "agentAutomations.loadFailed": "자동화를 불러오지 못했습니다.",
  "agentAutomations.retry": "다시 시도",
  "agentAutomations.forbidden":
    "개발자 역할 이상의 멤버만 자동화를 사용할 수 있습니다.",
  "agentAutomations.notFound": "이 자동화가 존재하지 않거나 삭제되었습니다.",
  "agentAutomations.noTrigger": "일정 없음",
  "agentAutomations.nextRun": "다음 실행",
  "agentAutomations.lastRun": "마지막 실행",
  "agentAutomations.neverRun": "없음",
  "agentAutomations.lastSession": "세션 보기",
  "agentAutomations.pauseLabel": "{name} 일시 중지",
  "agentAutomations.resumeLabel": "{name} 재개",
  "agentAutomations.pausedBadge": "일시 중지됨",
  "agentAutomations.ended": "종료됨",
  "agentAutomations.active": "활성",
  "agentAutomations.paused.repeated_failures": "일시 중지됨: 반복 실패",
  "agentAutomations.paused.creator_lost_access":
    "일시 중지됨: 작성자 권한 상실",
  "agentAutomations.paused.template_invalid":
    "일시 중지됨: 템플릿 유효하지 않음",
  "agentAutomations.paused.app_disconnected":
    "일시 중지됨: 연결된 앱 연결 해제",
  "agentAutomations.paused.unknown": "플랫폼에서 일시 중지함",
  "agentAutomations.pausedExplain.repeated_failures":
    "이 자동화는 {failures}회 연속 실행에 실패하여 일시 중지되었습니다. 실행 기록을 확인하고 원인을 해결한 후 재개하세요.",
  "agentAutomations.pausedExplain.creator_lost_access":
    "이 자동화를 만든 멤버가 더 이상 세션을 시작할 권한이 없습니다. 워크스페이스 관리자가 인수하면 재개됩니다.",
  "agentAutomations.pausedExplain.template_invalid":
    "시크릿이나 모델 설정이 변경되는 등의 이유로 세션 템플릿이 더 이상 검증을 통과하지 못합니다. 작성자가 편집한 후 재개할 수 있습니다.",
  "agentAutomations.pausedExplain.app_disconnected":
    "이 자동화를 만들었거나 마지막으로 변경한 연결된 앱의 연결이 해제되었습니다. 실행 내용을 확인한 후 재개하면 일정대로 계속 실행됩니다.",
  "agentAutomations.pausedExplain.unknown":
    "플랫폼에서 이 자동화를 일시 중지했습니다. 원인을 해결한 후 재개하세요.",
  "agentAutomations.pausedToast": "{name} 자동화를 일시 중지했습니다.",
  "agentAutomations.resumedToast": "{name} 자동화를 재개했습니다.",
  "agentAutomations.resumeTimePast":
    "{name} 자동화를 재개할 수 없습니다. 실행하도록 설정한 시간이 지났습니다. 편집하여 다른 시간을 선택한 후 재개하세요.",
  "agentAutomations.resumeEnded":
    "{name} 자동화를 재개할 수 없습니다. 종료일까지 남은 실행이 없습니다. 편집하여 더 늦은 종료일을 선택한 후 재개하세요.",
  "agentAutomations.runStartedToast": "{name} 자동화가 세션을 시작했습니다.",
  "agentAutomations.runSettledToast": "{name} 실행 결과: {outcome}.",
  "agentAutomations.tookOverToast":
    "이제 {name} 자동화의 소유자는 회원님입니다.",
  "agentAutomations.deletedToast": "{name} 자동화를 삭제했습니다.",
  "agentAutomations.createdToast": "{name} 자동화를 만들었습니다.",
  "agentAutomations.updatedToast": "{name} 자동화를 저장했습니다.",
  "agentAutomations.actionFailed":
    "작업을 완료하지 못했습니다. 다시 시도하세요.",
  "agentAutomations.saveFailed":
    "자동화를 저장하지 못했습니다. 다시 시도하세요.",
  "agentAutomations.actionsLabel": "자동화 작업",
  "agentAutomations.runNow": "지금 실행",
  "agentAutomations.runNowPausedHint": "실행하기 전에 이 자동화를 재개하세요.",
  "agentAutomations.pause": "일시 중지",
  "agentAutomations.resume": "재개",
  "agentAutomations.edit": "편집",
  "agentAutomations.editCreatorOnly":
    "이 자동화를 만든 멤버만 편집할 수 있습니다.",
  "agentAutomations.takeOver": "인수",
  "agentAutomations.takeOverAdminOnly":
    "이 자동화를 만들지 않은 워크스페이스 관리자만 인수할 수 있습니다.",
  "agentAutomations.takeOverTitle": "{name} 자동화를 인수하시겠습니까?",
  "agentAutomations.takeOverBody":
    "앞으로의 실행은 회원님의 권한으로 회원님 명의의 세션을 시작하며, 템플릿도 회원님의 권한으로 다시 검증됩니다. 작성자의 권한 상실로 일시 중지된 자동화는 재개됩니다.",
  "agentAutomations.delete": "삭제",
  "agentAutomations.deleteTitle": "{name} 자동화를 삭제하시겠습니까?",
  "agentAutomations.deleteBody":
    "자동화와 실행 기록이 삭제됩니다. 이미 시작된 세션은 유지됩니다.",
  "agentAutomations.settingsTitle": "설정",
  "agentAutomations.row.status": "상태",
  "agentAutomations.row.schedule": "일정",
  "agentAutomations.row.nextRun": "다음 실행",
  "agentAutomations.row.lastRun": "마지막 실행",
  "agentAutomations.row.createdBy": "만든 사람",
  "agentAutomations.row.repo": "저장소",
  "agentAutomations.row.agent": "에이전트",
  "agentAutomations.row.spendLimit": "실행당 지출 한도",
  "agentAutomations.row.emailNotifications": "이메일 알림",
  "agentAutomations.row.secrets": "시크릿",
  "agentAutomations.row.skills": "스킬",
  "agentAutomations.taskTitle": "작업",
  "agentAutomations.noRepo": "없음 (채팅 전용 세션)",
  "agentAutomations.noSpendLimit": "한도 없음",
  "agentAutomations.none": "없음",
  "agentAutomations.runsTitle": "실행 기록",
  "agentAutomations.runsDescription":
    "예약 실행과 수동 실행을 모두 최신순으로 표시합니다.",
  "agentAutomations.runsEmpty": "아직 실행 기록이 없습니다.",
  "agentAutomations.runs.fireAt": "실행 시각",
  "agentAutomations.runs.outcome": "결과",
  "agentAutomations.runs.session": "세션",
  "agentAutomations.runs.missed": "누락",
  "agentAutomations.runs.error": "오류",
  "agentAutomations.runs.openSession": "세션 열기",
  "agentAutomations.outcome.started": "시작됨",
  "agentAutomations.outcome.claimed": "진행 중",
  "agentAutomations.outcome.skipped_overlap": "건너뜀",
  "agentAutomations.outcome.failed_create": "실패",
  "agentAutomations.outcome.denied": "거부됨",
  "agentAutomations.outcome.didNotStart": "시작되지 않음",
  "agentAutomations.outcome.unknown": "알 수 없음",
  "agentAutomations.section.details": "세부 정보",
  "agentAutomations.section.schedule": "일정",
  "agentAutomations.section.scheduleDescription":
    "자동화가 실행되는 시점입니다. 시간대에 따라 09:00의 의미가 달라집니다.",
  "agentAutomations.section.session": "세션",
  "agentAutomations.section.sessionDescription":
    "실행할 때마다 시작되는 에이전트 세션입니다. 에이전트 페이지의 새 세션과 같은 옵션을 사용합니다.",
  "agentAutomations.field.name": "이름",
  "agentAutomations.field.frequency": "반복",
  "agentAutomations.field.minute": "정시 이후 분",
  "agentAutomations.field.at": "시간",
  "agentAutomations.field.weekdays": "요일",
  "agentAutomations.field.runAt": "날짜 및 시간",
  "agentAutomations.field.cron": "Cron 표현식",
  "agentAutomations.field.timezone": "시간대",
  "agentAutomations.field.endsOn": "종료일 (선택 사항)",
  "agentAutomations.field.task": "작업",
  "agentAutomations.field.repo": "저장소",
  "agentAutomations.field.agent": "에이전트",
  "agentAutomations.field.model": "모델",
  "agentAutomations.field.template": "샌드박스",
  "agentAutomations.field.spendLimit": "실행당 지출 한도 (USD)",
  "agentAutomations.field.emailNotifications": "이메일 알림",
  "agentAutomations.field.secrets": "시크릿",
  "agentAutomations.field.skills": "스킬",
  "agentAutomations.frequency.hour": "매시간",
  "agentAutomations.frequency.day": "매일",
  "agentAutomations.frequency.week": "매주",
  "agentAutomations.frequency.once": "한 번",
  "agentAutomations.frequency.custom": "사용자 지정 (cron)",
  "agentAutomations.emailNotifications.always": "항상",
  "agentAutomations.emailNotifications.on_failure": "실패 시",
  "agentAutomations.emailNotifications.on_success": "성공 시",
  "agentAutomations.emailNotifications.never": "안 함",
  "agentAutomations.weekday.mon": "월",
  "agentAutomations.weekday.tue": "화",
  "agentAutomations.weekday.wed": "수",
  "agentAutomations.weekday.thu": "목",
  "agentAutomations.weekday.fri": "금",
  "agentAutomations.weekday.sat": "토",
  "agentAutomations.weekday.sun": "일",
  "agentAutomations.help.name":
    "소문자, 숫자, 단일 하이픈만 사용할 수 있으며 최대 64자입니다.",
  "agentAutomations.help.minute": "0~59.",
  "agentAutomations.help.runAt": "아래에서 선택한 시간대({zone}) 기준입니다.",
  "agentAutomations.help.cron":
    "다섯 개 필드: 분 시 일 월 요일. 실행 간격은 5분 이상이어야 합니다.",
  "agentAutomations.help.endsOn":
    "실행할 수 있는 마지막 날입니다. 비워 두면 일시 중지할 때까지 실행됩니다.",
  "agentAutomations.help.task":
    "실행할 때마다 에이전트가 해야 할 일입니다. 기대하는 결과물을 함께 적으세요.",
  "agentAutomations.help.repo":
    "선택 사항입니다. 저장소가 없으면 실행할 때마다 채팅 전용 세션이 됩니다. 실행할 때마다 새 bex-agent 브랜치에서 작업합니다.",
  "agentAutomations.help.spendLimit":
    "실행당 모델 지출 상한입니다. 플랫폼 모델을 사용하는 실행에는 필수입니다.",
  "agentAutomations.help.model":
    "각 실행에서 사용할 모델입니다. 기본값으로 두면 워크스페이스 설정을 따릅니다.",
  "agentAutomations.help.modelUnoffered":
    "{model} 모델은 이 워크스페이스에서 더 이상 제공되지 않습니다. 관리자가 껐거나 플랫폼 카탈로그에서 빠졌습니다. 실행에는 대신 워크스페이스 기본 모델인 {fallback} 모델이 사용됩니다. 변경 사항을 저장하려면 제공되는 모델을 선택하세요.",
  "agentAutomations.help.template":
    "각 실행의 샌드박스가 받는 머신입니다. 워크스페이스 기본값은 실행할 때마다 설정 → 에이전트를 따릅니다.",
  "agentAutomations.help.githubCli":
    "이 자동화의 세션이 gh를 받을지 여부입니다. 상속은 설정 → 에이전트의 “자동화의 GitHub CLI”를 따릅니다.",
  "agentAutomations.help.emailNotifications":
    "어떤 실행에 대해 이메일을 받을지 선택합니다. 플랫폼에 의한 일시 중지는 항상 이메일로 알려드립니다.",
  "agentAutomations.field.includeFinalResponse":
    "에이전트의 최종 응답을 이메일에 포함",
  "agentAutomations.help.includeFinalResponse":
    "완료되거나 실패한 실행의 이메일에 에이전트의 마지막 메시지를 추가합니다. 긴 응답은 줄여서 보냅니다.",
  "agentAutomations.row.finalResponse": "이메일의 최종 응답",
  "agentAutomations.finalResponse.included": "포함",
  "agentAutomations.finalResponse.notIncluded": "포함 안 함",
  "agentAutomations.help.secrets":
    "에이전트가 환경 변수로 받는 워크스페이스 시크릿입니다. 워크스페이스 설정에서 추가하세요.",
  "agentAutomations.noSecrets": "시크릿 없음",
  "agentAutomations.noSkills": "스킬 없음",
  "agentAutomations.placeholder.name": "nightly-dependency-check",
  "agentAutomations.placeholder.repo": "owner/repository",
  "agentAutomations.placeholder.model": "워크스페이스 기본값",
  "agentAutomations.placeholder.template": "워크스페이스 기본값",
  "agentAutomations.summary": "실행: {schedule}",
  "agentAutomations.schedule.hour": "매시간 {minute}분",
  "agentAutomations.schedule.day": "매일 {at}",
  "agentAutomations.schedule.week": "매주 {days} {at}",
  "agentAutomations.schedule.once": "{when}에 한 번",
  "agentAutomations.schedule.custom": "Cron {cron}",
  "agentAutomations.schedule.until": "{date}까지",
  "agentAutomations.problem.nameRequired": "이름을 입력하세요.",
  "agentAutomations.problem.nameInvalid":
    "소문자, 숫자, 단일 하이픈만 사용하세요. 최대 64자입니다.",
  "agentAutomations.problem.nameTaken":
    "이 워크스페이스에 같은 이름의 자동화가 이미 있습니다. 다른 이름을 선택하세요.",
  "agentAutomations.problem.taskRequired": "작업을 설명하세요.",
  "agentAutomations.problem.spendLimit":
    "0보다 크고 100000 이하인 금액을 입력하거나 비워 두세요.",
  "agentAutomations.problem.spendLimitRequired":
    "0보다 크고 100000 이하인 금액을 입력하세요. 플랫폼 모델을 사용하는 실행에는 지출 한도가 필요합니다.",
  "agentAutomations.problem.skills":
    "스킬의 인수는 최대 4 KB의 한 줄이어야 합니다.",
  "agentAutomations.problem.githubCliMandatory":
    "이 워크스페이스에서는 GitHub CLI 끄기가 필수이므로 자동화에서 gh를 켤 수 없습니다. 꺼짐 또는 상속을 선택하세요.",
  "agentAutomations.problem.githubCliAdminRequired":
    "워크스페이스 관리자만 자동화의 GitHub CLI를 선택하거나 변경할 수 있습니다. 원래 선택을 유지하세요.",
  "agentAutomations.problem.timezone": "올바른 시간대를 선택하세요.",
  "agentAutomations.problem.minute": "0~59 사이의 분을 입력하세요.",
  "agentAutomations.problem.at": "시간을 입력하세요.",
  "agentAutomations.problem.weekdays": "요일을 하나 이상 선택하세요.",
  "agentAutomations.problem.runAtRequired": "날짜와 시간을 선택하세요.",
  "agentAutomations.problem.runAtPast": "미래의 시간을 선택하세요.",
  "agentAutomations.problem.cron":
    "다섯 개 필드를 입력하세요: 분 시 일 월 요일.",
  "agentAutomations.problem.endsOn": "올바른 날짜를 입력하세요.",
  "agentAutomations.problem.endsOnPast": "미래의 날짜를 선택하세요.",
  "agentAutomations.problem.cronInvalid":
    "올바른 표현식이 아닙니다. 사용할 수 있는 값은 분 0~59, 시 0~23, 일 1~31, 월 1~12, 요일 0~6(0은 일요일)입니다.",
  "agentAutomations.problem.cronTooFrequent":
    "이 표현식에는 간격이 5분 미만인 실행이 있습니다. 실행 사이에 5분 이상 간격을 두세요.",
  "agentAutomations.problem.endsOnTooEarly":
    "이 날짜까지 예정된 실행이 없습니다. 더 늦은 날짜를 선택하거나 비워 두세요.",
  "agentAutomations.startedBy": "자동화로 시작됨",
};

export default koAgentAutomations;
