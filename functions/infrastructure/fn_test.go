package main

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/testing/protocmp"

	"github.com/crossplane/function-sdk-go/logging"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/resource"
)

func mustResource(t *testing.T, v any) *fnv1.Resource {
	t.Helper()
	bs, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return &fnv1.Resource{Resource: resource.MustStructJSON(string(bs))}
}

// xr is the GlobalApp shop. A nil spec or status is left out.
func xr(t *testing.T, spec, status map[string]any) *fnv1.Resource {
	t.Helper()
	v := map[string]any{
		"apiVersion": "example.upbound.io/v1alpha1",
		"kind":       "GlobalApp",
		"metadata":   map[string]any{"name": "shop", "namespace": "web"},
	}
	if spec != nil {
		v["spec"] = spec
	}
	if status != nil {
		v["status"] = status
	}
	return mustResource(t, v)
}

func run(t *testing.T, req *fnv1.RunFunctionRequest) *fnv1.RunFunctionResponse {
	t.Helper()
	rsp, err := (&Function{log: logging.NewNopLogger()}).RunFunction(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return rsp
}

// wantNoResults fails the test on any result, an error included.
func wantNoResults(t *testing.T, rsp *fnv1.RunFunctionResponse) {
	t.Helper()
	if r := rsp.GetResults(); len(r) != 0 {
		t.Fatalf("results: want none, got %v", r)
	}
}

// wantResources are the complete composed resources of the GlobalApp shop.
func wantResources(region string, policies ...any) map[string]any {
	return map[string]any{
		"resource-group": map[string]any{
			"apiVersion": "azure.m.upbound.io/v1beta1",
			"kind":       "ResourceGroup",
			"metadata": map[string]any{
				"name":        "resource-group-shop",
				"annotations": map[string]any{"crossplane.io/external-name": "gslb-demo-rg-shop"},
				"labels":      map[string]any{"demo": "gslb"},
			},
			"spec": map[string]any{
				"managementPolicies": policies,
				"forProvider":        map[string]any{"location": region},
			},
		},
		"redis-cache": map[string]any{
			"apiVersion": "cache.azure.m.upbound.io/v1beta1",
			"kind":       "RedisCache",
			"metadata": map[string]any{
				"name":        "redis-cache-shop",
				"annotations": map[string]any{"crossplane.io/external-name": "redis-cache-shop"},
			},
			"spec": map[string]any{
				"managementPolicies": policies,
				"forProvider": map[string]any{
					"location":                  region,
					"resourceGroupNameSelector": map[string]any{"matchControllerRef": true},
					"capacity":                  float64(2),
					"family":                    "C",
					"skuName":                   "Standard",
					"redisVersion":              "6",
					"nonSslPortEnabled":         false,
					"minimumTlsVersion":         "1.2",
				},
			},
		},
	}
}

func TestResources(t *testing.T) {
	recommends := func(policy string) map[string]any {
		return map[string]any{"gslb": map[string]any{"recommendedPolicy": policy}}
	}
	cases := map[string]struct {
		spec   map[string]any
		status map[string]any
		want   map[string]any
	}{
		"NoSpec":      {want: wantResources("West US", "*")},
		"EmptySpec":   {spec: map[string]any{}, want: wantResources("West US", "*")},
		"Region":      {spec: map[string]any{"region": "North Europe"}, want: wantResources("North Europe", "*")},
		"EmptyRegion": {spec: map[string]any{"region": ""}, want: wantResources("West US", "*")},
		"PoliciesInOrder": {
			spec: map[string]any{"managementPolicies": []any{"Update", "Create", "Observe"}},
			want: wantResources("West US", "Update", "Create", "Observe"),
		},
		"EmptyPolicies": {
			spec: map[string]any{"managementPolicies": []any{}},
			want: wantResources("West US", "*"),
		},
		"RecommendationNotApplied": {
			spec:   map[string]any{"managementPolicies": []any{"Observe"}, "autoApplyRecommendedPolicy": false},
			status: recommends("*"),
			want:   wantResources("West US", "Observe"),
		},
		"RecommendationNotMentioned": {
			spec:   map[string]any{"managementPolicies": []any{"Observe"}},
			status: recommends("*"),
			want:   wantResources("West US", "Observe"),
		},
		"RecommendationApplied": {
			spec:   map[string]any{"managementPolicies": []any{"Create", "Update"}, "autoApplyRecommendedPolicy": true},
			status: recommends("Observe"),
			want:   wantResources("West US", "Observe"),
		},
		// A passive member must not take control of the active one's resources
		// before it has a recommendation.
		"NoRecommendationYet": {
			spec: map[string]any{"managementPolicies": []any{"Observe"}, "autoApplyRecommendedPolicy": true},
			want: wantResources("West US", "Observe"),
		},
		"EmptyRecommendation": {
			spec:   map[string]any{"managementPolicies": []any{"Observe"}, "autoApplyRecommendedPolicy": true},
			status: recommends(""),
			want:   wantResources("West US", "Observe"),
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rsp := run(t, &fnv1.RunFunctionRequest{Observed: &fnv1.State{Composite: xr(t, tc.spec, tc.status)}})
			wantNoResults(t, rsp)
			got := map[string]any{}
			for n, r := range rsp.GetDesired().GetResources() {
				got[n] = r.GetResource().AsMap()
				if r.GetReady() != fnv1.Ready_READY_UNSPECIFIED {
					t.Errorf("%s: readiness is set, want it left to a later step", n)
				}
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("composed resources (-want +got):\n%s", diff)
			}
		})
	}
}

// The status tells for each of the two resources how far it is. Nothing else is
// in the desired XR: no connection details and no readiness.
func TestStatus(t *testing.T) {
	observed := func(conditions ...any) *fnv1.Resource {
		return mustResource(t, map[string]any{"status": map[string]any{"conditions": conditions}})
	}
	condition := func(conditionType, status string) any {
		return map[string]any{"type": conditionType, "status": status, "lastTransitionTime": "2026-01-01T00:00:00Z"}
	}
	ready := observed(condition("Synced", "False"), condition("Ready", "True"))
	notReady := observed(condition("Synced", "True"), condition("Ready", "False"))

	cases := map[string]struct {
		observed          map[string]*fnv1.Resource
		wantResourceGroup string
		wantRedis         string
	}{
		"NothingObserved": {
			wantResourceGroup: "Resource group not found",
			wantRedis:         "Redis cache not found",
		},
		"OnlyResourceGroup": {
			observed:          map[string]*fnv1.Resource{"resource-group": ready},
			wantResourceGroup: "Resource group ready",
			wantRedis:         "Redis cache not found",
		},
		"OnlyRedis": {
			observed:          map[string]*fnv1.Resource{"redis-cache": ready},
			wantResourceGroup: "Resource group not found",
			wantRedis:         "Redis cache ready",
		},
		"NotReady": {
			observed:          map[string]*fnv1.Resource{"resource-group": notReady, "redis-cache": notReady},
			wantResourceGroup: "Resource group provisioning",
			wantRedis:         "Redis cache provisioning",
		},
		"ReadyUnknown": {
			observed:          map[string]*fnv1.Resource{"resource-group": observed(condition("Ready", "Unknown")), "redis-cache": ready},
			wantResourceGroup: "Resource group provisioning",
			wantRedis:         "Redis cache ready",
		},
		"NoConditions": {
			observed: map[string]*fnv1.Resource{
				"resource-group": observed(),
				"redis-cache":    mustResource(t, map[string]any{"kind": "RedisCache"}),
			},
			wantResourceGroup: "Resource group provisioning",
			wantRedis:         "Redis cache provisioning",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rsp := run(t, &fnv1.RunFunctionRequest{Observed: &fnv1.State{
				Composite: xr(t, map[string]any{}, nil),
				Resources: tc.observed,
			}})
			wantNoResults(t, rsp)
			want := mustResource(t, map[string]any{"status": map[string]any{"infrastructure": map[string]any{
				"resourceGroup": tc.wantResourceGroup,
				"redis":         tc.wantRedis,
			}}})
			if diff := cmp.Diff(want, rsp.GetDesired().GetComposite(), protocmp.Transform()); diff != "" {
				t.Errorf("desired XR (-want +got):\n%s", diff)
			}
		})
	}
}

// What earlier pipeline steps desire is added to, never replaced.
func TestEarlierStepsAreKept(t *testing.T) {
	rsp := run(t, &fnv1.RunFunctionRequest{
		Observed: &fnv1.State{Composite: xr(t, nil, nil)},
		Desired: &fnv1.State{
			Composite: mustResource(t, map[string]any{"status": map[string]any{
				"earlier":        "kept",
				"infrastructure": map[string]any{"earlier": "kept", "redis": "replaced"},
			}}),
			Resources: map[string]*fnv1.Resource{"earlier": mustResource(t, map[string]any{"apiVersion": "v1", "kind": "ConfigMap"})},
		},
	})
	wantNoResults(t, rsp)
	want := wantResources("West US", "*")
	want["earlier"] = map[string]any{"apiVersion": "v1", "kind": "ConfigMap"}
	got := map[string]any{}
	for n, r := range rsp.GetDesired().GetResources() {
		got[n] = r.GetResource().AsMap()
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("composed resources (-want +got):\n%s", diff)
	}
	wantStatus := map[string]any{
		"earlier": "kept",
		"infrastructure": map[string]any{
			"earlier":       "kept",
			"resourceGroup": "Resource group not found",
			"redis":         "Redis cache not found",
		},
	}
	if diff := cmp.Diff(wantStatus, rsp.GetDesired().GetComposite().GetResource().AsMap()["status"]); diff != "" {
		t.Errorf("status (-want +got):\n%s", diff)
	}
}

// An error composes nothing and leaves what earlier steps desire as it was.
func TestErrorKeepsDesiredState(t *testing.T) {
	earlier := &fnv1.State{Resources: map[string]*fnv1.Resource{
		"earlier": mustResource(t, map[string]any{"apiVersion": "v1", "kind": "ConfigMap"}),
	}}
	rsp := run(t, &fnv1.RunFunctionRequest{
		Observed: &fnv1.State{Composite: xr(t, map[string]any{"region": 1}, nil)},
		Desired:  earlier,
	})
	if r := rsp.GetResults(); len(r) != 1 || r[0].GetSeverity() != fnv1.Severity_SEVERITY_FATAL {
		t.Errorf("results: want one fatal result, got %v", r)
	}
	if diff := cmp.Diff(earlier, rsp.GetDesired(), protocmp.Transform()); diff != "" {
		t.Errorf("desired state (-want +got):\n%s", diff)
	}
}

// alsoRedisCache builds a resource under the name that redisCache uses.
type alsoRedisCache struct{ noValidate }

func (alsoRedisCache) Build(*input) (built, error) {
	resources, err := toComposedResources(map[resource.Name]any{keyRedisCache: map[string]any{"kind": "Other"}})
	return built{resources: resources}, err
}

func TestSameResourceTwiceIsAnError(t *testing.T) {
	_, err := compose(&input{name: "shop"}, []component{redisCache{}, alsoRedisCache{}}, nil)
	want := "more than one component builds the resource redis-cache"
	if err == nil || err.Error() != want {
		t.Errorf("error: want %q, got %v", want, err)
	}
}
