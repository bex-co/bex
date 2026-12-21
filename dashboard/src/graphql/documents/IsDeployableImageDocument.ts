import type * as Types from "../schema-types";
import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type IsDeployableImageQueryVariables = Exact<{
  externalImageReference: Types.ExternalImageReferenceInput;
}>;

export type IsDeployableImageQuery = { isDeployableImage: { __typename: 'IsDeployableImageResult', deployable: boolean, failureCode: Types.UndeployableImageFailureCode | null, failureReason: string | null } };

export const IsDeployableImageDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"query","name":{"kind":"Name","value":"IsDeployableImage"},"variableDefinitions":[{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"externalImageReference"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"ExternalImageReferenceInput"}}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"isDeployableImage"},"arguments":[{"kind":"Argument","name":{"kind":"Name","value":"externalImageReference"},"value":{"kind":"Variable","name":{"kind":"Name","value":"externalImageReference"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"deployable"}},{"kind":"Field","name":{"kind":"Name","value":"failureCode"}},{"kind":"Field","name":{"kind":"Name","value":"failureReason"}}]}}]}}]} as unknown as DocumentNode<IsDeployableImageQuery, IsDeployableImageQueryVariables>;