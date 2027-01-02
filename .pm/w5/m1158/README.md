# w5 · m1158 — Production's Kubernetes API servers keep an audit log that answers who did what

**Worker:** worker5 **Goal:** each kube-apiserver on production writes an audit log of who asked for what. The lines an incident needs reach Loki, nothing a request carried goes with them, and an alert fires when they stop. **Status:** todo

This is the cluster's own log, for bex's operators. It is not the customer audit log of ADR018.

## Tasks (in order)

| id   | title                                                                                            | est   | depends_on |
| ---- | ------------------------------------------------------------------------------------------------ | ----- | ---------- |
| t001 | [The audit policy, proven against a real API server](t001.md)                                    | 1h30m | —          |
| t002 | [The log shipper sends the lines worth keeping to Loki, and nothing a request carried](t002.md)  | 2h    | t001       |
| t003 | [An alert says when a control-plane node's audit log stops arriving](t003.md)                    | 1h    | t002       |
| t004 | [The drill: the audit log goes on, goes wrong and comes off on a mock control plane](t004.md)    | 2h    | t001, t002 |
| t005 | [Production's control plane rolls once, onto the audit log and the image cleanup flags](t005.md) | 1h30m | t003, t004 |
| t006 | [The production walk, the runbook and the ADRs](t006.md)                                         | 1h30m | t005       |
| t007 | [Simplify](t007.md)                                                                              | 20m   | t006       |
| t008 | [Test coverage](t008.md)                                                                         | 30m   | t006       |
| t009 | [Closeout](t009.md)                                                                              | 10m   | t007, t008 |

Total: **9 tasks, about 10h30m**.

t001 to t004 change nothing on production's control plane. t002 and t003 reach production through Argo: t002 restarts the log shipper on all 20 nodes and finds no file to read until t005.

## Definition of done

1. All three kube-apiserver pods run with the audit flags. On each, `apiserver_audit_event_total` rises and `apiserver_audit_error_total` stays 0.
2. On production, a write, an `exec`, a call proxied to a node, a Secret read by the admin identity and a refused request by kpack's service account, all made for the check, are each found in Loki within a minute with who, what, when and the answer's code.
3. A Secret's value, a token, an `exec` argument and the query of a proxied call, all made for the check, are in no line in Loki. A test fails if the policy or the pipeline would let one through.
4. No log read a customer can make (REST, GraphQL, MCP, a log stream) returns an audit line, by test and on production.
5. Loki's forecast for 30 days of every stream, made from a measured day, stays under 70% of its 20Gi claim.
6. An alert fires when a control-plane node's audit log stops arriving (promtool), and is quiet on production.
7. `configz` shows image cleanup at 70/55 on every control-plane node, and [w33/045](../../w33/blocked/045.md) is closed.
8. The roll recorded no failure fact, and no worker node went `Unknown`.

## Source + Goal linkage

- **Source:** user decision 2027-01-02: build the audit log as a milestone and, once the preparation and the drill are done, roll the control plane once for it alone. That is also the yes [w33/045](../../w33/blocked/045.md) waits for, so its two kubelet flags ride in the same commit. Three investigations had met the gap ([w5/218](../done/218.md), [w5/m988](../done/m988/README.md), and one on 2027-01-01). An independent check on 2027-01-01 confirmed it, and `09bd940f56` corrected the kpack README that pointed at a log production does not have.
- **Goal linkage:** a secure, supportable substrate under every workspace. The API server is where every platform identity acts.
- **Expected outcome:** an advisory that says "check your audit log" can be answered, and so can "which identity changed this?".
- **Why now:** December brought two Kubernetes advisories. The second one's own check, a search of the audit log, could not be made on production ([w5/218](../done/218.md)), and the first could not be checked against a record either.
- **Why in this order:** a policy edit rolls the control plane again, because the file is part of the KubeadmControlPlane. So the policy is broad and settled before the roll. The narrowing is in the log shipper, which can change on any day.
- **Render parity:** omitted. This is pure infrastructure, with no REST, GraphQL, MCP or dashboard change. Customers see nothing new, which t002 tests.

## What was measured (read-only, 2027-01-01 and 02)

**Requests on production**, all three API servers together, from `apiserver_request_total`. "Since start" is the average of 119 h; "window" is 4 minutes at 04:40Z.

| what                             | since start | window | on the node               | in Loki                        |
| -------------------------------- | ----------- | ------ | ------------------------- | ------------------------------ |
| reads of anything but Secrets    | 22.7/s      | 24.3/s | yes, less Kubernetes' own | only if refused                |
| leases and Events                | 17.5/s      | 17.7/s | no                        | no                             |
| Secret reads                     | 16.8/s      | 19.6/s | yes                       | only by an unexpected identity |
| health checks and discovery      | 6.0/s       | 6.0/s  | no                        | no                             |
| calls proxied to nodes           | 1.7/s       | 1.7/s  | yes                       | all but Prometheus' scrapes    |
| writes                           | 1.6/s       | 1.9/s  | yes                       | yes                            |
| token and access reviews         | 0.5/s       | 0.5/s  | no                        | no                             |
| `exec`, `attach`, `port-forward` | 0.07/s      | 0.17/s | yes, start and end        | yes                            |
| refused (401 or 403), any kind   | 0.002/s     | —      | yes                       | yes, see t002                  |

- **Kept on the nodes:** at most 43 to 48 events/s in all, 28/s on the busiest server. It is an upper bound: the metric has no identity, so it still counts the reads of Kubernetes' own components, which the policy leaves out.
- **Sent to Loki:** about 1.7 to 2.2 events/s, or 150,000 to 190,000 a day.
- **Size:** 0.7 to 1.2 KB an event in the trial below. At 1.2 KB, which production must confirm (t006), that is up to 2.9 GB a day on the busiest node, and 180 to 230 MB a day into Loki before compression, 5.4 to 6.8 GB in 30 days.
- **Loki's volume:** 2.1 GiB used of 19.5 GiB, 15 days after the store started empty. With 30 days of today's logs (about 4.3 GiB) and 30 days of audit lines stored without any compression (6.4 GiB), it would hold about 11 GiB, 55%.
- **Control-plane disks:** 13.7, 14.9 and 13.9 GiB used of 74.8 GiB each, 57 to 58 GiB free.
- **Most Secret reads look like one client's.** In the window one server took 19.1/s of them and the other two under 0.4/s each, and over the days the load moved between servers, as a single long connection does. The likely one is the operator, whose Secret cache covers one namespace ([ADR004](../../../docs/ADR004-app-deployment.md)). That is an inference: today no record says whose they are. t006 names it.

**A trial of the draft policy** (in t001) on kube-apiserver v1.35.0, one local process, 2027-01-02. Every event was at level `Metadata`. No Secret value, token or object body was in the file, which is created with mode 0600. Three things a request carried were:

- an `exec`'s arguments, in the request's address;
- the query of a call proxied to a Service;
- a refused object's bad value, quoted in the error message (`Unsupported value: "…"`). In the one Secret case tried, a bad registry credential, Kubernetes hid the value.

The policy has no setting for these, so the shipper must leave them out (t002). They stay in the file on the node, which only root reads.

## What the log cannot say

`fetch-app-kubeconfig.sh` gives everyone the same certificate, `CN=kubernetes-admin`. People and CI jobs that use it are one identity in the log. In the trial the API server also recorded the certificate's fingerprint, but each node has one shared copy, so at most that tells which of three files was used. The address in each line is probably the load balancer's, which t006 checks. The day-to-day and session credentials are better off: each is a token of its own, and the log ties its use to the request that made it.

**A small follow-up should fix this**, and this milestone should not wait for it: the script asks the control-plane node for a short-lived certificate in the caller's name (`kubeadm kubeconfig user --client-name … --validity-period …`) and no longer copies `admin.conf`. The trial confirmed that such a name appears in the log. It needs no roll. The name is the caller's own word, because whoever holds the SSH key can ask for any, so it tells colleagues and jobs apart and proves nothing about an intruder. t009 files it.
