import{y as e}from"./hooks-HooK5x9Q.js";
var an=e`
  fragment sandboxEventFields on SandboxEvent {
    id
    timestamp
    outcome
    label
    __typename
  }
`,on=e`
  fragment sandboxLifecycleEventFields on SandboxLifecycleEvent {
    lifecycleType
    trigger
    source
    user {
      id
      email
      avatarDownload {
        url
      }
    }
  }
`,J=e`
  fragment allSandboxEvents on SandboxEvent {
    ...sandboxEventFields
    ...sandboxLifecycleEventFields
  }
  ${an}
  ${on}
`;
export{J};
