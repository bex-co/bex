import { AlertTriangle, KeyRound, ShieldAlert } from "lucide-react";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardAction,
  CardContent,
} from "@/common/components/ui/card";
import {
  Table,
  TableHeader,
  TableBody,
  TableRow,
  TableHead,
} from "@/common/components/ui/table";
import {
  PanelCenteredState,
  TableActionsHead,
} from "@/common/components/panel-states";
import { isForbiddenError } from "@/common/lib/graphql-error";
import { useTranslations } from "@/common/hooks/use-translations";
import { useRegistryCredentials } from "@/features/registry-credentials/hooks/use-registry-credentials";
import { useDeleteRegistryCredential } from "@/features/registry-credentials/hooks/use-delete-registry-credential";
import {
  CREATED_BY_COLUMN_CLASS,
  RegistryCredentialRow,
} from "@/features/registry-credentials/components/registry-credential-row";
import { CreateRegistryCredentialDialog } from "@/features/registry-credentials/components/create-registry-credential-dialog";
import { RegistryCredentialsLoadingFrame } from "@/features/registry-credentials/components/registry-credentials-panel-skeleton";
import { SECTION_NAVIGATION_TARGET_CLASS } from "@/common/components/section-navigation";

/**
 * Workspace Settings → Container Registry Credentials (w2/m14; in Render's
 * place since w3/m305): a workspace's stored credentials for private external
 * image registries (Docker Hub, GHCR, GitLab Container Registry, ECR, etc.),
 * so an existing-image service can pull from a non-public, non-Zot source.
 */
export function RegistryCredentialsPanel() {
  const { t } = useTranslations();
  const { credentials, loading, error, refetch } = useRegistryCredentials({
    withCreators: true,
  });
  const { remove, deleting } = useDeleteRegistryCredential();

  const forbidden = isForbiddenError(error);
  const initialLoading = loading && credentials.length === 0;

  async function handleDelete(id: string, name: string) {
    const ok = await remove(id, name);
    if (ok) await refetch();
    return ok;
  }

  return (
    <Card id="registry-credentials" className={SECTION_NAVIGATION_TARGET_CLASS}>
      <CardHeader>
        <CardTitle>{t("registryCredentials.title")}</CardTitle>
        <CardDescription>
          {t("registryCredentials.description")}
        </CardDescription>
        <CardAction>
          <CreateRegistryCredentialDialog onCreated={() => void refetch()} />
        </CardAction>
      </CardHeader>
      <CardContent>
        {error ? (
          <PanelCenteredState
            icon={forbidden ? <ShieldAlert /> : <AlertTriangle />}
            title={t(
              forbidden
                ? "registryCredentials.forbiddenTitle"
                : "registryCredentials.errorTitle",
            )}
            body={t(
              forbidden
                ? "registryCredentials.forbiddenBody"
                : "registryCredentials.errorBody",
            )}
          />
        ) : initialLoading ? (
          <RegistryCredentialsLoadingFrame />
        ) : credentials.length === 0 ? (
          <PanelCenteredState
            icon={<KeyRound />}
            title={t("registryCredentials.emptyTitle")}
            body={t("registryCredentials.emptyBody")}
          />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("registryCredentials.colName")}</TableHead>
                <TableHead>{t("registryCredentials.colUsername")}</TableHead>
                <TableHead>{t("registryCredentials.colStatus")}</TableHead>
                <TableHead className={CREATED_BY_COLUMN_CLASS}>
                  {t("registryCredentials.colCreatedBy")}
                </TableHead>
                <TableHead>{t("registryCredentials.colCreated")}</TableHead>
                <TableActionsHead />
              </TableRow>
            </TableHeader>
            <TableBody>
              {credentials.map((entry) => (
                <RegistryCredentialRow
                  key={entry.id}
                  entry={entry}
                  onDelete={handleDelete}
                  deleting={deleting === entry.id}
                />
              ))}
            </TableBody>
          </Table>
        )}
      </CardContent>
    </Card>
  );
}
