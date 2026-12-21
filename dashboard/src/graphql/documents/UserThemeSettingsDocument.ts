import type * as Types from "../schema-types";
import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type UserThemeSettingsQueryVariables = Exact<{ [key: string]: never; }>;

export type UserThemeSettingsQuery = { user: { __typename: 'User', id: string, themeSetting: Types.ThemeSetting, logThemeSetting: Types.LogThemeSetting, avatarDownload: { __typename: 'PresignedDownload', url: string } | null } | null };

export const UserThemeSettingsDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"query","name":{"kind":"Name","value":"UserThemeSettings"},"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"user"},"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"id"}},{"kind":"Field","name":{"kind":"Name","value":"themeSetting"}},{"kind":"Field","name":{"kind":"Name","value":"logThemeSetting"}},{"kind":"Field","name":{"kind":"Name","value":"avatarDownload"},"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"url"}}]}}]}}]}}]} as unknown as DocumentNode<UserThemeSettingsQuery, UserThemeSettingsQueryVariables>;