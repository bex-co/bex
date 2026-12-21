import type { TranslationEntry } from "@/i18n";

const jaCapabilities: Record<string, TranslationEntry> = {
  "capabilities.reasonCanCreate": {
    message:
      "あなたのロールではこの変更はできません。ワークスペースの管理者に依頼してください。",
    description:
      "Tooltip/hint on a create-gated service, environment, or datastore control for a member without can_create",
  },
  "capabilities.reasonCanOperate": {
    message:
      "あなたのロールでは、このサービスを閲覧のみできます。変更するには、ワークスペースの管理者に依頼してください。",
    description:
      "Tooltip/hint on an operate-gated lifecycle control (e.g. a service restart) for a viewer without can_operate",
  },
  "capabilities.reasonCanViewSensitive": {
    message:
      "あなたのロールではシークレットの値を表示できません。ワークスペースの管理者に依頼してください。",
    description:
      "Tooltip on a reveal control (connection string, env value) for a member without can_view_sensitive",
  },
  "capabilities.reasonCanManageBilling": {
    message:
      "あなたのロールでは請求を管理できません。ワークスペースの管理者または請求担当のメンバーに依頼してください。",
    description:
      "Tooltip on a billing control for a member without can_manage_billing",
  },
  "capabilities.reasonCanViewBilling": {
    message:
      "あなたのロールでは請求の詳細を表示できません。ワークスペースの管理者に依頼してください。",
    description:
      "Why a member without can_view_billing (a Contributor or a Viewer, as on Render) sees no billing page, nav entry or figures",
  },
  "capabilities.reasonCanViewActivity": {
    message:
      "あなたのロールではサービスのイベント、デプロイ、メトリクスを表示できません。ワークスペースの管理者に依頼してください。",
    description:
      "Why a member without can_view_activity (a Billing member, as on Render) sees no service events, deploys or metrics: the reason on those pages and panels, whose nav entries are hidden",
  },
  "capabilities.reasonCanViewLogs": {
    message:
      "あなたのロールではログを表示できません。ワークスペースの管理者に依頼してください。",
    description:
      "Why a member without can_view_logs (a Viewer or a Billing member, as on Render) sees no logs: the reason on the Logs pages and panels, whose nav entries are hidden",
  },
  "capabilities.roleDeniedTitle": {
    message: "あなたのロールでは利用できません",
    description:
      "Title above the role's reason (capabilities.reasonCanViewActivity or capabilities.reasonCanViewLogs) where a page or panel of service events, deploys, metrics or logs would be",
  },
  "capabilities.reasonCanManage": {
    message:
      "あなたのロールではメンバーを管理できません。ワークスペースの管理者に依頼してください。",
    description:
      "Tooltip on a member-management control for a member without can_manage",
  },
  "capabilities.actionDenied": {
    message:
      "あなたのロールではこの操作はできません。ワークスペースの管理者に依頼してください。",
    description:
      "Tooltip on a service/deploy action refused by the server action decision",
  },
  "capabilities.actionAdminOnly": {
    message: "この操作は管理者のみ実行できます。",
    description:
      "Tooltip on an action refused to a non-admin in a protected environment: Suspend or Resume, per resource and in bulk (Render's copy, w4/m578); a datastore's connection-info reveal and IP rules, and an environment group's variables, secret files, links and Delete (w4/m594)",
  },
  "capabilities.actionPrimaryOnly": {
    message:
      "この操作はプライマリデータベースに適用され、リードレプリカには適用されません。",
    description:
      "Tooltip on a read replica row's Suspend, Resume, Delete, credentials or IP-rules action: the verb applies to the primary Postgres only (primary_only, POSTGRES_REPLICA_PRIMARY_ONLY)",
  },
  "capabilities.actionUnavailable": {
    message:
      "サーバーが現在、この操作を確認できませんでした。もう一度お試しください。",
    description:
      "Tooltip when an action projection is unavailable or returned an unknown outcome",
  },
  "capabilities.actionChecking": {
    message: "この操作を実行できるかどうかを確認しています…",
    description:
      "Tooltip while a service/deploy action decision is still loading",
  },
  "capabilities.blockedProtectedConfirmation": {
    message:
      "この保護されたリソースでは、この操作を実行する前に追加の確認が必要です。",
    description: "Blocked reason for protected_confirmation_required",
  },
  "capabilities.blockedSuspended": {
    message: "サービスが一時停止中のため利用できません。先に再開してください。",
    description: "Blocked reason for suspended precondition",
  },
  "capabilities.blockedNotSuspended": {
    message: "このリソースはすでに実行中のため、再開するものはありません。",
    description: "Blocked reason for not_suspended precondition",
  },
  "capabilities.blockedNoActiveDeploy": {
    message: "現在、キャンセルできるアクティブなデプロイはありません。",
    description: "Blocked reason for no_active_deploy",
  },
  "capabilities.blockedNoActiveRun": {
    message: "現在、キャンセルできるアクティブな実行はありません。",
    description: "Blocked reason for no_active_run",
  },
  "capabilities.blockedNoEligibleRollbackTarget": {
    message: "ロールバック先として利用できる以前のデプロイはありません。",
    description: "Blocked reason for no_eligible_rollback_target",
  },
  "capabilities.blockedBillingBlocked": {
    message:
      "この操作を実行する前に、請求の確認が必要です。請求ページで解決してください。",
    description: "Blocked reason for billing_blocked",
  },
  "capabilities.blockedExpired": {
    message:
      "無料プランの有効期限が切れたため、このリソースは一時停止のままです。再開するには有料プランにアップグレードしてください。",
    description: "Blocked reason for expired precondition",
  },
  "capabilities.blockedRecoveryFailed": {
    message:
      "このデータベースの復旧に失敗したため、削除するまでこの状態のままになります。削除して、新しい復旧を開始してください。",
    description: "Blocked reason for recovery_failed precondition",
  },
  "capabilities.blockedFreeHoursExhausted": {
    message:
      "今月の無料インスタンス時間を使い果たしたため、このサービスは一時停止のままです。無料サービスは翌月に再開します。今すぐ実行するには有料プランにアップグレードしてください。",
    description: "Blocked reason for free_hours_exhausted precondition",
  },
  "capabilities.blockedBandwidthExhausted": {
    message:
      "今月のプランに含まれる帯域を使い果たしたため、このサービスは一時停止のままです。サービスは翌月に再開します。今すぐ実行するにはお支払い方法を追加してください。",
    description: "Blocked reason for bandwidth_exhausted precondition",
  },
  "capabilities.blockedHighEgress": {
    message:
      "この無料 Web サービスはパブリックインターネットへ異常に多くの通信を送信したため、一時停止のままです。実行するにはコンピュートプランをアップグレードしてください。",
    description: "Blocked reason for high_egress precondition",
  },
  "capabilities.blockedPaidPlanRequired": {
    message:
      "シェルを利用するには有料のコンピュートプランが必要です。無料のサービスではSSHもシェルも使えません。",
    description: "Blocked reason for paid_plan_required precondition",
  },
  "capabilities.blockedNoRunningInstance": {
    message:
      "このサービスにはまだ実行中のインスタンスがありません。現在のデプロイが公開されるまでお待ちください。",
    description: "Blocked reason for no_running_instance precondition",
  },
  "capabilities.blockedNoSuccessfulBuild": {
    message:
      "まだ成功したビルドが検出されていません。最初のデプロイが公開されるまでお待ちください。",
    description: "Blocked reason for no_successful_build precondition",
  },
  "capabilities.blockedUnavailable": {
    message:
      "サーバーが現在、この操作を確認できませんでした。もう一度お試しください。",
    description: "Blocked reason for unavailable precondition",
  },
  "capabilities.blockedGeneric": {
    message:
      "現在、サーバーがこの操作を許可していません。もう一度お試しください。",
    description: "Fallback blocked reason",
  },
  "capabilities.grantUnavailable": {
    message:
      "権限を更新できませんでした。もう一度お試しください。ロールが変更されたわけではありません。",
    description:
      "Recovery copy when a capability grant check fails or is stale (m144)",
  },
  "capabilities.grantStale": {
    message: "この操作を実行する前に、権限の更新が必要です。",
    description:
      "Copy when a capability answer is older than the freshness bound",
  },
};

export default jaCapabilities;
