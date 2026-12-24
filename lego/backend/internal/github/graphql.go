/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package github

import (
	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
)

// gitConnectionGQLType mirrors the REST Connection object. Both queries and the
// connect/disconnect mutations resolve it (a bex extension — Render's dashboard
// GraphQL for git connections is uncaptured).
var gitConnectionGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "GitConnection",
	Fields: graphql.Fields{
		"connected":      gqlutil.BoolField(func(c Connection) any { return c.Connected }),
		"accountLogin":   gqlutil.StrField(func(c Connection) any { return c.AccountLogin }),
		"installationId": gqlutil.FloatField(func(c Connection) any { return c.InstallationID }),
		"createdAt":      gqlutil.StrField(func(c Connection) any { return c.CreatedAt }),
		"installUrl":     gqlutil.StrField(func(c Connection) any { return c.InstallURL }),
	},
})

// repoGQLType mirrors the REST Repo object (bex extension — Render has no public
// repo-list GraphQL). Field set is identical to REST/MCP.
var repoGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "Repo",
	Fields: graphql.Fields{
		"id":             gqlutil.FloatField(func(r Repo) any { return r.ID }),
		"fullName":       gqlutil.StrField(func(r Repo) any { return r.FullName }),
		"private":        gqlutil.BoolField(func(r Repo) any { return r.Private }),
		"defaultBranch":  gqlutil.StrField(func(r Repo) any { return r.DefaultBranch }),
		"htmlUrl":        gqlutil.StrField(func(r Repo) any { return r.HTMLURL }),
		"cloneUrl":       gqlutil.StrField(func(r Repo) any { return r.CloneURL }),
		"accountLogin":   gqlutil.StrField(func(r Repo) any { return r.AccountLogin }),
		"installationId": gqlutil.FloatField(func(r Repo) any { return r.InstallationID }),
	},
})

var repoRuntimeDetectionGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "RepoRuntimeDetection",
	Fields: graphql.Fields{
		"runtime":         gqlutil.OptionalStrField(func(d RuntimeDetection) any { return d.Runtime }),
		"matchedManifest": gqlutil.OptionalStrField(func(d RuntimeDetection) any { return d.MatchedManifest }),
	},
})

// ownerIDArg is the optional workspace-scoping arg (Render's `ownerId`,
// w6/m18) every git-connect query/mutation takes; omitted means the caller's
// default workspace.
var ownerIDArg = graphql.FieldConfigArgument{"ownerId": gqlutil.Arg(graphql.String)}

// GraphQLQuery returns the gitConnections + gitConnection + repos queries.
func (s *Service) GraphQLQuery() graphql.Fields {
	return graphql.Fields{
		// gitConnections is the multi-account surface (ADR078): every GitHub
		// installation this workspace has connected. Empty list => none.
		"gitConnections": &graphql.Field{
			Type: graphql.NewList(gitConnectionGQLType),
			Args: ownerIDArg,
			Resolve: func(p graphql.ResolveParams) (any, error) {
				conns, err := s.ListConnections(p.Context, gqlutil.Str(p.Args, "ownerId"))
				if err != nil {
					return nil, err
				}
				return conns, nil
			},
		},
		"gitConnection": &graphql.Field{
			Type:              gitConnectionGQLType,
			Args:              ownerIDArg,
			DeprecationReason: "A workspace can hold several GitHub connections; use gitConnections. This returns the oldest connection only.", // ADR078
			Resolve: func(p graphql.ResolveParams) (any, error) {
				connection, err := s.GetConnection(p.Context, gqlutil.Str(p.Args, "ownerId"))
				if err != nil {
					return nil, err
				}
				return connection, nil
			},
		},
		// gitClaimSelection renders an ambiguous claim's proved options so the
		// dashboard can offer a picker (ADR078 §3a). Subject-matched: the id names
		// a pending choice, it is not a capability.
		"gitClaimSelection": &graphql.Field{
			Type: gitClaimSelectionGQLType,
			Args: graphql.FieldConfigArgument{
				"ownerId": gqlutil.Arg(graphql.String),
				"id":      gqlutil.Arg(graphql.NewNonNull(graphql.String)),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				sel, err := s.GetClaimSelection(p.Context, gqlutil.Str(p.Args, "ownerId"), gqlutil.Str(p.Args, "id"))
				if err != nil {
					return nil, err
				}
				return sel, nil
			},
		},
		"repos": &graphql.Field{
			Type: graphql.NewList(repoGQLType),
			Args: ownerIDArg,
			Resolve: func(p graphql.ResolveParams) (any, error) {
				repos, err := s.ListRepos(p.Context, gqlutil.Str(p.Args, "ownerId"))
				if err != nil {
					return nil, err
				}
				return repos, nil
			},
		},
		// repoBranches feeds the dashboard's searchable Branch combobox (w5/m54):
		// the actual branches of a connected GitHub repo. Empty (never an error)
		// for a non-GitHub repo or no connection, so the UI degrades to free text.
		"repoBranches": &graphql.Field{
			Type: graphql.NewList(graphql.String),
			Args: graphql.FieldConfigArgument{
				"repo":    gqlutil.ReqArg(graphql.String),
				"ownerId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				branches, err := s.ListBranches(p.Context, gqlutil.Str(p.Args, "ownerId"), gqlutil.Str(p.Args, "repo"))
				if err != nil {
					return nil, err
				}
				return branches, nil
			},
		},
		// repoBranchesNamed is Render's GitRepo.branchesNamed(names) (w2/m863):
		// which of names are branches of repo, in the repository's spelling.
		// The dashboard asks it before it saves a typed branch
		// (gitRepoBranchesNamed) and to read a pasted …/tree/<ref> link
		// (gitRepoRefBranches), as Render's does. Null when bex cannot read
		// the repository's branches, so the form keeps the typed name; an
		// error when GitHub, gitlab.com or bitbucket.org gave no answer, which
		// the form reports as Render's does (w2/092).
		"repoBranchesNamed": &graphql.Field{
			Type: graphql.NewList(graphql.NewNonNull(graphql.String)),
			Args: graphql.FieldConfigArgument{
				"repo":    gqlutil.ReqArg(graphql.String),
				"names":   gqlutil.ReqArg(graphql.NewList(graphql.NewNonNull(graphql.String))),
				"ownerId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				found, readable, err := s.BranchesNamed(p.Context, gqlutil.Str(p.Args, "ownerId"), gqlutil.Str(p.Args, "repo"), gqlutil.StringList(p.Args["names"]))
				if err != nil || !readable {
					return nil, err
				}
				return found, nil
			},
		},
		// repoRuntimeDetection is dashboard-only repo introspection. Render has
		// no public REST or MCP counterpart; expected GitHub failures resolve to
		// nullable fields so service creation always retains its manual fallback.
		"repoRuntimeDetection": &graphql.Field{
			Type: repoRuntimeDetectionGQLType,
			Args: graphql.FieldConfigArgument{
				"repo":    gqlutil.ReqArg(graphql.String),
				"branch":  gqlutil.ReqArg(graphql.String),
				"rootDir": gqlutil.Arg(graphql.String),
				"ownerId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				detection, err := s.DetectRepoRuntime(
					p.Context,
					gqlutil.Str(p.Args, "ownerId"),
					gqlutil.Str(p.Args, "repo"),
					gqlutil.Str(p.Args, "branch"),
					gqlutil.Str(p.Args, "rootDir"),
				)
				if err != nil {
					return nil, err
				}
				return detection, nil
			},
		},
	}
}

// gitClaimGQLType mirrors the REST Claim object (ADR078 §3a).
var gitClaimGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "GitClaim",
	Fields: graphql.Fields{
		"claimUrl": gqlutil.StrField(func(c Claim) any { return c.ClaimURL }),
	},
})

// gitClaimCandidateGQLType is one proved option of a pending claim (ADR078 §3a).
var gitClaimCandidateGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "GitClaimCandidate",
	Fields: graphql.Fields{
		"installationId": &graphql.Field{
			Type:    graphql.Float,
			Resolve: func(p graphql.ResolveParams) (any, error) { return p.Source.(ClaimCandidate).InstallationID, nil },
		},
		"accountLogin": gqlutil.StrField(func(c ClaimCandidate) any { return c.AccountLogin }),
		// connected: already bound to the selection's workspace (ADR078 §3b) —
		// the chooser marks it instead of offering it as a new bind.
		"connected": gqlutil.BoolField(func(c ClaimCandidate) any { return c.Connected }),
	},
})

// gitClaimSelectionGQLType mirrors the REST ClaimSelection object.
var gitClaimSelectionGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "GitClaimSelection",
	Fields: graphql.Fields{
		"id":        gqlutil.StrField(func(s ClaimSelection) any { return s.ID }),
		"expiresAt": gqlutil.StrField(func(s ClaimSelection) any { return s.ExpiresAt }),
		"candidates": &graphql.Field{
			Type:    graphql.NewList(gitClaimCandidateGQLType),
			Resolve: func(p graphql.ResolveParams) (any, error) { return p.Source.(ClaimSelection).Candidates, nil },
		},
	},
})

// GraphQLMutation returns connectGit (returns the connection + install URL),
// claimGit (the ADR078 §3a claim flow for already-installed accounts), and
// disconnectGit.
func (s *Service) GraphQLMutation() graphql.Fields {
	return graphql.Fields{
		"connectGit": &graphql.Field{
			Type: gitConnectionGQLType,
			Args: ownerIDArg,
			Resolve: func(p graphql.ResolveParams) (any, error) {
				connection, err := s.StartConnect(p.Context, gqlutil.Str(p.Args, "ownerId"))
				if err != nil {
					return nil, err
				}
				return connection, nil
			},
		},
		// claimGit binds an installation that ALREADY exists on GitHub (where the
		// install URL strips the signed state) through the OAuth user-authorization
		// flow — see ADR078 §3a. Browser-only ceremony; deliberately not on MCP.
		"claimGit": &graphql.Field{
			Type: gitClaimGQLType,
			Args: graphql.FieldConfigArgument{
				"ownerId": gqlutil.Arg(graphql.String),
				// installationId (optional) narrows the candidate set the callback
				// proves (ADR078 §3a). It cannot widen it: an installation the
				// authorizing GitHub user does not administer is never a candidate.
				"installationId": gqlutil.Arg(graphql.Float),
				// chooser (optional): see ClaimOptions.Chooser (ADR078 §3b).
				"chooser": gqlutil.Arg(graphql.Boolean),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				var installationID int64
				if v, ok := p.Args["installationId"].(float64); ok {
					installationID = int64(v)
				}
				claim, err := s.StartClaim(p.Context, gqlutil.Str(p.Args, "ownerId"), ClaimOptions{InstallationID: installationID, Chooser: gqlutil.Bool(p.Args, "chooser")})
				if err != nil {
					return nil, err
				}
				return claim, nil
			},
		},
		// selectGitClaim completes an ambiguous claim by binding ONE option the
		// callback already proved (ADR078 §3a). Single-use, subject-matched, and
		// closed to ids outside the stored set — it grants nothing the callback had
		// not established. Browser-only ceremony; deliberately not on MCP.
		"selectGitClaim": &graphql.Field{
			Type: gitConnectionGQLType,
			Args: graphql.FieldConfigArgument{
				"ownerId":        gqlutil.Arg(graphql.String),
				"selectionId":    gqlutil.Arg(graphql.NewNonNull(graphql.String)),
				"installationId": gqlutil.Arg(graphql.NewNonNull(graphql.Float)),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				var installationID int64
				if v, ok := p.Args["installationId"].(float64); ok {
					installationID = int64(v)
				}
				conn, err := s.SelectClaim(p.Context, gqlutil.Str(p.Args, "ownerId"), gqlutil.Str(p.Args, "selectionId"), installationID)
				if err != nil {
					return nil, err
				}
				return conn, nil
			},
		},
		"disconnectGit": &graphql.Field{
			Type: graphql.Boolean,
			Args: graphql.FieldConfigArgument{
				"ownerId": gqlutil.Arg(graphql.String),
				// installationId names the exact connection to remove (ADR078).
				// Omitted => the workspace's sole connection (409 when ambiguous).
				"installationId": gqlutil.Arg(graphql.Float),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				var installationID int64
				if v, ok := p.Args["installationId"].(float64); ok {
					installationID = int64(v)
				}
				err := s.Disconnect(p.Context, gqlutil.Str(p.Args, "ownerId"), installationID)
				return err == nil, err
			},
		},
	}
}
