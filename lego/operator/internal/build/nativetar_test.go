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

package build

import (
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
)

// Every native build's tar leaves an archive's owners out, and the image a
// service runs in does not say so (w8-routine/m1001). The line comes after the
// source copy: the build nodes' ready copy holds the steps before it, and a
// changed step there would make every build do them again.
func TestNativeBuildsTellTarToLeaveOwnersOut(t *testing.T) {
	check := func(name string, o Options) {
		t.Helper()
		df := nativeDockerfile(o)
		source := strings.Index(df, "\n"+nativeSourceCopyLine+"\n")
		arg := strings.Index(df, "\nARG TAR_OPTIONS=--no-same-owner\n")
		build := strings.Index(df, "\n"+nativeEnvRunMount)
		if source < 0 || arg < source || arg > build {
			t.Errorf("%s: the build command's tar would restore an archive's owners:\n%s", name, df)
		}
		if strings.Count(df, "TAR_OPTIONS") != 1 {
			t.Errorf("%s: TAR_OPTIONS outlives the build stage's ARG:\n%s", name, df)
		}
	}
	for runtime := range nativeToolchains {
		o := nativeOptions()
		o.Runtime = runtime
		check(runtime, o)
		o.StaticSite, o.StaticPublishPath, o.StartCommand = true, "dist", ""
		check(runtime+" static site", o)
	}
	o := nativeOptions()
	o.StaticSite, o.StaticPublishPath, o.Runtime, o.StartCommand = true, "dist", "", ""
	check("static site with no runtime of its own", o)
}

// A service that sets TAR_OPTIONS gets its own value in the build, an empty
// one included, whether the value is a literal or from a Secret.
func TestAServicesOwnTarOptionsWin(t *testing.T) {
	for _, value := range []string{"--totals", ""} {
		for _, literal := range []bool{true, false} {
			o := nativeOptions()
			o.BuildCommand = `printf '%s' "[$TAR_OPTIONS]"`
			vars := []corev1.EnvVar{{Name: "TAR_OPTIONS", Value: value}}
			o.BuildEnv = nil
			if literal {
				o.BuildEnv, vars = vars, nil
			}
			out, err := runNativeBuildShell(t, o, prepareNativeEnv(t, o, vars))
			if err != nil || string(out) != "["+value+"]" {
				t.Errorf("literal=%v: the command saw %q (%v), want the service's %q", literal, out, err, value)
			}
		}
	}
	o := nativeOptions()
	o.BuildEnv, o.BuildCommand = nil, `printf '%s' "[$TAR_OPTIONS]"`
	if out, err := runNativeBuildShell(t, o, prepareNativeEnv(t, o, nil)); err != nil || string(out) != "[--no-same-owner]" {
		t.Errorf("without a value of its own the command saw %q (%v)", out, err)
	}
}
