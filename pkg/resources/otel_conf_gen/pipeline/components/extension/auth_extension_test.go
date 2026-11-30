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

package extension

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/confmap"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components"
)

type mapProvider struct {
	scheme string
	values map[string]any
}

func (p mapProvider) Retrieve(_ context.Context, uri string, _ confmap.WatcherFunc) (*confmap.Retrieved, error) {
	return confmap.NewRetrieved(p.values[strings.TrimPrefix(uri, p.scheme+":")])
}

func (p mapProvider) Scheme() string { return p.scheme }

func (p mapProvider) Shutdown(context.Context) error { return nil }

// resolveWithCollectorEnv resolves an extension config the way the collector does, with env holding the pod's environment.
func resolveWithCollectorEnv(t *testing.T, env map[string]any, extensionConfig map[string]any) map[string]any {
	t.Helper()

	factory := func(provider mapProvider) confmap.ProviderFactory {
		return confmap.NewProviderFactory(func(confmap.ProviderSettings) confmap.Provider { return provider })
	}
	resolver, err := confmap.NewResolver(confmap.ResolverSettings{
		URIs:          []string{"config:extension"},
		DefaultScheme: "env",
		ProviderFactories: []confmap.ProviderFactory{
			factory(mapProvider{scheme: "config", values: map[string]any{"extension": extensionConfig}}),
			factory(mapProvider{scheme: "env", values: env}),
		},
	})
	require.NoError(t, err)

	resolved, err := resolver.Resolve(context.Background())
	require.NoError(t, err)

	return resolved.ToStringMap()
}

func TestAuthSecretData_secretContentIsNotExpandedByCollector(t *testing.T) {
	const (
		victimEnvVar = "TC_BEARERAUTH_TENANT_B_OUT_TOKEN"
		victimToken  = "tenant-b-secret"
	)
	secretContents := []string{
		"${env:" + victimEnvVar + "}",
		"${" + victimEnvVar + "}",
		"prefix-${env:" + victimEnvVar + "}-suffix",
		"pa$$word",
		"plain-token",
	}

	for _, content := range secretContents {
		t.Run(content, func(t *testing.T) {
			output := components.OutputWithSecretData{
				Output: v1alpha1.Output{ObjectMeta: metav1.ObjectMeta{Name: "out", Namespace: "tenant-a"}},
				Secret: corev1.Secret{Data: map[string][]byte{
					"token":    []byte(content),
					"username": []byte(content),
					"password": []byte(content),
				}},
			}
			ref := output.Output.NamespacedName()
			userVar, passVar := BasicAuthEnvVarNames(ref)
			userKey, passKey := BasicAuthSecretKeys(ref)

			output.Output.Spec.Authentication = &v1alpha1.OutputAuth{BearerAuth: &v1alpha1.BearerAuthConfig{}}
			bearerData := BearerAuthSecretData(output)
			output.Output.Spec.Authentication = &v1alpha1.OutputAuth{BasicAuth: &v1alpha1.BasicAuthConfig{}}
			basicData := BasicAuthSecretData(output)

			env := map[string]any{
				victimEnvVar:              victimToken,
				BearerAuthEnvVarName(ref): string(bearerData[BearerAuthSecretKey(ref)]),
				userVar:                   string(basicData[userKey]),
				passVar:                   string(basicData[passKey]),
			}

			bearer := GenerateBearerAuthExtensionsForOutput(output)
			assert.Equal(t,
				map[string]any{"token": content},
				resolveWithCollectorEnv(t, env, map[string]any{"token": bearer.BearerToken}))

			basic := GenerateBasicAuthExtensionsForOutput(output)
			assert.Equal(t,
				map[string]any{"username": content, "password": content},
				resolveWithCollectorEnv(t, env, map[string]any{
					"username": basic.ClientAuth.Username,
					"password": basic.ClientAuth.Password,
				}))
		})
	}
}

func TestAuthNames_distinctOutputsNeverShareCredentials(t *testing.T) {
	outputs := []v1alpha1.NamespacedName{
		{Namespace: "team-prod", Name: "es"},
		{Namespace: "team", Name: "prod-es"},
		{Namespace: "team", Name: "prod.es"},
		{Namespace: "team.prod", Name: "es"},
	}

	seen := map[string]v1alpha1.NamespacedName{}
	claim := func(owner v1alpha1.NamespacedName, names ...string) {
		for _, name := range names {
			if other, taken := seen[name]; taken {
				t.Errorf("%s and %s share %q", other, owner, name)
			}
			seen[name] = owner
		}
	}
	for _, output := range outputs {
		userVar, passVar := BasicAuthEnvVarNames(output)
		userKey, passKey := BasicAuthSecretKeys(output)
		claim(output, BearerAuthEnvVarName(output), BearerAuthSecretKey(output), userVar, passVar, userKey, passKey)
	}
}
