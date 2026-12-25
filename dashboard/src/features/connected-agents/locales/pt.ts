import type { TranslationEntry } from "@/i18n";

const pt: Record<string, TranslationEntry> = {
  "connectedAgents.title": {
    message: "Agentes conectados",
    description: "Connected Agents settings card title",
  },
  "connectedAgents.description": {
    message:
      "Clientes OAuth que você autorizou a agir em seu nome. Revogar um deles invalida imediatamente os tokens de acesso dele. Autorizações de 24 de dezembro de 2026 ou anteriores podem não aparecer aqui; “Desconectar tudo” também as encerra.",
    description:
      "Connected Agents settings card description. Hydra does not list some approvals from that date or earlier; Disconnect all is connectedAgents.disconnectAll",
  },
  "connectedAgents.colClient": {
    message: "Cliente",
    description: "Connected Agents table column: client name",
  },
  "connectedAgents.colScopes": {
    message: "Escopos",
    description: "Connected Agents table column: granted scopes",
  },
  "connectedAgents.colGranted": {
    message: "Concedido em",
    description: "Connected Agents table column: grant date",
  },
  "connectedAgents.emptyTitle": {
    message: "Nenhum agente na lista",
    description:
      "Connected Agents empty state title: the list is empty, which does not mean nothing has access",
  },
  "connectedAgents.emptyBody": {
    message: "Os agentes e apps que você autorizar aparecem aqui.",
    description: "Connected Agents empty state body",
  },
  "connectedAgents.errorTitle": {
    message: "Não foi possível carregar os agentes conectados",
    description: "Connected Agents generic error state title",
  },
  "connectedAgents.errorBody": {
    message: "Algo deu errado. Tente novamente em instantes.",
    description: "Connected Agents generic error state body",
  },
  "connectedAgents.revoke": {
    message: "Revogar",
    description: "Connected Agents row revoke confirmation button",
  },
  "connectedAgents.revokeNamed": {
    message: "Revogar o agente conectado {name}",
    description:
      "Connected Agents row revoke button aria-label identifying the client",
  },
  "connectedAgents.revokeConfirmTitle": {
    message: "Revogar o acesso de “{name}”?",
    description: "Connected Agents revoke confirmation dialog title",
  },
  "connectedAgents.revokeConfirmBody": {
    message:
      "Isso invalida imediatamente todos os tokens de acesso deste cliente. Ele precisará ser autorizado novamente para agir como você.",
    description: "Connected Agents revoke confirmation dialog body",
  },
  "connectedAgents.revokeCancel": {
    message: "Cancelar",
    description: "Connected Agents revoke confirmation dialog cancel button",
  },
  "connectedAgents.revokeSuccess": {
    message: "Acesso de “{name}” revogado",
    description: "Connected Agents revoke success toast",
  },
  "connectedAgents.revokeError": {
    message: "Não foi possível revogar o acesso de “{name}”",
    description: "Connected Agents revoke failure toast",
  },
  "connectedAgents.disconnectAll": {
    message: "Desconectar tudo",
    description:
      "Connected Agents button, and its confirmation button, that ends every OAuth client's access at once",
  },
  "connectedAgents.disconnectAllConfirmTitle": {
    message: "Desconectar todos os agentes e apps?",
    description: "Connected Agents disconnect-all confirmation dialog title",
  },
  "connectedAgents.disconnectAllConfirmBody": {
    message:
      "Todos os agentes e apps que você autorizou perdem imediatamente o acesso à sua conta, inclusive os que não aparecem aqui. Você também sai da CLI do bex e dos apps do bex para desktop e celular em todos os dispositivos. Suas chaves de API e sessões do navegador continuam funcionando.",
    description: "Connected Agents disconnect-all confirmation dialog body",
  },
  "connectedAgents.disconnectAllSuccess": {
    message: "Todos os agentes e apps foram desconectados",
    description: "Connected Agents disconnect-all success toast",
  },
  "connectedAgents.disconnectAllError": {
    message: "Não foi possível desconectar tudo. Tente novamente.",
    description: "Connected Agents disconnect-all failure toast",
  },
};

export default pt;
