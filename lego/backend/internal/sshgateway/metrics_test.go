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

package sshgateway

import (
	"slices"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestMetricsUseOnlyBoundedPrivacySafeLabels(t *testing.T) {
	registry := prometheus.NewRegistry()
	metrics := NewMetrics(registry)
	metrics.Handshake("established")
	metrics.Authentication("accepted")
	metrics.SessionStarted()
	metrics.SessionEnded("completed", 2*time.Second)
	metrics.LimitRejected("identity")
	metrics.ChannelOpened()
	metrics.ChannelClosed()
	metrics.Reauthorization("accepted")
	metrics.TwoFactorRefusal("not_enrolled")
	metrics.GitProxyUpstreamFailure("refused")
	metrics.SandboxBrokerRequest("transparent", "injected")
	metrics.SandboxBrokerOverlap()
	metrics.SandboxBrokerLookupDuration(10 * time.Millisecond)
	metrics.SandboxBrokerCache(true)
	metrics.ModelRequestBody(1)
	metrics.ModelCallStarted(1)()

	families, err := registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"bex_ssh_gateway_active_channels",
		"bex_ssh_gateway_active_sandbox_streams",
		"bex_ssh_gateway_active_sessions",
		"bex_ssh_gateway_authentications_total",
		"bex_ssh_gateway_channel_reauthorizations_total",
		"bex_ssh_gateway_channel_requests_total",
		"bex_ssh_gateway_channels_total",
		"bex_ssh_gateway_drain_buffered_bytes",
		"bex_ssh_gateway_drain_fallback_writes_total",
		"bex_ssh_gateway_exec_streams_total",
		"bex_ssh_gateway_forwarded_bytes_total",
		"bex_ssh_gateway_forwarded_channels_total",
		"bex_ssh_gateway_git_proxy_upstream_failures_total",
		"bex_ssh_gateway_handshakes_total",
		"bex_ssh_gateway_limit_rejections_total",
		"bex_ssh_gateway_model_proxy_calls_in_flight",
		"bex_ssh_gateway_model_proxy_request_body_bytes",
		"bex_ssh_gateway_model_proxy_sandbox_calls_in_flight",
		"bex_ssh_gateway_model_proxy_usage_reports_total",
		"bex_ssh_gateway_sandbox_broker_cache_total",
		"bex_ssh_gateway_sandbox_broker_lookup_duration_seconds",
		"bex_ssh_gateway_sandbox_broker_overlaps_total",
		"bex_ssh_gateway_sandbox_broker_requests_total",
		"bex_ssh_gateway_session_duration_seconds",
		"bex_ssh_gateway_sessions_total",
		"bex_ssh_gateway_sftp_bytes_total",
		"bex_ssh_gateway_two_factor_refusals_total",
	}
	got := make([]string, 0, len(families))
	for _, family := range families {
		got = append(got, family.GetName())
		for _, metric := range family.Metric {
			for _, label := range metric.Label {
				if label.GetName() != "result" && label.GetName() != "scope" && label.GetName() != "cause" && label.GetName() != "outcome" && label.GetName() != "pool" && label.GetName() != "transport" &&
					label.GetName() != "kind" && label.GetName() != "direction" && label.GetName() != "entry" {
					t.Fatalf("metric %s has privacy-unsafe/unbounded label %q", family.GetName(), label.GetName())
				}
			}
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("metric families = %v, want %v", got, want)
	}
}

// The results PlatformModelUsageUnread fires on exist at 0 from the start, so
// the first one a replica counts is an increase Prometheus can see.
func TestModelUsageLossResultsStartAtZero(t *testing.T) {
	metrics := NewMetrics(prometheus.NewRegistry())
	if got := testutil.CollectAndCount(metrics.modelUsage); got != 3 {
		t.Fatalf("%d usage-report series before any report, want 3", got)
	}
	for _, result := range []string{"unparsed", "dropped_queue_full", "dropped_failed"} {
		if got := testutil.ToFloat64(metrics.modelUsage.WithLabelValues(result)); got != 0 {
			t.Fatalf("%s starts at %v, want 0", result, got)
		}
	}
}
