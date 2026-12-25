import type { TranslationEntry } from "@/i18n";

const en: Record<string, TranslationEntry> = {
  "connectedAgents.title": {
    message: "Connected agents",
    description: "Connected Agents settings card title",
  },
  "connectedAgents.description": {
    message:
      'OAuth clients you\'ve authorized to act on your behalf. Revoking one immediately invalidates its access tokens. Approvals from December 24, 2026 or earlier may not be listed here; "Disconnect all" ends those too.',
    description:
      "Connected Agents settings card description. Hydra does not list some approvals from that date or earlier; Disconnect all is connectedAgents.disconnectAll",
  },
  "connectedAgents.colClient": {
    message: "Client",
    description: "Connected Agents table column: client name",
  },
  "connectedAgents.colScopes": {
    message: "Scopes",
    description: "Connected Agents table column: granted scopes",
  },
  "connectedAgents.colGranted": {
    message: "Granted",
    description: "Connected Agents table column: grant date",
  },
  "connectedAgents.emptyTitle": {
    message: "No agents listed",
    description:
      "Connected Agents empty state title: the list is empty, which does not mean nothing has access",
  },
  "connectedAgents.emptyBody": {
    message: "Agents and apps you authorize appear here.",
    description: "Connected Agents empty state body",
  },
  "connectedAgents.errorTitle": {
    message: "Couldn't load connected agents",
    description: "Connected Agents generic error state title",
  },
  "connectedAgents.errorBody": {
    message: "Something went wrong. Try again in a moment.",
    description: "Connected Agents generic error state body",
  },
  "connectedAgents.revoke": {
    message: "Revoke",
    description: "Connected Agents row revoke confirmation button",
  },
  "connectedAgents.revokeNamed": {
    message: "Revoke connected agent {name}",
    description:
      "Connected Agents row revoke button aria-label identifying the client",
  },
  "connectedAgents.revokeConfirmTitle": {
    message: 'Revoke access for "{name}"?',
    description: "Connected Agents revoke confirmation dialog title",
  },
  "connectedAgents.revokeConfirmBody": {
    message:
      "This immediately invalidates every access token this client holds. It will need to be re-authorized to act as you again.",
    description: "Connected Agents revoke confirmation dialog body",
  },
  "connectedAgents.revokeCancel": {
    message: "Cancel",
    description: "Connected Agents revoke confirmation dialog cancel button",
  },
  "connectedAgents.revokeSuccess": {
    message: 'Revoked access for "{name}"',
    description: "Connected Agents revoke success toast",
  },
  "connectedAgents.revokeError": {
    message: 'Couldn\'t revoke access for "{name}"',
    description: "Connected Agents revoke failure toast",
  },
  "connectedAgents.disconnectAll": {
    message: "Disconnect all",
    description:
      "Connected Agents button, and its confirmation button, that ends every OAuth client's access at once",
  },
  "connectedAgents.disconnectAllConfirmTitle": {
    message: "Disconnect every agent and app?",
    description: "Connected Agents disconnect-all confirmation dialog title",
  },
  "connectedAgents.disconnectAllConfirmBody": {
    message:
      "Every agent and app you've authorized immediately loses access to your account, including any not listed here. This also signs you out of the bex CLI and the bex desktop and mobile apps on every device. Your API keys and browser sessions keep working.",
    description: "Connected Agents disconnect-all confirmation dialog body",
  },
  "connectedAgents.disconnectAllSuccess": {
    message: "Disconnected every agent and app",
    description: "Connected Agents disconnect-all success toast",
  },
  "connectedAgents.disconnectAllError": {
    message: "Couldn't disconnect everything. Try again.",
    description: "Connected Agents disconnect-all failure toast",
  },
};

export default en;
