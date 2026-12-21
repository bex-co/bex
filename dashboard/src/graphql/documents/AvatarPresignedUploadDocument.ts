import type * as Types from "../schema-types";
import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type AvatarPresignedUploadQueryVariables = Exact<{
  avatarOwnerId: string;
  avatarType: Types.AvatarType;
  avatarSizeBytes: number;
}>;

export type AvatarPresignedUploadQuery = { avatarPresignedUpload: { __typename: 'PresignedUpload', url: string, verb: string } };

export const AvatarPresignedUploadDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"query","name":{"kind":"Name","value":"AvatarPresignedUpload"},"variableDefinitions":[{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"avatarOwnerId"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}},{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"avatarType"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"AvatarType"}}}},{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"avatarSizeBytes"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"Int"}}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"avatarPresignedUpload"},"arguments":[{"kind":"Argument","name":{"kind":"Name","value":"avatarOwnerId"},"value":{"kind":"Variable","name":{"kind":"Name","value":"avatarOwnerId"}}},{"kind":"Argument","name":{"kind":"Name","value":"avatarType"},"value":{"kind":"Variable","name":{"kind":"Name","value":"avatarType"}}},{"kind":"Argument","name":{"kind":"Name","value":"avatarSizeBytes"},"value":{"kind":"Variable","name":{"kind":"Name","value":"avatarSizeBytes"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"url"}},{"kind":"Field","name":{"kind":"Name","value":"verb"}}]}}]}}]} as unknown as DocumentNode<AvatarPresignedUploadQuery, AvatarPresignedUploadQueryVariables>;