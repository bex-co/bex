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

package tiers

// Render's one-off job plan ids (render.com/docs/one-off-jobs, w6/m998). A
// job on a web service, private service or background worker takes a
// plan-srv-… id and a job on a cron job a plan-crn-… id; each names the
// compute rung of the same CPU and memory, as Render's table lists them:
// 0.5 CPU/512 MB, 1 CPU/2 GB, 2 CPU/4 GB, 4 CPU/8 GB, 4 CPU/16 GB, 8 CPU/32 GB.
// Render lists no job plan for Free.
type jobPlan struct{ id, tier string }

var (
	serviceJobPlans = []jobPlan{
		{"plan-srv-006", "starter"},
		{"plan-srv-008", "standard"},
		{"plan-srv-010", "pro"},
		{"plan-srv-011", "pro-plus"},
		{"plan-srv-013", "pro-max"},
		{"plan-srv-014", "pro-ultra"},
	}
	cronJobPlans = []jobPlan{
		{"plan-crn-003", "starter"},
		{"plan-crn-005", "standard"},
		{"plan-crn-007", "pro"},
		{"plan-crn-008", "pro-plus"},
	}
)

func jobPlans(cron bool) []jobPlan {
	if cron {
		return cronJobPlans
	}
	return serviceJobPlans
}

// JobPlanTier is the compute tier a one-off job plan id runs on, and whether
// it is a cron job's plan. ok is false for an id Render lists for neither.
func JobPlanTier(planID string) (tier string, cron, ok bool) {
	for _, c := range []bool{false, true} {
		for _, p := range jobPlans(c) {
			if p.id == planID {
				return p.tier, c, true
			}
		}
	}
	return "", false, false
}

// JobPlanID is the job plan id of the rung tier: what a job on a service of
// that plan runs on when it names none. ok is false when Render lists no job
// plan of that size for the service's kind.
func JobPlanID(tier string, cron bool) (string, bool) {
	for _, p := range jobPlans(cron) {
		if p.tier == tier {
			return p.id, true
		}
	}
	return "", false
}

// JobPlanIDs lists the job plan ids for a service's kind, smallest first.
func JobPlanIDs(cron bool) []string {
	plans := jobPlans(cron)
	out := make([]string, len(plans))
	for i, p := range plans {
		out[i] = p.id
	}
	return out
}
