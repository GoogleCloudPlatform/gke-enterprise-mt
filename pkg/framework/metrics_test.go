package framework

import (
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic/fake"
	"github.com/GoogleCloudPlatform/gke-enterprise-mt/pkg/mtmetrics"
)

func TestControllerNameFromFinalizer(t *testing.T) {
	testCases := []struct {
		name          string
		finalizerName string
		want          string
		wantErr       bool
	}{
		{name: "valid_neg", finalizerName: "multiproject.networking.gke.io/neg-cleanup", want: "neg"},
		{name: "valid_clouddns", finalizerName: "multiproject.networking.gke.io/clouddns-cleanup", want: "clouddns"},
		{name: "valid_ccm", finalizerName: "multiproject.networking.gke.io/ccm-cleanup", want: "ccm"},
		{name: "valid_hyphenated", finalizerName: "multiproject.networking.gke.io/my-custom-ctrl-cleanup", want: "my-custom-ctrl"},
		{name: "empty", finalizerName: "", wantErr: true},
		{name: "missing_domain", finalizerName: "neg-cleanup", wantErr: true},
		{name: "empty_domain", finalizerName: "/neg-cleanup", wantErr: true},
		{name: "missing_cleanup_suffix", finalizerName: "multiproject.networking.gke.io/custom-finalizer", wantErr: true},
		{name: "empty_controller_name", finalizerName: "multiproject.networking.gke.io/-cleanup", wantErr: true},
		{name: "extra_slash", finalizerName: "multiproject.networking.gke.io/sub/neg-cleanup", wantErr: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := controllerNameFromFinalizer(tc.finalizerName)
			if (err != nil) != tc.wantErr {
				t.Fatalf("controllerNameFromFinalizer(%q) error = %v, wantErr %v", tc.finalizerName, err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("controllerNameFromFinalizer(%q) = %q, want %q", tc.finalizerName, got, tc.want)
			}
		})
	}
}

func TestSetControllerRunningMetricInvalidFinalizerSkipsEmission(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), nil)
	const (
		invalidFinalizer = "multiproject.networking.gke.io/custom-finalizer"
		pcName           = "test-pc-invalid-finalizer"
		tenantUID        = "tenant-uid-invalid-finalizer"
	)
	pc := createTestTenantProviderConfig(t, dynamicClient, pcName, tenantUID)
	mgr := newManager(dynamicClient, invalidFinalizer, newMockControllerStarter())
	if err := mgr.StartControllersForProviderConfig(t.Context(), pc); err != nil {
		t.Fatalf("StartControllersForProviderConfig(%q) failed: %v", pcName, err)
	}

	mg, ok := mtmetrics.DefaultMultiGatherer.(*mtmetrics.MultiGatherer)
	if !ok {
		t.Fatalf("DefaultMultiGatherer is %T, want *mtmetrics.MultiGatherer", mtmetrics.DefaultMultiGatherer)
	}
	mfs, err := mg.Gather()
	if err != nil {
		t.Fatalf("DefaultMultiGatherer.Gather() failed: %v", err)
	}
	for _, mf := range mfs {
		for _, m := range mf.GetMetric() {
			for _, l := range m.GetLabel() {
				if l.GetName() == "tenant_uid" && l.GetValue() == tenantUID {
					t.Errorf("Gather() emitted metric %q for tenant %q with invalid finalizer %q, want none", mf.GetName(), tenantUID, invalidFinalizer)
				}
			}
		}
	}
}
