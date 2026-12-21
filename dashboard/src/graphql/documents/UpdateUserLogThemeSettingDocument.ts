import type * as Types from "../schema-types";
import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type UpdateUserLogThemeSettingMutationVariables = Exact<{
  id: string;
  logThemeSetting: Types.LogThemeSetting;
}>;

export type UpdateUserLogThemeSettingMutation = { updateUserLogThemeSetting: { __typename: 'User', id: string, logThemeSetting: Types.LogThemeSetting } | null };

export const UpdateUserLogThemeSettingDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"mutation","name":{"kind":"Name","value":"UpdateUserLogThemeSetting"},"variableDefinitions":[{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"id"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}},{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"logThemeSetting"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"LogThemeSetting"}}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"updateUserLogThemeSetting"},"arguments":[{"kind":"Argument","name":{"kind":"Name","value":"id"},"value":{"kind":"Variable","name":{"kind":"Name","value":"id"}}},{"kind":"Argument","name":{"kind":"Name","value":"logThemeSetting"},"value":{"kind":"Variable","name":{"kind":"Name","value":"logThemeSetting"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"id"}},{"kind":"Field","name":{"kind":"Name","value":"logThemeSetting"}}]}}]}}]} as unknown as DocumentNode<UpdateUserLogThemeSettingMutation, UpdateUserLogThemeSettingMutationVariables>;