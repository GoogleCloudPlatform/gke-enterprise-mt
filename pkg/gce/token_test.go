package gce

import (
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	providerconfigv1 "github.com/GoogleCloudPlatform/gke-enterprise-mt/pkg/apis/providerconfig/v1"
)

func TestTokenURLForProviderConfig(t *testing.T) {
	testCases := []struct {
		name           string
		tokenURL       string
		providerConfig *providerconfigv1.ProviderConfig

		wantTokenURL string
		wantErr      bool
	}{
		{
			name:         "nil provider config returns default config",
			tokenURL:     "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			wantTokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
		},
		{
			name:     "does not update when no tenant label is present",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					ProjectID:     "new-project",
					ProjectNumber: 67890,
				},
			},
			wantTokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
		},
		{
			name:     "provider config with name and tenant label updates tokenURL to generateTenantToken",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				ObjectMeta: metav1.ObjectMeta{
					Name:   "example-tenant",
					Labels: map[string]string{tenantLabelKey: "example-tenant"},
				},
				Spec: providerconfigv1.ProviderConfigSpec{
					ProjectNumber: 67890,
				},
			},
			wantTokenURL: "https://gkeauth.googleapis.com/v1/projects/67890/locations/us-central1/tenants/example-tenant:generateTenantToken",
		},
		{
			name:     "provider config with name but no tenant label updates project, keeps original path structure",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				ObjectMeta: metav1.ObjectMeta{
					Name: "example-tenant",
				},
				Spec: providerconfigv1.ProviderConfigSpec{
					ProjectNumber: 67890,
				},
			},
			wantTokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
		},
		{
			name:     "malformed tokenURL for project replacement returns error",
			tokenURL: "https://gkeauth.googleapis.com/v1/projectswithoutslashlocations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				ObjectMeta: metav1.ObjectMeta{
					Name:   "example-tenant",
					Labels: map[string]string{tenantLabelKey: "example-tenant"},
				},
				Spec: providerconfigv1.ProviderConfigSpec{
					ProjectNumber: 67890,
				},
			},
			wantErr: true,
		},
		{
			name:     "provider config with name and owner label, non-standard base URL, updates to tenant URL",
			tokenURL: "https://staging-gkeauth.googleapis.com/v60/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				ObjectMeta: metav1.ObjectMeta{
					Name:   "example-tenant",
					Labels: map[string]string{tenantLabelKey: "example-owner"},
				},
				Spec: providerconfigv1.ProviderConfigSpec{
					ProjectNumber: 67890,
				},
			},
			wantTokenURL: "https://staging-gkeauth.googleapis.com/v60/projects/67890/locations/us-central1/tenants/example-tenant:generateTenantToken",
		},
		{
			name:     "valid AuthConfig tokenURL matching gkeauth prod host succeeds",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://gkeauth.googleapis.com/v1/projects/67890/locations/us-central1/tenants/example-tenant:generateTenantToken",
					},
				},
			},
			wantTokenURL: "https://gkeauth.googleapis.com/v1/projects/67890/locations/us-central1/tenants/example-tenant:generateTenantToken",
		},
		{
			name:     "valid AuthConfig tokenURL on sandbox gkeauth host succeeds",
			tokenURL: "https://preprod-gkeauth.sandbox.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://devsandbox-us-c1-gkeauth.sandbox.googleapis.com/v1/projects/67890/locations/us-central1/tenants/example-tenant:generateTenantToken",
					},
				},
			},
			wantTokenURL: "https://devsandbox-us-c1-gkeauth.sandbox.googleapis.com/v1/projects/67890/locations/us-central1/tenants/example-tenant:generateTenantToken",
		},
		{
			name:     "valid AuthConfig tokenURL matching custom universe existingTokenURL host succeeds",
			tokenURL: "https://gkeauth.example-universe.internal/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://gkeauth.example-universe.internal/v1/projects/67890/locations/us-central1/tenants/example-tenant:generateTenantToken",
					},
				},
			},
			wantTokenURL: "https://gkeauth.example-universe.internal/v1/projects/67890/locations/us-central1/tenants/example-tenant:generateTenantToken",
		},
		{
			name:     "valid AuthConfig tokenURL with generateTenantProjectToken suffix succeeds",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster/tenantProjects/67890:generateTenantProjectToken",
					},
				},
			},
			wantTokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster/tenantProjects/67890:generateTenantProjectToken",
		},
		{
			name:     "valid AuthConfig tokenURL with empty existingTokenURL on trusted gkeauth host succeeds",
			tokenURL: "",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://gkeauth.googleapis.com/v1/projects/67890/locations/us-central1/tenants/example-tenant:generateTenantToken",
					},
				},
			},
			wantTokenURL: "https://gkeauth.googleapis.com/v1/projects/67890/locations/us-central1/tenants/example-tenant:generateTenantToken",
		},
		{
			name:     "rejects untrusted host with empty existingTokenURL",
			tokenURL: "",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://untrusted.example.com/v1/projects/67890/locations/us-central1/tenants/example-tenant:generateTenantToken",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects untrusted host matching non-HTTPS existingTokenURL",
			tokenURL: "http://untrusted.example.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://untrusted.example.com/v1/projects/67890/locations/us-central1/tenants/example-tenant:generateTenantToken",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects untrusted host matching existingTokenURL with explicit port",
			tokenURL: "https://untrusted.example.com:8443/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://untrusted.example.com/v1/projects/67890/locations/us-central1/tenants/example-tenant:generateTenantToken",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects non-HTTPS AuthConfig tokenURL",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "http://gkeauth.googleapis.com/v1/projects/67890/locations/us-central1/tenants/example-tenant:generateTenantToken",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects untrusted host in AuthConfig tokenURL",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://169.254.169.254/computeMetadata/v1/instance/service-accounts/default/token",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects port in AuthConfig tokenURL",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://gkeauth.googleapis.com:8443/v1/projects/67890:generateTenantToken",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects trailing empty port colon in AuthConfig tokenURL",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://gkeauth.googleapis.com:/v1/projects/67890:generateTenantToken",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects userinfo in AuthConfig tokenURL",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://user@gkeauth.googleapis.com/v1/projects/67890:generateTenantToken",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects query in AuthConfig tokenURL",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://gkeauth.googleapis.com/v1/projects/67890:generateTenantToken?foo=bar",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects bare trailing question mark in AuthConfig tokenURL",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://gkeauth.googleapis.com/v1/projects/67890:generateTenantToken?",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects fragment in AuthConfig tokenURL",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://gkeauth.googleapis.com/v1/projects/67890:generateTenantToken#frag",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects missing path in AuthConfig tokenURL",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://gkeauth.googleapis.com",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects path traversal in AuthConfig tokenURL",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://gkeauth.googleapis.com/v1/projects/../clusters/67890:generateTenantToken",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects multi-label DNS prefix on gkeauth host",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://evil.com-gkeauth.googleapis.com/v1/projects/67890:generateTenantToken",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects leading hyphen DNS prefix on gkeauth host",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://-gkeauth.googleapis.com/v1/projects/67890:generateTenantToken",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects untrusted host with valid action suffix in AuthConfig tokenURL",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://attacker.example.com/v1/projects/67890/locations/us-central1/tenants/example-tenant:generateTenantToken",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects disallowed gkeauth RPC signCertificate",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://gkeauth.googleapis.com/v1/projects/67890/locations/us-central1/clusters/example-cluster:signCertificate",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects disallowed gkeauth RPC generateNodeToken",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://gkeauth.googleapis.com/v1/projects/67890/locations/us-central1/clusters/example-cluster:generateNodeToken",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects empty resource before action suffix in AuthConfig tokenURL",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://gkeauth.googleapis.com/:generateToken",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects double slash path in AuthConfig tokenURL",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://gkeauth.googleapis.com/v1//projects/67890/locations/us-central1/tenants/example-tenant:generateTenantToken",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects percent-encoded path in AuthConfig tokenURL",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://gkeauth.googleapis.com/v1/projects/67890/locations/us-central1/tenants/example%2ftenant:generateTenantToken",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects bare trailing hash in AuthConfig tokenURL",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://gkeauth.googleapis.com/v1/projects/67890/locations/us-central1/tenants/example-tenant:generateTenantToken#",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects trailing whitespace in AuthConfig tokenURL",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://gkeauth.googleapis.com/v1/projects/67890/locations/us-central1/tenants/example-tenant:generateTenantToken ",
					},
				},
			},
			wantErr: true,
		},
		{
			name:     "rejects overlong DNS label prefix on gkeauth host",
			tokenURL: "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					AuthConfig: &providerconfigv1.AuthConfig{
						TokenURL: "https://" + strings.Repeat("a", 64) + "-gkeauth.googleapis.com/v1/projects/67890:generateTenantToken",
					},
				},
			},
			wantErr: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			gotTokenURL, err := TokenURLForProviderConfig(tc.tokenURL, tc.providerConfig)
			if (err != nil) != tc.wantErr {
				t.Errorf("TokenURLForProviderConfig(tokenURL=%q, providerConfig=%+v) returned error: %v, wantErr: %t", tc.tokenURL, tc.providerConfig, err, tc.wantErr)
			}
			if err != nil {
				return
			}
			if gotTokenURL != tc.wantTokenURL {
				t.Errorf("TokenURLForProviderConfig(tokenURL=%q, providerConfig=%+v) = %q, want %q", tc.tokenURL, tc.providerConfig, gotTokenURL, tc.wantTokenURL)
			}
		})
	}
}

func TestTokenURLForTenantProject(t *testing.T) {
	testCases := []struct {
		name          string
		tokenURL      string
		tenantProject string
		wantError     bool
		wantTokenURL  string
	}{
		{
			name:          "invalid_existing_token_url",
			tokenURL:      "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters",
			tenantProject: "123456",
			wantError:     true,
		},
		{
			name:          "valid_existing_token_url",
			tokenURL:      "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster:generateToken",
			tenantProject: "123456",
			wantTokenURL:  "https://gkeauth.googleapis.com/v1/projects/12345/locations/us-central1/clusters/example-cluster/tenantProjects/123456:generateTenantProjectToken",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			gotTokenURL, err := TokenURLForTenantProject(tc.tokenURL, tc.tenantProject)
			if (err != nil) != tc.wantError {
				t.Errorf("TokenURLForTenantProject(tokenURL=%q, tenantProject=%q) returned error: %v, wantErr: %t", tc.tokenURL, tc.tenantProject, err, tc.wantError)
			}
			if err != nil {
				return
			}
			if gotTokenURL != tc.wantTokenURL {
				t.Errorf("TokenURLForTenantProject(tokenURL=%q, tenantProject=%q) = %q, want %q", tc.tokenURL, tc.tenantProject, gotTokenURL, tc.wantTokenURL)
			}
		})
	}
}

func TestTokenBodyForProviderConfig(t *testing.T) {
	testCases := []struct {
		name           string
		tokenBody      string
		providerConfig *providerconfigv1.ProviderConfig

		wantTokenBody string
		wantErr       bool
	}{
		{
			name:          "nil provider config returns default token body",
			tokenBody:     `{"projectNumber":12345,"clusterId":"example-cluster"}`,
			wantTokenBody: `{"projectNumber":12345,"clusterId":"example-cluster"}`,
		},
		{
			name:          "quoted token body, nil provider config, returns quoted config",
			tokenBody:     `"{\"projectNumber\":12345,\"clusterId\":\"example-cluster\"}"`,
			wantTokenBody: `"{\"projectNumber\":12345,\"clusterId\":\"example-cluster\"}"`,
		},
		{
			name:      "does not update when no tenant label is present",
			tokenBody: `"{\"projectNumber\":12345,\"clusterId\":\"example-cluster\"}"`,
			providerConfig: &providerconfigv1.ProviderConfig{
				Spec: providerconfigv1.ProviderConfigSpec{
					ProjectID:     "new-project",
					ProjectNumber: 67890,
				},
			},
			wantTokenBody: `"{\"projectNumber\":12345,\"clusterId\":\"example-cluster\"}"`,
		},
		{
			name:      "provider config with name and tenant label updates token body",
			tokenBody: `"{\"projectNumber\":12345,\"clusterId\":\"example-cluster\"}"`,
			providerConfig: &providerconfigv1.ProviderConfig{
				ObjectMeta: metav1.ObjectMeta{
					Name:   "example-tenant",
					Labels: map[string]string{tenantLabelKey: "example-tenant"},
				},
				Spec: providerconfigv1.ProviderConfigSpec{
					ProjectNumber: 67890,
				},
			},
			wantTokenBody: `"{\"projectNumber\":67890,\"clusterId\":\"example-cluster\"}"`,
		},
		{
			name:      "provider config with name and tenant label updates unquoted token body",
			tokenBody: `{"projectNumber":12345,"clusterId":"example-cluster"}`,
			providerConfig: &providerconfigv1.ProviderConfig{
				ObjectMeta: metav1.ObjectMeta{
					Name:   "example-tenant",
					Labels: map[string]string{tenantLabelKey: "example-tenant"},
				},
				Spec: providerconfigv1.ProviderConfigSpec{
					ProjectNumber: 67890,
				},
			},
			wantTokenBody: `{"projectNumber":67890,"clusterId":"example-cluster"}`,
		},
		{
			name:      "provider config with name and tenant label adds project number if missing",
			tokenBody: `"{\"clusterId\":\"example-cluster\"}"`,
			providerConfig: &providerconfigv1.ProviderConfig{
				ObjectMeta: metav1.ObjectMeta{
					Name:   "example-tenant",
					Labels: map[string]string{tenantLabelKey: "example-tenant"},
				},
				Spec: providerconfigv1.ProviderConfigSpec{
					ProjectNumber: 67890,
				},
			},
			wantTokenBody: `"{\"projectNumber\":67890,\"clusterId\":\"example-cluster\"}"`,
		},
		{
			name:      "malformed token body returns error",
			tokenBody: `{"clusterId":"example-cluster"`,
			providerConfig: &providerconfigv1.ProviderConfig{
				ObjectMeta: metav1.ObjectMeta{
					Name:   "example-tenant",
					Labels: map[string]string{tenantLabelKey: "example-tenant"},
				},
				Spec: providerconfigv1.ProviderConfigSpec{
					ProjectNumber: 67890,
				},
			},
			wantErr: true,
		},
		{
			name:      "works with nested json",
			tokenBody: `{"data": {"random-field": "qwerty"},"clusterId":"example-cluster"}`,
			providerConfig: &providerconfigv1.ProviderConfig{
				ObjectMeta: metav1.ObjectMeta{
					Name:   "example-tenant",
					Labels: map[string]string{tenantLabelKey: "example-owner"},
				},
				Spec: providerconfigv1.ProviderConfigSpec{
					ProjectNumber: 67890,
				},
			},
			wantTokenBody: `{"clusterId":"example-cluster","data":{"random-field":"qwerty"},"projectNumber":67890}`,
			wantErr:       false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := TokenBodyForProviderConfig(tc.tokenBody, tc.providerConfig)
			if tc.wantErr {
				if err == nil {
					t.Errorf("TokenBodyForProviderConfig(%q, %+v) = %q, want error", tc.tokenBody, tc.providerConfig, result)
				}
				return
			}
			if err != nil {
				t.Errorf("TokenBodyForProviderConfig(%q, %+v) returned unexpected error: %v", tc.tokenBody, tc.providerConfig, err)
				return
			}
			expectedJSON := mustNormalizeJSON(t, tc.wantTokenBody)
			resultJSON := mustNormalizeJSON(t, result)

			if resultJSON != expectedJSON {
				t.Errorf("TokenBodyForProviderConfig(%q, %+v) = %s, want %s", tc.tokenBody, tc.providerConfig, resultJSON, expectedJSON)
			}
		})
	}
}
