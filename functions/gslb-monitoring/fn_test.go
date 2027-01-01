package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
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

// requestFor has the GlobalApp shop with this spec, and a Gslb with this status
// unless it is nil. A nil spec is left out.
func requestFor(t *testing.T, spec, gslbStatus map[string]any) *fnv1.RunFunctionRequest {
	t.Helper()
	xr := map[string]any{
		"apiVersion": "example.upbound.io/v1alpha1",
		"kind":       "GlobalApp",
		"metadata":   map[string]any{"name": "shop", "namespace": "web"},
	}
	if spec != nil {
		xr["spec"] = spec
	}
	req := &fnv1.RunFunctionRequest{Observed: &fnv1.State{Composite: mustResource(t, xr)}}
	if gslbStatus != nil {
		req.Observed.Resources = map[string]*fnv1.Resource{
			"gslb-resource": mustResource(t, map[string]any{"status": gslbStatus}),
		}
	}
	return req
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

// gslbStatusOf runs the function and returns status.gslb, whole.
func gslbStatusOf(t *testing.T, req *fnv1.RunFunctionRequest) map[string]any {
	t.Helper()
	rsp := run(t, req)
	wantNoResults(t, rsp)
	status, _ := rsp.GetDesired().GetComposite().GetResource().AsMap()["status"].(map[string]any)
	gslb, _ := status["gslb"].(map[string]any)
	return gslb
}

// wantFields compares only the fields that want names.
func wantFields(t *testing.T, want, got map[string]any) {
	t.Helper()
	some := map[string]any{}
	for k := range want {
		if v, ok := got[k]; ok {
			some[k] = v
		}
	}
	if diff := cmp.Diff(want, some); diff != "" {
		t.Errorf("status.gslb (-want +got):\n%s", diff)
	}
}

// reported is the status of a Gslb whose one host, shop.example.net, is healthy.
func reported(healthyRecords, exposedIPs any) map[string]any {
	return map[string]any{
		"geoTag":         "us",
		"serviceHealth":  map[string]any{"shop.example.net": "Healthy"},
		"healthyRecords": map[string]any{"shop.example.net": healthyRecords},
		"loadBalancer":   map[string]any{"exposedIps": exposedIPs},
	}
}

func with(m map[string]any, key string, value any) map[string]any {
	m = maps.Clone(m)
	m[key] = value
	return m
}

func without(m map[string]any, key string) map[string]any {
	m = maps.Clone(m)
	delete(m, key)
	return m
}

var shopSpec = map[string]any{"hostname": "shop.example.net"}

// The desired XR, whole: a field is there or not as the cases say, false is
// written out, and nothing else is set.
func TestDesiredXR(t *testing.T) {
	cases := map[string]struct {
		spec map[string]any
		gslb map[string]any
		want map[string]any
	}{
		"NoGslbNoSpec": {want: map[string]any{
			"healthy":           "GSLB resource not found",
			"isActiveCluster":   false,
			"recommendedPolicy": "*",
			"policyReason":      "GSLB not available",
			"autoApplyEnabled":  false,
			"appliedPolicy":     "*",
			"autoApplyStatus":   "Manual policy used: *",
		}},
		"GslbWithoutStatus": {spec: shopSpec, gslb: map[string]any{}, want: map[string]any{
			"healthy":             "No GSLB serviceHealth data available",
			"geoTag":              "unknown",
			"isActiveCluster":     false,
			"recommendedPolicy":   "Observe",
			"policyReason":        "GSLB unhealthy or traffic routed elsewhere",
			"debugHealthyRecords": "[]",
			"debugExposedIps":     "[]",
			"autoApplyEnabled":    false,
			"appliedPolicy":       "*",
			"autoApplyStatus":     "Manual policy used: *",
		}},
		"ActiveAutomatic": {
			spec: with(with(shopSpec, "autoApplyRecommendedPolicy", true), "managementPolicies", []any{"Observe"}),
			gslb: reported([]any{"10.0.0.2", "10.0.0.1"}, []any{"10.0.0.2", "10.0.0.1"}),
			want: map[string]any{
				"healthy":             "All 1 GSLB domains are healthy",
				"geoTag":              "us",
				"isActiveCluster":     true,
				"recommendedPolicy":   "*",
				"policyReason":        "GSLB healthy and cluster is active",
				"debugHealthyRecords": "[10.0.0.2, 10.0.0.1]",
				"debugExposedIps":     "[10.0.0.2, 10.0.0.1]",
				"autoApplyEnabled":    true,
				"appliedPolicy":       "*",
				"autoApplyStatus":     "Policy automatically applied: *",
			},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rsp := run(t, requestFor(t, tc.spec, tc.gslb))
			wantNoResults(t, rsp)
			if got := rsp.GetDesired().GetResources(); len(got) != 0 {
				t.Errorf("composed resources: want none, got %v", got)
			}
			want := mustResource(t, map[string]any{"status": map[string]any{"gslb": tc.want}})
			if diff := cmp.Diff(want, rsp.GetDesired().GetComposite(), protocmp.Transform()); diff != "" {
				t.Errorf("desired XR (-want +got):\n%s", diff)
			}
		})
	}
}

// The cluster is active when the healthy records of the GlobalApp's host name
// are its own addresses, in the same order.
func TestActive(t *testing.T) {
	a, b, c := "10.0.0.1", "10.0.0.2", "10.0.0.3"
	cases := map[string]struct {
		spec    map[string]any
		gslb    map[string]any
		active  bool
		records string
		ips     string
	}{
		"Same":             {gslb: reported([]any{b, a}, []any{b, a}), active: true, records: "[10.0.0.2, 10.0.0.1]", ips: "[10.0.0.2, 10.0.0.1]"},
		"AnotherOrder":     {gslb: reported([]any{a, b}, []any{b, a}), records: "[10.0.0.1, 10.0.0.2]", ips: "[10.0.0.2, 10.0.0.1]"},
		"AnotherCluster":   {gslb: reported([]any{c}, []any{a}), records: "[10.0.0.3]", ips: "[10.0.0.1]"},
		"FewerRecords":     {gslb: reported([]any{a}, []any{a, b}), records: "[10.0.0.1]", ips: "[10.0.0.1, 10.0.0.2]"},
		"MoreRecords":      {gslb: reported([]any{a, b}, []any{a}), records: "[10.0.0.1, 10.0.0.2]", ips: "[10.0.0.1]"},
		"BothEmpty":        {gslb: reported([]any{}, []any{}), records: "[]", ips: "[]"},
		"BothNull":         {gslb: reported(nil, nil), records: "[]", ips: "[]"},
		"NoRecords":        {gslb: without(reported(nil, []any{a}), "healthyRecords"), records: "[]", ips: "[10.0.0.1]"},
		"NoLoadBalancer":   {gslb: without(reported([]any{a}, nil), "loadBalancer"), records: "[10.0.0.1]", ips: "[]"},
		"OtherHostRecords": {gslb: with(reported(nil, []any{a}), "healthyRecords", map[string]any{"www.example.net": []any{a}}), records: "[]", ips: "[10.0.0.1]"},
		// An empty host name counts as not set.
		"DefaultHost": {
			spec:   map[string]any{"hostname": ""},
			gslb:   with(reported(nil, []any{a}), "healthyRecords", map[string]any{"globalapp.cloud.example.com": []any{a}}),
			active: true, records: "[10.0.0.1]", ips: "[10.0.0.1]",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			spec := shopSpec
			if tc.spec != nil {
				spec = tc.spec
			}
			// The host is healthy in every case, so only active decides.
			policy := "Observe"
			if tc.active {
				policy = "*"
			}
			wantFields(t, map[string]any{
				"isActiveCluster":     tc.active,
				"recommendedPolicy":   policy,
				"debugHealthyRecords": tc.records,
				"debugExposedIps":     tc.ips,
			}, gslbStatusOf(t, requestFor(t, spec, tc.gslb)))
		})
	}
}

// An active cluster gets the recommendation "*" only when every host is healthy.
func TestHealth(t *testing.T) {
	cases := map[string]struct {
		health any
		want   string
		policy string
	}{
		"OneHost":    {health: map[string]any{"a.example.com": "Healthy"}, want: "All 1 GSLB domains are healthy", policy: "*"},
		"AllHealthy": {health: map[string]any{"a.example.com": "Healthy", "b.example.com": "Healthy"}, want: "All 2 GSLB domains are healthy", policy: "*"},
		"OneOfThree": {
			health: map[string]any{"a.example.com": "Healthy", "b.example.com": "NotFound", "c.example.com": "Healthy"},
			want:   "GSLB UNHEALTHY: [b.example.com] (1/3 unhealthy)", policy: "Observe",
		},
		"TwoOfThree": {
			health: map[string]any{"b.example.com": "Unhealthy", "c.example.com": "Healthy", "a.example.com": "Unhealthy"},
			want:   "GSLB UNHEALTHY: [a.example.com, b.example.com] (2/3 unhealthy)", policy: "Observe",
		},
		"NoHosts":  {health: map[string]any{}, want: "No GSLB serviceHealth data available", policy: "Observe"},
		"NoHealth": {health: nil, want: "No GSLB serviceHealth data available", policy: "Observe"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ips := []any{"10.0.0.1"}
			reason := "GSLB unhealthy or traffic routed elsewhere"
			if tc.policy == "*" {
				reason = "GSLB healthy and cluster is active"
			}
			wantFields(t, map[string]any{
				"healthy":           tc.want,
				"isActiveCluster":   true,
				"recommendedPolicy": tc.policy,
				"policyReason":      reason,
			}, gslbStatusOf(t, requestFor(t, shopSpec, with(reported(ips, ips), "serviceHealth", tc.health))))
		})
	}
}

// managementPolicies decides the recommendation only without a Gslb, and names
// the applied policy only when it is set by hand.
func TestPolicy(t *testing.T) {
	passive := reported([]any{"10.9.0.1"}, []any{"10.0.0.1"})
	cases := map[string]struct {
		policies    any
		automatic   bool
		gslb        map[string]any
		recommended string
		applied     string
	}{
		"ManualOne":             {policies: []any{"Observe"}, recommended: "Observe", applied: "Observe"},
		"ManualSeveral":         {policies: []any{"Create", "Observe"}, recommended: "Create", applied: "Create"},
		"ManualNone":            {policies: []any{}, recommended: "*", applied: "*"},
		"ManualEmptyText":       {policies: []any{"", "Observe"}, recommended: "*", applied: ""},
		"ManualSeveralWithGslb": {policies: []any{"Create", "Observe"}, gslb: passive, recommended: "Observe", applied: "Create"},
		"AutomaticSeveral":      {policies: []any{"Create", "Observe"}, automatic: true, recommended: "Create", applied: "Create"},
		"AutomaticNone":         {policies: []any{}, automatic: true, recommended: "*", applied: "*"},
		"AutomaticEmptyText":    {policies: []any{""}, automatic: true, recommended: "*", applied: "*"},
		"AutomaticWithGslb":     {policies: []any{"Create", "Update"}, automatic: true, gslb: passive, recommended: "Observe", applied: "Observe"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			text := "Manual policy used: "
			if tc.automatic {
				text = "Policy automatically applied: "
			}
			spec := with(with(shopSpec, "managementPolicies", tc.policies), "autoApplyRecommendedPolicy", tc.automatic)
			wantFields(t, map[string]any{
				"recommendedPolicy": tc.recommended,
				"autoApplyEnabled":  tc.automatic,
				"appliedPolicy":     tc.applied,
				"autoApplyStatus":   text + tc.applied,
			}, gslbStatusOf(t, requestFor(t, spec, tc.gslb)))
		})
	}
}

// Without a geo tag of the Gslb the status says so, since podinfo shows it.
func TestGeoTag(t *testing.T) {
	ips := []any{"10.0.0.1"}
	cases := map[string]struct {
		gslb map[string]any
		want string
	}{
		"Set":     {gslb: reported(ips, ips), want: "us"},
		"Empty":   {gslb: with(reported(ips, ips), "geoTag", ""), want: "unknown"},
		"Missing": {gslb: without(reported(ips, ips), "geoTag"), want: "unknown"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			wantFields(t, map[string]any{"geoTag": tc.want}, gslbStatusOf(t, requestFor(t, shopSpec, tc.gslb)))
		})
	}
}

// The same Gslb gives the same text on every run, although a map of hosts has no
// order.
func TestSameTextOnEveryRun(t *testing.T) {
	health := map[string]any{}
	for i := range 9 {
		health[fmt.Sprintf("%d.example.com", 9-i)] = "Unhealthy"
	}
	want := "GSLB UNHEALTHY: [1.example.com, 2.example.com, 3.example.com, 4.example.com, 5.example.com, " +
		"6.example.com, 7.example.com, 8.example.com, 9.example.com] (9/9 unhealthy)"
	for range 50 {
		got := gslbStatusOf(t, requestFor(t, shopSpec, map[string]any{"serviceHealth": health}))
		if got["healthy"] != want {
			t.Fatalf("status.gslb.healthy: want %q, got %q", want, got["healthy"])
		}
	}
}

// What earlier pipeline steps desire is added to, never replaced.
func TestEarlierStepsAreKept(t *testing.T) {
	application := map[string]any{"podinfo": "Creating Podinfo", "gslb": "Waiting for Podinfo"}
	earlier := mustResource(t, map[string]any{"apiVersion": "v1", "kind": "ConfigMap"})
	earlier.Ready = fnv1.Ready_READY_TRUE
	req := requestFor(t, nil, nil)
	req.Desired = &fnv1.State{
		Composite: mustResource(t, map[string]any{"status": map[string]any{"application": application}}),
		Resources: map[string]*fnv1.Resource{"earlier": earlier},
	}
	rsp := run(t, req)
	wantNoResults(t, rsp)
	if diff := cmp.Diff(req.GetDesired().GetResources(), rsp.GetDesired().GetResources(), protocmp.Transform()); diff != "" {
		t.Errorf("composed resources (-want +got):\n%s", diff)
	}
	status, _ := rsp.GetDesired().GetComposite().GetResource().AsMap()["status"].(map[string]any)
	if diff := cmp.Diff(application, status["application"]); diff != "" {
		t.Errorf("status.application (-want +got):\n%s", diff)
	}
	if status["gslb"] == nil {
		t.Error("status.gslb: want it set, got none")
	}
}

// An error leaves what earlier steps desire as it was.
func TestErrorKeepsDesiredState(t *testing.T) {
	cases := map[string]*fnv1.RunFunctionRequest{
		"XR":   requestFor(t, map[string]any{"hostname": 1}, nil),
		"Gslb": requestFor(t, shopSpec, map[string]any{"healthyRecords": "10.0.0.1"}),
	}
	for name, req := range cases {
		t.Run(name, func(t *testing.T) {
			req.Desired = &fnv1.State{Resources: map[string]*fnv1.Resource{
				"earlier": mustResource(t, map[string]any{"apiVersion": "v1", "kind": "ConfigMap"}),
			}}
			rsp := run(t, req)
			if r := rsp.GetResults(); len(r) != 1 || r[0].GetSeverity() != fnv1.Severity_SEVERITY_FATAL {
				t.Errorf("results: want one fatal result, got %v", r)
			}
			if diff := cmp.Diff(req.GetDesired(), rsp.GetDesired(), protocmp.Transform()); diff != "" {
				t.Errorf("desired state (-want +got):\n%s", diff)
			}
		})
	}
}

// fixed builds a resource that is always called fixed.
type fixed struct{ noValidate }

func (fixed) Build(*input) (built, error) {
	return built{resources: map[resource.Name]*resource.DesiredComposed{"fixed": resource.NewDesiredComposed()}}, nil
}

func TestSameResourceTwiceIsAnError(t *testing.T) {
	_, err := compose(&input{}, []component{fixed{}, fixed{}}, nil)
	want := "more than one component builds the resource fixed"
	if err == nil || err.Error() != want {
		t.Errorf("error: want %q, got %v", want, err)
	}
}
