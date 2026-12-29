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

package resourcemeta

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// The refusals below are Render's REST creates' answers to the fields they
// judge beside the region, in Render's words (read live 2026-12-25 with the
// reference account's Render CLI login, on bodies Render refuses before it
// writes, w6/m1169). Each repeats the value sent only when it is made of an
// id's characters (core.IDCharacters, ADR006), where Render repeats any
// value, and otherwise reads with the field's name alone. A list of values a
// field takes is Render's, in Render's order, less the values bex does not
// take, which the caller's takes reports.

// InvalidJSON is Render's service create's answer to a body field of the
// wrong JSON type (`name: 7`, a region that is no string), judged before
// every other field. bex answers a body that is not JSON the same way (w1/318).
func InvalidJSON() error { return core.BadRequestSentence("invalid JSON") }

// ServiceCreateOwnerRequired is Render's service create's answer to a body
// with no ownerId, or a blank one, judged before every field but a mistyped
// one.
func ServiceCreateOwnerRequired() error {
	return core.BadRequestSentence("ownerID is a required field")
}

// ServiceCreateOwnerError is Render's service create's answer to an ownerId it
// cannot find, judged before the plan: 400 `invalid ownerID: <id>. valid owner
// IDs can be found using the /v1/owners API.`
func ServiceCreateOwnerError(ownerID string) error {
	return core.BadRequestSentence(withListedValue("invalid ownerID", ownerID) + ". valid owner IDs can be found using the /v1/owners API.")
}

// renderServicePaidPlans is Render's service create's PaidPlans list. free,
// which Render's web service takes, is not in it.
var renderServicePaidPlans = []string{
	"starter", "standard", "pro", "pro_plus", "pro_max", "pro_ultra",
	"0.5c-512mb", "1c-2g", "2c-4g", "2c-8g", "2c-16g", "4c-8g", "4c-16g", "4c-32g",
	"8c-16g", "8c-32g", "8c-64g", "12c-24g", "12c-48g", "12c-96g",
}

// ServiceCreatePlanError is Render's service create's answer to a plan it does
// not know, judged after the owner and before autoDeploy and the type: 400
// `invalid plan: <p>. valid PaidPlans are [...]`.
func ServiceCreatePlanError(plan string, takes func(string) bool) error {
	return core.BadRequestSentence(withListedValue("invalid plan", plan) + ". valid PaidPlans are [" + taken(renderServicePaidPlans, takes) + "]")
}

// ServiceCreateAutoDeployError is Render's service create's answer to an
// autoDeploy other than yes or no, judged after the plan and before the type.
func ServiceCreateAutoDeployError(value string) error {
	return core.BadRequestSentence(withListedValue("invalid autoDeploy", value) + ". Valid values are: [yes, no]")
}

// renderServiceTypes is Render's service create's service types.
var renderServiceTypes = []string{"static_site", "web_service", "private_service", "background_worker", "cron_job", "workflow"}

// ServiceCreateTypeError is Render's service create's answer to a type it does
// not know, one left out or blank included (`invalid service type: . …`),
// judged after autoDeploy and before the region.
func ServiceCreateTypeError(serviceType string, takes func(string) bool) error {
	return core.BadRequestSentence(withListedValue("invalid service type", serviceType) + ". valid service types are: [" + taken(renderServiceTypes, takes) + "]")
}

// renderServiceRuntimes is Render's service create's runtimes.
var renderServiceRuntimes = []string{"docker", "elixir", "go", "node", "python", "ruby", "rust", "image"}

// ServiceCreateRuntimeError is Render's service create's answer to a runtime
// it does not know, one left out included (`invalid runtime: . …`), judged
// after the region and before a missing repo.
func ServiceCreateRuntimeError(runtime string, takes func(string) bool) error {
	return core.BadRequestSentence(withListedValue("invalid runtime", runtime) + ". valid runtimes are: [" + taken(renderServiceRuntimes, takes) + "]")
}

// ServiceCreateRepoRequired is Render's service create's answer to a native
// or Docker runtime or a static site with no repo: `repo is required when
// using runtime: node`, `repo is required when using service type:
// static_site`. using names a value bex already took.
func ServiceCreateRepoRequired(using string) error {
	return core.BadRequestSentence("repo is required when using " + using)
}

// ServiceCreateRepoInvalid is Render's service create's answer to a repo it
// does not take, judged where one left out is: `passed in repository URL is
// invalid or unfetchable: https://not-a-url. Accepted formats are: …` (read
// live 2026-12-27 and 2026-12-29, w6/436, w7/116). An empty one, one that is
// no URL, an SSH URL, another host's, and a page of a Git host that is no
// repository all answer it. Render reads a value with no scheme as an https
// URL. Its service update answers a repo so too (read live 2026-12-29, w7/126).
func ServiceCreateRepoInvalid(repo string) error {
	refusal := "passed in repository URL is invalid or unfetchable"
	switch {
	case repo == "":
		refusal += ": "
	case core.IDCharacters.MatchString(repo):
		refusal += ": https://" + repo
	}
	return core.BadRequestSentence(refusal + ". Accepted formats are: https://github.com/{namespace}/{repository}, https://gitlab.com/{namespace}/{repository}, https://bitbucket.org/{namespace}/{repository}, or https://cursor.com/codebase/{namespace}/{repository}. You may pass in a branch in the branch field.")
}

// ServiceCreateImageRequired is Render's service create's answer to the image
// runtime with no image.
func ServiceCreateImageRequired() error {
	return core.BadRequestSentence("image is required when using the image runtime")
}

// ServiceCreateEnvSpecificDetailsRequired is Render's service create's answer
// to a native runtime sent with no serviceDetails.envSpecificDetails, judged
// after the repo and before the env vars (read live 2026-12-29, w7/116).
func ServiceCreateEnvSpecificDetailsRequired() error {
	return core.BadRequestSentence("serviceDetails must include envSpecificDetails when creating non-static, non-docker services")
}

// ServiceCreateEnvKeyRequired is Render's service create's answer to an env
// var with an empty key, judged after a missing repo or image and before the
// environment (read live 2026-12-26, w6/425), and, in the same words, to a
// secret file with an empty name or none, judged after the disk and once the
// service is written, which stays with no deploy (read live 2026-12-29,
// w7/116).
func ServiceCreateEnvKeyRequired() error {
	return core.BadRequestSentence("empty environment variable key")
}

// ServiceCreateEnvKeyInvalid is Render's service create's answer to an env var
// key that breaks its rule (ServiceCreateTakesEnvKey), in the place of
// ServiceCreateEnvKeyRequired (read live 2026-12-27, w6/437).
func ServiceCreateEnvKeyInvalid() error {
	return core.BadRequestSentence("environment variable keys must consist of alphabetic characters, digits, '_', '-', or '.', must not start with a digit, and must not be a single '.'")
}

var renderEnvKey = regexp.MustCompile(`^[A-Za-z_.-][A-Za-z0-9_.-]*$`)

// ServiceCreateTakesEnvKey reports whether key keeps the rule
// ServiceCreateEnvKeyInvalid states, and is not a single "_", which Render
// refuses in the same words though they do not name it; "__", "_A" and "-" it
// takes (read live 2026-12-29, w7/116). bex's own rule (core.CheckEnvKey)
// takes "_" and a leading digit, and refuses a key that starts with ".." or is
// over 253 characters.
func ServiceCreateTakesEnvKey(key string) bool {
	return renderEnvKey.MatchString(key) && key != "." && key != "_"
}

// ServiceCreateInstancesNotPositive is Render's service create's answer to a
// numInstances below 1, judged after the environment and before the name.
func ServiceCreateInstancesNotPositive(n int32) error {
	return core.BadRequestSentence(fmt.Sprintf("numInstances is not positive: %d", n))
}

// ServiceCreateInstancesNotTaken is Render's service create's answer to a
// numInstances sent for a static site or a cron job, which run none, in the
// place of ServiceCreateInstancesNotPositive (read live 2026-12-27, w6/437).
// serviceType is a type bex already took.
func ServiceCreateInstancesNotTaken(serviceType string) error {
	return core.BadRequestSentence("numInstances is not a valid parameter for " + serviceType + "s")
}

// ServiceCreateNameRequired is Render's service create's answer to a name
// left out or sent empty, judged after the environment, the env vars and
// numInstances and before a disk. Every other name passes it, one of spaces,
// of 300 characters or with a tab included (read live 2026-12-27, w6/439).
func ServiceCreateNameRequired() error { return core.BadRequestSentence("Name must not be empty") }

// ServiceCreateNameInUse is Render's service create's answer to a name another
// service of the workspace has, judged before a secret file with no name (read
// live 2026-12-29, w7/116).
func ServiceCreateNameInUse(name string) error {
	return core.BadRequestSentence(nameInUseSentence(name))
}

func nameInUseSentence(name string) string { return "name: (" + name + ") already in use" }

// RESTNameInUse is err with the refusal of a name in use in Render's words, any
// other err as it is: 409 `name: (<name>) already in use`, its answer to a
// service's rename and to a Postgres's or Key Value's create under the exact
// name another has (read live 2026-12-28, w6/465). A service's create answers
// 400 instead (ServiceCreateNameInUse).
func RESTNameInUse(err error) error {
	var inUse *core.NameInUseError
	if errors.As(err, &inUse) {
		return core.ConflictSentence(nameInUseSentence(inUse.Name))
	}
	return err
}

// ServiceCreateInstancesOverLimit is Render's service create's answer to a
// numInstances above its limit, judged with the name (ServiceCreateRefusals).
func ServiceCreateInstancesOverLimit() error {
	return core.BadRequestSentence("Limit exceeded: Please contact Support to unlock the full scaling capabilities for your workspace.")
}

// ServiceCreateDiskNotScalable is Render's service create's answer to a disk
// beside a numInstances above 1, alone and before the name, whatever else is
// wrong with the disk (read live 2026-12-27 and 2026-12-29, w6/m1173, w7/116).
func ServiceCreateDiskNotScalable() error {
	return core.BadRequestSentence("Scalable disk-backed services early access feature must be enabled to enable scaling for services with a disk.")
}

// ServiceCreateDiskMountPathError is Render's service create's answer to a
// disk whose mount path is not absolute, judged after the name and before the
// secret files, in one step with the size (ServiceCreateRefusals; read live
// 2026-12-25 to 2026-12-29, w6/m1169, w6/439, w7/116).
func ServiceCreateDiskMountPathError(path string) error {
	return core.BadRequestSentence(withListedValue("MountPath must have leading slash", path))
}

// RenderMaxDiskSizeGB is the largest disk Render's service create takes. bex's
// own is smaller, and a size between the two is bex's to refuse.
const RenderMaxDiskSizeGB = 6000

// ServiceCreateDiskSizeError is Render's service create's answer to a disk
// below 1 GB or above RenderMaxDiskSizeGB, beside
// ServiceCreateDiskMountPathError: `Size (0) must but between 1 and 6000`,
// with bex's largest size for Render's.
func ServiceCreateDiskSizeError(sizeGB, largest int32) error {
	return core.BadRequestSentence(fmt.Sprintf("Size (%d) must but between 1 and %d", sizeGB, largest))
}

// ServiceCreateRefusals is how Render's service create answers what it judges
// in one step, a missing name and a numInstances above its limit: one refusal
// alone in its own words, two as a list, and nil for none (read live
// 2026-12-25 and 2026-12-27, w6/m1169, w6/m1173). The limit was read beside a
// missing name only; that it answers alone as the name does is an inference.
func ServiceCreateRefusals(refusals ...error) error {
	switch len(refusals) {
	case 0:
		return nil
	case 1:
		return refusals[0]
	}
	list := fmt.Sprintf("%d errors occurred:\n", len(refusals))
	for _, refusal := range refusals {
		list += "\t* " + refusal.Error() + "\n"
	}
	return core.BadRequestSentence(list + "\n")
}

// DatastoreOwnerNotFound is Render's Postgres and Key Value creates' answer
// to an ownerId they cannot find: 404 `not found`. The Postgres create answers
// one left out or blank so too, before every field; the Key Value create
// judges one it cannot find after persistenceMode.
func DatastoreOwnerNotFound() error { return core.NotFoundSentence("not found") }

// KeyValueCreateOwnerRequired is Render's Key Value create's answer to a body
// with no ownerId, or a blank one, judged after the name and before the plan.
func KeyValueCreateOwnerRequired() error { return core.BadRequestSentence("ownerId is required") }

// DatastoreNameRequired is Render's Postgres and Key Value creates' answer to
// a name left out or sent empty. Every other name passes, as on the service
// create (ServiceCreateNameRequired).
func DatastoreNameRequired() error { return core.BadRequestSentence("name is required") }

// RESTDatastoreAllowList is core.ValidateAllowList with its refusal of an
// entry whose cidrBlock does not parse in the words of Render's REST Postgres
// and Key Value creates: 400 `invalid ip allow list ("<cidr>" is an invalid
// CIDR)`, or, for a value not made of an id's characters, the entry's field,
// `invalid ip allow list (ipAllowList[0].cidrBlock is an invalid CIDR)`. A
// list too long keeps bex's refusal. The Postgres create judges it after the
// plan, the Key Value create before maxmemoryPolicy.
func RESTDatastoreAllowList(entries []core.IPAllowListEntry) error {
	err := core.ValidateAllowList(entries)
	index, ok := core.RefusedAllowListEntry(err)
	if !ok {
		return err
	}
	subject := fmt.Sprintf("ipAllowList[%d].cidrBlock", index)
	if cidr := entries[index].CIDRBlock; core.IDCharacters.MatchString(cidr) {
		subject = `"` + cidr + `"`
	}
	return core.BadRequestSentence("invalid ip allow list (" + subject + " is an invalid CIDR)")
}

// PostgresVersionRequired is Render's Postgres create's answer to a body with
// no version, a null or blank one included, judged after the name and before
// the plan and the allow list (read live 2026-12-26, w6/424).
func PostgresVersionRequired() error { return core.BadRequestSentence("version is required") }

// PostgresVersionError is Render's Postgres create's answer to a version it
// does not take, judged after the name and before the plan and the allow list
// (read live 2026-12-26, w6/424).
func PostgresVersionError(version string) error {
	return core.BadRequestSentence(withListedValue("invalid Postgres major version", version))
}

// renderPostgresPlans is Render's Postgres create's PostgresPlans list.
var renderPostgresPlans = []string{
	"free", "starter", "standard", "pro", "pro_plus", "custom",
	"basic_256mb", "basic_1gb", "basic_4gb",
	"pro_4gb", "pro_8gb", "pro_16gb", "pro_32gb", "pro_64gb", "pro_128gb", "pro_192gb", "pro_256gb", "pro_384gb", "pro_512gb",
	"accelerated_16gb", "accelerated_32gb", "accelerated_64gb", "accelerated_128gb", "accelerated_256gb",
	"accelerated_384gb", "accelerated_512gb", "accelerated_768gb", "accelerated_1024gb",
	"0.1c-256mb", "0.5c-1g", "1c-2g", "1c-4g", "2c-4g", "2c-8g", "2c-16g", "4c-16g", "4c-32g",
	"8c-32g", "8c-64g", "16c-64g", "16c-128g", "32c-128g", "32c-256g", "48c-192g", "48c-384g",
	"64c-256g", "64c-512g", "96c-384g", "96c-768g", "128c-512g", "128c-1024g",
}

// PostgresPlanError is Render's Postgres create's answer to a plan it does not
// know, judged after the version and before the allow list and the region:
// 400 `unknown plan "<p>". valid PostgresPlans are [...]`.
func PostgresPlanError(plan string, takes func(string) bool) error {
	return datastorePlanError(plan, "PostgresPlans", renderPostgresPlans, takes)
}

// renderKeyValuePlans is Render's Key Value create's RedisPlans list.
var renderKeyValuePlans = []string{"free", "starter", "standard", "pro", "pro_plus", "custom", "256mb", "1g", "5g", "10g", "20g", "40g"}

// KeyValuePlanError is Render's Key Value create's answer to a plan it does
// not know, judged after the name and before the allow list: 400 `unknown
// plan "<p>". valid RedisPlans are [...]`.
func KeyValuePlanError(plan string, takes func(string) bool) error {
	return datastorePlanError(plan, "RedisPlans", renderKeyValuePlans, takes)
}

func datastorePlanError(plan, list string, plans []string, takes func(string) bool) error {
	return core.BadRequestSentence(quotedValue("unknown plan", plan) + ". valid " + list + " are [" + taken(plans, takes) + "]")
}

// KeyValueMaxmemoryPolicyError is Render's Key Value create's answer to a
// maxmemoryPolicy it does not know, judged after the allow list and before
// persistenceMode: 400 `invalid max memory policy "<v>"`.
func KeyValueMaxmemoryPolicyError(policy string) error {
	return core.BadRequestSentence(quotedValue("invalid max memory policy", policy))
}

// KeyValuePersistenceModeError is Render's Key Value create's answer to a
// persistenceMode it does not know, judged after maxmemoryPolicy and before
// the region: 400 `invalid persistence mode "<v>"`.
func KeyValuePersistenceModeError(mode string) error {
	return core.BadRequestSentence(quotedValue("invalid persistence mode", mode))
}

// quotedValue is withListedValue for a sentence that quotes the value:
// `<sentence> "<value>"`.
func quotedValue(sentence, value string) string {
	if core.IDCharacters.MatchString(value) {
		return sentence + ` "` + value + `"`
	}
	return sentence
}

// taken is the values takes reports, joined as Render lists them.
func taken(values []string, takes func(string) bool) string {
	kept := make([]string, 0, len(values))
	for _, value := range values {
		if takes(value) {
			kept = append(kept, value)
		}
	}
	return strings.Join(kept, ", ")
}
