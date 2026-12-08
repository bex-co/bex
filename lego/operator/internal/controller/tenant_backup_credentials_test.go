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
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/execution"
)

const (
	backupTestWorkspace = "tea-00000000000000000001"
	backupTestPolicy    = "arn:aws:iam::123456789012:policy/bex-tenant-backup"
)

type backupTestIAM struct {
	t       *testing.T
	now     time.Time
	user    bool
	created int
	policy  bool
	keys    map[string]time.Time
}

func (s *backupTestIAM) Do(request *http.Request) (*http.Response, error) {
	data, err := io.ReadAll(request.Body)
	if err != nil {
		return nil, err
	}
	query, err := url.ParseQuery(string(data))
	if err != nil {
		return nil, err
	}
	action := query.Get("Action")
	result, status := "", http.StatusOK
	switch action {
	case "ListAccessKeys":
		if !s.user {
			return &http.Response{StatusCode: http.StatusNotFound, Header: http.Header{},
				Body: io.NopCloser(strings.NewReader("<ErrorResponse><Error><Type>Sender</Type><Code>NoSuchEntity</Code><Message>missing user</Message></Error></ErrorResponse>"))}, nil
		}
		var list strings.Builder
		for id, date := range s.keys {
			fmt.Fprintf(&list, "<member><AccessKeyId>%s</AccessKeyId><Status>Active</Status><CreateDate>%s</CreateDate></member>", id, date.Format(time.RFC3339))
		}
		result = "<AccessKeyMetadata>" + list.String() + "</AccessKeyMetadata>"
	case "CreateUser":
		s.user = true
	case "ListAttachedUserPolicies":
		if s.policy {
			result = "<AttachedPolicies><member><PolicyArn>" + backupTestPolicy + "</PolicyArn></member></AttachedPolicies>"
		}
	case "AttachUserPolicy":
		if query.Get("PolicyArn") != backupTestPolicy {
			return nil, fmt.Errorf("unexpected attached policy %q", query.Get("PolicyArn"))
		}
		s.policy = true
	case "CreateAccessKey":
		if len(s.keys) >= 2 {
			return nil, fmt.Errorf("attempted a third IAM access key")
		}
		s.created++
		id := fmt.Sprintf("test-key-%d", s.created)
		s.keys[id] = s.now
		result = "<AccessKey><AccessKeyId>" + id + "</AccessKeyId><SecretAccessKey>fixture-secret-" + id + "</SecretAccessKey></AccessKey>"
	case "DeleteAccessKey":
		delete(s.keys, query.Get("AccessKeyId"))
	case "ListUsers":
		if s.user {
			result = "<Users><member><UserName>" + backupTestWorkspace + "</UserName></member></Users>"
		}
	case "DetachUserPolicy":
		s.policy = false
	case "DeleteUser":
		if len(s.keys) != 0 || s.policy {
			return nil, fmt.Errorf("IAM user deleted before its keys and policy")
		}
		s.user = false
	default:
		s.t.Errorf("unexpected IAM action %q", action)
		status = http.StatusBadRequest
	}
	xml := "<" + action + "Response><" + action + "Result>" + result + "</" + action + "Result></" + action + "Response>"
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(xml))}, nil
}

func TestTenantBackupIAMMintRotateAndRetire(t *testing.T) {
	ctx := context.Background()
	scheme := datastoreSecretScheme(t)
	backupListGVK := cnpgBackupGVK.GroupVersion().WithKind("BackupList")
	scheme.AddKnownTypeWithName(backupListGVK, &unstructured.UnstructuredList{})
	scheme.AddKnownTypeWithName(cnpgBackupGVK, &unstructured.Unstructured{})
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: backupTestWorkspace}}
	names := []string{"postgres-backups", "keyvalue-backups"}
	objects := make([]client.Object, 0, 1+len(names))
	objects = append(objects, namespace)
	for _, name := range names {
		objects = append(objects, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{
			Namespace: backupTestWorkspace, Name: name,
			Labels: map[string]string{execution.LabelProtectedFromTenantMount: execution.ProtectedFromTenantMount},
		}, Data: map[string][]byte{backupAccessKey: []byte("fallback"), backupSecretKey: []byte("fixture")}})
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).Build()
	manager := &TenantBackupCredentials{Client: cl, PostgresSecret: names[0], KeyValueSecret: names[1]}
	start := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	store := &backupTestIAM{t: t, keys: make(map[string]time.Time)}
	identity := iam.New(iam.Options{Region: "us-east-1", BaseEndpoint: aws.String("https://iam.example.test"),
		Credentials: credentials.NewStaticCredentialsProvider("test", "test", ""), HTTPClient: store})
	reconcile := func(when time.Time) {
		t.Helper()
		store.now = when
		if err := manager.reconcileWorkspace(ctx, identity, backupTestPolicy, backupTestWorkspace, names, when); err != nil {
			t.Fatal(err)
		}
	}
	assertKeys := func(wantID string, count int) {
		t.Helper()
		if len(store.keys) != count {
			t.Fatalf("IAM has %d keys, want %d", len(store.keys), count)
		}
		for _, name := range names {
			var target corev1.Secret
			if err := cl.Get(ctx, client.ObjectKey{Namespace: backupTestWorkspace, Name: name}, &target); err != nil {
				t.Fatal(err)
			}
			if string(target.Data[backupAccessKey]) != wantID ||
				target.Annotations[tenantBackupOwner] != backupTestWorkspace {
				t.Fatalf("projected backup identity did not converge on %s", name)
			}
		}
	}

	reconcile(start)
	assertKeys("test-key-1", 1)
	reconcile(start.Add(time.Minute))
	assertKeys("test-key-1", 1)
	rotation := start.Add(tenantBackupRotation)
	reconcile(rotation)
	assertKeys("test-key-2", 2)
	reconcile(rotation.Add(30 * time.Minute))
	assertKeys("test-key-2", 2)

	backup := &unstructured.Unstructured{}
	backup.SetGroupVersionKind(cnpgBackupGVK)
	backup.SetNamespace(backupTestWorkspace)
	backup.SetName("running-backup")
	if err := unstructured.SetNestedField(backup.Object, "running", "status", "phase"); err != nil {
		t.Fatal(err)
	}
	if err := cl.Create(ctx, backup); err != nil {
		t.Fatal(err)
	}
	reconcile(rotation.Add(tenantBackupOverlap))
	assertKeys("test-key-2", 2)
	if err := cl.Delete(ctx, backup); err != nil {
		t.Fatal(err)
	}
	reconcile(rotation.Add(2 * tenantBackupOverlap))
	assertKeys("test-key-2", 1)

	nextRotation := rotation.Add(tenantBackupRotation)
	reconcile(nextRotation)
	assertKeys("test-key-3", 2)
	if err := cl.Get(ctx, client.ObjectKeyFromObject(namespace), namespace); err != nil {
		t.Fatal(err)
	}
	namespace.Annotations = map[string]string{tenantBackupRotate: "fixture-request"}
	if err := cl.Update(ctx, namespace); err != nil {
		t.Fatal(err)
	}
	reconcile(nextRotation.Add(time.Minute))
	assertKeys("test-key-4", 1)
	if err := manager.removeOrphanUsers(ctx, identity, backupTestPolicy, nil); err != nil {
		t.Fatal(err)
	}
	assertKeys("test-key-4", 1)
	for _, object := range objects[1:] {
		if err := cl.Delete(ctx, object); err != nil {
			t.Fatal(err)
		}
	}
	if err := manager.removeOrphanUsers(ctx, identity, backupTestPolicy, nil); err != nil {
		t.Fatal(err)
	}
	if store.user || len(store.keys) != 0 {
		t.Fatal("orphan workspace IAM identity still exists after its backup projections are gone")
	}
}
