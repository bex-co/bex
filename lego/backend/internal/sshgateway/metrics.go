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
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Metrics exposes only bounded operational labels. Subjects, service ids,
// instance ids, remote addresses, commands, and terminal content are
// deliberately absent so observability cannot become a second audit stream.
type Metrics struct {
	handshakes                 *prometheus.CounterVec
	authentications            *prometheus.CounterVec
	activeSessions             prometheus.Gauge
	activeSandboxStreams       *prometheus.GaugeVec
	detachedStreams            *prometheus.CounterVec
	sessions                   *prometheus.CounterVec
	durations                  *prometheus.HistogramVec
	limitRejections            *prometheus.CounterVec
	channels                   prometheus.Counter
	activeChannels             prometheus.Gauge
	reauths                    *prometheus.CounterVec
	sessionWakes               *prometheus.CounterVec
	webShellWakes              *prometheus.CounterVec
	twoFactor                  *prometheus.CounterVec
	gitUpstream                *prometheus.CounterVec
	modelUsage                 *prometheus.CounterVec
	modelBodyBytes             prometheus.Histogram
	modelSandboxCalls          prometheus.Histogram
	modelCalls                 prometheus.Gauge
	egressConns                *prometheus.CounterVec
	egressBytes                *prometheus.CounterVec
	sandboxBrokerRequests      *prometheus.CounterVec
	sandboxBrokerOverlaps      prometheus.Counter
	sandboxBrokerLookupSeconds prometheus.Histogram
	sandboxBrokerCache         *prometheus.CounterVec
	drainBuffered              prometheus.Gauge
	drainFallbacks             prometheus.Counter
	execStreams                *prometheus.CounterVec
	channelRequests            *prometheus.CounterVec
	sftpBytes                  *prometheus.CounterVec
	forwardedChannels          *prometheus.CounterVec
	forwardedBytes             *prometheus.CounterVec
}

// The kinds of request a native SSH session channel serves, the bounded
// label of channel_requests_total (w6/m996): an interactive shell, a command,
// a command in the legacy SCP protocol (`scp -O` sends `scp -t`/`-f`), and
// the `sftp` subsystem, which `scp -s`, `scp` and `sftp` open.
const (
	RequestShell = "shell"
	RequestExec  = "exec"
	RequestSCP   = "scp"
	RequestSFTP  = "sftp"
)

var channelRequestKinds = []string{RequestShell, RequestExec, RequestSCP, RequestSFTP}

// The results of a native SSH `direct-tcpip` channel, which `ssh -L` opens
// (w6/m997), the bounded label of forwarded_channels_total: opened, refused by
// a limit, refused for a malformed destination, refused because the instance
// could not connect to the destination, or refused because the instance runs
// a release from before forwarding.
const (
	ForwardOpened        = "opened"
	ForwardLimit         = "limit"
	ForwardInvalid       = "invalid"
	ForwardConnectFailed = "connect_failed"
	ForwardHelperMissing = "helper_missing"
)

var forwardedChannelResults = []string{ForwardOpened, ForwardLimit, ForwardInvalid, ForwardConnectFailed, ForwardHelperMissing}

// modelUsageAlertResults are the model_proxy_usage_reports_total results
// PlatformModelUsageUnread fires on. They start at 0, so that the first one a
// replica counts is an increase.
var modelUsageAlertResults = []string{"unparsed", "dropped_queue_full", "dropped_failed"}

func NewMetrics(registerer prometheus.Registerer) *Metrics {
	m := &Metrics{
		// Pre-authentication transport outcome. "established" means the SSH
		// version exchange + key exchange completed and the connection reached
		// authentication; "failed" means it never did (a malformed handshake, an
		// un-stripped PROXY header, or the peer hanging up before KEXINIT). An
		// infrastructure fault that kills the handshake for everyone — the w6/m132
		// regression — turns "failed" into ~100% of this counter while
		// authentications_total stays flat, so a dead edge is loud and is
		// distinguishable from an authorization refusal (which fails AFTER the
		// handshake, in authentications_total). It carries no subject, address, or
		// cause, so ADR035:106's non-disclosure of AUTHENTICATION causes is intact.
		handshakes: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "handshakes_total",
			Help: "Pre-authentication SSH handshakes by bounded transport result.",
		}, []string{"result"}),
		authentications: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "authentications_total",
			Help: "Completed SSH public-key authentication attempts by bounded result.",
		}, []string{"result"}),
		activeSessions: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "active_sessions",
			Help: "Native SSH connections, web shells and agent attach streams currently held by the gateway: how close it is to BEX_SSH_MAX_SESSIONS.",
		}),
		// w22/m623: sandbox exec and file streams hold SandboxStreamLimits, not
		// the session limiter, so they have a gauge of their own.
		activeSandboxStreams: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "active_sandbox_streams",
			Help: "Sandbox exec and file streams currently held by the gateway, by pool: caller (BEX_SANDBOX_MAX_STREAMS), platform, bex-api's own (BEX_SANDBOX_MAX_PLATFORM_STREAMS), or detached, execs read on after their client left (BEX_SANDBOX_MAX_DETACHED_STREAMS).",
		}, []string{"pool"}),
		// w1/223: how the execs read on after their client left ended.
		detachedStreams: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "detached_sandbox_streams_total",
			Help: "Sandbox exec streams the gateway read on after their client left, by how they ended: completed (the command ended), revoked, timed_out (BEX_SSH_SESSION_TIMEOUT) or failed.",
		}, []string{"result"}),
		sessions: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "sessions_total",
			Help: "SSH connections completed by bounded result.",
		}, []string{"result"}),
		durations: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "session_duration_seconds",
			Help:    "Duration of authenticated SSH connections by bounded result.",
			Buckets: prometheus.ExponentialBuckets(1, 4, 8),
		}, []string{"result"}),
		limitRejections: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "limit_rejections_total",
			Help: "Connections and streams refused by a concurrency limit, by scope: global and identity (BEX_SSH_MAX_SESSIONS[_PER_IDENTITY]), sandbox_global and sandbox_identity (BEX_SANDBOX_MAX_STREAMS[_PER_IDENTITY]), sandbox_platform_global and sandbox_platform_identity (BEX_SANDBOX_MAX_PLATFORM_STREAMS[_PER_KEY]), sandbox_detached (BEX_SANDBOX_MAX_DETACHED_STREAMS: an exec whose client left was ended, not read on), channel_*, listener_*, sandbox_broker_* and sandbox_broker_transparent_* (the credential broker's two entries: a sandbox's connections, its workspace's or the replica's), sandbox_broker_memory_* (what those connections may hold in memory: one was offered HTTP/1.1 only, or a message's headers or an upload found no room), archive_index_*, and model_* (a model call over the request-body cap, the gateway's or its sandbox's calls at once, or its session's or workspace's request budget).",
		}, []string{"scope"}),
		channels: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "channels_total",
			Help: "Session channels accepted on multi-channel (agent-session sandbox) connections.",
		}),
		activeChannels: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "active_channels",
			Help: "Session channels (pods/exec streams) currently held open by the gateway, single- and multi-channel paths alike.",
		}),
		reauths: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "channel_reauthorizations_total",
			Help: "Native SSH reassertions of the transport-auth-time key + target authorization (codex round-8 #5), at each channel open and revalidation tick, by bounded result: accepted, rejected (a definite no), or unavailable (no answer; a live session retries it, w6/147).",
		}, []string{"result"}),
		sessionWakes: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "session_wakes_total",
			Help: "Native SSH logins into an agent session whose sandbox was closed or starting (w10/m597), once each, by bounded result: refused (the caller may not start it), refused_start (bex-api refused the start: admission, or the session's state), unavailable (no answer from bex-api; the login got the banner), opened (the sandbox came up), no_sandbox (the start ended without one), timed_out (the start's ceiling passed), abandoned (the connection, its authorization or the gateway ended first). No session, workspace or subject label.",
		}, []string{"result"}),
		webShellWakes: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "web_shell_wakes_total",
			Help: "Agent-session Terminals (web shells, w10/m615) that waited for the sandbox bex-api's mint started, or found that start already ended, once each, by bounded result: opened (the sandbox came up), no_sandbox (the start ended without one, or the session was canceled or archived meanwhile), timed_out (the start's ceiling passed), abandoned (the browser, the subject's access, the key's grant, the Terminal's cap or the gateway ended first). No session, workspace or subject label.",
		}, []string{"result"}),
		twoFactor: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "two_factor_refusals_total",
			Help: "Gateway authorizations (native SSH, web shell, agent attach, sandbox exec and files) refused by a workspace's login requirements, by bounded result: not_enrolled (two-factor), not_google (Google login, w7/m465), or unavailable (bex-api could not answer, failed closed). No workspace or subject label.",
		}, []string{"result"}),
		gitUpstream: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "git_proxy_upstream_failures_total",
			Help: "Agent-session Git smart-HTTP exchanges that were admitted and authorized but failed on the gateway->forge hop, by bounded cause.",
		}, []string{"cause"}),
		modelUsage: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "model_proxy_usage_reports_total",
			Help: "Platform model route token-usage reports (w10/m14) by bounded result: reported, retried, looked_up, estimated, unparsed, dropped_queue_full, dropped_failed.",
		}, []string{"result"}),
		// w36/043: how near model calls come to the model proxy's limits. No
		// model label: on a workspace's own key the sandbox names the model.
		modelBodyBytes: prometheus.NewHistogram(prometheus.HistogramOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "model_proxy_request_body_bytes",
			Help: "Size of the model calls' request bodies, those refused for their size included (at the length they declare, or just past the cap when they declare none).",
			// 64 KiB to 32 MiB, Anthropic's own limit, with the 4 MiB cap between.
			Buckets: prometheus.ExponentialBuckets(64<<10, 2, 10),
		}),
		modelSandboxCalls: prometheus.NewHistogram(prometheus.HistogramOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "model_proxy_sandbox_calls_in_flight",
			Help:    "Model calls the calling sandbox had in flight on this replica as each call was admitted, that call included. Its cap is BEX_AGENT_MODEL_MAX_CONNS_PER_POD.",
			Buckets: []float64{1, 2, 3, 4, 6, 8, 16},
		}),
		modelCalls: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "model_proxy_calls_in_flight",
			Help: "Model calls this replica currently holds: how close it is to BEX_AGENT_MODEL_MAX_CONNS.",
		}),
		egressConns: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "egress_proxy_connections_total",
			Help: "Agent-session egress proxy requests (w10/m19) by bounded result: allowed, or the refusal reason (provider, private, port, tier, sni, dns, dial, budget, ...). No host, URL or session label.",
		}, []string{"result"}),
		egressBytes: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "egress_proxy_bytes_total",
			Help: "Bytes relayed by the agent-session egress proxy, by direction (upstream = sandbox to internet, downstream = internet to sandbox).",
		}, []string{"direction"}),
		sandboxBrokerRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "sandbox_broker_requests_total",
			Help: "Sandbox credential broker requests (w2/m534) by entry (proxy: a client that honors HTTPS_PROXY; transparent: a TCP 443 connection Cilium's Envoy redirected, w4/m1208) and closed outcome: injected, passthrough, denied, or error. Zero host, path, secret, or sandbox labels.",
		}, []string{"entry", "outcome"}),
		sandboxBrokerOverlaps: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "sandbox_broker_overlaps_total",
			Help: "Sandbox credential broker requests where multiple enabled credentials matched and the earliest-created one was injected.",
		}),
		sandboxBrokerLookupSeconds: prometheus.NewHistogram(prometheus.HistogramOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "sandbox_broker_lookup_duration_seconds",
			Help:    "Latency of gateway->bex-api internal sandbox credential broker lookups.",
			Buckets: prometheus.DefBuckets,
		}),
		sandboxBrokerCache: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "sandbox_broker_cache_total",
			Help: "Sandbox credential broker lookup cache accesses by result: hit or miss.",
		}, []string{"result"}),
		// w6/101: the exec drain buffer (w6/099) holding output read ahead of
		// a slow SSH client, and the writes that went straight through because
		// the process-wide budget was spent, which is when kube-apiserver's
		// slow-reader tail loss can return.
		drainBuffered: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "drain_buffered_bytes",
			Help: "Exec output bytes the gateway currently holds ahead of slow SSH clients, process-wide.",
		}),
		drainFallbacks: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "drain_fallback_writes_total",
			Help: "Exec output writes forwarded unbuffered because the process-wide drain budget was spent.",
		}),
		// w22/036: a held SPDY stream costs about five times a WebSocket one,
		// so a stream that fell back to SPDY is counted where it shows.
		execStreams: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "exec_streams_total",
			Help: "pods/exec streams ended, by the transport that carried them: websocket, or spdy when kube-apiserver refused the WebSocket upgrade.",
		}, []string{"transport"}),
		// w6/m996: file transfer into a running service rides the same
		// session channels as a shell, so the kind tells them apart.
		channelRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "channel_requests_total",
			Help: "Native SSH session channel requests accepted, by kind: shell (an interactive shell), exec (a command), scp (a command in the legacy SCP protocol, scp -O) or sftp (the sftp subsystem, which scp and sftp open).",
		}, []string{"kind"}),
		sftpBytes: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "sftp_bytes_total",
			Help: "SFTP protocol bytes carried by native SSH sftp subsystems, by direction: to_instance (from the client) or from_instance (to the client).",
		}, []string{"direction"}),
		// w6/m997: `ssh -L` into a running service. Each forwarded connection
		// is its own channel and pods/exec stream; the destination is in the
		// gateway's log, never a label.
		forwardedChannels: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "forwarded_channels_total",
			Help: "Native SSH direct-tcpip channels (ssh -L) into service instances, by result: opened, limit (the per-connection cap BEX_SSH_MAX_FORWARDS_PER_CONN or a channel limit), invalid (a malformed destination), connect_failed (the instance could not connect to the destination) or helper_missing (the instance runs a release from before forwarding).",
		}, []string{"result"}),
		forwardedBytes: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "ssh_gateway", Name: "forwarded_bytes_total",
			Help: "Bytes carried by native SSH direct-tcpip channels (ssh -L), by direction: to_instance (from the client) or from_instance (to the client).",
		}, []string{"direction"}),
	}
	for _, kind := range channelRequestKinds {
		m.channelRequests.WithLabelValues(kind)
	}
	for _, direction := range []string{"to_instance", "from_instance"} {
		m.sftpBytes.WithLabelValues(direction)
		m.forwardedBytes.WithLabelValues(direction)
	}
	for _, result := range forwardedChannelResults {
		m.forwardedChannels.WithLabelValues(result)
	}
	for _, result := range modelUsageAlertResults {
		m.modelUsage.WithLabelValues(result)
	}
	for _, pool := range []string{sandboxPoolCaller, sandboxPoolPlatform, sandboxPoolDetached} {
		m.activeSandboxStreams.WithLabelValues(pool)
	}
	for _, transport := range []string{ExecTransportWebSocket, ExecTransportSPDY} {
		m.execStreams.WithLabelValues(transport)
	}
	registerer.MustRegister(m.handshakes, m.authentications, m.activeSessions, m.activeSandboxStreams, m.detachedStreams, m.sessions, m.durations, m.limitRejections, m.channels, m.activeChannels, m.reauths, m.sessionWakes, m.webShellWakes, m.twoFactor, m.gitUpstream, m.modelUsage, m.modelBodyBytes, m.modelSandboxCalls, m.modelCalls, m.egressConns, m.egressBytes, m.sandboxBrokerRequests, m.sandboxBrokerOverlaps, m.sandboxBrokerLookupSeconds, m.sandboxBrokerCache, m.drainBuffered, m.drainFallbacks, m.execStreams, m.channelRequests, m.sftpBytes, m.forwardedChannels, m.forwardedBytes)
	return m
}

// Handshake records one pre-authentication transport outcome ("established" /
// "failed"). "failed" is the honest, content-free signal that a connection
// never reached authentication — the loud, distinguishable pre-auth failure
// w6/m132 needed and that ADR035:106 does not govern (it covers only causes
// AFTER authentication begins).
func (m *Metrics) Handshake(result string) {
	if m != nil {
		m.handshakes.WithLabelValues(result).Inc()
	}
}

func (m *Metrics) Authentication(result string) {
	if m != nil {
		m.authentications.WithLabelValues(result).Inc()
	}
}

func (m *Metrics) SessionStarted() {
	if m != nil {
		m.activeSessions.Inc()
	}
}

func (m *Metrics) SessionEnded(result string, elapsed time.Duration) {
	if m != nil {
		m.activeSessions.Dec()
		m.sessionCompleted(result, elapsed)
	}
}

func (m *Metrics) sessionCompleted(result string, elapsed time.Duration) {
	m.sessions.WithLabelValues(result).Inc()
	m.durations.WithLabelValues(result).Observe(elapsed.Seconds())
}

// sandboxStreamStarted and sandboxStreamEnded bracket one sandbox exec or file
// stream's slot in pool (SandboxStreamLimits.Admit). The stream counts in
// sessions_total and session_duration_seconds as before, and in the sandbox
// gauge, not active_sessions.
func (m *Metrics) sandboxStreamStarted(pool string) {
	if m != nil {
		m.activeSandboxStreams.WithLabelValues(pool).Inc()
	}
}

func (m *Metrics) sandboxStreamEnded(pool, result string, elapsed time.Duration) {
	if m != nil {
		m.activeSandboxStreams.WithLabelValues(pool).Dec()
		m.sessionCompleted(result, elapsed)
	}
}

// detachedStreamEnded ends a detached exec stream's slot
// (SandboxStreamLimits.Detach). Its session was already counted when its
// client left, so it counts only here.
func (m *Metrics) detachedStreamEnded(result string) {
	if m != nil {
		m.activeSandboxStreams.WithLabelValues(sandboxPoolDetached).Dec()
		m.detachedStreams.WithLabelValues(result).Inc()
	}
}

// SessionWake records how one login into an agent session with no sandbox to
// open ended (w10/m597): a refusal at login, or its wait's outcome.
func (m *Metrics) SessionWake(result string) {
	if m != nil {
		m.sessionWakes.WithLabelValues(result).Inc()
	}
}

// WebShellWake records how one agent-session Terminal's wait for its
// sandbox ended (w10/m615).
func (m *Metrics) WebShellWake(result string) {
	if m != nil {
		m.webShellWakes.WithLabelValues(result).Inc()
	}
}

func (m *Metrics) LimitRejected(scope string) {
	if m != nil {
		m.limitRejections.WithLabelValues(scope).Inc()
	}
}

func (m *Metrics) ChannelOpened() {
	if m != nil {
		m.channels.Inc()
		m.activeChannels.Inc()
	}
}

// ChannelClosed pairs with ChannelOpened once the channel's exec stream ends.
func (m *Metrics) ChannelClosed() {
	if m != nil {
		m.activeChannels.Dec()
	}
}

// Reauthorization records one reassertion outcome ("accepted", "rejected" or
// "unavailable") — the transport may live for hours, so each channel and each
// revalidation tick re-checks the key and the authorization that admitted the
// transport (codex round-8 #5).
func (m *Metrics) Reauthorization(result string) {
	if m != nil {
		m.reauths.WithLabelValues(result).Inc()
	}
}

// The refusal results of the gateway's workspace login-requirements check, the
// whole vocabulary of the two_factor_refusals_total result label.
const (
	twoFactorNotEnrolled    = "not_enrolled"
	twoFactorNotGoogle      = "not_google"
	twoFactorNotLoginMethod = "not_login_method"
	twoFactorUnavailable    = "unavailable"
)

// TwoFactorRefusal records one authorization the gateway refused because of a
// workspace's login requirements: twoFactorNotEnrolled for a member with no
// second factor, twoFactorNotGoogle for one not signed in with Google (or a
// key not created so), twoFactorNotLoginMethod for one whose sign-in is not
// one of an org's login methods that include email and password (w1/m792),
// twoFactorUnavailable when bex-api could not answer (failed closed).
func (m *Metrics) TwoFactorRefusal(result string) {
	if m != nil {
		m.twoFactor.WithLabelValues(result).Inc()
	}
}

// GitProxyUpstreamFailure records one agent-session Git smart-HTTP exchange
// that passed admission and authorization but failed on the gateway→forge hop,
// by bounded cause ("mint" / "request" / "network" / "refused" /
// "response_cap" / "stream"). The sandbox
// deliberately sees only an undifferentiated 502 (upstream error bodies are
// never reflected), so this counter plus the paired gateway log line is where
// a broken upstream becomes loud (w5/m82).
func (m *Metrics) GitProxyUpstreamFailure(cause string) {
	if m != nil {
		m.gitUpstream.WithLabelValues(cause).Inc()
	}
}

// ModelUsageReport records one platform model route usage-report outcome
// (w10/m14 t003). unparsed is a relayed response without usage the meter could
// read: one the provider completed is settled like a stopped one (looked_up or
// estimated), one it broke off or failed is not charged (ADR091 D2.4). A
// dropped_* count is a report that never reached bex-api. Both alert
// (PlatformModelUsageUnread).
func (m *Metrics) ModelUsageReport(result string) {
	if m != nil {
		m.modelUsage.WithLabelValues(result).Inc()
	}
}

// ModelRequestBody records the size of one model call's request body (w36/043).
func (m *Metrics) ModelRequestBody(bytes int64) {
	if m != nil {
		m.modelBodyBytes.Observe(float64(bytes))
	}
}

// ModelCallStarted records one admitted model call and how many its sandbox
// then has in flight, that one included (w36/043). The result records its end.
func (m *Metrics) ModelCallStarted(sandboxCalls int) (end func()) {
	if m == nil {
		return func() {}
	}
	m.modelSandboxCalls.Observe(float64(sandboxCalls))
	m.modelCalls.Inc()
	return m.modelCalls.Dec
}

// EgressProxyConnection records one egress proxy request outcome (w10/m19):
// "allowed" or a bounded refusal reason. Hosts and URLs never become labels.
func (m *Metrics) EgressProxyConnection(result string) {
	if m != nil {
		m.egressConns.WithLabelValues(result).Inc()
	}
}

// EgressProxyBytes adds n relayed bytes in direction ("upstream" sandbox to
// internet, "downstream" internet to sandbox).
func (m *Metrics) EgressProxyBytes(direction string, n int64) {
	if m != nil && n > 0 {
		m.egressBytes.WithLabelValues(direction).Add(float64(n))
	}
}

// SandboxBrokerRequest records one sandbox credential broker outcome
// ("injected", "passthrough", "denied", or "error") on its entry ("proxy" or
// "transparent"). Closed labels only.
func (m *Metrics) SandboxBrokerRequest(entry, outcome string) {
	if m != nil {
		m.sandboxBrokerRequests.WithLabelValues(entry, outcome).Inc()
	}
}

// SandboxBrokerOverlap counts one request where multiple enabled group
// credentials matched and deterministic tie-breaking selected one winner.
func (m *Metrics) SandboxBrokerOverlap() {
	if m != nil {
		m.sandboxBrokerOverlaps.Inc()
	}
}

// SandboxBrokerLookupDuration observes one bex-api internal broker lookup.
func (m *Metrics) SandboxBrokerLookupDuration(d time.Duration) {
	if m != nil {
		m.sandboxBrokerLookupSeconds.Observe(d.Seconds())
	}
}

// SandboxBrokerCache records one lookup cache "hit" or "miss".
func (m *Metrics) SandboxBrokerCache(hit bool) {
	if m != nil {
		if hit {
			m.sandboxBrokerCache.WithLabelValues("hit").Inc()
		} else {
			m.sandboxBrokerCache.WithLabelValues("miss").Inc()
		}
	}
}

// DrainBuffered moves the process-wide drain buffer gauge by delta bytes.
func (m *Metrics) DrainBuffered(delta int64) {
	if m != nil {
		m.drainBuffered.Add(float64(delta))
	}
}

// DrainFallback counts one write forwarded unbuffered because the drain
// budget was spent.
func (m *Metrics) DrainFallback() {
	if m != nil {
		m.drainFallbacks.Inc()
	}
}

// ExecStream counts one ended pods/exec stream by its transport
// (ExecTransportWebSocket or ExecTransportSPDY).
func (m *Metrics) ExecStream(transport string) {
	if m != nil {
		m.execStreams.WithLabelValues(transport).Inc()
	}
}

// ChannelRequest counts one accepted session channel request of kind: shell,
// exec, scp or sftp (channelRequestKinds).
func (m *Metrics) ChannelRequest(kind string) {
	if m != nil {
		m.channelRequests.WithLabelValues(kind).Inc()
	}
}

// SFTPBytes adds one sftp subsystem's protocol bytes: in from the client to
// the instance, out from the instance to the client.
func (m *Metrics) SFTPBytes(in, out int64) {
	if m != nil {
		m.sftpBytes.WithLabelValues("to_instance").Add(float64(in))
		m.sftpBytes.WithLabelValues("from_instance").Add(float64(out))
	}
}

// ForwardedChannel counts one direct-tcpip channel by its result
// (forwardedChannelResults).
func (m *Metrics) ForwardedChannel(result string) {
	if m != nil {
		m.forwardedChannels.WithLabelValues(result).Inc()
	}
}

// ForwardedBytes adds one forwarded channel's bytes: in from the client to
// the instance, out from the instance to the client.
func (m *Metrics) ForwardedBytes(in, out int64) {
	if m != nil {
		m.forwardedBytes.WithLabelValues("to_instance").Add(float64(in))
		m.forwardedBytes.WithLabelValues("from_instance").Add(float64(out))
	}
}
