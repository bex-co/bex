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
	"context"
	"errors"
	"fmt"
	"net/http"
	neturl "net/url"
	"strings"
	"time"
)

// A GitHub deployment is the record a repository's Environments list and
// `deployment_status` workflows read. bex writes one for each deploy of a
// Blueprint's service, as Render does (w8-routine/m999, ADR026 §9,
// docs/render-artifacts/github-deployments.md).

// The deployment states bex writes, of the ones GitHub has.
const (
	DeploymentInProgress = "in_progress"
	DeploymentSuccess    = "success"
	DeploymentFailure    = "failure"
	DeploymentInactive   = "inactive"
)

// ErrDeploymentsNotGranted is an installation that has not granted the App
// Deployments: write, which only the account's owner can.
var ErrDeploymentsNotGranted = errors.New("github: the installation has not granted Deployments: write")

// Deployment is one deployment GitHub holds.
type Deployment struct {
	ID        int64     `json:"id"`
	Ref       string    `json:"ref"`
	SHA       string    `json:"sha"`
	CreatedAt time.Time `json:"created_at"`
	Creator   struct {
		Login string `json:"login"`
	} `json:"creator"`
}

// DeploymentStatus is one state of a deployment, with where to see the deploy
// (LogURL) and what it deployed (EnvironmentURL); an empty URL is left out.
type DeploymentStatus struct {
	State          string `json:"state"`
	LogURL         string `json:"log_url,omitempty"`
	EnvironmentURL string `json:"environment_url,omitempty"`
}

// OwnerRepo is the owner and name of a github.com repository URL; ok is false
// for any other URL (githubOwnerRepo).
func OwnerRepo(repoURL string) (owner, repo string, ok bool) { return githubOwnerRepo(repoURL) }

// MintDeploymentsToken mints a token that writes the deployments of one
// repository and nothing else. GitHub refuses it with one 422 for two reasons,
// so the installation's own permissions tell them apart:
// ErrDeploymentsNotGranted, or the refusal itself (RepositoryRefused) for a
// repository the installation does not serve.
func (c *Client) MintDeploymentsToken(ctx context.Context, installationID int64, repository string) (string, error) {
	token, err := c.repoToken(ctx, installationID, repository, map[string]string{"deployments": "write"})
	if !unprocessable(err) {
		return token, err
	}
	installation, getErr := c.GetInstallation(ctx, installationID)
	if getErr != nil {
		return "", getErr
	}
	if installation.Permissions["deployments"] != "write" {
		return "", ErrDeploymentsNotGranted
	}
	return "", err
}

// CreateDeployment records a production deployment of ref, a branch or a
// commit, to environment; GitHub resolves a branch to its head. It turns off
// what GitHub does by itself before one: merging the default branch into ref,
// and refusing a ref whose commit statuses have not passed.
func (c *Client) CreateDeployment(ctx context.Context, token, owner, repo, ref, environment string) (Deployment, error) {
	var out Deployment
	err := c.tokenJSON(ctx, token, http.MethodPost, c.repoURL(owner, repo)+"/deployments", struct {
		Ref                   string   `json:"ref"`
		Environment           string   `json:"environment"`
		ProductionEnvironment bool     `json:"production_environment"`
		AutoMerge             bool     `json:"auto_merge"`
		RequiredContexts      []string `json:"required_contexts"`
	}{Ref: ref, Environment: environment, ProductionEnvironment: true, RequiredContexts: []string{}}, http.StatusCreated, &out)
	if err == nil && out.ID == 0 {
		err = errors.New("github: a created deployment has no id")
	}
	return out, err
}

// CreateDeploymentStatus adds status to deployment id.
func (c *Client) CreateDeploymentStatus(ctx context.Context, token, owner, repo string, id int64, status DeploymentStatus) error {
	return c.tokenJSON(ctx, token, http.MethodPost, fmt.Sprintf("%s/deployments/%d/statuses", c.repoURL(owner, repo), id),
		status, http.StatusCreated, nil)
}

// AppDeployments lists the newest deployments this App wrote to environment,
// newest first.
func (c *Client) AppDeployments(ctx context.Context, token, owner, repo, environment string) ([]Deployment, error) {
	var all []Deployment
	if err := c.tokenJSON(ctx, token, http.MethodGet,
		c.repoURL(owner, repo)+"/deployments?per_page=30&environment="+neturl.QueryEscape(environment),
		nil, http.StatusOK, &all); err != nil {
		return nil, err
	}
	var own []Deployment
	for _, d := range all {
		if strings.EqualFold(d.Creator.Login, c.slug+"[bot]") {
			own = append(own, d)
		}
	}
	return own, nil
}
