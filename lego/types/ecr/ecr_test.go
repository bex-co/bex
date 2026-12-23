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

package ecr

import "testing"

func TestIsHost(t *testing.T) {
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
		if got := IsHost(host); got != want {
			t.Errorf("IsHost(%q) = %v, want %v", host, got, want)
		}
	}
}
