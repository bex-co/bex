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

package registrylogin

import "testing"

func TestServes(t *testing.T) {
	for _, tc := range []struct {
		registry, host string
		want           bool
	}{
		{GoogleArtifact, "gcr.io", true},
		{GoogleArtifact, "eu.gcr.io", true},
		{GoogleArtifact, "us-docker.pkg.dev", true},
		{GoogleArtifact, "europe-west1-docker.pkg.dev", true},
		{GoogleArtifact, "US-docker.pkg.dev", true},
		{GoogleArtifact, "gcr.io.example.com", false},
		{GoogleArtifact, "example-gcr.io", false},
		{GoogleArtifact, "x-docker.pkg.dev.example.com", false},
		{GoogleArtifact, "us-docker.pkg.dev:8443", false},
		{GoogleArtifact, "us-docker.pkg.dev\n.example.com", false},
		{GoogleArtifact, "us-docker-pkg.dev", false},
		{GoogleArtifact, "us-npm.pkg.dev", false},
		{GoogleArtifact, "pkg.dev", false},
		{GoogleArtifact, "123456789012.dkr.ecr.us-east-1.amazonaws.com", false},
		{GoogleArtifact, "", false},
		{AWSECR, "123456789012.dkr.ecr.us-east-1.amazonaws.com", true},
		{AWSECR, "210987654321.dkr.ecr.eu-west-1.amazonaws.com", true},
		{AWSECR, "123456789012.dkr.ecr.us-east-1.amazonaws.com.example.com", false},
		{AWSECR, "123456789012-dkr-ecr.us-east-1.elb.amazonaws.com", false},
		{AWSECR, "dkr.ecr.example.com", false},
		{AWSECR, "us-docker.pkg.dev", false},
		{"DOCKER", "docker.io", false},
		{"", "registry.example.com", false},
	} {
		if got := Serves(tc.registry, tc.host); got != tc.want {
			t.Errorf("Serves(%q, %q) = %v, want %v", tc.registry, tc.host, got, tc.want)
		}
	}
}

// Every form of an ECR private registry host, and the names customers control
// beside them.
func TestServesECR(t *testing.T) {
	for host, want := range map[string]bool{
		"123456789012.dkr.ecr.us-east-1.amazonaws.com":                true,
		"123456789012.DKR.ECR.us-east-1.amazonaws.com":                true,
		"123456789012.dkr.ecr-fips.us-gov-west-1.amazonaws.com":       true,
		"123456789012.dkr-ecr.us-east-1.on.aws":                       true,
		"123456789012.dkr-ecr-fips.us-east-1.on.aws":                  true,
		"123456789012.dkr.ecr.cn-north-1.amazonaws.com.cn":            true,
		"123456789012.dkr-ecr.cn-north-1.on.amazonwebservices.com.cn": true,
		"123456789012.dkr.ecr.eusc-de-east-1.amazonaws.eu":            true,
		"123456789012.dkr-ecr.eusc-de-east-1.on.amazonwebservices.eu": true,
		"123456789012.dkr.ecr.us-east-1.amazonaws.com.example.com":    false,
		"123456789012.dkr-ecr.us-east-1.on.aws.example.com":           false,
		"123456789012.dkr.ecr.us-east-1.amazonaws.com\n.example.com":  false,
		"x.123456789012.dkr.ecr.us-east-1.amazonaws.com":              false,
		"123456789012-dkr-ecr.us-east-1.elb.amazonaws.com":            false,
		"123456789012.dkr.ecr.a.us-east-1.elb.amazonaws.com":          false,
		"123456789012.dkr-ecr.lambda-url.us-east-1.on.aws":            false,
		"123456789012.dkr.ecr.us-east-1.on.aws":                       false,
		"123456789012xdkrxecr.us-east-1.amazonaws.com":                false,
		"12345.dkr.ecr.us-east-1.amazonaws.com":                       false,
		"dkr.ecr.example.com":                                         false,
		"public.ecr.aws":                                              false,
		"docker.io":                                                   false,
		"":                                                            false,
	} {
		if got := Serves(AWSECR, host); got != want {
			t.Errorf("Serves(AWSECR, %q) = %v, want %v", host, got, want)
		}
	}
}
