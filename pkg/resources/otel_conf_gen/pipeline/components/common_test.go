// Copyright © 2026 Kube logging authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package components

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
)

func TestQueryOutputSecretWithData_namespaceIsolation(t *testing.T) {
	const tenantNamespace = "tenant-a"

	secret := func(namespace, value string) *corev1.Secret {
		return &corev1.Secret{
			Name: "creds", Namespace: namespace,
			Data: map[string][]byte{"token": []byte(value)},
		}
	}
	k8sClient := fake.NewClientBuilder().
		WithObjects(secret(tenantNamespace, "own"), secret("kube-system", "foreign")).
		Build()

	bearer := func(ref *corev1.SecretReference) *v1alpha1.OutputAuth {
		return &v1alpha1.OutputAuth{BearerAuth: &v1alpha1.BearerAuthConfig{SecretRef: ref}}
	}
	basic := func(ref *corev1.SecretReference) *v1alpha1.OutputAuth {
		return &v1alpha1.OutputAuth{BasicAuth: &v1alpha1.BasicAuthConfig{SecretRef: ref}}
	}

	tests := []struct {
		name      string
		auth      *v1alpha1.OutputAuth
		wantToken string
		wantErr   bool
	}{
		{
			name:      "secret in the output's namespace is resolved",
			auth:      bearer(&corev1.SecretReference{Name: "creds", Namespace: tenantNamespace}),
			wantToken: "own",
		},
		{
			name:      "omitted namespace means the output's namespace",
			auth:      bearer(&corev1.SecretReference{Name: "creds"}),
			wantToken: "own",
		},
		{
			name:    "bearer auth cannot reference another namespace",
			auth:    bearer(&corev1.SecretReference{Name: "creds", Namespace: "kube-system"}),
			wantErr: true,
		},
		{
			name:    "basic auth cannot reference another namespace",
			auth:    basic(&corev1.SecretReference{Name: "creds", Namespace: "kube-system"}),
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output := &v1alpha1.Output{
				Name: "out", Namespace: tenantNamespace,
				Spec: v1alpha1.OutputSpec{Authentication: tt.auth},
			}

			got, err := QueryOutputSecretWithData(context.Background(), k8sClient, output)
			if tt.wantErr {
				require.Error(t, err)
				assert.Nil(t, got)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantToken, string(got.Data["token"]))
		})
	}
}
