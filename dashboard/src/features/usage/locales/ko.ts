const koUsage: Record<string, string> = {
  "usage.pageTitle": "결제",
  "usage.pageSubtitle": "결제 수단, 청구서, 이번 달 워크스페이스 사용량",
  "usage.sectionNavigation": "결제 섹션",
  "usage.resourceCapsServices": "서비스",
  "usage.resourceCapsPostgres": "Postgres",
  "usage.resourceCapsKeyValues": "Key Value",
  "usage.resourceCapsFree": "무료: {limit}개 중 {used}개",
  "usage.freeHoursTitle": "월 포함 사용량",
  "usage.freeHoursDescription":
    "무료 Web Service는 워크스페이스당 매월 인스턴스 시간 허용량을 공유합니다. 절전 상태로 보낸 시간은 포함되지 않습니다.",
  "usage.freeHoursUsed": "이번 달 무료 인스턴스 시간 {included} 중 {used} 사용",
  "usage.freeHoursNear":
    "허용량에 가까워졌습니다. 허용량을 모두 사용하면 다음 달 초까지 무료 Web Service가 일시 중지됩니다.",
  "usage.freeHoursSpent":
    "허용량을 모두 사용했습니다. 다음 달 초까지 무료 Web Service가 일시 중지됩니다. 지금 실행하려면 서비스를 유료 요금제로 업그레이드하세요.",
  "usage.buildMinutesTitle": "파이프라인 시간",
  "usage.buildMinutesDescription":
    "빌드와 사전 배포 명령은 파이프라인 시간을 사용합니다. 요금제에 매월 일정량이 포함되어 있으며, 초과분은 분 단위로 청구됩니다.",
  "usage.buildMinutesUsed":
    "이번 달 포함된 빌드 시간 {included} 중 {used} 사용",
  "usage.buildMinutesNear":
    "포함된 빌드 시간에 가까워졌습니다. 결제 수단이 없으면 소진 시 다음 달 초까지 새 빌드와 사전 배포 명령이 중지됩니다.",
  "usage.buildMinutesSpent":
    "포함된 빌드 시간을 모두 사용했습니다. 추가 시간은 분 단위로 청구되며, 결제 수단이 없으면 다음 달 초까지 새 빌드와 사전 배포 명령이 중지됩니다.",
  "usage.bandwidthTitle": "아웃바운드 대역폭",
  "usage.bandwidthDescription":
    "서비스가 인터넷으로 보내는 트래픽과 오브젝트 스토리지 다운로드는 대역폭을 사용합니다. 요금제에 매월 일정량이 포함되어 있으며, 초과분은 GB당 ${rate}로 청구됩니다.",
  "usage.bandwidthUsed": "이번 달 포함된 대역폭 {included} GB 중 {used} 사용",
  "usage.bandwidthNear":
    "포함된 대역폭에 가까워졌습니다. 결제 수단이 없으면 소진 시 다음 달 초까지 워크스페이스의 서비스가 절전 상태가 됩니다.",
  "usage.bandwidthSpent":
    "포함된 대역폭을 모두 사용했습니다. 추가 대역폭은 GB 단위로 청구되며, 결제 수단이 없으면 다음 달 초까지 워크스페이스의 서비스가 절전 상태가 됩니다.",
  "usage.customDomainsTitle": "사용자 지정 도메인",
  "usage.customDomainsDescription":
    "플랜에는 일정 수의 인증된 사용자 지정 도메인이 포함됩니다. 이를 초과하는 도메인은 인증된 기간만큼 도메인당 매월 청구됩니다. 도메인 수 때문에 추가가 거부되지는 않습니다.",
  "usage.customDomainsUsed":
    "플랜에 포함된 {included}개 중 {used}개의 사용자 지정 도메인 사용 중",
  "usage.customDomainsNear":
    "플랜에 포함된 사용자 지정 도메인 수에 가까워지고 있습니다. 초과하는 도메인은 도메인당 매월 청구됩니다.",
  "usage.customDomainsSpent":
    "플랜에 포함된 사용자 지정 도메인을 모두 사용 중입니다. 추가로 인증된 도메인은 도메인당 매월 청구됩니다.",
  "usage.categoryCustomDomains": "사용자 지정 도메인",
  "usage.categoryWorkspacePlan": "워크스페이스 요금제",
  "usage.chargePlanFee": "월 요금",
  "usage.chargePlanFeeWaived": "요금 면제: 서비스 및 활동 없음",
  "usage.chargePlanFeeRate": "요금제 사용 시간 기준",
  "usage.planFeeStarts":
    "요금제 요금(월 {price})은 {date}(UTC)부터 청구됩니다. 그때까지 요금제는 무료이며 변경할 수 있습니다.",
  "usage.planFeeCharged":
    "요금제 사용 시간에 대해 월 {price}이며, 매월이 끝난 후 청구됩니다. 서비스와 활동이 없는 달은 청구되지 않습니다.",
  "usage.chargeCronMinimum": "Cron Job 최소 요금",
  "usage.chargeCronMinimumRate": "월 최소 ${minimum}",
  "usage.chargeCustomDomains": "플랜 초과 사용자 지정 도메인",
  "usage.chargeIncluded": "{included} 포함",
  "usage.pipelineTitle": "빌드 파이프라인",
  "usage.pipelineDescription":
    "빌드와 사전 배포 명령은 파이프라인 시간을 사용합니다. 요금제에 포함된 시간을 초과한 분량은 설정한 월 지출 한도까지 분 단위로 청구됩니다. 한도에 도달하면 다음 달까지 빌드가 중지됩니다.",
  "usage.pipelineSpendLimitValue": "지출 한도: 월 {limit}",
  "usage.pipelineSpendLimitNone": "지출 한도 없음",
  "usage.pipelineSpendLimitSet": "지출 한도 설정",
  "usage.pipelineSpendLimitEdit": "편집",
  "usage.pipelineSpendLimitRemove": "한도 제거",
  "usage.pipelineSpendLimitDialogTitle": "지출 한도 설정",
  "usage.pipelineSpendLimitDialogDescription":
    "요금제에 포함된 시간을 초과한 빌드 시간에 대해 이 워크스페이스가 매월 지출할 수 있는 최대 금액입니다. 한도에 도달하면 다음 달 초까지 새 빌드와 사전 배포 명령이 중지됩니다.",
  "usage.pipelineSpendLimitLabel": "월 한도(USD)",
  "usage.pipelineSpendLimitInvalid":
    "금액을 미국 달러로, 소수점 둘째 자리까지 입력하세요.",
  "usage.pipelineSpendLimitSave": "저장",
  "usage.pipelineSpendLimitSaved": "지출 한도를 월 {limit}(으)로 설정했습니다",
  "usage.pipelineSpendLimitRemoved": "지출 한도를 제거했습니다",
  "usage.pipelineSpendLimitError": "지출 한도를 업데이트하지 못했습니다",
  "usage.pipelineSpendLimitUnreadable":
    "지출 한도를 불러오지 못했습니다. 페이지를 새로 고쳐 다시 시도하세요.",
  "usage.pipelineSpendLimitForbidden":
    "결제 관리자만 지출 한도를 보고 변경할 수 있습니다.",
  "usage.resourceCapsNearLimit": "한도 근접",
  "usage.resourceCapsLimitReached": "한도 도달",
  "usage.resourceCapsFinishingDeletion": "삭제 완료 중 {count}개",
  "usage.resourceCapsFinishingDeletionHint":
    "삭제가 완료될 때까지 한도에 계속 포함됩니다",
  "usage.billingDetailsDeniedTitle":
    "현재 역할로는 결제 세부 정보를 볼 수 없습니다",
  "usage.errorTitle": "사용량을 불러오지 못했습니다",
  "usage.monthPickerLabel": "월 선택",
  "usage.currentMonth": "이번 달",
  "usage.creditsTitle": "남은 크레딧",
  "usage.creditsDescription":
    "결제 수단에 청구하기 전에 청구서에 먼저 적용되는 프로모션 크레딧",
  "usage.creditsExpiryNote": "그중 {amount}은 {date}에 만료됩니다",
  "usage.creditsCardStillRequired":
    "크레딧이 있어도 결제 수단은 여전히 필요합니다. 크레딧이 먼저 청구서에 적용되고 나머지는 카드로 결제됩니다.",
  "usage.colInvoicePeriod": "기간",
  "usage.colInvoiceStatus": "상태",
  "usage.colInvoiceAmount": "금액",
  "usage.colInvoiceActions": "작업",
  "usage.billingSetupTitle": "결제 설정",
  "usage.billingSetupDescription":
    "이 워크스페이스의 결제 수금 및 세금 준비 상태",
  "usage.billingTestMode": "Stripe 테스트 모드",
  "usage.billingMode": "Stripe Billing",
  "usage.billingReady": "준비됨",
  "usage.billingActionNeeded": "조치 필요",
  "usage.billingCustomerStatus": "고객",
  "usage.billingSubscriptionStatus": "종량제 구독",
  "usage.billingPaymentStatus": "결제 수단",
  "usage.billingTaxStatus": "자동 세금 계산",
  "usage.billingLifecycleStatus": "수금 상태",
  "usage.billingLifecycleGrace":
    "결제에 실패했습니다({reason}). 유예 기간 동안 워크스페이스를 계속 사용할 수 있으며, {deadline} 이후 되돌릴 수 있는 일시 중지가 예약됩니다.",
  "usage.billingLifecycleEnforced":
    "결제 제한이 적용 중입니다({reason}). 컴퓨팅은 일시 중지되었지만 데이터베이스, Key Value 데이터, 시크릿, 결제 증빙은 삭제되지 않았습니다.",
  "usage.billingLifecycleRecovering":
    "결제가 복구되었습니다. bex가 결제 제한으로 변경된 리소스만 복원하는 중입니다.",
  "usage.billingLifecycleExcluded":
    "운영자가 이 워크스페이스를 Stripe 수금 대상에서 제외했습니다.",
  "usage.billingLifecycleComped":
    "이 워크스페이스는 요금이 산정되지만 운영자가 전액 면제했습니다.",
  "usage.billingLifecycleUnknown":
    "결제 상태: {reason}. 결제 포털을 이용하거나 {support}하세요.",
  "usage.billingNoDeadline": "보고된 기한 없음",
  "usage.billingOff": "꺼짐",
  "usage.billingAddPayment": "결제 수단 추가",
  "usage.billingUpdatePayment": "결제 수단 업데이트",
  "usage.billingAddPaymentTest": "테스트 결제 수단 추가",
  "usage.billingUpdatePaymentTest": "테스트 결제 수단 업데이트",
  "usage.billingOpenPortal": "결제 포털 열기",
  "usage.billingHostedNote":
    "결제 정보는 Stripe가 호스팅하는 페이지에서만 입력합니다. bex는 Stripe 서버 키를 브라우저로 보내지 않습니다.",
  "usage.billingUnavailable":
    "지금은 결제 세부 정보를 사용할 수 없습니다. 나중에 다시 시도하세요.",
  "usage.billingCheckoutError":
    "Stripe Checkout을 열지 못했습니다. 다시 시도하세요.",
  "usage.billingPortalError":
    "Stripe 결제 포털을 열지 못했습니다. 다시 시도하세요.",
  "usage.paymentRequiredTitle": "계속하려면 결제 수단을 추가하세요",
  "usage.paymentRequiredDescription":
    "이 작업에는 결제 수단이 필요합니다. 새 탭에서 Stripe Checkout을 완료하세요. 준비되면 작업이 자동으로 이어서 진행됩니다.",
  "usage.paymentRequiredRetrying":
    "결제 수단을 확인했습니다. 작업을 다시 시도하는 중…",
  "usage.paymentRequiredCancel": "취소",
  "usage.planTitle": "요금제",
  "usage.planChange": "요금제 변경",
  "usage.paymentMethodTitle": "결제 수단",
  "usage.paymentMethodCard": "{brand} 카드, 끝자리 {last4}",
  "usage.paymentMethodOnFile": "등록된 결제 수단",
  "usage.paymentMethodNone": "결제 수단 없음",
  "usage.paymentMethodRemove": "카드 제거",
  "usage.paymentMethodRemoveCharges":
    "아직 청구되지 않은 사용량이 먼저 이 카드로 청구됩니다. 그런 다음 등록된 모든 결제 수단이 제거됩니다.",
  "usage.paymentMethodRemoveWait": "{date}부터 카드를 다시 추가할 수 있습니다.",
  "usage.paymentMethodRemoveConfirm":
    "카드를 제거하면 {date} 이후까지 유료 서비스와 기능을 만들거나 복원할 수 없음을 이해합니다",
  "usage.paymentMethodRemoveInUse":
    "워크스페이스에 활성 상태의 유료 서비스가 있는 동안에는 유효한 카드가 있어야 합니다. 카드를 제거하려면 유료 서비스를 다운그레이드하거나 일시 중지하거나 삭제해야 합니다.",
  "usage.paymentMethodRemoveInUsePlan":
    "카드를 제거하려면 이 워크스페이스를 Hobby 플랜으로 변경하세요.",
  "usage.paymentMethodRemoveInUseStorage":
    "디스크, Postgres 데이터베이스, Key Value 인스턴스는 일시 중지된 상태에서도 카드가 필요합니다. 대신 삭제하세요.",
  "usage.paymentMethodRemoveError":
    "카드를 제거하지 못했습니다. 다시 시도하세요.",
  "usage.paymentMethodRemoved":
    "카드가 제거되었습니다. {date}부터 다른 카드를 추가할 수 있습니다.",
  "usage.paymentMethodLocked":
    "이 워크스페이스의 카드가 제거되었습니다. {date}부터 결제 수단을 추가할 수 있습니다.",
  "usage.billedKind.service": "서비스",
  "usage.billedKind.disk": "디스크",
  "usage.billedKind.postgres": "Postgres",
  "usage.billedKind.key_value": "Key Value",
  "usage.billedKind.custom_domains": "사용자 지정 도메인",
  "usage.billedKind.workspace_plan": "워크스페이스 플랜",
  "usage.billedKind.sandbox": "샌드박스",
  "usage.billedKind.sandbox_snapshot": "샌드박스 스냅샷",
  "usage.billedKind.agent_session": "에이전트 세션",
  "usage.billingEmailTitle": "청구 이메일",
  "usage.billingEmailDescription":
    "이 워크스페이스의 청구 알림은 이 주소로 발송되며, 청구서도 이 주소로 발행됩니다.",
  "usage.billingEmailHobbyNote":
    "Hobby 워크스페이스는 소유자의 계정 이메일을 사용합니다. 별도의 청구 이메일은 Pro 이상에서 사용할 수 있습니다.",
  "usage.billingEmailNone": "청구 이메일 없음",
  "usage.billingEmailUnreadable": "청구 이메일을 불러올 수 없습니다.",
  "usage.billingEmailEdit": "편집",
  "usage.billingEmailDialogTitle": "청구 이메일 편집",
  "usage.billingEmailDialogDescription":
    "청구 알림은 워크스페이스 관리자 각자의 주소로도 발송됩니다.",
  "usage.billingEmailLabel": "이메일 주소",
  "usage.billingEmailSave": "저장",
  "usage.billingEmailSaved": "청구 이메일을 {email}(으)로 설정했습니다",
  "usage.billingEmailError": "청구 이메일을 업데이트할 수 없습니다",
  "usage.billingInfoTitle": "청구 정보",
  "usage.billingInfoDescription":
    "모든 청구서에 표시되는 회사명, 주소, VAT 번호 또는 세금 ID입니다.",
  "usage.billingInfoBillTo": "청구 대상",
  "usage.billingInfoCompanyName": "회사명",
  "usage.billingInfoAddress": "주소",
  "usage.billingInfoTaxId": "세금 ID",
  "usage.billingInfoNotSet": "설정 안 됨",
  "usage.billingInfoUnreadable": "청구 정보를 불러올 수 없습니다.",
  "usage.billingInfoCustomerNotReady":
    "먼저 결제 수단을 추가하세요. 청구 정보는 결제 수단과 함께 보관됩니다.",
  "usage.billingInfoAdd": "청구 정보 추가",
  "usage.billingInfoEdit": "편집",
  "usage.billingInfoDialogTitle": "청구 정보",
  "usage.billingInfoDialogDescription":
    "회사명, 주소, VAT 번호 등 추가 청구 정보로, 앞으로 모든 청구서에 표시됩니다.",
  "usage.billingInfoCompanyNameHint":
    "비워 두면 워크스페이스 이름으로 청구됩니다.",
  "usage.billingInfoCountry": "국가 또는 지역",
  "usage.billingInfoCountryPlaceholder": "국가 또는 지역 선택",
  "usage.billingInfoNoCountry": "국가 없음",
  "usage.billingInfoCountryRequired": "국가 또는 지역을 선택하세요",
  "usage.billingInfoLine1": "주소 1",
  "usage.billingInfoLine2": "주소 2",
  "usage.billingInfoCity": "도시",
  "usage.billingInfoState": "주 / 도 / 지역",
  "usage.billingInfoPostalCode": "우편번호",
  "usage.billingInfoTaxIdType": "세금 ID 유형",
  "usage.billingInfoSave": "저장",
  "usage.billingInfoSaved":
    "청구 정보를 저장했습니다. 새 청구서는 {name} 앞으로 발행됩니다.",
  "usage.billingInfoError": "청구 정보를 저장할 수 없습니다",
  "usage.includedUsageTitle": "포함 사용량",
  "usage.includedUsageDescription":
    "이 워크스페이스의 요금제에 포함된 항목과 사용 중인 양입니다.",
  "usage.chargesTitle": "요금",
  "usage.chargesDescriptionEstimate":
    "bex 요금표를 기준으로 이번 기간에 지금까지 누적된 금액입니다. 청구서가 아닌 추정치입니다.",
  "usage.chargesDescriptionInvoiced":
    "Stripe가 산정한, 이번 기간에 지금까지 누적된 금액입니다.",
  "usage.amountDueAfterCredits": "크레딧 적용 후 결제 금액",
  "usage.chargesEmpty": "이 기간에는 사용량이 없습니다.",
  "usage.coveragePartial": "일부 데이터",
  "usage.coveragePartialLead":
    "이 추정치는 사용량을 실제보다 적게 반영했을 수 있습니다.",
  "usage.coveragePartialThrough": "{through}까지 측정되었습니다.",
  "usage.coveragePartialSources": "성능이 저하된 측정 소스: {sources}.",
  "usage.expandAll": "모두 펼치기",
  "usage.collapseAll": "모두 접기",
  "usage.totalToDate": "이번 달 누적 합계",
  "usage.totalForPeriod": "기간 합계",
  "usage.totalBillingPeriodWindow": "이번 결제 기간 합계({start} – {end})",
  "usage.totalBillingPeriod": "이번 결제 기간 합계",
  "usage.breakdownMonthToDate": "위 내역: {month} 누적",
  "usage.projectedTotal": "{month} 예상 합계",
  "usage.projectedTotalBillingPeriod": "이번 결제 기간 예상 금액",
  "usage.chargeFree": "포함됨",
  "usage.resourceDeleted": "(삭제됨)",
  "usage.categoryServices": "서비스",
  "usage.categoryPostgres": "Postgres",
  "usage.categoryKeyValue": "Key Value",
  "usage.categoryObjectStorage": "오브젝트 스토리지",
  "usage.categoryAgentSessions": "에이전트 세션",
  "usage.chargeDisk": "디스크",
  "usage.chargeAgentModelCost": "모델 사용량",
  "usage.chargeAgentModelRate": "제공업체 비용 + 30%",
  "usage.chargeAgentModelInputTokens": "입력 토큰",
  "usage.chargeAgentModelOutputTokens": "출력 토큰",
  "usage.chargeAgentModelCacheReadTokens": "캐시 읽기 토큰",
  "usage.chargeAgentModelCacheWriteTokens": "캐시 쓰기 토큰",
  "usage.categorySandboxes": "샌드박스",
  "usage.chargeCompute": "컴퓨팅",
  "usage.chargeCronCompute": "Cron Job 컴퓨팅",
  "usage.chargeBandwidth": "대역폭",
  "usage.chargeBuild": "빌드 시간",
  "usage.chargeStorage": "스토리지",
  "usage.chargeStorageUsed": "사용된 스토리지",
  "usage.chargeStorageCapacityUnbilled": "스토리지(아직 청구되지 않음)",
  "usage.chargeSandboxCompute": "샌드박스 컴퓨팅",
  "usage.chargeSandboxMemory": "샌드박스 메모리",
  "usage.chargeSandboxMemoryUnbilled": "샌드박스 메모리(컴퓨팅에 포함)",
  "usage.chargeSandboxCpu": "샌드박스 CPU",
  "usage.chargeSandboxCpuUnbilled": "샌드박스 CPU(컴퓨팅에 포함)",
  "usage.sandboxUsageBilledFromNote":
    "{date} UTC부터 실행 중인 샌드박스는 사용한 CPU와 할당된 메모리에 대해 요금이 청구됩니다. 그 이전 사용량은 샌드박스 컴퓨팅으로 청구되었습니다.",
  "usage.agentSandboxUsageBilledFromNote":
    "에이전트 세션의 샌드박스는 {date} UTC부터 이 방식으로 요금이 청구됩니다. 그 이전 사용량은 샌드박스 컴퓨팅으로 청구됩니다.",
  "usage.storageCapacityBilledFromNote":
    "{date} UTC부터 Postgres 데이터베이스는 Render와 같이 보유한 스토리지 용량으로 청구되며, 사용된 스토리지는 $0로 표시됩니다. Key Value의 스토리지는 청구되지 않습니다. 그 이전에는 둘 다 사용한 스토리지로 청구되었습니다.",
  "usage.chargeSandboxSnapshotStorage": "샌드박스 스냅샷 스토리지",
  "usage.chargeObjectStorage": "스토리지",
  "usage.chargeObjectStorageIngress": "인바운드 대역폭",
  "usage.chargeObjectStorageEgress": "아웃바운드 대역폭",
  "usage.creditsTotalLabel": "총 잔액",
  "usage.invoiceHistoryTitle": "청구서 내역",
  "usage.invoiceHistoryDescription": "확정된 청구서입니다.",
  "usage.invoiceKindAgentModelCharge": "에이전트 모델 요금",
  "usage.invoiceActionsMenu": "{period} 청구서 작업",
  "usage.invoicePayNow": "지금 결제",
  "usage.invoiceDownloadPdf": "PDF 다운로드",
  "usage.invoiceStatusOpen": "미결제",
  "usage.invoiceStatusPaid": "결제 완료",
  "usage.invoiceStatusVoid": "무효",
  "usage.invoiceStatusUncollectible": "회수 불가",
  "usage.invoiceHistoryChargesNote":
    "한 달 동안 발생한 에이전트 모델 요금은 해당 월 청구서에서 차감됩니다.",
  "usage.creditsAppliedLine": "적용된 크레딧 −{applied} → 결제 금액 {due}",
  "usage.chargesDescriptionPending":
    "bex 요금표를 기준으로 이번 기간에 지금까지 누적된 금액입니다.",
  "usage.paymentMethodRejectedPrepaid":
    "선불 카드는 사용할 수 없습니다. 신용 카드 또는 체크 카드를 추가하세요.",
  "usage.paymentMethodRejectedUnpaidBalance":
    "이 카드에는 미결제 잔액이 연결되어 있습니다. 다른 카드를 추가하세요.",
  "usage.paymentMethodRejectedPrepaidKept":
    "마지막으로 추가한 카드는 선불 카드라서 사용할 수 없습니다. 등록된 결제 수단은 그대로입니다.",
  "usage.paymentMethodRejectedUnpaidBalanceKept":
    "마지막으로 추가한 카드에는 미결제 잔액이 연결되어 있어 사용할 수 없습니다. 등록된 결제 수단은 그대로입니다.",
  "usage.agentModelTitle": "에이전트 모델",
  "usage.agentModelPricing": "모델 제공업체 비용 + 30%로 청구됩니다.",
  "usage.agentModelStopped": "중지된 턴은 이미 생성된 만큼 청구됩니다.",
  "usage.agentModelEstimated_other":
    "중지된 요청 {count}건의 추정 금액 {amount} 포함",
  "usage.agentModelMonthToDate": "이번 달 누적",
  "usage.agentModelPeriodTotal": "월 합계",
  "usage.agentModelBreakdown_other": "모델별 내역(모델 {count}개)",
  "usage.agentModelEmpty": "이 기간에는 에이전트 모델 사용량이 없습니다.",
  "usage.lessThanAmount": "<{amount}",
  "usage.pipelineMinutesExceeded":
    "지출 한도에 지정된 최대 {minutes}을 모두 사용했습니다. {learnMore}.",
  "usage.pipelineMinutesLink": "파이프라인 시간",
  "usage.pipelineMinutesLearnMore": "자세히 알아보기",
  "usage.invoicePageTitle": "청구서",
  "usage.usagePageTitle": "사용량",
  "usage.pendingInvoicePageTitle": "예정된 청구서",
  "usage.invoiceForPeriodTitle": "{period} 청구서",
  "usage.usageForPeriodTitle": "{period} 사용량",
  "usage.invoiceDownloadButton": "다운로드",
  "usage.invoiceDownloadCsv": "CSV로 다운로드",
  "usage.invoiceDownloadPdfMenu": "PDF로 다운로드",
  "usage.unpaidInvoiceBannerTitle": "미납 청구서",
  "usage.unpaidInvoiceBannerBody": "{period} 청구서가 연체되었습니다.",
  "usage.unpaidInvoicePayAction": "청구서 결제",
  "usage.noInvoiceForPeriod": "{period} 청구서가 없습니다.",
  "usage.noUsageForPeriod": "{period} 사용량이 없습니다.",
  "usage.invoiceHistoryAction": "청구 내역",
  "usage.pendingInvoiceEntity": "예정된 청구서",
  "usage.invoiceSubtotal": "소계",
  "usage.invoiceCreditsApplied": "적용된 크레딧",
  "usage.invoiceTotal": "합계",
  "usage.invoiceBreakdownMonthTotal": "계량 내역 ({period})",
  "usage.invoiceSummaryDescription":
    "{start}부터 {end}까지의 확정된 청구서입니다.",
  "usage.invoiceSummaryDescriptionNoRange": "확정된 청구서 요약입니다.",
};

export default koUsage;
