import type { TranslationEntry } from "@/i18n";

const zhUsage: Record<string, TranslationEntry> = {
  "usage.pageTitle": {
    message: "账单",
    description:
      "Billing page heading and browser title (renamed from Usage in w5/m70)",
  },
  "usage.pageSubtitle": {
    message: "付款、发票与工作区本月累计消耗",
    description: "Billing page subtitle beneath the heading",
  },
  "usage.sectionNavigation": {
    message: "账单区块",
    description: "Accessible label for the billing page section navigation",
  },
  "usage.resourceCapsServices": {
    message: "服务",
    description: "Service count label in the resource-cap card",
  },
  "usage.resourceCapsPostgres": {
    message: "Postgres",
    description: "Postgres count label in the resource-cap card",
  },
  "usage.resourceCapsKeyValues": {
    message: "Key Value",
    description: "Key Value count label in the resource-cap card",
  },
  "usage.resourceCapsFree": {
    message: "免费：{used} / {limit}",
    description: "Free-instance count in the resource-cap card (w4/m241)",
  },
  "usage.freeHoursTitle": {
    message: "每月包含用量",
    description:
      "Title of the Free instance hours card on the usage page (w8/m139)",
  },
  "usage.freeHoursDescription": {
    message:
      "每个工作区的免费 Web 服务共享每月的实例小时额度。休眠时间不计入。",
    description: "Explains the monthly Free instance hours allowance (w8/m139)",
  },
  "usage.freeHoursUsed": {
    message: "本月已使用 {used} / {included} 免费实例小时",
    description:
      "Free instance hours used against the monthly allowance (w8/m139)",
  },
  "usage.freeHoursNear": {
    message: "额度即将用尽。用尽后，你的免费 Web 服务将暂停，直到下月初。",
    description:
      "Warning once Free instance hours reach 80 percent of the allowance (w8/m139)",
  },
  "usage.freeHoursSpent": {
    message:
      "额度已用尽。免费 Web 服务暂停至下月初；将服务升级到付费套餐即可立即运行。",
    description:
      "Notice once the monthly Free instance hours are spent (w8/m139)",
  },
  "usage.buildMinutesTitle": {
    message: "流水线分钟",
    description:
      "Title of the included build minutes card on the billing page (w6/m308)",
  },
  "usage.buildMinutesDescription": {
    message:
      "构建和预部署命令会消耗流水线分钟。你的套餐每月包含一定额度；超出部分按分钟计费。",
    description: "Explains the plan's included build minutes (w6/m308)",
  },
  "usage.buildMinutesUsed": {
    message: "本月已使用 {used} / {included} 包含的构建分钟",
    description:
      "Build minutes used against the plan's included minutes (w6/m308)",
  },
  "usage.buildMinutesNear": {
    message:
      "包含的构建分钟即将用尽。如果没有付款方式，用尽后新的构建和预部署命令将停止，直到下月初。",
    description:
      "Warning once build minutes reach 80 percent of the included minutes (w6/m308)",
  },
  "usage.buildMinutesSpent": {
    message:
      "包含的构建分钟已用尽。超出部分按分钟计费；如果没有付款方式，新的构建和预部署命令将停止，直到下月初。",
    description: "Notice once the included build minutes are spent (w6/m308)",
  },
  "usage.bandwidthTitle": {
    message: "出站流量",
    description:
      "Title of the included bandwidth card on the billing page (w6/m319)",
  },
  "usage.bandwidthDescription": {
    message:
      "服务向互联网发送的流量会消耗带宽。你的套餐每月包含一定额度；超出部分按 GB 计费。",
    description: "Explains the plan's included outbound bandwidth (w6/m319)",
  },
  "usage.bandwidthUsed": {
    message: "本月已使用 {used} / {included} GB 包含的流量",
    description:
      "Outbound bandwidth used against the plan's included bandwidth, in GB (w6/m319)",
  },
  "usage.bandwidthNear": {
    message:
      "包含的流量即将用尽。如果没有付款方式，用尽后工作区的服务将停止运行，直到下月初。",
    description:
      "Warning once bandwidth reaches 80 percent of the included bandwidth (w6/m319)",
  },
  "usage.bandwidthSpent": {
    message:
      "包含的流量已用尽。超出部分按 GB 计费；如果没有付款方式，工作区的服务将停止运行，直到下月初。",
    description: "Notice once the included bandwidth is spent (w6/m319)",
  },
  "usage.customDomainsTitle": {
    message: "自定义域名",
    description:
      "Title of the included custom domains card on the billing page (w7/m429)",
  },
  "usage.customDomainsDescription": {
    message:
      "你的套餐包含一定数量的已验证自定义域名。超出的每个域名按月计费，按其验证的时长计算。添加域名不会因数量而被拒绝。",
    description:
      "Explains the plan's included custom domains and how domains beyond them are billed (w7/m429)",
  },
  "usage.customDomainsUsed": {
    message: "已使用 {used} 个自定义域名，套餐包含 {included} 个",
    description:
      "Verified custom domains now against the count the plan includes (w7/m429)",
  },
  "usage.customDomainsNear": {
    message: "你即将用完套餐包含的自定义域名。超出的每个域名按月计费。",
    description:
      "Note once the verified custom domains reach 80 percent of the included count (w7/m429)",
  },
  "usage.customDomainsSpent": {
    message: "套餐包含的自定义域名已全部使用。之后每个已验证的域名按月计费。",
    description: "Notice once every included custom domain is in use (w7/m429)",
  },
  "usage.categoryCustomDomains": {
    message: "自定义域名",
    description:
      "Charge-tree category for a workspace's custom domains beyond its plan (w7/m429)",
  },
  "usage.chargeCronMinimum": {
    message: "定时任务最低收费",
    description:
      "Charge line under a cron job: what its runs in a month cost short of the cron job minimum, charged once the month ends (w9/m448)",
  },
  "usage.chargeCronMinimumRate": {
    message: "每月最低 ${minimum}",
    description:
      "Rate column value for the cron job minimum line; minimum is the USD amount without the currency symbol (w9/m448)",
  },
  "usage.chargeCustomDomains": {
    message: "超出套餐的自定义域名",
    description:
      "Charge line for custom domains beyond the plan's included count, billed per domain-month (w7/m429)",
  },
  "usage.chargeIncluded": {
    message: "其中 {included} 为套餐包含",
    description:
      "Part of a charge line's quantity that the plan's included build minutes or bandwidth covered (w6/m308, w6/m319)",
  },
  "usage.pipelineTitle": {
    message: "构建流水线",
    description:
      "Title of the Build Pipeline card in workspace settings (w6/m309)",
  },
  "usage.pipelineDescription": {
    message:
      "构建和预部署命令会消耗流水线分钟。超出套餐包含额度的分钟按分钟计费，不超过你设置的每月消费上限。达到上限后，构建将停止到下月。",
    description: "Explains the pipeline spend limit (w6/m309)",
  },
  "usage.pipelineSpendLimitValue": {
    message: "消费上限：每月 {limit}",
    description: "The workspace pipeline spend limit (w6/m309)",
  },
  "usage.pipelineSpendLimitNone": {
    message: "未设置消费上限",
    description: "The workspace has no pipeline spend limit (w6/m309)",
  },
  "usage.pipelineSpendLimitSet": {
    message: "设置消费上限",
    description: "Button that opens the pipeline spend limit dialog (w6/m309)",
  },
  "usage.pipelineSpendLimitEdit": {
    message: "编辑",
    description: "Button that edits the pipeline spend limit (w6/m309)",
  },
  "usage.pipelineSpendLimitRemove": {
    message: "移除上限",
    description: "Button that removes the pipeline spend limit (w6/m309)",
  },
  "usage.pipelineSpendLimitDialogTitle": {
    message: "设置消费上限",
    description: "Title of the pipeline spend limit dialog (w6/m309)",
  },
  "usage.pipelineSpendLimitDialogDescription": {
    message:
      "此工作区每月在超出套餐包含额度的构建分钟上的最高花费。达到后，新的构建和预部署命令将停止，直到下月初。",
    description: "Explains what the pipeline spend limit caps (w6/m309)",
  },
  "usage.pipelineSpendLimitLabel": {
    message: "每月上限（美元）",
    description: "Label of the pipeline spend limit input (w6/m309)",
  },
  "usage.pipelineSpendLimitSave": {
    message: "保存",
    description: "Saves the pipeline spend limit (w6/m309)",
  },
  "usage.pipelineSpendLimitSaved": {
    message: "消费上限已设为每月 {limit}",
    description: "Toast after setting the pipeline spend limit (w6/m309)",
  },
  "usage.pipelineSpendLimitRemoved": {
    message: "已移除消费上限",
    description: "Toast after removing the pipeline spend limit (w6/m309)",
  },
  "usage.pipelineSpendLimitError": {
    message: "无法更新消费上限",
    description: "Toast when updating the pipeline spend limit fails (w6/m309)",
  },
  "usage.pipelineSpendLimitUnreadable": {
    message: "无法加载消费上限。请重新加载后重试。",
    description: "The pipeline spend limit could not be read (w6/m309)",
  },
  "usage.pipelineSpendLimitForbidden": {
    message: "只有账单管理员可以查看和更改消费上限。",
    description: "The caller may not read the pipeline spend limit (w6/m309)",
  },
  "usage.resourceCapsNearLimit": {
    message: "接近上限",
    description:
      "Warning shown once a resource count reaches 80 percent of its cap, below the cap itself",
  },
  "usage.resourceCapsLimitReached": {
    message: "已达上限",
    description:
      "Shown when a resource count is at or over its cap, so creating another is refused",
  },
  "usage.resourceCapsFinishingDeletion": {
    message: "{count} 个正在删除",
    description:
      "Sub-line on a resource-cap tile: how many of the counted resources are mid-deletion and thus hidden from the resource list but still holding quota (w6/m129)",
  },
  "usage.resourceCapsFinishingDeletionHint": {
    message: "删除完成前仍占用配额",
    description:
      "Tooltip explaining why resources finishing deletion are included in the used count",
  },
  "usage.billingDetailsDeniedTitle": {
    message: "你的角色无法查看账单详情",
    description:
      "Billing page heading for a Contributor or a Viewer, whose role may not view billing details (Render's View billing details row, w9/m620)",
  },
  "usage.errorTitle": {
    message: "无法加载用量数据",
    description: "Error state heading on the Usage page",
  },
  "usage.monthPickerLabel": {
    message: "选择月份",
    description: "Aria-label for the month-picker select on the Usage page",
  },
  "usage.currentMonth": {
    message: "当月",
    description:
      "Default option in the month picker meaning the current calendar month",
  },
  "usage.creditsTitle": {
    message: "剩余额度",
    description: "Heading of the remaining billing-credit card (w5/m70)",
  },
  "usage.creditsDescription": {
    message: "促销额度会在扣款前先抵扣发票金额",
    description: "Subtitle of the remaining billing-credit card",
  },
  "usage.creditsExpiryNote": {
    message: "其中 {amount} 将于 {date} 过期",
    description:
      "Earliest-expiring grant note beside the credit balance; amount is a $ value, date is YYYY-MM-DD",
  },
  "usage.creditsCardStillRequired": {
    message:
      "即使持有额度也仍需绑定付款方式：额度优先抵扣发票，剩余部分由银行卡支付。",
    description:
      "ADR046 clarification on the credit card — credit does not replace payment onboarding",
  },
  "usage.colInvoicePeriod": {
    message: "周期",
    description: "Table column header for an invoice's billing period start",
  },
  "usage.colInvoiceStatus": {
    message: "状态",
    description: "Table column header for an invoice's status",
  },
  "usage.colInvoiceAmount": {
    message: "金额",
    description: "Table column header for an invoice's amount",
  },
  "usage.colInvoiceActions": {
    message: "操作",
    description: "Screen-reader header of the invoice table's row-menu column",
  },
  "usage.billingSetupTitle": {
    message: "账单设置",
    description: "Customer billing onboarding card title",
  },
  "usage.billingSetupDescription": {
    message: "此工作区的付款收取与税务就绪状态",
    description: "Customer billing onboarding card description",
  },
  "usage.billingTestMode": {
    message: "Stripe 测试模式",
    description: "Badge making the non-live Stripe environment explicit",
  },
  "usage.billingMode": {
    message: "Stripe Billing",
    description: "Fallback badge for the Stripe billing environment",
  },
  "usage.billingReady": {
    message: "已就绪",
    description: "Billing onboarding status is ready",
  },
  "usage.billingActionNeeded": {
    message: "需要操作",
    description: "Billing onboarding status needs action",
  },
  "usage.billingCustomerStatus": {
    message: "客户",
    description: "Stripe Customer readiness row",
  },
  "usage.billingSubscriptionStatus": {
    message: "计量订阅",
    description: "Stripe Subscription readiness row",
  },
  "usage.billingPaymentStatus": {
    message: "付款方式",
    description: "Default payment method readiness row",
  },
  "usage.billingTaxStatus": {
    message: "自动计税",
    description: "Stripe Tax activation row",
  },
  "usage.billingLifecycleStatus": {
    message: "收款生命周期",
    description: "Stripe collection and reversible enforcement state row",
  },
  "usage.billingLifecycleGrace": {
    message:
      "付款失败（{reason}）。宽限期内工作区仍可用；可逆暂停将在 {deadline} 后执行。",
    description: "Visible billing grace state and authoritative deadline",
  },
  "usage.billingLifecycleEnforced": {
    message:
      "账单限制已生效（{reason}）。计算资源已暂停，但数据库、Key Value 数据、Secrets 与账单证据均未删除。",
    description: "Visible reversible billing enforcement state",
  },
  "usage.billingLifecycleRecovering": {
    message: "付款已恢复。bex 正在仅恢复由账单限制所变更的资源。",
    description: "Visible precise recovery state",
  },
  "usage.billingLifecycleExcluded": {
    message: "运营人员已将此工作区排除在 Stripe 收款之外。",
    description: "Visible structural billing exclusion state",
  },
  "usage.billingLifecycleComped": {
    message: "运营人员已为此工作区应用全额减免，但仍保留计价记录。",
    description: "Visible rated-but-free comp state",
  },
  "usage.billingLifecycleUnknown": {
    message: "账单状态为 {reason}。请使用账单门户或{support}。",
    description: "Forward-compatible unknown billing lifecycle state",
  },
  "usage.billingNoDeadline": {
    message: "未报告截止时间",
    description: "Fallback when a malformed grace state has no deadline",
  },
  "usage.billingOff": {
    message: "未启用",
    description:
      "Neutral status for a deliberately disabled billing capability (e.g. tax not activated)",
  },
  "usage.billingAddPayment": {
    message: "添加付款方式",
    description: "Button opening setup-mode Stripe Checkout (live mode)",
  },
  "usage.billingUpdatePayment": {
    message: "更新付款方式",
    description: "Button reopening setup-mode Stripe Checkout (live mode)",
  },
  "usage.billingAddPaymentTest": {
    message: "添加测试付款方式",
    description:
      "Button opening setup-mode Stripe Checkout when Stripe is in test mode",
  },
  "usage.billingUpdatePaymentTest": {
    message: "更新测试付款方式",
    description:
      "Button reopening setup-mode Stripe Checkout when Stripe is in test mode",
  },
  "usage.billingOpenPortal": {
    message: "打开账单门户",
    description: "Button opening Stripe Customer Portal",
  },
  "usage.billingHostedNote": {
    message:
      "付款信息只会在 Stripe 托管页面中输入；bex 不会向浏览器发送 Stripe 服务端密钥。",
    description: "Hosted billing security note",
  },
  "usage.billingUnavailable": {
    message: "账单详情暂不可用，请稍后重试。",
    description:
      "Billing readiness could not be read (a Stripe outage, the integration off). Every role that reaches the card may view billing details since w9/m620, so this is never a role refusal",
  },
  "usage.billingCheckoutError": {
    message: "无法打开 Stripe Checkout，请重试。",
    description: "Toast after Checkout session creation fails",
  },
  "usage.billingPortalError": {
    message: "无法打开 Stripe 账单门户，请重试。",
    description: "Toast after Portal session creation fails",
  },
  "usage.paymentRequiredTitle": {
    message: "添加付款方式以继续",
    description: "Just-in-time paid-intent onboarding dialog title",
  },
  "usage.paymentRequiredDescription": {
    message:
      "此付费套餐需要付款方式。请在新标签页中完成 Stripe Checkout；准备就绪后，此操作将自动继续。",
    description: "Just-in-time paid-intent onboarding explanation",
  },
  "usage.paymentRequiredRetrying": {
    message: "已找到付款方式，正在重试操作…",
    description: "Status while resuming the interrupted paid mutation",
  },
  "usage.paymentRequiredCancel": {
    message: "取消",
    description: "Cancel just-in-time payment onboarding",
  },
  "usage.planTitle": {
    message: "套餐",
    description: "Plan card title on the billing page",
  },
  "usage.planChange": {
    message: "更改套餐",
    description:
      "Link from the billing page's plan card to Render's plan page (w3/m708)",
  },
  "usage.paymentMethodTitle": {
    message: "付款方式",
    description: "Payment-method card title on the billing page",
  },
  "usage.paymentMethodCard": {
    message: "{brand} 尾号 {last4}",
    description: "Names the card on file, e.g. 'Visa ending in 4242'",
  },
  "usage.paymentMethodOnFile": {
    message: "已保存付款方式",
    description:
      "Shown when a payment method exists but is not a card the provider could name",
  },
  "usage.paymentMethodNone": {
    message: "未添加付款方式",
    description: "Shown when the workspace has no payment method",
  },
  "usage.paymentMethodRemove": {
    message: "移除银行卡",
    description:
      "Button that opens the Remove card dialog, and its submit (Render's Remove Card, w10/m1209)",
  },
  "usage.paymentMethodRemoveCharges": {
    message: "尚未结算的用量会先从此卡扣款，随后移除所有已保存的付款方式。",
    description:
      "Remove card dialog: unbilled usage is paid with the card before it goes",
  },
  "usage.paymentMethodRemoveWait": {
    message: "{date}起可以重新添加银行卡。",
    description:
      "Remove card dialog: when a card can be added again; {date} is the 1st of the next month",
  },
  "usage.paymentMethodRemoveConfirm": {
    message: "我了解移除银行卡后，在{date}之后才能重新创建或恢复付费服务和功能",
    description:
      "Render's checkbox sentence that arms Remove card; {date} is the 1st of the next month",
  },
  "usage.paymentMethodRemoveInUse": {
    message:
      "工作区中有运行中的付费服务时，必须保留有效的银行卡。要移除银行卡，请先降级、暂停或删除付费服务。",
    description:
      "Render's refusal while something in the workspace is still billed",
  },
  "usage.paymentMethodRemoveInUsePlan": {
    message: "要移除银行卡，请先将此工作区更改为 Hobby 套餐。",
    description:
      "Refusal to remove the card while the workspace's plan is all it pays for",
  },
  "usage.paymentMethodRemoveInUseStorage": {
    message:
      "磁盘、Postgres 数据库和 Key Value 实例即使已暂停也需要银行卡，请改为删除它们。",
    description:
      "Note under the refusal when a disk, a Postgres database or a Key Value instance causes it, which suspending does not lift",
  },
  "usage.paymentMethodRemoveError": {
    message: "无法移除银行卡，请重试。",
    description: "Fallback error when the card could not be removed",
  },
  "usage.paymentMethodRemoved": {
    message: "银行卡已移除。{date}起可以添加新卡。",
    description:
      "Toast after the card was removed; {date} is when another can be added",
  },
  "usage.paymentMethodLocked": {
    message: "此工作区的银行卡已移除。{date}起可以添加付款方式。",
    description:
      "Alert, and tooltip of the disabled Add payment method button, after the workspace removed its card; {date} is when another can be added",
  },
  "usage.billedKind.service": {
    message: "服务",
    description:
      "Kind of a billed resource that keeps the card on file: a paid service",
  },
  "usage.billedKind.disk": {
    message: "磁盘",
    description: "Kind of a billed resource: a service's persistent disk",
  },
  "usage.billedKind.postgres": {
    message: "Postgres",
    description: "Kind of a billed resource: a Postgres database",
  },
  "usage.billedKind.key_value": {
    message: "Key Value",
    description: "Kind of a billed resource: a Key Value instance",
  },
  "usage.billedKind.custom_domains": {
    message: "自定义域名",
    description:
      "Kind of a billed resource: custom domains above the plan's included number",
  },
  "usage.billedKind.workspace_plan": {
    message: "工作区套餐",
    description: "Kind of a billed resource: a workspace plan above Hobby",
  },
  "usage.billedKind.sandbox": {
    message: "沙箱",
    description: "Kind of a billed resource: a running sandbox",
  },
  "usage.billedKind.sandbox_snapshot": {
    message: "沙箱快照",
    description: "Kind of a billed resource: the stored image of a sandbox",
  },
  "usage.billedKind.agent_session": {
    message: "智能体会话",
    description: "Kind of a billed resource: an active agent session",
  },
  "usage.billingEmailTitle": {
    message: "账单邮箱",
    description:
      "Billing email card title and section navigation entry on the billing page (w6/m627)",
  },
  "usage.billingEmailDescription": {
    message: "此工作区的账单通知会发送到此地址，发票也开给此地址。",
    description: "Billing email card description: what the address is used for",
  },
  "usage.billingEmailHobbyNote": {
    message:
      "Hobby 工作区使用所有者的账户邮箱。Pro 及以上套餐可设置单独的账单邮箱。",
    description:
      "Note under a Hobby workspace's billing email, which is read-only and is the owner's account email",
  },
  "usage.billingEmailNone": {
    message: "暂无账单邮箱",
    description:
      "Shown when neither a billing email nor the owner's account email is known",
  },
  "usage.billingEmailUnreadable": {
    message: "无法加载账单邮箱。",
    description: "Shown when the billing email could not be read",
  },
  "usage.billingEmailEdit": {
    message: "编辑",
    description: "Button that opens the billing email dialog (Pro and higher)",
  },
  "usage.billingEmailDialogTitle": {
    message: "编辑账单邮箱",
    description: "Title of the dialog that sets the billing email",
  },
  "usage.billingEmailDialogDescription": {
    message: "账单通知也会发送到工作区管理员各自的邮箱。",
    description: "Description in the billing email dialog",
  },
  "usage.billingEmailLabel": {
    message: "邮箱地址",
    description: "Label of the billing email input",
  },
  "usage.billingEmailSave": {
    message: "保存",
    description: "Save button of the billing email dialog",
  },
  "usage.billingEmailSaved": {
    message: "账单邮箱已设为 {email}",
    description:
      "Toast after the billing email was saved; {email} is the new address",
  },
  "usage.billingEmailError": {
    message: "无法更新账单邮箱",
    description: "Fallback toast when the billing email could not be saved",
  },
  "usage.billingInfoTitle": {
    message: "账单信息",
    description:
      "Billing info card title and section navigation entry on the billing page (w6/m628)",
  },
  "usage.billingInfoDescription": {
    message: "每张发票上显示的公司名称、地址以及增值税号或税号。",
    description: "Billing info card description: what the billing info is for",
  },
  "usage.billingInfoBillTo": {
    message: "开票对象",
    description:
      "Label of the name invoices bill: the company name when set, else the workspace's name",
  },
  "usage.billingInfoCompanyName": {
    message: "公司名称",
    description:
      "Label of the company name, on the billing info card and in its dialog",
  },
  "usage.billingInfoAddress": {
    message: "地址",
    description: "Label of the billing address on the billing info card",
  },
  "usage.billingInfoTaxId": {
    message: "税号",
    description:
      "Label of the VAT or tax ID on the billing info card, and of its value in the dialog when the country has several types",
  },
  "usage.billingInfoNotSet": {
    message: "未设置",
    description: "Shown for a part of the billing info that is not set",
  },
  "usage.billingInfoUnreadable": {
    message: "无法加载账单信息。",
    description: "Shown when the billing info could not be read",
  },
  "usage.billingInfoCustomerNotReady": {
    message: "请先添加付款方式；账单信息会与它一起保存。",
    description:
      "Note on the billing info card, and error toast, while the workspace has no billing account (no payment method was ever added)",
  },
  "usage.billingInfoAdd": {
    message: "添加账单信息",
    description:
      "Button that opens the billing info dialog when no billing info is set",
  },
  "usage.billingInfoEdit": {
    message: "编辑",
    description:
      "Button that opens the billing info dialog when billing info is set",
  },
  "usage.billingInfoDialogTitle": {
    message: "账单信息",
    description: "Title of the dialog that sets the billing info",
  },
  "usage.billingInfoDialogDescription": {
    message:
      "补充账单信息，例如公司名称、地址或增值税号，此后会显示在所有发票上。",
    description: "Description in the billing info dialog (Render's wording)",
  },
  "usage.billingInfoCompanyNameHint": {
    message: "留空则发票开给工作区名称。",
    description:
      "Hint under the company name field: an empty company name bills the workspace's name",
  },
  "usage.billingInfoCountry": {
    message: "国家或地区",
    description: "Label of the billing address country picker",
  },
  "usage.billingInfoCountryPlaceholder": {
    message: "选择国家或地区",
    description: "Placeholder of the country picker when no country is chosen",
  },
  "usage.billingInfoNoCountry": {
    message: "不选择国家或地区",
    description:
      "Country picker choice that clears the country (and so the address)",
  },
  "usage.billingInfoCountryRequired": {
    message: "请选择国家或地区",
    description:
      "Error under the country picker when an address line was typed without a country",
  },
  "usage.billingInfoLine1": {
    message: "地址行 1",
    description: "Label of the first street address line",
  },
  "usage.billingInfoLine2": {
    message: "地址行 2",
    description: "Label of the second street address line",
  },
  "usage.billingInfoCity": {
    message: "城市",
    description: "Label of the city field",
  },
  "usage.billingInfoState": {
    message: "州 / 省 / 地区",
    description: "Label of the state, province or region field",
  },
  "usage.billingInfoPostalCode": {
    message: "邮政编码",
    description: "Label of the postal code field",
  },
  "usage.billingInfoTaxIdType": {
    message: "税号类型",
    description:
      "Label of the tax ID type picker, shown when the country has several types",
  },
  "usage.billingInfoSave": {
    message: "保存",
    description: "Save button of the billing info dialog",
  },
  "usage.billingInfoSaved": {
    message: "账单信息已保存。新发票将开给 {name}。",
    description:
      "Toast after the billing info was saved; {name} is the name new invoices bill",
  },
  "usage.billingInfoError": {
    message: "无法保存账单信息",
    description: "Fallback toast when the billing info could not be saved",
  },
  "usage.includedUsageTitle": {
    message: "包含用量",
    description:
      "Plan-allowance card title on the billing page (was 'Resource limits')",
  },
  "usage.includedUsageDescription": {
    message: "该工作区套餐包含的额度，以及已使用的部分。",
    description: "Included-usage card description",
  },
  "usage.chargesTitle": {
    message: "费用",
    description: "Charge-tree card title on the billing page",
  },
  "usage.chargesDescriptionEstimate": {
    message: "本周期至今的累计费用，按 bex 价目表计算。仅为估算，非发票。",
    description:
      "Charge-tree description when no Stripe subscription prices the period",
  },
  "usage.chargesDescriptionInvoiced": {
    message: "本周期至今的累计费用，由 Stripe 计价。",
    description:
      "Charge-tree description when a real Stripe amount is available. Says the total is Stripe's rating rather than the amount it will invoice: credits and comp discounts can sit between the two, and the amount actually due gets its own line (w6/m98).",
  },
  "usage.amountDueAfterCredits": {
    message: "抵扣后应付",
    description:
      "Label for the charge-tree line showing what Stripe actually collects once credits and discounts are applied to the charge above it",
  },
  "usage.chargesEmpty": {
    message: "本周期没有用量。",
    description: "Charge-tree empty state",
  },
  "usage.coveragePartial": {
    message: "数据不完整",
    description:
      "Amber caveat label above the charges when the metering behind the estimate is degraded/incomplete (w4/048), mirroring the Metrics page's degraded badge",
  },
  "usage.coveragePartialLead": {
    message: "此估算可能低估了用量。",
    description: "Lead sentence of the partial-coverage caveat tooltip",
  },
  "usage.coveragePartialThrough": {
    message: "已计量至 {through}。",
    description:
      "Partial-coverage caveat clause naming the date the meters have recorded through (a degraded hour counts as recorded, w4/496); {through} is a YYYY-MM-DD date",
  },
  "usage.coveragePartialSources": {
    message: "降级的计量来源：{sources}。",
    description:
      "Partial-coverage caveat clause listing the degraded metering source names; {sources} is a comma-separated list",
  },
  "usage.expandAll": {
    message: "全部展开",
    description: "Charge-tree button that opens every category",
  },
  "usage.collapseAll": {
    message: "全部收起",
    description: "Charge-tree button that closes every category",
  },
  "usage.totalToDate": {
    message: "本月至今合计",
    description: "Charge-tree total row for the month in progress",
  },
  "usage.totalForPeriod": {
    message: "本周期合计",
    description: "Charge-tree total row for a completed past month",
  },
  "usage.totalBillingPeriodWindow": {
    message: "本计费周期合计（{start} – {end}）",
    description:
      "Charge total row when the headline is Stripe's rated amount: it covers the subscription period (anchored on the subscription's day of month), not the calendar month (w4/m139)",
  },
  "usage.totalBillingPeriod": {
    message: "本计费周期合计",
    description:
      "Charge total row for Stripe's rated amount when its period bounds are unknown (w4/m139)",
  },
  "usage.breakdownMonthToDate": {
    message: "上方明细：{month}至今",
    description:
      "Row under a Stripe-rated total: the charge tree's own sum and window (the calendar month), which differs from the subscription period (w4/m139)",
  },
  "usage.projectedTotal": {
    message: "{month} 预计合计",
    description:
      "Charge-tree straight-line projection of month-end spend, for the estimate fallback whose total accrues over the calendar month",
  },
  "usage.projectedTotalBillingPeriod": {
    message: "本计费周期预计合计",
    description:
      "Charge-tree straight-line projection of a Stripe-rated total. The subscription period need not align with the calendar month (it can span two), so no month is named (w6/050).",
  },
  "usage.chargeFree": {
    message: "已包含",
    description: "Rate column value for a charge line that is priced at zero",
  },
  "usage.resourceDeleted": {
    message: "（已删除）",
    description:
      "Marker beside a charged resource that no longer exists; the name shown is the one bex retained",
  },
  "usage.categoryServices": {
    message: "服务",
    description: "Charge-tree category for App services",
  },
  "usage.categoryPostgres": {
    message: "Postgres",
    description: "Charge-tree category for managed Postgres instances",
  },
  "usage.categoryKeyValue": {
    message: "Key Value",
    description: "Charge-tree category for managed Key Value instances",
  },
  "usage.categoryObjectStorage": {
    message: "对象存储",
    description:
      "Charge-tree category for a workspace's object storage (ADR112)",
  },
  "usage.categoryAgentSessions": {
    message: "Agent 会话",
    description:
      "Charge-tree category for platform model usage of agent sessions",
  },
  "usage.chargeDisk": {
    message: "磁盘",
    description: "Charge line for a service's provisioned persistent disk",
  },
  "usage.chargeAgentModelCost": {
    message: "模型用量",
    description:
      "Charge line for platform model spend, billed at provider cost plus markup (ADR091)",
  },
  "usage.chargeAgentModelRate": {
    message: "服务商成本 + 30%",
    description: "Rate column value for the platform model spend line",
  },
  "usage.chargeAgentModelInputTokens": {
    message: "输入 token",
    description: "Breakdown line for platform model input tokens",
  },
  "usage.chargeAgentModelOutputTokens": {
    message: "输出 token",
    description: "Breakdown line for platform model output tokens",
  },
  "usage.chargeAgentModelCacheReadTokens": {
    message: "缓存读取 token",
    description: "Breakdown line for platform model cache-read tokens",
  },
  "usage.chargeAgentModelCacheWriteTokens": {
    message: "缓存写入 token",
    description: "Breakdown line for platform model cache-write tokens",
  },
  "usage.categorySandboxes": {
    message: "沙箱",
    description: "Charge-tree category for hosted agent sandboxes",
  },
  "usage.chargeCompute": {
    message: "计算",
    description: "Charge line for metered instance time",
  },
  "usage.chargeCronCompute": {
    message: "定时任务计算",
    description:
      "Charge line for metered cron job run time billed at the cron per-minute rate (w4/m715)",
  },
  "usage.chargeBandwidth": {
    message: "带宽",
    description: "Charge line for metered outbound bandwidth",
  },
  "usage.chargeBuild": {
    message: "构建时长",
    description: "Charge line for metered build time",
  },
  "usage.chargeStorage": {
    message: "存储",
    description:
      "Charge line for a Postgres database's provisioned storage capacity, on every instance, billed per GB-month (w4/m713)",
  },
  "usage.chargeStorageUsed": {
    message: "已用存储",
    description:
      "Charge line for the storage a Postgres database or Key Value uses; billed before the storage switch, shown at $0 from it",
  },
  "usage.chargeStorageCapacityUnbilled": {
    message: "存储（尚未计费）",
    description:
      "Charge line for a Postgres database's provisioned storage before billing switched to it; shown at $0 because the storage it used was billed then",
  },
  "usage.chargeSandboxCompute": {
    message: "沙箱计算",
    description: "Charge line for metered sandbox compute",
  },
  "usage.chargeSandboxMemory": {
    message: "沙箱内存",
    description:
      "Charge line for the memory a running sandbox was allocated, billed per GiB-hour since billing switched to use",
  },
  "usage.chargeSandboxMemoryUnbilled": {
    message: "沙箱内存(已含在计算中)",
    description:
      "Charge line for the allocated memory a sandbox ran with before billing switched to use; recorded beside sandbox compute, which already includes it, so it is shown and not billed separately",
  },
  "usage.chargeSandboxCpu": {
    message: "沙箱 CPU",
    description:
      "Charge line for the CPU a running sandbox used, billed per CPU-hour used",
  },
  "usage.chargeSandboxCpuUnbilled": {
    message: "沙箱 CPU(已含在计算中)",
    description:
      "Charge line for the CPU a sandbox used before billing switched to use; recorded beside sandbox compute, which already charged for it, so it is shown and not billed separately",
  },
  "usage.sandboxUsageBilledFromNote": {
    message:
      "自 {date} UTC 起，运行中的沙箱按实际使用的 CPU 和分配的内存计费。此前的用量按沙箱计算计费。",
    description:
      "Note under the charge tree of a period with sandbox usage; date is the instant billing switched, formatted in UTC",
  },
  "usage.agentSandboxUsageBilledFromNote": {
    message:
      "智能体会话的沙箱自 {date} UTC 起按此方式计费；此前其用量按沙箱计算计费。",
    description:
      "Second sentence of the note under the charge tree of a period with sandbox usage; date is the instant an agent session's sandbox switched from sandbox compute to used CPU and allocated memory, formatted in UTC (it may be in the future)",
  },
  "usage.storageCapacityBilledFromNote": {
    message:
      "自 {date} UTC 起，Postgres 数据库按其拥有的存储容量计费（与 Render 一致），已用存储按 $0 显示；Key Value 的存储不收费。在此之前，两者均按已用存储计费。",
    description:
      "Note under the charge tree of a period with datastore storage; date is the instant a Postgres database's storage switched from used bytes to its capacity, formatted in UTC (it may be in the future)",
  },
  "usage.chargeSandboxSnapshotStorage": {
    message: "沙箱快照存储",
    description:
      "Charge line for the image a suspended sandbox retains, billed per GB-month",
  },
  "usage.chargeObjectStorage": {
    message: "存储",
    description:
      "Charge line for the data a workspace keeps in object storage, billed per GB-month (shown at no charge until a price is set, ADR112 D8)",
  },
  "usage.chargeObjectStorageIngress": {
    message: "入站带宽",
    description:
      "Charge line for the bytes put into a workspace's object storage (shown at no charge, ADR112 D8)",
  },
  "usage.chargeObjectStorageEgress": {
    message: "出站带宽",
    description:
      "Charge line for the bytes read out of a workspace's object storage, public reads included (shown at no charge, ADR112 D8)",
  },
  "usage.creditsTotalLabel": {
    message: "余额合计",
    description: "Label above the credit balance amount",
  },
  "usage.invoiceHistoryTitle": {
    message: "发票记录",
    description: "Invoice-history card title on the billing page",
  },
  "usage.invoiceHistoryDescription": {
    message: "已开具的发票。",
    description: "Invoice-history card description",
  },
  "usage.invoiceKindAgentModelCharge": {
    message: "智能体模型扣款",
    description:
      "Label on an invoice-history row for a charge made when agent model spend reached its threshold",
  },
  "usage.invoiceActionsMenu": {
    message: "{period} 发票的操作",
    description:
      "Accessible label of an invoice row's three-dot menu; {period} is the invoice's month",
  },
  "usage.invoicePayNow": {
    message: "立即支付",
    description:
      "Invoice row menu item that opens Stripe's hosted page to pay an unpaid invoice (Render's Pay Now)",
  },
  "usage.invoiceDownloadPdf": {
    message: "下载 PDF",
    description: "Invoice row menu item that downloads the invoice as a PDF",
  },
  "usage.invoiceStatusOpen": {
    message: "未支付",
    description:
      "Status of an invoice that is finalized and not yet paid (Stripe: open)",
  },
  "usage.invoiceStatusPaid": {
    message: "已支付",
    description: "Status of a paid invoice (Stripe: paid)",
  },
  "usage.invoiceStatusVoid": {
    message: "已作废",
    description:
      "Status of a voided invoice, which is owed no longer (Stripe: void)",
  },
  "usage.invoiceStatusUncollectible": {
    message: "无法收回",
    description:
      "Status of an invoice written off as uncollectible, which can still be paid (Stripe: uncollectible)",
  },
  "usage.invoiceHistoryChargesNote": {
    message: "当月产生的智能体模型扣款，会从当月的账单中扣除。",
    description:
      "Invoice-history note when the list includes agent model charges",
  },
  "usage.creditsAppliedLine": {
    message: "已抵扣 −{applied} → 应付 {due}",
    description:
      "Credit applied to the current period and the remaining amount due",
  },
  "usage.chargesDescriptionPending": {
    message: "本期累计用量，按 bex 价目表计价。",
    description:
      "Charges card description while the invoiced total is still loading; deliberately states only what is already true, without claiming the figure is or is not a Stripe invoice.",
  },
  "usage.paymentMethodRejectedPrepaid": {
    message: "不接受预付卡；请添加信用卡或借记卡。",
    description:
      "Shown when the last card offered was refused at binding because it is prepaid (ADR091 D10.5)",
  },
  "usage.paymentMethodRejectedUnpaidBalance": {
    message: "此卡关联了一笔未付余额；请添加另一张卡。",
    description:
      "Shown when the last card offered was refused because it carries an unpaid written-off balance (ADR091 D10.6)",
  },
  "usage.agentModelTitle": {
    message: "智能体模型",
    description:
      "Billing page card and nav entry for agent model spend (ADR091 D6)",
  },
  "usage.agentModelPricing": {
    message: "按模型提供方成本 + 30% 计费。",
    description: "Pricing statement under the Agent model title",
  },
  "usage.agentModelStopped": {
    message: "已停止的轮次按已生成的内容计费。",
    description:
      "Under the pricing statement: what a turn stopped midway costs",
  },
  "usage.agentModelEstimated_other": {
    message: "包含 {count} 个已停止请求的估算费用 {amount}",
    description:
      "Marks the part of a model's cost that was estimated, because the requests were stopped before their usage arrived",
  },
  "usage.agentModelMonthToDate": {
    message: "本月至今",
    description: "Label of the current month's agent model total",
  },
  "usage.agentModelPeriodTotal": {
    message: "当月合计",
    description: "Label of a closed month's agent model total",
  },
  "usage.agentModelBreakdown_other": {
    message: "按模型细分（{count} 个模型）",
    description: "Toggle that expands the per-model breakdown",
  },
  "usage.agentModelEmpty": {
    message: "此期间没有智能体模型用量。",
    description: "Shown when the period has no agent model spend",
  },
  "usage.lessThanAmount": {
    message: "不足 {amount}",
    description:
      "A charge that rounds below the smallest amount shown, e.g. <$0.01",
  },
  "usage.pipelineMinutesExceeded": {
    message: "你已用完消费上限所允许的最多{minutes}。{learnMore}。",
    description:
      "Why Manual Build and Manual Deploy are disabled while the workspace's pipeline minutes are spent; {minutes} is a link to Workspace Settings → Build Pipeline named by usage.pipelineMinutesLink, {learnMore} a link to the docs named by usage.pipelineMinutesLearnMore, which starts its own line (Render's text, w3/108)",
  },
  "usage.pipelineMinutesLink": {
    message: "流水线分钟",
    description:
      "Link text inside usage.pipelineMinutesExceeded, to Workspace Settings → Build Pipeline (Render's text, w3/108)",
  },
  "usage.pipelineMinutesLearnMore": {
    message: "了解更多",
    description:
      "Link text inside usage.pipelineMinutesExceeded, to the pipeline minutes docs (Render's text, w3/108)",
  },
  "usage.invoicePageTitle": {
    message: "账单",
    description: "Document title and breadcrumb label for /i/<id>/view",
  },
  "usage.usagePageTitle": {
    message: "用量",
    description: "Document title and breadcrumb label for /usage/<id>/view",
  },
  "usage.pendingInvoicePageTitle": {
    message: "待出账单",
    description:
      "Document title and breadcrumb label for /pending-invoice/<month>/<year>/view",
  },
  "usage.invoiceForPeriodTitle": {
    message: "{period} 账单",
    description:
      "Page heading on /i/<id>/view and /pending-invoice/<month>/<year>/view; {period} is the formatted month and year",
  },
  "usage.usageForPeriodTitle": {
    message: "{period} 用量",
    description:
      "Page heading on /usage/<id>/view; {period} is the formatted month and year",
  },
  "usage.invoiceDownloadButton": {
    message: "下载",
    description:
      "Download dropdown trigger on the invoice and usage view pages",
  },
  "usage.invoiceDownloadCsv": {
    message: "下载 CSV",
    description: "Download dropdown action exporting the period charges as CSV",
  },
  "usage.invoiceDownloadPdfMenu": {
    message: "下载 PDF",
    description: "Download dropdown action opening Stripe's invoice PDF",
  },
  "usage.unpaidInvoiceBannerTitle": {
    message: "未支付账单",
    description: "Critical alert heading when viewing an unpaid invoice",
  },
  "usage.unpaidInvoiceBannerBody": {
    message: "你 {period} 的账单已逾期。",
    description:
      "Critical alert message when viewing an unpaid invoice; {period} is the formatted month and year",
  },
  "usage.unpaidInvoicePayAction": {
    message: "支付账单",
    description:
      "External link inside the unpaid invoice alert opening Stripe's hosted invoice page",
  },
  "usage.noInvoiceForPeriod": {
    message: "{period} 无账单。",
    description:
      "Empty state on an invoice or pending-invoice page when the period has no charges; {period} is the formatted month and year",
  },
  "usage.noUsageForPeriod": {
    message: "{period} 无用量。",
    description:
      "Empty state on a usage page when the period has no charges; {period} is the formatted month and year",
  },
  "usage.invoiceHistoryAction": {
    message: "历史账单",
    description:
      "Action button on the not-found view for a missing invoice or pending invoice, linking to /billing#invoice-history",
  },
  "usage.pendingInvoiceEntity": {
    message: "待出账单",
    description:
      "Entity label inserted into '<id> doesn’t exist.' when a pending-invoice URL is invalid or unavailable",
  },
  "usage.invoiceSubtotal": {
    message: "小计",
    description: "Gross pre-credit subtotal row on a finalized invoice page",
  },
  "usage.invoiceCreditsApplied": {
    message: "已抵扣额度",
    description:
      "Credit deduction row on a finalized invoice page, linking to /billing#credit-balance",
  },
  "usage.invoiceTotal": {
    message: "总计",
    description: "Final amount-due row on a finalized invoice page",
  },
  "usage.invoiceBreakdownMonthTotal": {
    message: "计量明细（{period}）",
    description:
      "Disclosure row showing the calendar-month metered sum when it differs from Stripe's rated invoice total; {period} is the formatted month and year",
  },
  "usage.invoiceSummaryDescription": {
    message: "{start} 至 {end} 的已结算账单。",
    description:
      "Subtitle on a finalized invoice page naming the ISO start and end dates of Stripe's billing period",
  },
  "usage.invoiceSummaryDescriptionNoRange": {
    message: "已结算账单摘要。",
    description:
      "Fallback subtitle on a finalized invoice page when billing period dates are unavailable",
  },
};

export default zhUsage;
