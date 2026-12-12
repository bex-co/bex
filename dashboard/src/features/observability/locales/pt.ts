import type { TranslationEntry } from "@/i18n";

const ptObservability: Record<string, TranslationEntry> = {
  "observability.pageTitle": {
    message: "Observabilidade",
    description: "Integrations > Observability page title and sidebar label",
  },
  "observability.title": {
    message: "Fluxos de logs",
    description: "Log Streams section card title",
  },
  "observability.description": {
    message:
      "Encaminhe os logs dos seus serviços bex para um provedor de logs de terceiros. Estas configurações se aplicam a todos os serviços.",
    description: "Log Streams card description",
  },
  "observability.learnMore": {
    message: "Saiba mais.",
    description: "Link text after the Log Streams description",
  },
  "observability.defaultLabel": {
    message: "Destino padrão",
    description: "Row label of the workspace's default log destination",
  },
  "observability.defaultHelp": {
    message:
      "Os serviços do workspace encaminharão os logs para este destino por padrão. Você pode substituir isso por serviço.",
    description: "Help under the default destination label",
  },
  "observability.setDefault": {
    message: "Definir padrão",
    description: "Button that sets the default log destination",
  },
  "observability.manage": {
    message: "Gerenciar fluxo de logs",
    description: "aria-label of the default destination's overflow menu",
  },
  "observability.edit": {
    message: "Editar fluxo de logs",
    description: "Overflow menu item that edits the default log stream",
  },
  "observability.delete": {
    message: "Excluir fluxo de logs",
    description: "Overflow menu item that deletes the default log stream",
  },
  "observability.adminOnly": {
    message: "Isso requer permissões de administrador",
    description: "Tooltip on a log stream control a non-admin cannot use",
  },
  "observability.overridesLabel": {
    message: "Substituições",
    description: "Row label of the per-service overrides",
  },
  "observability.overridesHelp": {
    message: "Estes serviços têm substituições de fluxo de logs configuradas.",
    description: "Help under the Overrides label",
  },
  "observability.overridesEmpty": {
    message: "Nenhum serviço substitui o padrão.",
    description: "Shown when no service overrides the default",
  },
  "observability.overridesNeedPro": {
    message:
      "Substituir o fluxo de logs de um serviço exige um workspace Pro ou superior.",
    description:
      "Shown to a Hobby workspace in place of the Add override button",
  },
  "observability.addOverride": {
    message: "Adicionar substituição",
    description: "Button that adds a per-service log stream override",
  },
  "observability.searchOverrides": {
    message: "Pesquisar substituições",
    description: "Placeholder and label of the overrides search field",
  },
  "observability.colService": {
    message: "Serviço",
    description: "Overrides table column header",
  },
  "observability.colEndpoint": {
    message: "Endpoint de logs",
    description: "Overrides table column header and default card label",
  },
  "observability.colActions": {
    message: "Ações",
    description: "Screen-reader header of the overrides table's actions column",
  },
  "observability.excluded": {
    message: "Excluído",
    description: "Badge on an override that forwards none of a service's logs",
  },
  "observability.rowActions": {
    message: "Ações para {name}",
    description:
      "aria-label of an override row's overflow menu; {name} is the service",
  },
  "observability.editOverride": {
    message: "Editar substituição",
    description: "Overflow menu item that edits an override",
  },
  "observability.resetToDefault": {
    message: "Redefinir para o padrão",
    description: "Overflow menu item that removes an override",
  },
  "observability.tokenNone": {
    message: "Nenhum",
    description: "Default card's token line when none is stored",
  },
  "observability.fieldTokenShort": {
    message: "Token",
    description: "Default card's token label",
  },
  "observability.errorTitle": {
    message: "Não foi possível carregar os fluxos de logs",
    description: "Log Streams load failure title",
  },
  "observability.errorBody": {
    message: "Tente novamente em instantes.",
    description: "Log Streams load failure body",
  },
  "observability.forbiddenTitle": {
    message: "Você não pode ver os fluxos de logs",
    description: "Log Streams forbidden title",
  },
  "observability.forbiddenBody": {
    message: "Peça acesso a um administrador do workspace.",
    description: "Log Streams forbidden body",
  },
  "observability.deleteTitle": {
    message: "Excluir fluxo de logs",
    description: "Delete default log stream dialog title",
  },
  "observability.deleteBody": {
    message:
      "Os serviços deixarão de encaminhar logs para {endpoint}, a menos que um serviço substitua o padrão. Isso não pode ser desfeito.",
    description:
      "Delete default log stream dialog body; {endpoint} is the destination",
  },
  "observability.deleteConfirm": {
    message: "Excluir fluxo de logs",
    description: "Delete default log stream confirm button",
  },
  "observability.resetTitle": {
    message: "Redefinir para o fluxo de logs padrão",
    description: "Reset override dialog title",
  },
  "observability.resetBody": {
    message:
      "{name} encaminhará seus logs para o padrão do workspace, {endpoint}.",
    description:
      "Reset override dialog body; {name} is the service, {endpoint} the default destination",
  },
  "observability.resetBodyNoDefault": {
    message:
      "{name} não encaminhará logs, porque o workspace não tem um destino padrão.",
    description:
      "Reset override dialog body when the workspace has no default; {name} is the service",
  },
  "observability.resetConfirm": {
    message: "Confirmar e redefinir",
    description: "Reset override confirm button",
  },
  "observability.addTitle": {
    message: "Adicionar fluxo de logs",
    description: "Add Log Stream dialog title",
  },
  "observability.editTitle": {
    message: "Editar fluxo de logs",
    description: "Edit Log Stream dialog title",
  },
  "observability.dialogDescription": {
    message:
      "Endpoints syslog (HOST:PORT) recebem linhas RFC 5424 sobre TCP criptografado com TLS. Endpoints HTTPS do Datadog e do Loggly recebem JSON sobre HTTPS.",
    description: "Add Log Stream dialog description",
  },
  "observability.fieldEndpoint": {
    message: "Endpoint de logs",
    description: "Log endpoint field label",
  },
  "observability.fieldEndpointPlaceholder": {
    message: "por exemplo, logs.papertrailapp.com:34302",
    description: "Log endpoint field placeholder (Render's example)",
  },
  "observability.endpointInvalid": {
    message:
      "O valor deve estar no formato host:porta (por exemplo, logs.papertrailapp.com:34302) ou ser uma URL http(s):// completa",
    description: "Error under a malformed log endpoint (Render's wording)",
  },
  "observability.fieldToken": {
    message: "Token (opcional)",
    description: "Optional token field label",
  },
  "observability.fieldTokenPlaceholder": {
    message: "por exemplo, tok_123",
    description: "Token field placeholder",
  },
  "observability.fieldTokenStoredPlaceholder": {
    message: "•••••• (salvo)",
    description: "Token field placeholder when one is stored",
  },
  "observability.fieldTokenHelp": {
    message: "O bex envia o token com cada linha de log, se você definir um.",
    description: "Help under the token field",
  },
  "observability.fieldTokenKeep": {
    message: "Há um token salvo. Deixe em branco para mantê-lo.",
    description: "Help under the token field of a stream that has a token",
  },
  "observability.fieldTokenWillDrop": {
    message:
      "O token salvo é removido quando o endpoint muda. Informe um token para continuar enviando um.",
    description: "Help when the endpoint changed and no new token was typed",
  },
  "observability.docsLink": {
    message: "Saiba mais sobre tokens na nossa documentação.",
    description: "Link to the log streams docs",
  },
  "observability.cancel": {
    message: "Cancelar",
    description: "Cancel button of the log stream dialogs",
  },
  "observability.saveChanges": {
    message: "Salvar alterações",
    description: "Save button of the Edit Log Stream dialog",
  },
  "observability.addStream": {
    message: "Adicionar fluxo de logs",
    description: "Submit button of the Add Log Stream dialog",
  },
  "observability.overrideTitle": {
    message: "Substituir o fluxo de logs padrão",
    description: "Override dialog title",
  },
  "observability.overrideDescription": {
    message: "Escolha um serviço e depois para onde vão os logs dele.",
    description: "Override dialog description",
  },
  "observability.overrideDescriptionFor": {
    message: "Escolha para onde vão os logs de {name}.",
    description:
      "Override dialog description for a known service; {name} is the service",
  },
  "observability.fieldService": {
    message: "Serviço",
    description: "Service picker label of the override dialog",
  },
  "observability.fieldServicePlaceholder": {
    message: "Selecione um serviço",
    description: "Service picker placeholder",
  },
  "observability.overrideChoice": {
    message:
      "Enviar para um novo fluxo de logs ou descartar os logs deste serviço",
    description: "Legend of the override dialog's choice",
  },
  "observability.choiceSend": {
    message: "Encaminhar para outro destino",
    description: "Override choice that redirects a service's logs",
  },
  "observability.choiceSendHint": {
    message:
      "Encaminha os logs do serviço para um fluxo de logs específico, substituindo o padrão do workspace (se definido).",
    description: "Hint of the redirect choice",
  },
  "observability.choiceDrop": {
    message: "Não encaminhar os logs deste serviço",
    description: "Override choice that drops a service's logs",
  },
  "observability.choiceDropHint": {
    message:
      "Não encaminha os logs do serviço para nenhum fluxo, substituindo o padrão do workspace (se definido).",
    description: "Hint of the drop choice",
  },
  "observability.planScale": {
    message: "Scale",
    description: "Plan badge on the redirect choice",
  },
  "observability.planPro": {
    message: "Pro",
    description: "Plan badge on the drop choice",
  },
  "observability.saveOverride": {
    message: "Salvar substituição",
    description: "Save button of the override dialog",
  },
  "observability.defaultSaved": {
    message: "Fluxo de logs salvo",
    description: "Toast after the default log stream is saved",
  },
  "observability.defaultSaveError": {
    message: "Não foi possível salvar o fluxo de logs",
    description: "Fallback error when saving the default log stream fails",
  },
  "observability.defaultDeleted": {
    message: "Fluxo de logs excluído",
    description: "Toast after the default log stream is deleted",
  },
  "observability.defaultDeleteError": {
    message: "Não foi possível excluir o fluxo de logs",
    description: "Fallback error when deleting the default log stream fails",
  },
  "observability.overrideSaved": {
    message: "Substituição salva",
    description: "Toast after an override is saved",
  },
  "observability.overrideSaveError": {
    message: "Não foi possível salvar a substituição",
    description: "Fallback error when saving an override fails",
  },
  "observability.overrideReset": {
    message: "Redefinido para o padrão do workspace",
    description: "Toast after an override is reset",
  },
  "observability.overrideResetError": {
    message: "Não foi possível redefinir a substituição",
    description: "Fallback error when resetting an override fails",
  },
  "observability.serviceTitle": {
    message: "Fluxo de logs",
    description:
      "Service Settings section title (Log Stream) and its navigation entry",
  },
  "observability.serviceDescription": {
    message:
      "Encaminhe os logs dos serviços do bex para o seu provedor de logs externo.",
    description: "Service Settings Log Stream card description",
  },
  "observability.serviceDestinationLabel": {
    message: "Destino",
    description: "Row label of the service's log destination",
  },
  "observability.serviceDestinationHelp": {
    message:
      "Use o log stream padrão do seu workspace ou substitua-o para este serviço.",
    description: "Help under the service's log destination label",
  },
  "observability.serviceEndpointLabel": {
    message: "Endpoint de logs",
    description: "Label of the endpoint on the service's log stream card",
  },
  "observability.serviceNoneExclude": {
    message: "Nenhum - excluir logs",
    description: "Endpoint line of a service whose override forwards no logs",
  },
  "observability.serviceOverrides": {
    message: "Substitui o padrão do workspace",
    description:
      "Link under the card when the service overrides the workspace default",
  },
  "observability.serviceSetByDefault": {
    message: "Definido pelo padrão do workspace",
    description:
      "Link under the card when the workspace default sets the destination",
  },
  "observability.serviceUsingDefault": {
    message: "Usando o padrão do workspace",
    description:
      "Link under the card when the service uses the workspace default and none is set",
  },
  "observability.serviceMenu": {
    message: "Substituir o log stream do serviço",
    description:
      "aria-label of the service log stream card's menu (Override service log stream)",
  },
  "observability.serviceOverride": {
    message: "Substituir",
    description: "Menu item that overrides the service's log stream",
  },
  "observability.metricsTitle": {
    message: "Stream de métricas",
    description: "Metrics Stream section card title",
  },
  "observability.metricsDescription": {
    message:
      "Envie as métricas dos seus serviços em formato OpenTelemetry para o seu provedor de observabilidade.",
    description: "Metrics Stream card description",
  },
  "observability.metricsDestinationLabel": {
    message: "Destino",
    description: "Row label of the metrics stream destination",
  },
  "observability.metricsDestinationHelp": {
    message: "Os serviços do workspace enviarão métricas para este destino.",
    description: "Help under the metrics stream destination label",
  },
  "observability.metricsAdd": {
    message: "Adicionar destino",
    description: "Button that adds the metrics stream destination",
  },
  "observability.metricsManage": {
    message: "Gerenciar destino de métricas",
    description: "aria-label of the metrics destination card's menu",
  },
  "observability.metricsEdit": {
    message: "Editar destino",
    description: "Menu item that edits the metrics stream",
  },
  "observability.metricsDelete": {
    message: "Excluir destino",
    description: "Menu item that deletes the metrics stream",
  },
  "observability.metricsEndpoint": {
    message: "Endpoint",
    description: "Metrics destination card's endpoint label",
  },
  "observability.metricsNeedPro": {
    message:
      "Envie as métricas dos serviços ao seu provedor de observabilidade com o plano Professional.",
    description: "Notice on a Hobby workspace's Metrics Stream section",
  },
  "observability.metricsUpgrade": {
    message: "Fazer upgrade",
    description: "Link to billing after the Metrics Stream plan notice",
  },
  "observability.metricsAddTitle": {
    message: "Adicionar stream de métricas",
    description: "Add metrics stream dialog title",
  },
  "observability.metricsEditTitle": {
    message: "Editar stream de métricas do {provider}",
    description:
      "Edit metrics stream dialog title; {provider} is the provider's name",
  },
  "observability.metricsDialogDescription": {
    message:
      "O bex envia as métricas OpenTelemetry dos seus serviços a este destino em poucos minutos.",
    description: "Add and edit metrics stream dialog description",
  },
  "observability.metricsProvider": {
    message: "Provedor de observabilidade",
    description: "Label of the provider dropdown",
  },
  "observability.metricsProviderPlaceholder": {
    message: "Selecione um provedor",
    description: "Placeholder of the provider dropdown",
  },
  "observability.metricsSelect": {
    message: "Selecione {field}",
    description:
      "Placeholder of a provider's dropdown field; {field} is the field's label",
  },
  "observability.metricsRequired": {
    message: "Campo obrigatório",
    description: "Error under an empty metrics stream field",
  },
  "observability.metricsUrlInvalid": {
    message: "URL inválida",
    description: "Error under a metrics stream URL that is not a URL",
  },
  "observability.metricsTokenStoredPlaceholder": {
    message: "Deixe em branco para manter o token salvo",
    description: "Token placeholder when editing a metrics stream",
  },
  "observability.metricsTokenKeep": {
    message: "Há um token salvo. Deixe em branco para mantê-lo.",
    description: "Help in the edit dialog's token field",
  },
  "observability.metricsAddConfirm": {
    message: "Adicionar destino",
    description: "Add metrics stream dialog confirm button",
  },
  "observability.metricsDeleteTitle": {
    message: "Excluir stream de métricas",
    description: "Delete metrics stream dialog title",
  },
  "observability.metricsDeleteBody": {
    message:
      "Os serviços deixarão de enviar métricas ao {provider}. Isso não pode ser desfeito.",
    description:
      "Delete metrics stream dialog body; {provider} is the provider's name",
  },
  "observability.metricsDeleteConfirm": {
    message: "Excluir stream de métricas",
    description: "Delete metrics stream confirm button",
  },
  "observability.metricsAdded": {
    message:
      "Stream de métricas adicionado. Seu provedor começará a receber as métricas em poucos minutos.",
    description: "Toast after the metrics stream is added",
  },
  "observability.metricsUpdated": {
    message:
      "Stream de métricas atualizado. As alterações entram em vigor em poucos minutos.",
    description: "Toast after the metrics stream is edited",
  },
  "observability.metricsRemoved": {
    message:
      "Stream de métricas removido. As alterações entram em vigor em poucos minutos.",
    description: "Toast after the metrics stream is deleted",
  },
  "observability.metricsSaveError": {
    message: "Não foi possível salvar o stream de métricas.",
    description: "Fallback error when saving the metrics stream fails",
  },
  "observability.metricsDeleteError": {
    message: "Não foi possível excluir o stream de métricas.",
    description: "Fallback error when deleting the metrics stream fails",
  },
};

export default ptObservability;
