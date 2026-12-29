const koAgentSessions: Record<string, string> = {
  "agentSessions.pageTitle": "에이전트 세션",
  "agentSessions.colTask": "작업",
  "agentSessions.colPhase": "단계",
  "agentSessions.colPr": "PR",
  "agentSessions.colCreated": "생성",
  "agentSessions.prBadge": "#{number}",
  "agentSessions.prState.open": "열림",
  "agentSessions.prState.merged": "병합됨",
  "agentSessions.prState.closed": "닫힘",
  "agentSessions.prAutoMerge": "자동 병합",
  "agentSessions.prMergeQueued": "병합 대기열",
  "agentSessions.prMergeQueuedHint":
    "병합 대기열에 있음: 맨 앞에 오면 GitHub가 병합합니다.",
  "agentSessions.prAutoMergeEnabledBy": "{login}님이 자동 병합을 활성화함",
  "agentSessions.prAutoMergeEnabled": "자동 병합 활성화됨",
  "agentSessions.prAutoMergeHint":
    "필수 리뷰와 검사를 통과하면 GitHub가 병합합니다.",
  "agentSessions.prAutoMergeMethod.merge": "병합 커밋 만들기",
  "agentSessions.prAutoMergeMethod.squash": "스쿼시 후 병합",
  "agentSessions.prAutoMergeMethod.rebase": "리베이스 후 병합",
  "agentSessions.prStateFilter": "풀 리퀘스트 상태로 필터링",
  "agentSessions.prStateFilterAny": "전체",
  "agentSessions.errorTitle": "세션을 불러오지 못했습니다.",
  "agentSessions.retry": "다시 시도",
  "agentSessions.emptyBody": "시작한 세션이 여기에 표시됩니다.",
  "agentSessions.emptyArchivedTitle": "보관된 세션이 없습니다",
  "agentSessions.emptyArchivedBody": "보관한 세션이 여기에 표시됩니다.",
  "agentSessions.emptyFilteredTitle": "일치하는 세션이 없습니다",
  "agentSessions.emptyFilteredBody": "다른 단계를 선택하거나 필터를 지우세요.",
  "agentSessions.clearFilters": "필터 지우기",
  "agentSessions.phase.creating": "생성 중",
  "agentSessions.phase.running": "실행 중",
  "agentSessions.phase.resuming": "재개 중",
  "agentSessions.phase.redispatching": "재전달 중",
  "agentSessions.phase.completed": "완료됨",
  "agentSessions.phase.failed": "실패",
  "agentSessions.phase.canceling": "취소 중",
  "agentSessions.phase.canceled": "취소됨",
  "agentSessions.taskLabel": "작업",
  "agentSessions.taskPlaceholder": "코딩 작업을 설명하세요…",
  "agentSessions.mentionButton": "저장소 또는 세션 추가",
  "agentSessions.repoChip": "저장소 {repo}",
  "agentSessions.keyboardHint": "Enter로 시작 · Shift+Enter로 줄바꿈",
  "agentSessions.connectGitHubTitle": "시작하려면 GitHub를 연결하세요",
  "agentSessions.connectGitHubBody":
    "클라우드 에이전트를 사용하려면 연결된 GitHub 저장소가 필요합니다. 이 워크스페이스에 GitHub App을 연결한 후 돌아와서 세션을 시작하세요.",
  "agentSessions.connectGitHubSettings": "GitHub 설정",
  "agentSessions.exampleFixTests": "실패하는 테스트를 수정하고 초안 PR 열기",
  "agentSessions.exampleAddReadme": "프로젝트 실행 방법을 설명하는 README 추가",
  "agentSessions.mentionCategoryRepos": "저장소",
  "agentSessions.mentionCategoryReposDesc":
    "세션을 연결된 GitHub 저장소로 한정합니다",
  "agentSessions.mentionCategorySessions": "세션",
  "agentSessions.mentionCategorySessionsDesc":
    "이전 에이전트 세션을 컨텍스트로 참조합니다",
  "agentSessions.mentionNoResults": "일치하는 항목 없음",
  "agentSessions.mentionReposEmpty":
    "아직 저장소가 없습니다. GitHub 계정을 연결하거나 bex GitHub App에 저장소 접근 권한을 부여하세요.",
  "agentSessions.mentionSessionsEmpty": "아직 세션이 없습니다",
  "agentSessions.mentionConnected": "GitHub App으로 연결됨",
  "agentSessions.mentionDefaultBranch": "기본 브랜치: {branch}",
  "agentSessions.agentLabel": "에이전트",
  "agentSessions.modelLabel": "모델",
  "agentSessions.modelDefaultOption": "{model} (기본값)",
  "agentSessions.modelFixed": "이 에이전트는 항상 {model}을(를) 사용합니다",
  "agentSessions.metaModel": "모델: {model}",
  "agentSessions.sandboxLabel": "샌드박스",
  "agentSessions.sandboxSize": "CPU {cpu}코어, 메모리 {memory}GB",
  "agentSessions.sandboxOption": "{name} · {size}",
  "agentSessions.sandboxDefaultOption": "{template} (기본값)",
  "agentSessions.sandboxWorkspaceDefault": "워크스페이스 기본값 ({template})",
  "agentSessions.metaSandbox": "샌드박스: {template}",
  "agentSessions.githubCliInherit": "상속",
  "agentSessions.githubCliInheritOn": "상속(켜짐)",
  "agentSessions.githubCliInheritOff": "상속(꺼짐)",
  "agentSessions.githubCliOn": "켜짐",
  "agentSessions.githubCliOff": "꺼짐",
  "agentSessions.githubCliOnMandatory":
    "이 워크스페이스에서 GitHub CLI 끄기가 필수인 동안에는 사용할 수 없습니다.",
  "agentSessions.githubCliAdminOnly":
    "워크스페이스 관리자만 변경할 수 있습니다.",
  "agentSessions.githubCliTitle": "이 세션의 GitHub CLI: {choice}",
  "agentSessions.errors.AGENT_SESSION_GITHUB_CLI_LOCKED":
    "이 워크스페이스에서는 GitHub CLI 끄기가 필수이므로 세션에서 gh를 켤 수 없습니다. 꺼짐 또는 상속을 선택하세요.",
  "agentSessions.errors.AGENT_SESSION_GITHUB_CLI_LOCKED_adminRequired":
    "워크스페이스 관리자만 세션의 GitHub CLI를 선택할 수 있습니다. 상속을 선택하세요.",
  "agentSessions.agent.claude": "Claude",
  "agentSessions.agent.gemini": "Gemini",
  "agentSessions.agent.codex": "Codex",
  "agentSessions.agent.muse": "Muse Code",
  "agentSessions.agent.deepseek": "DeepSeek Harness",
  "agentSessions.submit": "세션 시작",
  "agentSessions.submitting": "시작하는 중…",
  "agentSessions.unavailableTitle": "에이전트 세션이 구성되지 않았습니다",
  "agentSessions.unavailableBody":
    "이 플랫폼에서는 클라우드 에이전트 세션이 활성화되지 않았습니다. 운영자에게 에이전트 세션 게이트웨이 구성을 요청하세요.",
  "agentSessions.dependencyUnavailableTitle":
    "에이전트 세션을 일시적으로 사용할 수 없습니다",
  "agentSessions.dependencyUnavailableBody":
    "플랫폼 의존 서비스에 현재 문제가 있습니다. 설정은 그대로 유지되니 잠시 후 다시 시도하세요.",
  "agentSessions.modelKeyMissingTitle": "먼저 모델 제공업체 키를 추가하세요",
  "agentSessions.modelKeyMissingBody":
    "이 워크스페이스에는 아직 모델 접근 권한이 없습니다. 워크스페이스 관리자가 설정 → 에이전트에서 워크스페이스 자체 모델 제공업체 키를 추가한 후 이곳으로 돌아오세요.",
  "agentSessions.modelKeyMissingAction": "설정 → 에이전트 열기",
  "agentSessions.createErrorTitle": "세션을 시작하지 못했습니다",
  "agentSessions.detailTitle": "세션",
  "agentSessions.untitled": "제목 없는 세션",
  "agentSessions.backToList": "모든 세션",
  "agentSessions.detailErrorTitle": "이 세션을 불러오지 못했습니다",
  "agentSessions.failureTitle": "세션 실패",
  "agentSessions.deliveryNoteTitle": "변경 사항이 완전히 전달되지 않았습니다",
  "agentSessions.deliveryNoteHint":
    "후속 메시지를 보내 에이전트에게 커밋, 푸시, 풀 리퀘스트 업데이트를 마무리하도록 요청하세요.",
  "agentSessions.failureReasonFallback": "세션을 시작하지 못했습니다.",
  "agentSessions.failureRetry": "다시 시도",
  "agentSessions.failureRetrying": "다시 시도하는 중…",
  "agentSessions.capacityFailureTitle": "샌드박스 용량 부족",
  "agentSessions.capacityFailureBody":
    "이 워크스페이스가 요금제의 동시 샌드박스 한도에 도달했습니다. 요금제를 업그레이드하여 더 많이 동시에 실행하거나, 유휴 세션을 중지한 후 다시 시도하세요.",
  "agentSessions.upgradePlan": "요금제 업그레이드",
  "agentSessions.failureCause.pool_full":
    "여유 있는 샌드박스 머신이 없었습니다",
  "agentSessions.failureCause.image_pull":
    "샌드박스 이미지를 가져올 수 없었습니다",
  "agentSessions.failureCause.runtime": "샌드박스 런타임이 시작하지 못했습니다",
  "agentSessions.failureCause.quota":
    "워크스페이스의 샌드박스 할당량이 거부했습니다",
  "agentSessions.failureCause.unknown": "플랫폼 문제",
  "agentSessions.failureCause.turn_timeout":
    "턴이 최대 실행 시간에 도달했습니다",
  "agentSessions.failureCause.no_progress":
    "에이전트의 작업이 더 이상 진행되지 않았습니다",
  "agentSessions.failureCause.tool_call_timeout":
    "도구 호출 하나가 너무 오래 걸렸습니다",
  "agentSessions.failureCause.max_tokens":
    "모델의 응답이 출력 한도에 도달했습니다",
  "agentSessions.failureCause.max_turn_requests":
    "에이전트가 모델 요청 한도에 도달했습니다",
  "agentSessions.failureCause.model_request_size":
    "대화가 모델 요청 한 번의 크기 한도를 넘었습니다",
  "agentSessions.failureCause.model_concurrency":
    "동시에 보낸 모델 요청이 너무 많습니다",
  "agentSessions.failureCause.session_model_requests":
    "세션이 모델 요청 한도에 도달했습니다",
  "agentSessions.failureCause.workspace_model_requests":
    "워크스페이스가 모델 요청 한도에 도달했습니다",
  "agentSessions.provisioning": "샌드박스를 시작하는 중…",
  "agentSessions.metaDuration": "소요 시간 {duration}",
  "agentSessions.metaTurns_other": "{count}턴",
  "agentSessions.cancel": "취소",
  "agentSessions.cancelDisabledCanceling": "이미 취소가 진행 중입니다.",
  "agentSessions.canceling": "취소하는 중…",
  "agentSessions.cancelSuccess": "세션을 취소하는 중…",
  "agentSessions.cancelConfirmTitle": "이 세션을 취소하시겠습니까?",
  "agentSessions.cancelConfirmBody":
    "에이전트가 중지됩니다. 브랜치에 이미 푸시된 커밋과 PR은 유지됩니다.",
  "agentSessions.cancelConfirmDismiss": "계속 실행",
  "agentSessions.cancelConfirmProceed": "세션 취소",
  "agentSessions.stopTurn": "턴 중지",
  "agentSessions.stoppingTurn": "중지하는 중…",
  "agentSessions.stopTurnHint":
    "실행 중인 턴만 종료합니다. 세션은 계속 열려 있으며 대기 중인 메시지는 순서를 유지합니다. 단축키: Ctrl/Cmd+Shift+Backspace.",
  "agentSessions.stopTurnStarting":
    "턴이 아직 시작되는 중입니다. 실행되기 시작하면 중지할 수 있습니다.",
  "agentSessions.stopTurnSuccess":
    "턴을 중지하는 중입니다. 몇 초 안에 종료됩니다.",
  "agentSessions.steerErrorTitle": "보내지 못했습니다",
  "agentSessions.steerPlaceholderIdle":
    "후속 지시를 보내 같은 브랜치에서 새 턴을 시작하세요.",
  "agentSessions.steerPlaceholderQueue":
    "메시지를 대기열에 추가하세요. 현재 턴이 끝나면 실행됩니다.",
  "agentSessions.steerHintIdle":
    "이 세션은 유휴 상태입니다. 메시지를 보내면 같은 브랜치의 새 샌드박스에서 대화가 이어집니다.",
  "agentSessions.steerHintQueue":
    "에이전트가 작업 중입니다. 메시지는 대기열에 추가되며, 이 턴이 끝나면 별도의 턴으로 실행됩니다.",
  "agentSessions.steerDisabledCanceling":
    "이 세션을 취소하는 중입니다. 이미 푸시된 작업은 유지됩니다.",
  "agentSessions.steerDisabledCanceled": "이 세션은 취소되었습니다.",
  "agentSessions.steerDisabledStream":
    "대화 스트림을 사용할 수 없어 실시간 조종이 일시 중지되었습니다.",
  "agentSessions.steerSubmit": "보내기",
  "agentSessions.steerSending": "보내는 중…",
  "agentSessions.steerSuccess": "전송했습니다. 새 턴을 다시 전달하는 중입니다.",
  "agentSessions.steerQueued":
    "대기열에 추가했습니다. 현재 턴이 끝나면 실행됩니다.",
  "agentSessions.queueRegion": "대기 중인 메시지",
  "agentSessions.queueTitle_other": "대기 중인 메시지 {count}개",
  "agentSessions.queueHint": "현재 턴이 끝난 후 이 순서대로 하나씩 실행됩니다.",
  "agentSessions.queuePosition": "대기열 {position}번째",
  "agentSessions.queueAttachments_other": "첨부 파일 {count}개",
  "agentSessions.queueBlocked":
    "아직 시작하지 못했습니다: {reason}. 자동으로 다시 시도합니다.",
  "agentSessions.queueModel": "세션을 {model}(으)로 전환합니다",
  "agentSessions.queueSendNow": "지금 보내기",
  "agentSessions.queueMoveUp": "위로 이동",
  "agentSessions.queueMoveDown": "아래로 이동",
  "agentSessions.queueEdit": "편집",
  "agentSessions.queueRemove": "제거",
  "agentSessions.queueEditLabel": "대기 중인 메시지 편집",
  "agentSessions.queueEditSave": "저장",
  "agentSessions.queueEditSaveSendNow": "저장 후 지금 보내기",
  "agentSessions.queueEditDiscard": "취소",
  "agentSessions.queueEditHint":
    "Enter는 저장, Shift+Enter는 줄바꿈, Ctrl/Cmd+Enter는 저장 후 지금 보내기, Esc는 취소입니다.",
  "agentSessions.queueSendNowStopping":
    "현재 턴을 중지하는 중입니다. 이 메시지가 다음에 실행됩니다.",
  "agentSessions.queueSendNowNext": "이 메시지가 다음에 실행됩니다.",
  "agentSessions.errors.AGENT_SESSION_INPUT_INVALID":
    "입력이 올바르지 않습니다. 저장소, 브랜치, 작업을 확인한 후 다시 시도하세요.",
  "agentSessions.errors.AGENT_SESSION_ID_INVALID":
    "세션 ID가 올바르지 않습니다.",
  "agentSessions.errors.AGENT_SESSION_NOT_FOUND":
    "해당 세션이 더 이상 존재하지 않습니다.",
  "agentSessions.errors.AGENT_SESSION_CONFLICT":
    "이 세션이 다른 작업을 처리 중입니다. 잠시 후 다시 시도하세요.",
  "agentSessions.errors.AGENT_SESSION_BRANCH_IN_USE":
    "다른 세션이 이미 이 브랜치에서 작업 중입니다. 해당 세션에 메시지를 보내거나 다른 bex-agent/ 브랜치를 사용하세요.",
  "agentSessions.errors.AGENT_SESSION_FORK_REVIEW":
    "이 세션은 포크의 풀 리퀘스트를 리뷰하므로 메시지를 받지 않습니다. 다시 리뷰하려면 풀 리퀘스트에 /bex review 댓글을 남기세요.",
  "agentSessions.errors.AGENT_SESSION_NOT_STEERABLE":
    "현재 단계({phase})에서는 이 세션을 조종할 수 없습니다.",
  "agentSessions.errors.AGENT_SESSION_NOT_RESUMABLE":
    "현재 단계({phase})에서는 이 세션을 재개할 수 없습니다.",
  "agentSessions.errors.AGENT_SESSION_NOT_ATTACHABLE":
    "현재 단계({phase})에서는 이 세션에 연결할 수 없습니다.",
  "agentSessions.errors.AGENT_SESSION_TURN_IN_FLIGHT":
    "이미 턴이 실행 중입니다. 끝날 때까지 기다린 후 다시 보내세요.",
  "agentSessions.errors.AGENT_SESSION_QUEUE_FULL":
    "이 세션에는 이미 메시지 {max}개가 대기 중입니다. 하나가 실행될 때까지 기다리거나 하나를 제거한 후 다시 보내세요.",
  "agentSessions.errors.AGENT_SESSION_QUEUE_INLINE_SECRETS":
    "인라인 시크릿이 포함된 메시지는 값이 저장되지 않으므로 대기열에서 기다릴 수 없습니다. 세션이 유휴 상태일 때 보내거나 워크스페이스 시크릿을 사용하세요.",
  "agentSessions.errors.AGENT_QUEUED_MESSAGE_DISPATCHED":
    "해당 메시지는 이미 실행이 시작되어 더 이상 변경할 수 없습니다.",
  "agentSessions.errors.AGENT_QUEUED_MESSAGE_NOT_FOUND":
    "해당 메시지는 더 이상 대기열에 없습니다.",
  "agentSessions.errors.AGENT_QUEUED_MESSAGE_ATTACHMENTS_OWNED":
    "이 메시지에는 보낸 사람의 첨부 파일이 포함되어 있어 보낸 사람만 편집할 수 있습니다. 이동하거나 제거는 할 수 있습니다.",
  "agentSessions.errors.AGENT_SESSION_NO_TURN_RUNNING":
    "실행 중인 턴이 없어 중지할 것이 없습니다.",
  "agentSessions.errors.AGENT_SESSION_TURN_STARTING":
    "턴이 아직 시작되는 중이라 지금은 중지할 수 없습니다. 몇 초 후에 다시 시도하세요.",
  "agentSessions.errors.AGENT_SESSION_MODEL_ENDPOINT_INVALID":
    "모델 엔드포인트는 올바른 HTTPS URL이어야 합니다.",
  "agentSessions.errors.AGENT_SESSION_MODEL_NOT_OFFERED":
    "이 워크스페이스의 플랫폼 모델은 {model}을(를) 제공하지 않습니다. 모델 목록에서 선택하세요.",
  "agentSessions.errors.AGENT_SESSION_REPO_NOT_CONNECTED":
    "이 저장소는 이 워크스페이스에 연결되어 있지 않습니다. 계정 설정 → 연동에서 저장소의 GitHub 계정을 연결하거나 bex GitHub App에 접근 권한을 부여하세요. 공개 저장소라면 저장소 없이 시작한 후 에이전트에게 클론을 요청할 수도 있습니다.",
  "agentSessions.errors.AGENT_SESSION_MODEL_PINNED":
    "이 에이전트는 {pinnedModel}만 사용합니다.",
  "agentSessions.errors.AGENT_SESSION_EGRESS_ALLOWLIST_INVALID":
    '이그레스 허용 목록 항목 "{entry}"이 올바르지 않습니다: {reason}',
  "agentSessions.errors.AGENT_SESSION_EGRESS_ALLOWLIST_INVALID_unnamed":
    "이그레스 허용 목록 항목이 올바르지 않습니다: {reason}",
  "agentSessions.errors.AGENT_SESSION_EGRESS_ALLOWLIST_IMMUTABLE":
    "세션이 시작된 후에는 이그레스 허용 목록을 변경할 수 없습니다.",
  "agentSessions.errors.AGENT_SESSION_EGRESS_PHASE_INVALID":
    "이 세션의 현재 단계에서는 이그레스 허용 목록을 설정할 수 없습니다.",
  "agentSessions.conversationLoading": "대화를 불러오는 중…",
  "agentSessions.conversationConnecting": "세션 스트림에 연결하는 중…",
  "agentSessions.conversationNotStarted":
    "샌드박스가 준비되면 대화가 표시됩니다.",
  "agentSessions.conversationEmpty": "아직 대화가 없습니다.",
  "agentSessions.turnInterrupted":
    "{turn}번째 턴이 끝나기 전에 중단되었습니다.",
  "agentSessions.turnRetentionSaving":
    "다음 메시지에서 이어갈 수 있도록 변경 사항을 저장하는 중입니다.",
  "agentSessions.turnRetentionKept": "변경 사항은 {time}까지 보관됩니다.",
  "agentSessions.turnRetentionKeptNoTime":
    "변경 사항은 다음 메시지를 위해 보관됩니다.",
  "agentSessions.turnRetentionContinued":
    "다음 메시지가 이 변경 사항에서 이어졌습니다.",
  "agentSessions.turnRetentionLostExpired":
    "보관된 샌드박스가 만료되어 푸시하지 않은 변경 사항이 사라졌습니다.",
  "agentSessions.turnRetentionLostStorageFull":
    "워크스페이스의 샌드박스 저장 공간이 가득 차서 푸시하지 않은 변경 사항이 보관되지 않았습니다.",
  "agentSessions.turnRetentionLostSaveFailed":
    "푸시하지 않은 변경 사항을 저장하지 못해 사라졌습니다.",
  "agentSessions.turnRetentionLostEditorOpen":
    "샌드박스에서 편집기가 열려 있어 푸시하지 않은 변경 사항이 보관되지 않았습니다.",
  "agentSessions.turnRetentionLostNotRestored":
    "푸시하지 않은 변경 사항을 복원하지 못해 다음 메시지는 새 체크아웃에서 시작되었습니다.",
  "agentSessions.turnRetentionLost": "푸시하지 않은 변경 사항이 사라졌습니다.",
  "agentSessions.turnRetentionLostSandboxLost":
    "턴이 실패하고 샌드박스가 사라져 푸시하지 않은 변경 사항이 사라졌습니다.",
  "agentSessions.turnStakeCommits_other": "푸시하지 않은 커밋 {count}개",
  "agentSessions.turnStakeChanges": "커밋하지 않은 변경 사항",
  "agentSessions.turnError": "{turn}번째 턴 실패",
  "agentSessions.continuitySessionLoad":
    "저장된 대화 상태로 에이전트가 재개되었습니다.",
  "agentSessions.continuityReprime":
    "에이전트가 다시 시작되었습니다. 세션 기록에서 컨텍스트를 다시 구성했습니다.",
  "agentSessions.continuityTaskRedelivery":
    "에이전트가 다시 시작되었습니다. 원래 작업을 다시 전달했습니다.",
  "agentSessions.conversationEndedEmpty":
    "대화가 기록되기 전에 이 세션이 종료되었습니다.",
  "agentSessions.conversationEnded": "세션이 종료되었습니다.",
  "agentSessions.conversationIncomplete":
    "일부 어시스턴트 출력을 보존하지 못했습니다",
  "agentSessions.conversationUnavailable":
    "현재 대화 스트림을 사용할 수 없습니다.",
  "agentSessions.conversationUnavailableTerminal":
    "이 세션의 대화 기록을 사용할 수 없습니다.",
  "agentSessions.groupThought": "생각",
  "agentSessions.groupPlan": "계획",
  "agentSessions.planStepDone": "완료:",
  "agentSessions.planStepRunning": "실행 중:",
  "agentSessions.planStepPending": "대기 중:",
  "agentSessions.groupTerminal": "터미널",
  "agentSessions.groupDiff": "Diff",
  "agentSessions.terminalNoOutput": "(출력 없음)",
  "agentSessions.toolStateRunning": "실행 중",
  "agentSessions.toolStateDone": "완료",
  "agentSessions.toolStateDenied": "거부됨",
  "agentSessions.toolStateInterrupted": "중단됨",
  "agentSessions.toolStateError": "실패",
  "agentSessions.activityEdited_other": "파일 {count}개 편집",
  "agentSessions.activityRan_other": "명령 {count}개 실행",
  "agentSessions.activityRead_other": "파일 {count}개 읽음",
  "agentSessions.activitySearched_other": "{count}회 검색",
  "agentSessions.activitySubagents_other": "서브에이전트 {count}개 실행",
  "agentSessions.activityTools_other": "도구 {count}개 사용",
  "agentSessions.activityThought_other": "{count}회 생각",
  "agentSessions.activityThinking": "생각하는 중…",
  "agentSessions.activityFailed_other": "{count}개 실패",
  "agentSessions.outputClipped_other": "{formatted}자 잘림",
  "agentSessions.showFullOutput": "전체 출력 표시",
  "agentSessions.hideFullOutput": "전체 출력 숨기기",
  "agentSessions.fullOutputNotRetained": "전체 출력이 보존되지 않았습니다",
  "agentSessions.fullOutputLoading": "전체 출력을 불러오는 중…",
  "agentSessions.fullOutputError": "전체 출력을 불러오지 못했습니다.",
  "agentSessions.fullOutputCopy": "전체 출력 복사",
  "agentSessions.fullOutputCopied": "전체 출력을 복사했습니다",
  "agentSessions.fullOutputCopyError": "전체 출력을 복사하지 못했습니다",
  "agentSessions.conversationPartial": "대화를 일부만 불러왔습니다.",
  "agentSessions.liveStatus": "에이전트 상태",
  "agentSessions.scrollToBottom": "최신 항목으로 스크롤",
  "agentSessions.recentSessions": "최근",
  "agentSessions.sidebarEmpty": "아직 세션이 없습니다",
  "agentSessions.sidebarLabel": "에이전트 세션",
  "agentSessions.sidebarSearch": "세션 검색",
  "agentSessions.sidebarSearchPlaceholder": "세션 검색…",
  "agentSessions.sidebarNoMatches": "일치하는 세션이 없습니다",
  "agentSessions.statusPhrase.prReady": "PR 준비됨",
  "agentSessions.statusPhrase.working": "작업 중…",
  "agentSessions.statusPhrase.waitingForSandbox": "샌드박스 머신을 기다리는 중",
  "agentSessions.menuMore": "더 많은 작업",
  "agentSessions.openPr": "풀 리퀘스트 열기",
  "agentSessions.connect": "연결",
  "agentSessions.openInZed": "Zed에서 열기",
  "agentSessions.openInZedHint":
    "SSH로 샌드박스의 /workspace를 엽니다. Zed 편집기가 필요합니다. 닫힌 샌드박스는 연결하면 시작됩니다.",
  "agentSessions.connectSSH": "SSH",
  "agentSessions.sshCopy": "SSH 명령 복사",
  "agentSessions.sshCopied": "SSH 명령을 복사했습니다",
  "agentSessions.sshCopyError": "복사하지 못했습니다",
  "agentSessions.groupThoughtFor": "{duration} 동안 생각함",
  "agentSessions.terminalStatus.completed": "에이전트 작업 완료",
  "agentSessions.terminalStatus.failed": "세션이 오류로 종료되었습니다",
  "agentSessions.terminalStatus.canceled": "세션이 취소되었습니다",
  "agentSessions.tagsLabel": "태그",
  "agentSessions.filterByTag": "{tag} 태그가 붙은 세션 표시",
  "agentSessions.filterTagged": "{tag} 태그",
  "agentSessions.archive": "보관",
  "agentSessions.unarchive": "보관 해제",
  "agentSessions.archiveSuccess": "세션을 보관했습니다",
  "agentSessions.undoArchive": "실행 취소",
  "agentSessions.unarchiveSuccess": "세션 보관을 해제했습니다",
  "agentSessions.archivedBadge": "보관됨",
  "agentSessions.startedFromSnapshot": "스냅샷에서 시작됨",
  "agentSessions.startedFromSnapshotTitle":
    "최근 턴은 설정 단계가 이미 실행된 환경 빌드 {id}에서 시작되었습니다.",
  "agentSessions.delete": "삭제",
  "agentSessions.deleting": "삭제하는 중…",
  "agentSessions.deleteSuccess": "세션을 삭제했습니다",
  "agentSessions.deleteConfirmTitle": "이 세션을 삭제하시겠습니까?",
  "agentSessions.deleteConfirmBody":
    "세션 기록과 대화 내용이 영구적으로 삭제됩니다. GitHub에 푸시된 브랜치와 풀 리퀘스트는 영향을 받지 않습니다. 이 작업은 되돌릴 수 없습니다.",
  "agentSessions.deleteConfirmDismiss": "세션 유지",
  "agentSessions.deleteConfirmProceed": "세션 삭제",
  "agentSessions.colActions": "작업",
  "agentSessions.filterActive": "최근",
  "agentSessions.filterArchived": "보관됨",
  "agentSessions.filterAll": "전체",
  "agentSessions.loadMore": "더 보기",
  "agentSessions.loadingMore": "로딩 중…",
  "agentSessions.attachFiles": "파일 첨부",
  "agentSessions.attachmentRemove": "{name} 제거",
  "agentSessions.attachmentTooLarge": "{max}보다 큼",
  "agentSessions.attachmentTooMany": "메시지당 최대 {max}개 파일",
  "agentSessions.attachmentDropHint": "파일을 놓아 첨부",
  "agentSessions.sharedFileLabel": "파일 공유됨",
  "agentSessions.filesButton": "파일",
  "agentSessions.filesTitle": "세션 파일",
  "agentSessions.filesDescription":
    "이 세션에서 첨부한 파일과 에이전트가 공유한 파일입니다.",
  "agentSessions.filesEmpty":
    "아직 파일이 없습니다. 메시지에 파일을 첨부하거나 에이전트에게 파일 공유를 요청하세요.",
  "agentSessions.filesError": "세션 파일을 불러오지 못했습니다.",
  "agentSessions.filesColumnName": "이름",
  "agentSessions.filesColumnFrom": "작성자",
  "agentSessions.filesColumnTurn": "턴",
  "agentSessions.filesColumnSize": "크기",
  "agentSessions.filesFromInput": "나",
  "agentSessions.filesFromOutput": "에이전트",
  "agentSessions.filesLoadMore": "더 보기",
  "agentSessions.attachmentsBlockSend":
    "업로드에 실패한 파일을 제거해야 보낼 수 있습니다",
  "agentSessions.attachmentOpen": "{name} 열기",
  "agentSessions.attachmentDownload": "{name} 다운로드",
  "agentSessions.attachmentUnavailable": "사용 불가",
  "agentSessions.attachmentUploading": "업로드 중, {percent}%",
  "agentSessions.attachmentReady": "업로드됨",
  "agentSessions.attachmentHttpError": "업로드 실패 (HTTP {status})",
  "agentSessions.attachmentNetworkError": "업로드 실패: 네트워크 오류",
  "agentSessions.attachmentsUploading":
    "파일 업로드가 끝날 때까지 기다리는 중…",
  "agentSessions.spendWarningTitle":
    "에이전트 모델 지출이 이번 달 한도의 {percent}%에 도달했습니다",
  "agentSessions.spendWarningBody":
    "{cap} 중 {used} 사용. 한도에 도달하면 새 모델 요청이 중단됩니다.",
  "agentSessions.spendWarningBodyCharge":
    "결제 크레딧 초과 지출 {cap} 중 {used} 사용. 결제 크레딧이 먼저 사용되며, 그 초과 지출이 {cap}에 도달하면 등록된 카드로 청구되고 세션은 계속 실행됩니다. 청구에 실패한 경우에만 새 모델 요청이 중단됩니다.",
  "agentSessions.spendWarningBodyCeiling":
    "결제 크레딧 초과 지출 {cap} 중 {used} 사용. 결제 크레딧이 먼저 사용되며, 그 초과 지출이 {cap}에 도달하면 새 모델 요청이 중단됩니다.",
  "agentSessions.spendReachedTitle.cap":
    "월 에이전트 모델 지출 한도에 도달했습니다",
  "agentSessions.spendReachedTitle.newWorkspace":
    "신규 워크스페이스 지출 한도에 도달했습니다",
  "agentSessions.spendReachedTitle.locked":
    "에이전트 모델 지출이 보류되었습니다",
  "agentSessions.spendReachedBody.cap":
    "사용량: {used} / 월 한도: {cap}. 새 세션을 시작할 수 없습니다. 워크스페이스 관리자가 한도를 올릴 수 있으며, 매월 1일(UTC)에 초기화됩니다.",
  "agentSessions.spendReachedBody.capMax":
    "사용량: {used} / 월 한도: {cap}(설정 가능한 최대값). 새 세션을 시작할 수 없습니다. 한도는 매월 1일(UTC)에 초기화되며, 더 높은 한도가 필요하면 {support}하세요.",
  "agentSessions.spendReachedBody.newWorkspace":
    "신규 워크스페이스는 첫 결제가 성공할 때까지 bex 제공 모델에 {cap}까지 지출할 수 있습니다. 이후 한도가 올라가며, 매월 1일(UTC)에 초기화됩니다.",
  "agentSessions.spendReachedBody.locked":
    "결제 실패 또는 분쟁으로 이 워크스페이스의 에이전트 모델 지출이 {cap} 이하로 제한됩니다. 결제에서 미결제 금액을 해결한 후 새 세션을 시작하세요.",
  "agentSessions.spendIncreaseCap": "한도 늘리기",
  "agentSessions.spendGoToBilling": "결제로 이동",
  "agentSessions.spendBalanceDueTitle": "결제에 실패했습니다",
  "agentSessions.spendBalanceDueBody":
    "미결제 청구서를 결제할 때까지 bex 제공 모델을 사용하는 에이전트 세션이 일시 중지됩니다.",
  "agentSessions.spendReachedHiddenTitle":
    "에이전트 모델 지출 한도에 도달했습니다",
  "agentSessions.spendReachedHiddenBody":
    "이 워크스페이스가 에이전트 모델 지출 한도에 도달하여 bex 제공 모델로 새 세션을 시작할 수 없습니다. 워크스페이스 관리자에게 문의하세요.",
  "agentSessions.errors.AGENT_SESSION_TRUST_LIMIT":
    "신규 워크스페이스는 첫 결제가 성공할 때까지 bex 제공 모델로 에이전트 세션을 동시에 {limit}개까지 실행할 수 있습니다. 실행 중인 세션이 끝나기를 기다리거나 하나를 중지한 후 다시 시도하세요.",
  "agentSessions.errors.AGENT_SESSION_TRUST_LIMIT_locked":
    "결제 실패 또는 분쟁 이후 이 워크스페이스는 bex 제공 모델로 에이전트 세션을 동시에 {limit}개까지 실행할 수 있습니다. 결제에서 미결제 금액을 해결하면 제한이 해제됩니다.",
  "agentSessions.errors.AGENT_SESSION_SPEND_LIMIT_INVALID":
    "지출 한도는 $0보다 크고 $100,000 이하여야 합니다.",
  "agentSessions.errors.AGENT_SESSION_SPEND_LIMIT_UNAVAILABLE":
    "지출 한도는 bex 제공 모델을 사용하는 세션에만 적용됩니다. 이 워크스페이스는 자체 모델 키를 사용하므로 한도를 지우거나 설정 → 에이전트에서 워크스페이스를 bex 모델로 전환하세요.",
  "agentSessions.spendLimitLabel": "지출 한도 (USD)",
  "agentSessions.spendLimitPlaceholder": "지출 한도",
  "agentSessions.spendLimitHint":
    "선택 사항입니다. bex 모델 지출이 이 금액에 도달하면 세션이 중지됩니다($0 초과, 최대 $100,000).",
  "agentSessions.spendLimitInvalid":
    "$0보다 크고 $100,000 이하인 금액을 입력하거나 비워 두세요.",
  "agentSessions.failureSessionSpendLimitReached":
    "모델 지출이 세션 한도 {limit}에 도달하여 이 세션이 중지되었습니다. 계속하려면 더 높은 한도로 새 세션을 시작하세요.",
  "agentSessions.spendNote": "모델 지출 {spent}",
  "agentSessions.spendNoteWithLimit": "모델 지출 {spent} / 세션 한도 {limit}",
  "agentSessions.costNote": "비용 {total} · 모델 {model}, 컴퓨팅 {compute}",
  "agentSessions.costNoteWithLimit":
    "비용 {total} · 모델 {model} / 세션 한도 {limit}, 컴퓨팅 {compute}",
  "agentSessions.resultTitle": "결과",
  "agentSessions.resultDraftTitle": "결과 초안",
  "agentSessions.resultDraftHint":
    "아직 최종 결과가 아닙니다. 에이전트가 변경할 수 있습니다.",
  "agentSessions.resultCopy": "JSON 복사",
  "agentSessions.resultCopied": "복사됨",
  "agentSessions.failureSpendCapReached":
    "이 워크스페이스가 이번 달 에이전트 모델 지출 한도에 도달했습니다. 관리자가 설정 → 에이전트에서 한도를 올릴 수 있으며, 매월 1일(UTC)에 초기화됩니다.",
  "agentSessions.failureRepoNotConnected":
    "이 워크스페이스의 GitHub 연결로 세션의 저장소에 더 이상 접근할 수 없어 bex가 저장소를 클론하지 못했습니다. 계정 설정 → 연동에서 다시 연결한 후 다시 시도하세요.",
  "agentSessions.failureStarterLostAccess":
    "이 턴을 시작한 사용자가 이 워크스페이스에서 더 이상 에이전트 턴을 시작할 수 없어 중지되었습니다. 개발자 또는 관리자가 메시지를 보내 계속할 수 있습니다.",
  "agentSessions.failureBalanceDue":
    "이 워크스페이스의 결제에 실패했습니다. 결제에서 미결제 청구서를 결제한 후 새 세션을 시작하세요.",
  "agentSessions.failureProviderScheduleHint":
    "자동화의 다음 예약 실행은 평소대로 진행됩니다.",
  "agentSessions.failureLimitTitle": "턴이 한도에서 중지되었습니다",
  "agentSessions.failureSetupTitle": "저장소 설정 실패",
  "agentSessions.failureSetupHint":
    "이 저장소 환경의 설정 단계가 실패하여 에이전트가 시작되지 않았고 모델 지출도 발생하지 않았습니다. 설정 → 에이전트 → 저장소 환경에서 해당 단계를 수정한 후 다시 시도하세요.",
  "agentSessions.failureSetupAction": "저장소 환경 편집",
  "agentSessions.costTotal": "모델 비용 {amount}",
  "agentSessions.costTotalAll": "총 비용 {amount}",
  "agentSessions.costBreakdown": "모델 {model} · 컴퓨팅 {compute}",
  "agentSessions.costByo": "제공업체에서 청구됨",
  "agentSessions.costTitle": "턴별 모델 비용",
  "agentSessions.costTurn": "{turn}번째 턴",
  "agentSessions.costSetup": "첫 번째 턴 이전",
  "agentSessions.costTurnTokens":
    "입력 {input} · 출력 {output} · 캐시 {cache} 토큰",
  "agentSessions.costTurnEstimated_other":
    "중지된 요청 {count}건 포함(추정치로 청구)",
  "agentSessions.costPricing": "모델 제공업체 비용 + 30%로 청구됩니다.",
  "agentSessions.secretsButton": "시크릿",
  "agentSessions.secretsButtonCount_other": "시크릿 ({count}개 첨부됨)",
  "agentSessions.secretsTitle": "이 세션의 시크릿",
  "agentSessions.secretsDescription":
    "에이전트가 각 시크릿을 환경 변수로 읽습니다. 값은 다시 표시되지 않으며 대화 기록에서 가려집니다.",
  "agentSessions.secretsWorkspace": "워크스페이스 시크릿",
  "agentSessions.secretsWorkspaceLoadFailed":
    "워크스페이스의 에이전트 시크릿을 불러오지 못했습니다.",
  "agentSessions.secretsWorkspaceEmpty": "아직 워크스페이스 시크릿이 없습니다.",
  "agentSessions.secretsManage": "설정에서 관리",
  "agentSessions.secretsInline": "이 세션 전용",
  "agentSessions.secretsRemove": "{name} 제거",
  "agentSessions.secretsNamePlaceholder": "NAME",
  "agentSessions.secretsNameLabel": "시크릿 이름",
  "agentSessions.secretsValuePlaceholder": "값",
  "agentSessions.secretsValueLabel": "시크릿 값",
  "agentSessions.secretsAdd": "추가",
  "agentSessions.secretsHint": "세션과 함께 삭제됩니다.",
  "agentSessions.secretsFull":
    "세션에는 시크릿을 최대 20개까지 사용할 수 있습니다.",
  "agentSessions.secretsDuplicate":
    "이 세션에 이미 같은 이름의 시크릿이 있습니다.",
  "agentSessions.secretsScopeRepo": "이 저장소",
  "agentSessions.secretsScopeOtherRepo": "{repo} 전용",
  "agentSessions.appliedSecretsTitle": "최근 턴의 시크릿",
  "agentSessions.appliedSecretSource.inline": "이 세션",
  "agentSessions.appliedSecretSource.explicit": "선택됨",
  "agentSessions.appliedSecretSource.repo": "저장소",
  "agentSessions.appliedSecretSource.workspace": "워크스페이스",
  "agentSessions.metaSecrets_other": "시크릿 {count}개",
  "agentSessions.skillsButton": "스킬",
  "agentSessions.skillsButtonCount_other": "스킬 ({count}개 선택됨)",
  "agentSessions.skillsTitle": "이 턴의 스킬",
  "agentSessions.skillsDescription":
    "에이전트는 선택한 각 스킬을 따릅니다. 활성화된 스킬은 에이전트가 스스로 적용할 수도 있습니다.",
  "agentSessions.skillsLoadFailed": "워크스페이스 스킬을 불러오지 못했습니다.",
  "agentSessions.skillsEmpty": "이 워크스페이스에는 아직 스킬이 없습니다.",
  "agentSessions.skillsManage": "스킬 관리",
  "agentSessions.skillsArgumentsLabel": "{name} 인수",
  "agentSessions.skillsArgumentsPlaceholder": "인수 (선택 사항)",
  "agentSessions.skillsArgumentsInvalid":
    "인수는 최대 4 KiB의 한 줄이어야 합니다.",
  "agentSessions.skillsFull":
    "한 턴에는 스킬을 최대 5개까지 사용할 수 있습니다.",
  "agentSessions.skillsHint": "인수는 스킬의 $ARGUMENTS 자리에 채워집니다.",
  "agentSessions.skillsRemove": "{name} 제거",
  "agentSessions.turnSkills": "이 턴에서 사용한 스킬",
  "agentSessions.turnOrigins": "이 턴을 조종한 원인",
  "agentSessions.turnOriginReview": "@{author}의 리뷰로 조종됨",
  "agentSessions.turnOriginReviewAnonymous": "PR 리뷰로 조종됨",
  "agentSessions.turnOriginComment": "@{author}의 PR 댓글로 조종됨",
  "agentSessions.turnOriginCommentAnonymous": "PR 댓글로 조종됨",
  "agentSessions.turnOriginCiFailure": "CI 실행 실패로 조종됨",
  "agentSessions.turnOriginCiFailureOnBase":
    "CI 실행 실패로 조종됨. 일부 검사는 이번 변경과 무관하게 {base}에서도 실패합니다",
  "agentSessions.turnOriginsStart": "이 세션을 시작한 원인",
  "agentSessions.turnOriginStartComment": "@{author}의 댓글로 시작됨",
  "agentSessions.turnOriginStartCommentAnonymous": "PR 댓글로 시작됨",
  "agentSessions.lineage.childSessions": "하위 세션",
  "agentSessions.lineage.childCardTitle": "세션을 생성함",
  "agentSessions.lineage.agentsPanel": "에이전트",
  "agentSessions.lineage.viewSession": "세션 보기",
  "agentSessions.lineage.parentSession": "상위 세션",
  "agentSessions.lineage.collapsePanel": "에이전트 패널 접기",
  "agentSessions.lineage.expandPanel": "에이전트 패널 펼치기",
  "agentSessions.lineage.collapseChildren": "하위 세션 숨기기",
  "agentSessions.lineage.expandChildren": "하위 세션 표시",
  "agentSessions.lineage.status.working": "작업 중",
  "agentSessions.lineage.status.done": "완료",
  "agentSessions.lineage.status.failed": "실패",
  "agentSessions.lineage.status.canceled": "취소됨",
  "agentSessions.sidebarMine": "내 세션",
  "agentSessions.sidebarEveryone": "모두",
  "agentSessions.sidebarOwnerFilter": "세션 소유자",
  "agentSessions.sidebarEmptyMine":
    '내가 시작한 세션이 없습니다. 이전 세션은 "모두"에서 볼 수 있습니다.',
  "agentSessions.startedByPerson": "{name} 님이 시작함",
  "agentSessions.startedForPerson": "{name} 님을 위해",
  "agentSessions.editTags": "태그 편집",
  "agentSessions.editTagsTitle": "태그 편집",
  "agentSessions.editTagsDescription":
    "입력한 태그가 세션의 현재 태그를 대체합니다. 쉼표나 공백으로 구분하며, 비워 두면 모두 지워집니다.",
  "agentSessions.editTagsHint":
    "최대 20개: 소문자, 숫자, 콜론, 밑줄, 하이픈만 사용할 수 있습니다.",
  "agentSessions.editTagsSave": "태그 저장",
  "agentSessions.editTagsSaved": "태그를 저장했습니다",
  "agentSessions.settings": "설정",
  "agentSessions.settingsTitle": "세션 설정",
  "agentSessions.settingsDescription":
    "실행 중인 이 세션에 적용되는 설정입니다. 워크스페이스 관리자만 변경할 수 있습니다.",
  "agentSessions.settingsGithubCliHint":
    "끄기를 선택하면 이 세션과 이 세션이 시작한 세션에서 다음 gh 호출부터 gh가 꺼집니다. 켜기 또는 상속을 선택하면 세션의 다음 턴부터 gh가 돌아옵니다.",
  "agentSessions.settingsSave": "설정 저장",
  "agentSessions.settingsSaved": "설정을 저장했습니다",
  "agentSessions.terminalButton": "터미널",
  "agentSessions.terminalTitle": "터미널",
  "agentSessions.terminalDescription":
    "이 세션 샌드박스의 /workspace에서 여는 셸입니다. 열면 닫힌 샌드박스가 시작됩니다.",
  "agentSessions.terminalConnecting": "샌드박스에 연결하는 중…",
  "agentSessions.terminalStarting": "샌드박스를 시작하는 중…",
  "agentSessions.terminalStartingDetail":
    "샌드박스가 시작되면 셸이 열립니다. 보통 1분 안에 열립니다.",
  "agentSessions.terminalStillStarting":
    "샌드박스를 아직 시작하는 중입니다({elapsed}). 시작되면 셸이 열립니다.",
  "agentSessions.terminalConnected": "연결됨",
  "agentSessions.terminalClosed": "세션 닫힘",
  "agentSessions.terminalErrorStatus": "연결 오류",
  "agentSessions.terminalEnded": "세션 종료됨",
  "agentSessions.terminalReconnect": "다시 연결",
  "agentSessions.terminalErrorGeneric": "샌드박스에서 셸을 열 수 없습니다.",
  "agentSessions.terminalUnavailable":
    "이 플랫폼에서는 브라우저 터미널이 활성화되어 있지 않습니다. 대신 연결에서 SSH로 샌드박스를 여세요.",
  "agentSessions.terminalCanceled":
    "이 세션은 취소되어 열 샌드박스가 없습니다.",
  "agentSessions.terminalArchived":
    "이 세션은 보관되었고 샌드박스가 닫혔습니다. 터미널을 열려면 보관을 해제하세요.",
  "agentSessions.terminalCannotStart":
    "이 세션은 실행 중이 아니며 샌드박스가 닫혔습니다. 다시 시작하려면 세션에 메시지를 보낸 다음 터미널을 다시 여세요.",
  "agentSessions.terminalStartRefused":
    "샌드박스를 시작할 수 없습니다: {reason}",
  "agentSessions.terminalEndRevoked":
    "이 세션에 대한 접근 권한이 종료되었습니다.",
  "agentSessions.terminalEndSandboxGone":
    "샌드박스가 중지되었습니다. 다시 연결하면 다시 시작됩니다.",
  "agentSessions.terminalEndTimeout":
    "터미널이 시간 제한에 도달했습니다. 계속 작업하려면 다시 연결하세요.",
  "agentSessions.terminalEndUnverified":
    "접근 권한을 다시 확인할 수 없어 터미널을 닫았습니다. 다시 연결해 보세요.",
  "agentSessions.terminalEndNoSandbox":
    "샌드박스가 시작되지 않았습니다. 다시 연결해 보세요.",
  "agentSessions.terminalEndWakeTimeout":
    "샌드박스가 제시간에 시작되지 않았습니다. 다시 연결해 보세요.",
  "agentSessions.terminalSandboxClosed":
    "이 세션의 샌드박스가 닫혔습니다. 셸을 열려면 샌드박스를 시작하세요.",
  "agentSessions.terminalStartSandbox": "샌드박스 시작",
};

export default koAgentSessions;
