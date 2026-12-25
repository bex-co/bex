const pt: Record<string, string> = {
  "connectedAgents.title": "Agentes conectados",
  "connectedAgents.description":
    "Clientes OAuth que você autorizou a agir em seu nome. Revogar um deles invalida imediatamente os tokens de acesso dele. Autorizações de 24 de dezembro de 2026 ou anteriores podem não aparecer aqui; “Desconectar tudo” também as encerra.",
  "connectedAgents.colClient": "Cliente",
  "connectedAgents.colScopes": "Escopos",
  "connectedAgents.colGranted": "Concedido em",
  "connectedAgents.emptyTitle": "Nenhum agente na lista",
  "connectedAgents.emptyBody":
    "Os agentes e apps que você autorizar aparecem aqui.",
  "connectedAgents.errorTitle":
    "Não foi possível carregar os agentes conectados",
  "connectedAgents.errorBody": "Algo deu errado. Tente novamente em instantes.",
  "connectedAgents.revoke": "Revogar",
  "connectedAgents.revokeNamed": "Revogar o agente conectado {name}",
  "connectedAgents.revokeConfirmTitle": "Revogar o acesso de “{name}”?",
  "connectedAgents.revokeConfirmBody":
    "Isso invalida imediatamente todos os tokens de acesso deste cliente. Ele precisará ser autorizado novamente para agir como você.",
  "connectedAgents.revokeCancel": "Cancelar",
  "connectedAgents.revokeSuccess": "Acesso de “{name}” revogado",
  "connectedAgents.revokeError":
    "Não foi possível revogar o acesso de “{name}”",
  "connectedAgents.disconnectAll": "Desconectar tudo",
  "connectedAgents.disconnectAllConfirmTitle":
    "Desconectar todos os agentes e apps?",
  "connectedAgents.disconnectAllConfirmBody":
    "Todos os agentes e apps que você autorizou perdem imediatamente o acesso à sua conta, inclusive os que não aparecem aqui. Você também sai da CLI do bex e dos apps do bex para desktop e celular em todos os dispositivos. Suas chaves de API e sessões do navegador continuam funcionando.",
  "connectedAgents.disconnectAllSuccess":
    "Todos os agentes e apps foram desconectados",
  "connectedAgents.disconnectAllError":
    "Não foi possível desconectar tudo. Tente novamente.",
};

export default pt;
