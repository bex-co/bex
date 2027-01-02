const ptUsage: Record<string, string> = {
  "usage.pageTitle": "Faturamento",
  "usage.pageSubtitle":
    "Pagamento, faturas e consumo do workspace no mês até agora",
  "usage.sectionNavigation": "Seções de faturamento",
  "usage.resourceCapsServices": "Serviços",
  "usage.resourceCapsPostgres": "Postgres",
  "usage.resourceCapsKeyValues": "Key Value",
  "usage.resourceCapsFree": "Gratuitas: {used} de {limit}",
  "usage.freeHoursTitle": "Uso incluído mensal",
  "usage.freeHoursDescription":
    "Web Services gratuitos compartilham uma cota mensal de horas de instância por workspace. O tempo em que ficam desligados não conta.",
  "usage.freeHoursUsed":
    "{used} de {included} horas de instância gratuitas usadas neste mês",
  "usage.freeHoursNear":
    "Você está perto da cota. Quando ela acabar, seus Web Services gratuitos serão suspensos até o início do próximo mês.",
  "usage.freeHoursSpent":
    "A cota acabou. Os Web Services gratuitos ficam suspensos até o início do próximo mês; faça upgrade de um serviço para um plano pago para executá-lo agora.",
  "usage.buildMinutesTitle": "Minutos de pipeline",
  "usage.buildMinutesDescription":
    "Builds e comandos de pré-deploy usam minutos de pipeline. Seu plano inclui alguns por mês; os minutos além deles são cobrados por minuto.",
  "usage.buildMinutesUsed":
    "{used} de {included} minutos de build incluídos usados neste mês",
  "usage.buildMinutesNear":
    "Você está perto dos seus minutos de build incluídos. Sem uma forma de pagamento, novos builds e comandos de pré-deploy param quando eles acabarem, até o início do próximo mês.",
  "usage.buildMinutesSpent":
    "Os minutos de build incluídos acabaram. Os minutos adicionais são cobrados por minuto; sem uma forma de pagamento, novos builds e comandos de pré-deploy param até o início do próximo mês.",
  "usage.bandwidthTitle": "Largura de banda de saída",
  "usage.bandwidthDescription":
    "O tráfego que seus serviços enviam para a internet e os downloads do seu armazenamento de objetos usam largura de banda. Seu plano inclui uma parte por mês; a largura de banda além dela é cobrada a ${rate} por GB.",
  "usage.bandwidthUsed":
    "{used} de {included} GB de largura de banda incluída usados neste mês",
  "usage.bandwidthNear":
    "Você está perto da largura de banda incluída. Sem uma forma de pagamento, os serviços do seu workspace são desligados quando ela acabar, até o início do próximo mês.",
  "usage.bandwidthSpent":
    "A largura de banda incluída acabou. A largura de banda adicional é cobrada por GB; sem uma forma de pagamento, os serviços do seu workspace ficam desligados até o início do próximo mês.",
  "usage.customDomainsTitle": "Domínios personalizados",
  "usage.customDomainsDescription":
    "Seu plano inclui uma quantidade de domínios personalizados verificados. Cada domínio além deles é cobrado por mês, pelo tempo em que fica verificado. Adicionar um domínio nunca é recusado pela quantidade.",
  "usage.customDomainsUsed":
    "{used} de {included} domínios personalizados incluídos em uso",
  "usage.customDomainsNear":
    "Você está perto dos domínios personalizados incluídos no seu plano. Cada domínio além deles é cobrado por mês.",
  "usage.customDomainsSpent":
    "Os domínios personalizados incluídos no seu plano estão em uso. Cada domínio verificado adicional é cobrado por mês.",
  "usage.categoryCustomDomains": "Domínios personalizados",
  "usage.categoryWorkspacePlan": "Plano do workspace",
  "usage.chargePlanFee": "Mensalidade",
  "usage.chargePlanFeeWaived": "Mensalidade isenta: sem serviços nem atividade",
  "usage.chargePlanFeeRate": "Pelo tempo no plano",
  "usage.planFeeStarts":
    "A mensalidade do plano, {price}, é cobrada a partir de {date} (UTC). Até lá, o plano não custa nada e você pode alterá-lo.",
  "usage.planFeeCharged":
    "{price} por mês pelo tempo no plano, cobrado após o fim de cada mês. Um mês sem serviços e sem atividade não é cobrado.",
  "usage.chargeCronMinimum": "Mínimo do Cron Job",
  "usage.chargeCronMinimumRate": "Mínimo de ${minimum}/mês",
  "usage.chargeCustomDomains": "Domínios personalizados além do plano",
  "usage.chargeIncluded": "{included} incluídos",
  "usage.pipelineTitle": "Pipeline de build",
  "usage.pipelineDescription":
    "Builds e comandos de pré-deploy usam minutos de pipeline. Os minutos além dos incluídos no seu plano são cobrados por minuto, até o limite de gastos mensal que você definir. Quando o limite é atingido, os builds param até o próximo mês.",
  "usage.pipelineSpendLimitValue": "Limite de gastos: {limit} por mês",
  "usage.pipelineSpendLimitNone": "Sem limite de gastos",
  "usage.pipelineSpendLimitSet": "Definir limite de gastos",
  "usage.pipelineSpendLimitEdit": "Editar",
  "usage.pipelineSpendLimitRemove": "Remover limite",
  "usage.pipelineSpendLimitDialogTitle": "Definir limite de gastos",
  "usage.pipelineSpendLimitDialogDescription":
    "O máximo que este workspace gasta por mês com minutos de build além dos incluídos no plano. Quando ele é atingido, novos builds e comandos de pré-deploy param até o início do próximo mês.",
  "usage.pipelineSpendLimitLabel": "Limite mensal (USD)",
  "usage.pipelineSpendLimitInvalid":
    "Insira um valor em dólares americanos, com no máximo duas casas decimais.",
  "usage.pipelineSpendLimitSave": "Salvar",
  "usage.pipelineSpendLimitSaved":
    "Limite de gastos definido em {limit} por mês",
  "usage.pipelineSpendLimitRemoved": "Limite de gastos removido",
  "usage.pipelineSpendLimitError":
    "Não foi possível atualizar o limite de gastos",
  "usage.pipelineSpendLimitUnreadable":
    "Não foi possível carregar o limite de gastos. Recarregue para tentar novamente.",
  "usage.pipelineSpendLimitForbidden":
    "Somente quem gerencia o faturamento pode ver e alterar o limite de gastos.",
  "usage.resourceCapsNearLimit": "Perto do limite",
  "usage.resourceCapsLimitReached": "Limite atingido",
  "usage.resourceCapsFinishingDeletion": "{count} concluindo a exclusão",
  "usage.resourceCapsFinishingDeletionHint":
    "Continua contando para o seu limite até a exclusão ser concluída",
  "usage.billingDetailsDeniedTitle":
    "Os detalhes de faturamento não estão disponíveis para a sua função",
  "usage.errorTitle": "Não foi possível carregar o uso",
  "usage.monthPickerLabel": "Selecionar mês",
  "usage.currentMonth": "Mês atual",
  "usage.creditsTitle": "Créditos restantes",
  "usage.creditsDescription":
    "Crédito promocional aplicado às faturas antes da cobrança da sua forma de pagamento",
  "usage.creditsExpiryNote": "{amount} expiram em {date}",
  "usage.creditsCardStillRequired":
    "Uma forma de pagamento ainda é necessária mesmo com crédito: o crédito cobre as faturas primeiro, e seu cartão paga o que sobrar.",
  "usage.colInvoicePeriod": "Período",
  "usage.colInvoiceStatus": "Status",
  "usage.colInvoiceAmount": "Valor",
  "usage.colInvoiceActions": "Ações",
  "usage.billingSetupTitle": "Configuração de faturamento",
  "usage.billingSetupDescription":
    "Cobrança de pagamentos e preparo fiscal deste workspace",
  "usage.billingTestMode": "Stripe em modo de teste",
  "usage.billingMode": "Stripe Billing",
  "usage.billingReady": "Pronto",
  "usage.billingActionNeeded": "Ação necessária",
  "usage.billingCustomerStatus": "Cliente",
  "usage.billingSubscriptionStatus": "Assinatura medida",
  "usage.billingPaymentStatus": "Forma de pagamento",
  "usage.billingTaxStatus": "Imposto automático",
  "usage.billingLifecycleStatus": "Ciclo de cobrança",
  "usage.billingLifecycleGrace":
    "O pagamento falhou ({reason}). O workspace continua disponível durante o período de carência; a suspensão reversível está agendada para depois de {deadline}.",
  "usage.billingLifecycleEnforced":
    "A aplicação do faturamento está ativa ({reason}). A computação está suspensa, mas bancos de dados, dados Key Value, segredos e registros de faturamento não foram excluídos.",
  "usage.billingLifecycleRecovering":
    "Pagamento recuperado. O bex está restaurando somente os recursos alterados pela aplicação do faturamento.",
  "usage.billingLifecycleExcluded":
    "Este workspace foi excluído da cobrança do Stripe por um operador.",
  "usage.billingLifecycleComped":
    "Este workspace é tarifado, mas totalmente isento por um operador.",
  "usage.billingLifecycleUnknown":
    "O estado do faturamento é {reason}. Use o portal de faturamento ou {support}.",
  "usage.billingNoDeadline": "nenhum prazo informado",
  "usage.billingOff": "Desativado",
  "usage.billingAddPayment": "Adicionar forma de pagamento",
  "usage.billingUpdatePayment": "Atualizar forma de pagamento",
  "usage.billingAddPaymentTest": "Adicionar forma de pagamento de teste",
  "usage.billingUpdatePaymentTest": "Atualizar forma de pagamento de teste",
  "usage.billingOpenPortal": "Abrir portal de faturamento",
  "usage.billingHostedNote":
    "Os dados de pagamento são informados somente em páginas hospedadas pelo Stripe. O bex nunca envia uma chave de servidor do Stripe ao seu navegador.",
  "usage.billingUnavailable":
    "Os detalhes de faturamento estão indisponíveis no momento. Tente novamente mais tarde.",
  "usage.billingCheckoutError":
    "Não foi possível abrir o Stripe Checkout. Tente novamente.",
  "usage.billingPortalError":
    "Não foi possível abrir o portal de faturamento do Stripe. Tente novamente.",
  "usage.paymentRequiredTitle":
    "Adicione uma forma de pagamento para continuar",
  "usage.paymentRequiredDescription":
    "Esta ação precisa de uma forma de pagamento. Conclua o Stripe Checkout na nova aba; a ação será retomada automaticamente quando estiver tudo pronto.",
  "usage.paymentRequiredRetrying":
    "Forma de pagamento encontrada. Tentando sua ação novamente…",
  "usage.paymentRequiredCancel": "Cancelar",
  "usage.planTitle": "Plano",
  "usage.planChange": "Alterar plano",
  "usage.paymentMethodTitle": "Forma de pagamento",
  "usage.paymentMethodCard": "{brand} com final {last4}",
  "usage.paymentMethodOnFile": "Forma de pagamento cadastrada",
  "usage.paymentMethodNone": "Nenhuma forma de pagamento",
  "usage.paymentMethodRemove": "Remover cartão",
  "usage.paymentMethodRemoveCharges":
    "O uso ainda não faturado é cobrado primeiro neste cartão. Depois, todas as formas de pagamento cadastradas são removidas.",
  "usage.paymentMethodRemoveWait":
    "Você poderá adicionar um cartão novamente a partir de {date}.",
  "usage.paymentMethodRemoveConfirm":
    "Entendo que, ao remover meu cartão, não poderei criar nem restaurar meus serviços e recursos pagos até depois de {date}",
  "usage.paymentMethodRemoveInUse":
    "Você precisa ter um cartão válido enquanto houver um serviço pago ativo no seu workspace. Para remover seu cartão, você precisa fazer downgrade, suspender ou excluir seus serviços pagos.",
  "usage.paymentMethodRemoveInUsePlan":
    "Para remover seu cartão, mude este workspace para o plano Hobby.",
  "usage.paymentMethodRemoveInUseStorage":
    "Um disco, um banco de dados Postgres e uma instância Key Value precisam do cartão mesmo suspensos: exclua-os.",
  "usage.paymentMethodRemoveError":
    "Não foi possível remover o cartão. Tente novamente.",
  "usage.paymentMethodRemoved":
    "Cartão removido. Você poderá adicionar outro a partir de {date}.",
  "usage.paymentMethodLocked":
    "O cartão deste workspace foi removido. Você poderá adicionar uma forma de pagamento a partir de {date}.",
  "usage.billedKind.service": "Serviço",
  "usage.billedKind.disk": "Disco",
  "usage.billedKind.postgres": "Postgres",
  "usage.billedKind.key_value": "Key Value",
  "usage.billedKind.custom_domains": "Domínios personalizados",
  "usage.billedKind.workspace_plan": "Plano do workspace",
  "usage.billedKind.sandbox": "Sandbox",
  "usage.billedKind.sandbox_snapshot": "Snapshot de sandbox",
  "usage.billedKind.agent_session": "Sessão de agente",
  "usage.billingEmailTitle": "E-mail de cobrança",
  "usage.billingEmailDescription":
    "Os avisos de cobrança deste workspace vão para este endereço, e as faturas são endereçadas a ele.",
  "usage.billingEmailHobbyNote":
    "Workspaces Hobby usam o e-mail da conta do proprietário. Um e-mail de cobrança próprio está disponível no Pro ou superior.",
  "usage.billingEmailNone": "Nenhum e-mail de cobrança",
  "usage.billingEmailUnreadable":
    "Não foi possível carregar o e-mail de cobrança.",
  "usage.billingEmailEdit": "Editar",
  "usage.billingEmailDialogTitle": "Editar e-mail de cobrança",
  "usage.billingEmailDialogDescription":
    "Os avisos de cobrança também chegam aos administradores do workspace nos próprios endereços deles.",
  "usage.billingEmailLabel": "Endereço de e-mail",
  "usage.billingEmailSave": "Salvar",
  "usage.billingEmailSaved": "E-mail de cobrança alterado para {email}",
  "usage.billingEmailError": "Não foi possível atualizar o e-mail de cobrança",
  "usage.billingInfoTitle": "Dados de faturamento",
  "usage.billingInfoDescription":
    "Nome da empresa, endereço e número de IVA ou identificação fiscal exibidos em todas as faturas.",
  "usage.billingInfoBillTo": "Faturar para",
  "usage.billingInfoCompanyName": "Nome da empresa",
  "usage.billingInfoAddress": "Endereço",
  "usage.billingInfoTaxId": "Identificação fiscal",
  "usage.billingInfoNotSet": "Não definido",
  "usage.billingInfoUnreadable":
    "Não foi possível carregar os dados de faturamento.",
  "usage.billingInfoCustomerNotReady":
    "Adicione primeiro uma forma de pagamento; os dados de faturamento ficam guardados com ela.",
  "usage.billingInfoAdd": "Adicionar dados de faturamento",
  "usage.billingInfoEdit": "Editar",
  "usage.billingInfoDialogTitle": "Dados de faturamento",
  "usage.billingInfoDialogDescription":
    "Dados de faturamento adicionais, como nome da empresa, endereço ou número de IVA, exibidos em todas as faturas a partir de agora.",
  "usage.billingInfoCompanyNameHint":
    "Deixe em branco para faturar em nome do workspace.",
  "usage.billingInfoCountry": "País",
  "usage.billingInfoCountryPlaceholder": "Escolha um país",
  "usage.billingInfoNoCountry": "Nenhum país",
  "usage.billingInfoCountryRequired": "Escolha um país",
  "usage.billingInfoLine1": "Endereço, linha 1",
  "usage.billingInfoLine2": "Endereço, linha 2",
  "usage.billingInfoCity": "Cidade",
  "usage.billingInfoState": "Estado / província / região",
  "usage.billingInfoPostalCode": "Código postal",
  "usage.billingInfoTaxIdType": "Tipo de identificação fiscal",
  "usage.billingInfoSave": "Salvar",
  "usage.billingInfoSaved":
    "Dados de faturamento salvos. As novas faturas serão emitidas em nome de {name}.",
  "usage.billingInfoError": "Não foi possível salvar os dados de faturamento",
  "usage.includedUsageTitle": "Uso incluído",
  "usage.includedUsageDescription":
    "O que o plano deste workspace inclui e quanto dele está em uso.",
  "usage.chargesTitle": "Cobranças",
  "usage.chargesDescriptionEstimate":
    "Acumulado até agora neste período, calculado pela tabela de preços do bex. Uma estimativa, não uma fatura.",
  "usage.chargesDescriptionInvoiced":
    "Acumulado até agora neste período, conforme tarifado pelo Stripe.",
  "usage.amountDueAfterCredits": "Valor a pagar após créditos",
  "usage.chargesEmpty": "Nenhum uso neste período.",
  "usage.coveragePartial": "Dados parciais",
  "usage.coveragePartialLead": "Esta estimativa pode subestimar o uso.",
  "usage.coveragePartialThrough": "Medido até {through}.",
  "usage.coveragePartialSources": "Fontes de medição degradadas: {sources}.",
  "usage.expandAll": "Expandir tudo",
  "usage.collapseAll": "Recolher tudo",
  "usage.totalToDate": "Total do mês até agora",
  "usage.totalForPeriod": "Total do período",
  "usage.totalBillingPeriodWindow":
    "Total neste período de faturamento ({start} – {end})",
  "usage.totalBillingPeriod": "Total neste período de faturamento",
  "usage.breakdownMonthToDate": "Detalhamento acima: {month} até agora",
  "usage.projectedTotal": "Total projetado para {month}",
  "usage.projectedTotalBillingPeriod":
    "Projetado para este período de faturamento",
  "usage.chargeFree": "Incluído",
  "usage.resourceDeleted": "(excluído)",
  "usage.categoryServices": "Serviços",
  "usage.categoryPostgres": "Postgres",
  "usage.categoryKeyValue": "Key Value",
  "usage.categoryObjectStorage": "Armazenamento de objetos",
  "usage.categoryAgentSessions": "Sessões de agente",
  "usage.chargeDisk": "Disco",
  "usage.chargeAgentModelCost": "Uso de modelo",
  "usage.chargeAgentModelRate": "Custo do provedor + 30%",
  "usage.chargeAgentModelInputTokens": "Tokens de entrada",
  "usage.chargeAgentModelOutputTokens": "Tokens de saída",
  "usage.chargeAgentModelCacheReadTokens": "Tokens de leitura de cache",
  "usage.chargeAgentModelCacheWriteTokens": "Tokens de gravação de cache",
  "usage.categorySandboxes": "Sandboxes",
  "usage.chargeCompute": "Computação",
  "usage.chargeCronCompute": "Computação do Cron Job",
  "usage.chargeBandwidth": "Largura de banda",
  "usage.chargeBuild": "Minutos de build",
  "usage.chargeStorage": "Armazenamento",
  "usage.chargeStorageUsed": "Armazenamento usado",
  "usage.chargeStorageCapacityUnbilled": "Armazenamento (ainda não cobrado)",
  "usage.chargeSandboxCompute": "Computação de sandbox",
  "usage.chargeSandboxMemory": "Memória de sandbox",
  "usage.chargeSandboxMemoryUnbilled":
    "Memória de sandbox (incluída na computação)",
  "usage.chargeSandboxCpu": "CPU de sandbox",
  "usage.chargeSandboxCpuUnbilled": "CPU de sandbox (incluída na computação)",
  "usage.sandboxUsageBilledFromNote":
    "Desde {date} UTC, um sandbox em execução é cobrado pela CPU que usa e pela memória alocada. O uso anterior foi cobrado como computação de sandbox.",
  "usage.agentSandboxUsageBilledFromNote":
    "O sandbox de uma sessão de agente é cobrado assim a partir de {date} UTC; antes disso, seu uso é cobrado como computação de sandbox.",
  "usage.storageCapacityBilledFromNote":
    "A partir de {date} UTC, um banco de dados Postgres é cobrado pela capacidade de armazenamento que tem, como na Render, e o armazenamento usado aparece a $0; o armazenamento de um Key Value não é cobrado. Antes disso, ambos eram cobrados pelo armazenamento usado.",
  "usage.chargeSandboxSnapshotStorage": "Armazenamento de snapshots de sandbox",
  "usage.chargeObjectStorage": "Armazenamento",
  "usage.chargeObjectStorageIngress": "Largura de banda de entrada",
  "usage.chargeObjectStorageEgress": "Largura de banda de saída",
  "usage.creditsTotalLabel": "Saldo total",
  "usage.invoiceHistoryTitle": "Histórico de faturas",
  "usage.invoiceHistoryDescription": "Suas faturas finalizadas.",
  "usage.invoiceKindAgentModelCharge": "Cobrança de modelo de agente",
  "usage.invoiceActionsMenu": "Ações da fatura de {period}",
  "usage.invoicePayNow": "Pagar agora",
  "usage.invoiceDownloadPdf": "Baixar PDF",
  "usage.invoiceStatusOpen": "Não paga",
  "usage.invoiceStatusPaid": "Paga",
  "usage.invoiceStatusVoid": "Anulada",
  "usage.invoiceStatusUncollectible": "Incobrável",
  "usage.invoiceHistoryChargesNote":
    "As cobranças de modelo de agente feitas durante um mês são deduzidas da fatura desse mês.",
  "usage.creditsAppliedLine":
    "Créditos aplicados −{applied} → valor a pagar {due}",
  "usage.chargesDescriptionPending":
    "Acumulado até agora neste período, calculado pela tabela de preços do bex.",
  "usage.paymentMethodRejectedPrepaid":
    "Cartões pré-pagos não são aceitos; adicione um cartão de crédito ou débito.",
  "usage.paymentMethodRejectedUnpaidBalance":
    "Este cartão está vinculado a um saldo não pago; adicione outro cartão.",
  "usage.paymentMethodRejectedPrepaidKept":
    "O último cartão adicionado não foi aceito porque é pré-pago. A forma de pagamento cadastrada não mudou.",
  "usage.paymentMethodRejectedUnpaidBalanceKept":
    "O último cartão adicionado não foi aceito porque está vinculado a um saldo não pago. A forma de pagamento cadastrada não mudou.",
  "usage.agentModelTitle": "Modelo de agente",
  "usage.agentModelPricing": "Cobrado ao custo do provedor do modelo + 30%.",
  "usage.agentModelStopped":
    "Um turno interrompido é cobrado pelo que já foi gerado.",
  "usage.agentModelEstimated_one":
    "Inclui {amount} estimado para {count} solicitação interrompida",
  "usage.agentModelEstimated_many":
    "Inclui {amount} estimado para {count} de solicitações interrompidas",
  "usage.agentModelEstimated_other":
    "Inclui {amount} estimado para {count} solicitações interrompidas",
  "usage.agentModelMonthToDate": "Mês até agora",
  "usage.agentModelPeriodTotal": "Total do mês",
  "usage.agentModelBreakdown_one": "Detalhamento por modelo ({count} modelo)",
  "usage.agentModelBreakdown_many":
    "Detalhamento por modelo ({count} de modelos)",
  "usage.agentModelBreakdown_other":
    "Detalhamento por modelo ({count} modelos)",
  "usage.agentModelEmpty": "Nenhum uso de modelo de agente neste período.",
  "usage.lessThanAmount": "<{amount}",
  "usage.pipelineMinutesExceeded":
    "Você usou o máximo de {minutes} permitido pelo seu limite de gastos. {learnMore}.",
  "usage.pipelineMinutesLink": "minutos de pipeline",
  "usage.pipelineMinutesLearnMore": "Saiba mais",
  "usage.invoicePageTitle": "Fatura",
  "usage.usagePageTitle": "Uso",
  "usage.pendingInvoicePageTitle": "Fatura pendente",
  "usage.invoiceForPeriodTitle": "Fatura de {period}",
  "usage.usageForPeriodTitle": "Uso de {period}",
  "usage.invoiceDownloadButton": "Baixar",
  "usage.invoiceDownloadCsv": "Baixar como CSV",
  "usage.invoiceDownloadPdfMenu": "Baixar como PDF",
  "usage.unpaidInvoiceBannerTitle": "Fatura em aberto",
  "usage.unpaidInvoiceBannerBody": "Sua fatura de {period} está vencida.",
  "usage.unpaidInvoicePayAction": "Pagar fatura",
  "usage.noInvoiceForPeriod": "Nenhuma fatura para {period}.",
  "usage.noUsageForPeriod": "Nenhum uso para {period}.",
  "usage.invoiceHistoryAction": "Histórico de faturas",
  "usage.pendingInvoiceEntity": "fatura pendente",
  "usage.invoiceSubtotal": "Subtotal",
  "usage.invoiceCreditsApplied": "Créditos aplicados",
  "usage.invoiceTotal": "Total",
  "usage.invoiceBreakdownMonthTotal": "Detalhamento medido ({period})",
  "usage.invoiceSummaryDescription": "Fatura fechada de {start} a {end}.",
  "usage.invoiceSummaryDescriptionNoRange": "Resumo da fatura fechada.",
};

export default ptUsage;
