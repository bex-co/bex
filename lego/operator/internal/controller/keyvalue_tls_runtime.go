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

package controller

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A store with the runtime TLS switch (w8/m134) turns its TLS listener on and
// off without a restart, so no external-access change ever restarts it:
//
//   - Its pod mounts the certificate Secret optional: true from birth, so the
//     pod starts whether or not a Certificate was ever requested.
//   - Its server starts through kvTLSWrapperScript, which adds the listener
//     flags only when the certificate files are present. A pod restarted while
//     the store is public comes back listening from the mounted Secret.
//   - On an enable, once the Secret exists, the operator has the kubelet
//     project it into the running pod (annotKVTLSSwitch), then sets the
//     certificate files and tls-port with CONFIG SET as the platform user; on
//     a disable it sets tls-port 0. Neither touches the pod template or data.
//   - When the certificate is renewed under an open listener, the operator has
//     the new files projected the same way and sets their paths again, which is
//     what makes Valkey read them (refreshKeyValueTLSCertificate, w4/882).
//
// Older stores keep the static listener in their template (w4/m233) until the
// first enable that would add it, which is the one restart they still take; it
// adopts the runtime switch in the same roll. Their renewals reach them the
// same way.
const (
	kvTLSMountPath = "/tls"
	kvTLSCertFile  = kvTLSMountPath + "/" + corev1.TLSCertKey
	kvTLSKeyFile   = kvTLSMountPath + "/" + corev1.TLSPrivateKeyKey
	// kvRuntimePendingRequeue paces the wait for the Certificate's Secret and
	// for the listener's next try, and the retry of a refused runtime maxmemory
	// or client limit change.
	kvRuntimePendingRequeue = 5 * time.Second
	// kvRuntimeDialTimeout bounds each exchange with a running server.
	kvRuntimeDialTimeout = 8 * time.Second
	// annotKVTLSSwitch, on the store's running pod, is "<resourceVersion of the
	// certificate Secret> <time before which the listener is not opened>".
	// Valkey writes four error lines to the customer's own log each time it is
	// told to open the listener before the files are in the pod
	// (w3-routine/272), and the kubelet projects a Secret into a running pod
	// only when it syncs that pod, about once a minute. A pod update starts that
	// sync, so the write of this annotation is what brings the files, and the
	// time in it leaves the kubelet kvTLSProjectionWait to do so. A renewed
	// certificate waits for its files the same way. The
	// bex-operator-pod-labels admission policy admits this one annotation on a
	// Key Value pod.
	annotKVTLSSwitch = "app.bex.co/kv-tls-switch"
	// kvTLSProjectionWait is far above what the kubelet needs: on production the
	// files were in the pod 0.07 to 0.35 s after the annotation, 12 times of 12.
	kvTLSProjectionWait = 5 * time.Second
	// kvTLSRefusedRetry spaces the tries of a server that still refused, each of
	// which writes those four lines again, and of one that still serves its
	// previous certificate.
	kvTLSRefusedRetry = 30 * time.Second
)

// valkeyTLSConfig is the listener's configuration, in the order a runtime
// enable applies it: the files first, then the port that opens the listener.
// It is both the startup flags and the CONFIG SET pairs, so the two cannot
// drift.
func valkeyTLSConfig() [][2]string {
	return [][2]string{
		{"tls-cert-file", kvTLSCertFile},
		{"tls-key-file", kvTLSKeyFile},
		{"tls-ca-cert-file", kvTLSCertFile},
		{"tls-auth-clients", "no"},
		{"tls-port", strconv.Itoa(kvTLSPort)},
	}
}

// valkeyTLSArgs renders valkeyTLSConfig as valkey-server flags.
func valkeyTLSArgs() []string {
	config := valkeyTLSConfig()
	args := make([]string, 0, 2*len(config))
	for _, setting := range config {
		args = append(args, "--"+setting[0], setting[1])
	}
	return args
}

// kvTLSWrapperScript starts valkey-server with the TLS listener only when the
// optionally mounted certificate is present. It runs as `sh -c <script>
// valkey-server <server args...>` through the image's own entrypoint (which
// sets the umask), so the server args, ACL users included, stay verbatim in
// the container's args. It holds no $(...) so Kubernetes' $(VAR) expansion
// leaves it alone.
var kvTLSWrapperScript = `if [ -s ` + kvTLSCertFile + ` ] && [ -s ` + kvTLSKeyFile + ` ]; then set -- "$@" ` +
	strings.Join(valkeyTLSArgs(), " ") + `; fi
exec valkey-server "$@"`

// keyValueTLSVolume returns the certificate volume among volumes, if any.
func keyValueTLSVolume(volumes []corev1.Volume) *corev1.Volume {
	for i := range volumes {
		if volumes[i].Name == kvTLSVolume {
			return &volumes[i]
		}
	}
	return nil
}

// keyValueVolumesSwitchTLS reports whether volumes mount the certificate
// optional, which only the runtime-switch layout does.
func keyValueVolumesSwitchTLS(volumes []corev1.Volume) bool {
	v := keyValueTLSVolume(volumes)
	return v != nil && v.Secret != nil && v.Secret.Optional != nil && *v.Secret.Optional
}

// keyValueTLSRuntime decides the layout: a new StatefulSet, one already
// switching at runtime, and an older store's first enable (which would add the
// static listener and restart anyway) all use the runtime switch. Any other
// older store keeps its template, so the operator upgrade restarts nothing.
func keyValueTLSRuntime(kv *appv1alpha1.KeyValue, sts *appsv1.StatefulSet, kvDomain string, listening bool) bool {
	return sts.ResourceVersion == "" || keyValueVolumesSwitchTLS(sts.Spec.Template.Spec.Volumes) ||
		kv.Status.TLSRuntimeSwitch || (kv.Spec.Public && kvDomain != "" && !listening)
}

// reconcileKeyValueTLSListener brings the running process's TLS listener to
// the store's external access and to its current certificate. It reports
// whether the process listens, plus whether a switch or a renewal is still
// pending. It never fails the store: a store that cannot open its listener yet
// still serves internally, and the next pass retries.
func (r *KeyValueReconciler) reconcileKeyValueTLSListener(ctx context.Context, kv *appv1alpha1.KeyValue, sts *appsv1.StatefulSet, platform *corev1.Secret, intent keyValueIntent) (listening, pending bool) {
	if intent.replicas == 0 || !intent.tlsForwarded() {
		return !intent.tlsRuntime && intent.tlsListener, false
	}
	pod := r.servingKeyValuePod(ctx, kv, sts)
	if !intent.tlsRuntime {
		// An older store's process opened its static listener as it started, so
		// only the certificate can be behind.
		return true, pod != nil && r.refreshKeyValueTLSCertificate(ctx, kv, pod, r.issuedKeyValueTLSSecret(ctx, kv, intent), platform)
	}
	if pod == nil || !keyValueVolumesSwitchTLS(pod.Spec.Volumes) {
		// No serving process with the switch yet (still starting, or an older
		// pod mid-roll); the pod watch brings the next pass.
		return false, intent.public
	}
	var secret *corev1.Secret
	if intent.public {
		// The listener can open only once cert-manager has written the Secret.
		if secret = r.issuedKeyValueTLSSecret(ctx, kv, intent); secret == nil {
			return false, true
		}
	}
	readTLS := r.readTLS
	if readTLS == nil {
		readTLS = valkeyTLSListeningAtPod
	}
	// The errors can name the pod address; they go to the log, not status.
	log := logf.FromContext(ctx).WithValues("name", kv.Name, "on", intent.public)
	listening, err := readTLS(ctx, pod, platform)
	if err != nil {
		log.Info("Valkey TLS listener state could not be read; retrying", "error", err.Error())
		return kv.Status.TLSListener, true
	}
	if listening == intent.public {
		return listening, listening && r.refreshKeyValueTLSCertificate(ctx, kv, pod, secret, platform)
	}
	if intent.public && !r.keyValueTLSFilesDue(ctx, pod, secret) {
		return false, true
	}
	if err := r.switchKeyValueTLS(ctx, pod, platform, intent.public); err != nil {
		log.Info("Valkey TLS listener switch did not complete; retrying", "error", err.Error())
		if intent.public && valkeyRefused(err) {
			r.projectKeyValueTLSFiles(ctx, pod, secret, kvTLSRefusedRetry)
		}
		return listening, true
	}
	return intent.public, false
}

// servingKeyValuePod returns the store's Ready pod, nil while none serves.
func (r *KeyValueReconciler) servingKeyValuePod(ctx context.Context, kv *appv1alpha1.KeyValue, sts *appsv1.StatefulSet) *corev1.Pod {
	reader := cmp.Or(r.APIReader, client.Reader(r.Client))
	pod := &corev1.Pod{}
	if err := reader.Get(ctx, client.ObjectKey{Namespace: kv.Namespace, Name: kv.Name + "-0"}, pod); err != nil ||
		!metav1.IsControlledBy(pod, sts) || !pod.DeletionTimestamp.IsZero() || pod.Status.PodIP == "" || !podReady(pod) {
		return nil
	}
	return pod
}

// issuedKeyValueTLSSecret returns the store's certificate Secret, nil until it
// holds both files.
func (r *KeyValueReconciler) issuedKeyValueTLSSecret(ctx context.Context, kv *appv1alpha1.KeyValue, intent keyValueIntent) *corev1.Secret {
	secret := &corev1.Secret{}
	if err := r.secretClient().Get(ctx, client.ObjectKey{Namespace: kv.Namespace, Name: intent.tlsSecretName}, secret); err != nil ||
		len(secret.Data[corev1.TLSCertKey]) == 0 || len(secret.Data[corev1.TLSPrivateKeyKey]) == 0 {
		return nil
	}
	return secret
}

// refreshKeyValueTLSCertificate has a running listener present the certificate
// secret holds, and reports whether it does not yet (w4/882). Valkey never
// rereads its certificate files by itself, so without this a store that runs
// longer than its certificate lives presents an expired one. What the listener
// presents is read from a handshake with it: a record of the last renewal
// would miss a process that started on files the kubelet had yet to replace.
//
// The previous certificate is still valid when cert-manager renews it, so
// every failure waits for a later pass, and the store keeps serving.
func (r *KeyValueReconciler) refreshKeyValueTLSCertificate(ctx context.Context, kv *appv1alpha1.KeyValue, pod *corev1.Pod, secret, platform *corev1.Secret) (pending bool) {
	if secret == nil {
		return false
	}
	log := logf.FromContext(ctx).WithValues("name", kv.Name)
	issued, err := certificateChain(secret)
	if err != nil {
		log.Info("the Key Value certificate could not be parsed", "error", err.Error())
		return false
	}
	servedTLS := r.servedTLS
	if servedTLS == nil {
		servedTLS = valkeyServedCertificateAtPod
	}
	served, err := servedTLS(ctx, pod)
	if err != nil {
		log.Info("the certificate Valkey serves could not be read", "error", err.Error())
		return false
	}
	if bytes.Equal(served, issued[0].Raw) {
		return false
	}
	if !r.keyValueTLSFilesDue(ctx, pod, secret) {
		return true
	}
	if err = r.switchKeyValueTLS(ctx, pod, platform, true); err == nil {
		if served, err = servedTLS(ctx, pod); err == nil && !bytes.Equal(served, issued[0].Raw) {
			err = errors.New("it still serves the previous one")
		}
	}
	if err != nil {
		log.Info("Valkey did not take its renewed certificate; retrying", "error", err.Error())
		r.projectKeyValueTLSFiles(ctx, pod, secret, kvTLSRefusedRetry)
		return true
	}
	log.Info("Valkey serves its renewed certificate", "notAfter", issued[0].NotAfter)
	return false
}

// switchKeyValueTLS runs switchTLS, or its test stand-in. Turning on a
// listener that is already open has it read its certificate files again.
func (r *KeyValueReconciler) switchKeyValueTLS(ctx context.Context, pod *corev1.Pod, platform *corev1.Secret, on bool) error {
	if r.switchTLS != nil {
		return r.switchTLS(ctx, pod, platform, on)
	}
	return switchValkeyTLSAtPod(ctx, pod, platform, on)
}

// keyValueTLSFilesDue reports whether the kubelet has had the time to project
// this version of the certificate Secret into pod, asking it to on the first
// call for that version.
func (r *KeyValueReconciler) keyValueTLSFilesDue(ctx context.Context, pod *corev1.Pod, secret *corev1.Secret) bool {
	version, notBefore, _ := strings.Cut(pod.Annotations[annotKVTLSSwitch], " ")
	if version != secret.ResourceVersion {
		// A pod that cannot be annotated still gets the files on the kubelet's
		// own schedule, so its listener is tried on every pass.
		return !r.projectKeyValueTLSFiles(ctx, pod, secret, kvTLSProjectionWait)
	}
	at, err := time.Parse(time.RFC3339, notBefore)
	return err != nil || !time.Now().Before(at)
}

// projectKeyValueTLSFiles has the kubelet project the certificate Secret into
// pod now and holds the listener's next try back by wait (annotKVTLSSwitch).
// It patches the pod, never the StatefulSet's template, so nothing restarts.
// It reports whether the pod took the annotation.
func (r *KeyValueReconciler) projectKeyValueTLSFiles(ctx context.Context, pod *corev1.Pod, secret *corev1.Secret, wait time.Duration) bool {
	patch := client.MergeFrom(pod.DeepCopy())
	metav1.SetMetaDataAnnotation(&pod.ObjectMeta, annotKVTLSSwitch, secret.ResourceVersion+" "+time.Now().Add(wait).UTC().Format(time.RFC3339))
	if err := r.Patch(ctx, pod, patch); err != nil {
		logf.FromContext(ctx).Error(err, "asking the node to project the certificate failed", "pod", pod.Name)
		return false
	}
	return true
}

// valkeyRefused reports whether err is the server's own answer rather than a
// failure to reach it.
func valkeyRefused(err error) bool {
	var reply redis.Error
	return errors.As(err, &reply)
}

// valkeyTLSListeningAtPod runs valkeyTLSListening as kvPlatformUser.
func valkeyTLSListeningAtPod(ctx context.Context, pod *corev1.Pod, platform *corev1.Secret) (bool, error) {
	return withPlatformValkey(ctx, pod, platform, valkeyTLSListening)
}

// valkeyTLSListening reports whether the running process has its TLS listener
// open.
func valkeyTLSListening(ctx context.Context, c *redis.Client) (bool, error) {
	current, err := c.ConfigGet(ctx, "tls-port").Result()
	return current["tls-port"] != "" && current["tls-port"] != "0", err
}

// switchValkeyTLSAtPod runs switchValkeyTLS as kvPlatformUser: CONFIG SET is
// an @admin verb the tenant's default user cannot run.
func switchValkeyTLSAtPod(ctx context.Context, pod *corev1.Pod, platform *corev1.Secret, on bool) error {
	_, err := withPlatformValkey(ctx, pod, platform, func(ctx context.Context, c *redis.Client) (struct{}, error) {
		return struct{}{}, switchValkeyTLS(ctx, c, on)
	})
	return err
}

// switchValkeyTLS turns the TLS listener on or off in the running process.
// Enabling sets the certificate files first, then tls-port: Valkey loads the
// certificate when the port opens, and refuses (keeping tls-port 0) while the
// files are missing. While the port is open, it loads them as their settings
// are written, even to the paths they already hold: new connections get the
// new certificate and open ones are kept. tls-port 0 closes the listener. None
// of it changes the keyspace.
func switchValkeyTLS(ctx context.Context, c *redis.Client, on bool) error {
	if !on {
		return c.ConfigSet(ctx, "tls-port", "0").Err()
	}
	config := valkeyTLSConfig()
	files := []any{"CONFIG", "SET"}
	for _, setting := range config[:len(config)-1] {
		files = append(files, setting[0], setting[1])
	}
	if err := c.Do(ctx, files...).Err(); err != nil {
		return err
	}
	port := config[len(config)-1]
	return c.ConfigSet(ctx, port[0], port[1]).Err()
}

// valkeyServedCertificateAtPod runs valkeyServedCertificate against pod's TLS
// listener, within the budget every runtime switch gets.
func valkeyServedCertificateAtPod(ctx context.Context, pod *corev1.Pod) ([]byte, error) {
	timeout, cancel := context.WithTimeout(ctx, kvRuntimeDialTimeout)
	defer cancel()
	return valkeyServedCertificate(timeout, net.JoinHostPort(pod.Status.PodIP, strconv.Itoa(kvTLSPort)))
}

// valkeyServedCertificate returns the certificate, DER-encoded, that the TLS
// listener at addr presents. It only completes the handshake and hangs up. The
// certificate is what is asked for, so nothing verifies it, and no credential
// is sent to whoever presented it.
func valkeyServedCertificate(ctx context.Context, addr string) ([]byte, error) {
	dialer := &tls.Dialer{Config: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	return conn.(*tls.Conn).ConnectionState().PeerCertificates[0].Raw, nil
}
