package main

import (
	"context"
	"encoding/json"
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

// observed is an observed object with this status. A nil status is left out.
func observed(t *testing.T, status map[string]any) *fnv1.Resource {
	t.Helper()
	v := map[string]any{}
	if status != nil {
		v["status"] = status
	}
	return mustResource(t, v)
}

func cache(t *testing.T, hostname string) *fnv1.Resource {
	t.Helper()
	return observed(t, map[string]any{"atProvider": map[string]any{"hostname": hostname}})
}

func release(t *testing.T, state string) *fnv1.Resource {
	t.Helper()
	return observed(t, map[string]any{"atProvider": map[string]any{"state": state}})
}

// releaseWith is a deployed release whose spec has these values.
func releaseWith(t *testing.T, values map[string]any) *fnv1.Resource {
	t.Helper()
	return mustResource(t, map[string]any{
		"spec":   map[string]any{"forProvider": map[string]any{"values": values}},
		"status": map[string]any{"atProvider": map[string]any{"state": "deployed"}},
	})
}

func gslbWith(t *testing.T, serviceHealth map[string]any) *fnv1.Resource {
	t.Helper()
	return observed(t, map[string]any{"serviceHealth": serviceHealth})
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

func composedResources(rsp *fnv1.RunFunctionResponse) map[string]any {
	got := map[string]any{}
	for n, r := range rsp.GetDesired().GetResources() {
		got[n] = r.GetResource().AsMap()
	}
	return got
}

// wantResources are the complete composed resources of the GlobalApp shop, whose
// cache has the host name cache.example.net.
func wantResources(hostname, primaryGeoTag, geoTag string) map[string]any {
	return map[string]any{
		"podinfo": map[string]any{
			"apiVersion": "helm.m.crossplane.io/v1beta1",
			"kind":       "Release",
			"metadata":   map[string]any{"name": "podinfo-shop"},
			"spec": map[string]any{
				"managementPolicies": []any{"*"},
				"forProvider": map[string]any{
					"namespace": "web",
					"chart": map[string]any{
						"name":       "podinfo",
						"repository": "https://stefanprodan.github.io/podinfo",
						"version":    "6.5.4",
					},
					"maxHistory": float64(20),
					"values": map[string]any{
						"ingress": map[string]any{
							"enabled":          true,
							"className":        "nginx",
							"additionalLabels": map[string]any{"gslb": "failover-ingress"},
							"hosts": []any{map[string]any{
								"host":  hostname,
								"paths": []any{map[string]any{"path": "/", "pathType": "Prefix"}},
							}},
						},
						"cache": "tcp://cache.example.net:6380",
						"ui":    map[string]any{"message": "Region: " + geoTag},
					},
				},
			},
		},
		"gslb-resource": map[string]any{
			"apiVersion": "k8gb.absa.oss/v1beta1",
			"kind":       "Gslb",
			"metadata":   map[string]any{"name": "failover-ingress-shop", "namespace": "web"},
			"spec": map[string]any{
				"strategy": map[string]any{"type": "failover", "primaryGeoTag": primaryGeoTag},
				"resourceRef": map[string]any{
					"apiVersion": "networking.k8s.io/v1",
					"kind":       "Ingress",
					"matchLabels": map[string]any{
						"gslb":                   "failover-ingress",
						"app.kubernetes.io/name": "podinfo-shop",
					},
				},
			},
		},
	}
}

func TestResources(t *testing.T) {
	const defaultHost = "globalapp.cloud.example.com"
	cases := map[string]struct {
		spec   map[string]any
		status map[string]any
		gslb   *fnv1.Resource
		want   map[string]any
	}{
		"NoSpec":    {want: wantResources(defaultHost, "eu", "unknown")},
		"EmptySpec": {spec: map[string]any{}, want: wantResources(defaultHost, "eu", "unknown")},
		"EmptyTexts": {
			spec:   map[string]any{"hostname": "", "primaryGeoTag": ""},
			status: map[string]any{"gslb": map[string]any{"geoTag": ""}},
			want:   wantResources(defaultHost, "eu", "unknown"),
		},
		"AllSet": {
			spec:   map[string]any{"hostname": "shop.example.net", "primaryGeoTag": "us"},
			status: map[string]any{"gslb": map[string]any{"geoTag": "ap"}},
			want:   wantResources("shop.example.net", "us", "ap"),
		},
		// The geo tag comes from the XR's status, not from the Gslb.
		"GeoTagOnlyInGslb": {
			gslb: observed(t, map[string]any{"geoTag": "us"}),
			want: wantResources(defaultHost, "eu", "unknown"),
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			resources := map[string]*fnv1.Resource{"redis-cache": cache(t, "cache.example.net")}
			if tc.gslb != nil {
				resources["gslb-resource"] = tc.gslb
			}
			rsp := run(t, &fnv1.RunFunctionRequest{Observed: &fnv1.State{
				Composite: xr(t, tc.spec, tc.status),
				Resources: resources,
			}})
			wantNoResults(t, rsp)
			if diff := cmp.Diff(tc.want, composedResources(rsp)); diff != "" {
				t.Errorf("composed resources (-want +got):\n%s", diff)
			}
		})
	}
}

// The ways in which the cache has no host name. Nil is a cache that isn't there.
func cachesWithoutHost(t *testing.T) map[string]*fnv1.Resource {
	t.Helper()
	return map[string]*fnv1.Resource{
		"NoCache":       nil,
		"NoStatus":      observed(t, nil),
		"NoHostname":    observed(t, map[string]any{"atProvider": map[string]any{}}),
		"EmptyHostname": cache(t, ""),
	}
}

// Without a host name of the cache podinfo and the Gslb stay, each for itself,
// when they are there, and wait when they aren't. podinfo keeps the address of
// the cache that it has, and every other value is the GlobalApp's.
func TestWithoutCacheHost(t *testing.T) {
	const host = "globalapp.cloud.example.com"
	all := wantResources(host, "eu", "unknown") // podinfo has the address tcp://cache.example.net:6380
	podinfo := releaseWith(t, map[string]any{
		"cache": "tcp://cache.example.net:6380",
		"ui":    map[string]any{"message": "an earlier message"},
		"other": "value",
	})
	gslb := gslbWith(t, map[string]any{host: "Healthy"})

	withoutAddress := wantResources(host, "eu", "unknown")["podinfo"].(map[string]any)
	delete(withoutAddress["spec"].(map[string]any)["forProvider"].(map[string]any)["values"].(map[string]any), "cache")

	cases := map[string]struct {
		observed map[string]*fnv1.Resource
		want     map[string]any
	}{
		"NothingThere": {want: map[string]any{}},
		"BothThere": {
			observed: map[string]*fnv1.Resource{"podinfo": podinfo, "gslb-resource": gslb},
			want:     all,
		},
		"OnlyPodinfoThere": {
			observed: map[string]*fnv1.Resource{"podinfo": podinfo},
			want:     map[string]any{"podinfo": all["podinfo"]},
		},
		"OnlyGslbThere": {
			observed: map[string]*fnv1.Resource{"gslb-resource": gslb},
			want:     map[string]any{"gslb-resource": all["gslb-resource"]},
		},
		// An address that podinfo doesn't have isn't made up.
		"PodinfoWithoutAddress": {
			observed: map[string]*fnv1.Resource{"podinfo": release(t, "deployed")},
			want:     map[string]any{"podinfo": withoutAddress},
		},
	}
	for name, tc := range cases {
		for cacheName, redisCache := range cachesWithoutHost(t) {
			t.Run(name+"/"+cacheName, func(t *testing.T) {
				resources := maps.Clone(tc.observed)
				if redisCache != nil {
					if resources == nil {
						resources = map[string]*fnv1.Resource{}
					}
					resources["redis-cache"] = redisCache
				}
				rsp := run(t, &fnv1.RunFunctionRequest{Observed: &fnv1.State{
					Composite: xr(t, nil, nil),
					Resources: resources,
				}})
				wantNoResults(t, rsp)
				if diff := cmp.Diff(tc.want, composedResources(rsp)); diff != "" {
					t.Errorf("composed resources (-want +got):\n%s", diff)
				}
			})
		}
	}
}

// The host name of the cache wins over the address that podinfo has.
func TestNewCacheHost(t *testing.T) {
	rsp := run(t, &fnv1.RunFunctionRequest{Observed: &fnv1.State{
		Composite: xr(t, nil, nil),
		Resources: map[string]*fnv1.Resource{
			"redis-cache": cache(t, "cache.example.net"),
			"podinfo":     releaseWith(t, map[string]any{"cache": "tcp://earlier.example.net:6380"}),
		},
	}})
	wantNoResults(t, rsp)
	want := wantResources("globalapp.cloud.example.com", "eu", "unknown")
	if diff := cmp.Diff(want, composedResources(rsp)); diff != "" {
		t.Errorf("composed resources (-want +got):\n%s", diff)
	}
}

// The Gslb is ready when it has hosts and every one is healthy. Otherwise its
// readiness stays unspecified, and podinfo's always does.
func TestReadiness(t *testing.T) {
	cases := map[string]struct {
		gslb *fnv1.Resource
		want fnv1.Ready
	}{
		"NotObserved":  {want: fnv1.Ready_READY_UNSPECIFIED},
		"NoStatus":     {gslb: observed(t, nil), want: fnv1.Ready_READY_UNSPECIFIED},
		"NoHealth":     {gslb: observed(t, map[string]any{"geoTag": "us"}), want: fnv1.Ready_READY_UNSPECIFIED},
		"NoHosts":      {gslb: gslbWith(t, map[string]any{}), want: fnv1.Ready_READY_UNSPECIFIED},
		"Healthy":      {gslb: gslbWith(t, map[string]any{"a": "Healthy"}), want: fnv1.Ready_READY_TRUE},
		"AllHealthy":   {gslb: gslbWith(t, map[string]any{"a": "Healthy", "b": "Healthy"}), want: fnv1.Ready_READY_TRUE},
		"OneUnhealthy": {gslb: gslbWith(t, map[string]any{"a": "Healthy", "b": "Unhealthy", "c": "Healthy"}), want: fnv1.Ready_READY_UNSPECIFIED},
		"NotFound":     {gslb: gslbWith(t, map[string]any{"a": "NotFound"}), want: fnv1.Ready_READY_UNSPECIFIED},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			resources := map[string]*fnv1.Resource{
				"redis-cache": cache(t, "cache.example.net"),
				"podinfo":     release(t, "deployed"),
			}
			if tc.gslb != nil {
				resources["gslb-resource"] = tc.gslb
			}
			rsp := run(t, &fnv1.RunFunctionRequest{Observed: &fnv1.State{
				Composite: xr(t, nil, nil),
				Resources: resources,
			}})
			wantNoResults(t, rsp)
			desired := rsp.GetDesired().GetResources()
			if desired["podinfo"] == nil || desired["gslb-resource"] == nil {
				t.Fatalf("composed resources: want podinfo and gslb-resource, got %v", desired)
			}
			if got := desired["gslb-resource"].GetReady(); got != tc.want {
				t.Errorf("gslb-resource: readiness: want %v, got %v", tc.want, got)
			}
			if got := desired["podinfo"].GetReady(); got != fnv1.Ready_READY_UNSPECIFIED {
				t.Errorf("podinfo: readiness: want it left to a later step, got %v", got)
			}
		})
	}
}

// The status tells how far podinfo and the Gslb are. Nothing else is in the
// desired XR: no connection details and no readiness.
func TestStatus(t *testing.T) {
	host := cache(t, "cache.example.net")
	anyGslb := observed(t, nil)
	cases := map[string]struct {
		observed    map[string]*fnv1.Resource
		wantPodinfo string
		wantGslb    string
	}{
		"NothingObserved": {
			wantPodinfo: "Waiting for Redis hostname",
			wantGslb:    "Waiting for application deployment",
		},
		"CacheLostHostname": {
			observed:    map[string]*fnv1.Resource{"redis-cache": cache(t, ""), "podinfo": release(t, "deployed"), "gslb-resource": anyGslb},
			wantPodinfo: "Podinfo deployed, waiting for Redis hostname",
			wantGslb:    "GSLB resource created",
		},
		"CacheLostHostnamePodinfoPending": {
			observed:    map[string]*fnv1.Resource{"redis-cache": cache(t, ""), "podinfo": release(t, "pending-upgrade"), "gslb-resource": anyGslb},
			wantPodinfo: "Podinfo deploying, waiting for Redis hostname",
			wantGslb:    "GSLB resource created",
		},
		"CacheLostHostnameWithoutGslb": {
			observed:    map[string]*fnv1.Resource{"podinfo": release(t, "deployed")},
			wantPodinfo: "Podinfo deployed, waiting for Redis hostname",
			wantGslb:    "Waiting for Redis hostname",
		},
		"CacheLostHostnameWithoutPodinfo": {
			observed:    map[string]*fnv1.Resource{"gslb-resource": anyGslb},
			wantPodinfo: "Waiting for Redis hostname",
			wantGslb:    "Waiting for application deployment",
		},
		"OnlyCache": {
			observed:    map[string]*fnv1.Resource{"redis-cache": host},
			wantPodinfo: "Creating Podinfo with Redis: cache.example.net",
			wantGslb:    "Waiting for Podinfo",
		},
		"GslbWithoutPodinfo": {
			observed:    map[string]*fnv1.Resource{"redis-cache": host, "gslb-resource": anyGslb},
			wantPodinfo: "Creating Podinfo with Redis: cache.example.net",
			wantGslb:    "Waiting for Podinfo",
		},
		// Without a Gslb the state of podinfo makes no difference.
		"PodinfoDeployedWithoutGslb": {
			observed:    map[string]*fnv1.Resource{"redis-cache": host, "podinfo": release(t, "deployed")},
			wantPodinfo: "Podinfo ready, creating GSLB",
			wantGslb:    "Creating GSLB resource",
		},
		"PodinfoFailedWithoutGslb": {
			observed:    map[string]*fnv1.Resource{"redis-cache": host, "podinfo": release(t, "failed")},
			wantPodinfo: "Podinfo ready, creating GSLB",
			wantGslb:    "Creating GSLB resource",
		},
		"PodinfoPending": {
			observed:    map[string]*fnv1.Resource{"redis-cache": host, "podinfo": release(t, "pending-install"), "gslb-resource": anyGslb},
			wantPodinfo: "Podinfo deploying with Redis: cache.example.net",
			wantGslb:    "GSLB resource created",
		},
		"PodinfoWithoutStatus": {
			observed:    map[string]*fnv1.Resource{"redis-cache": host, "podinfo": observed(t, nil), "gslb-resource": anyGslb},
			wantPodinfo: "Podinfo deploying with Redis: cache.example.net",
			wantGslb:    "GSLB resource created",
		},
		"PodinfoDeployed": {
			observed:    map[string]*fnv1.Resource{"redis-cache": host, "podinfo": release(t, "deployed"), "gslb-resource": anyGslb},
			wantPodinfo: "Podinfo deployed with Redis: cache.example.net",
			wantGslb:    "GSLB resource created",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rsp := run(t, &fnv1.RunFunctionRequest{Observed: &fnv1.State{
				Composite: xr(t, map[string]any{}, nil),
				Resources: tc.observed,
			}})
			wantNoResults(t, rsp)
			want := mustResource(t, map[string]any{"status": map[string]any{"application": map[string]any{
				"podinfo": tc.wantPodinfo,
				"gslb":    tc.wantGslb,
			}}})
			if diff := cmp.Diff(want, rsp.GetDesired().GetComposite(), protocmp.Transform()); diff != "" {
				t.Errorf("desired XR (-want +got):\n%s", diff)
			}
		})
	}
}

// What earlier pipeline steps desire is added to, never replaced.
func TestEarlierStepsAreKept(t *testing.T) {
	infrastructure := map[string]any{"resourceGroup": "Resource group ready", "redis": "Redis cache ready"}
	earlier := mustResource(t, map[string]any{"apiVersion": "v1", "kind": "ConfigMap"})
	earlier.Ready = fnv1.Ready_READY_TRUE
	rsp := run(t, &fnv1.RunFunctionRequest{
		Observed: &fnv1.State{
			Composite: xr(t, nil, nil),
			Resources: map[string]*fnv1.Resource{"redis-cache": cache(t, "cache.example.net")},
		},
		Desired: &fnv1.State{
			Composite: mustResource(t, map[string]any{"status": map[string]any{
				"infrastructure": infrastructure,
				"application":    map[string]any{"earlier": "kept", "podinfo": "replaced"},
			}}),
			Resources: map[string]*fnv1.Resource{"earlier": earlier},
		},
	})
	wantNoResults(t, rsp)
	want := wantResources("globalapp.cloud.example.com", "eu", "unknown")
	want["earlier"] = map[string]any{"apiVersion": "v1", "kind": "ConfigMap"}
	if diff := cmp.Diff(want, composedResources(rsp)); diff != "" {
		t.Errorf("composed resources (-want +got):\n%s", diff)
	}
	if got := rsp.GetDesired().GetResources()["earlier"].GetReady(); got != fnv1.Ready_READY_TRUE {
		t.Errorf("earlier: readiness: want it kept, got %v", got)
	}
	wantStatus := map[string]any{
		"infrastructure": infrastructure,
		"application": map[string]any{
			"earlier": "kept",
			"podinfo": "Creating Podinfo with Redis: cache.example.net",
			"gslb":    "Waiting for Podinfo",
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
		Observed: &fnv1.State{
			Composite: xr(t, map[string]any{"hostname": 1}, nil),
			Resources: map[string]*fnv1.Resource{"redis-cache": cache(t, "cache.example.net")},
		},
		Desired: earlier,
	})
	if r := rsp.GetResults(); len(r) != 1 || r[0].GetSeverity() != fnv1.Severity_SEVERITY_FATAL {
		t.Errorf("results: want one fatal result, got %v", r)
	}
	if diff := cmp.Diff(earlier, rsp.GetDesired(), protocmp.Transform()); diff != "" {
		t.Errorf("desired state (-want +got):\n%s", diff)
	}
}

// alsoGslb builds a resource under the name that gslb uses.
type alsoGslb struct{ noValidate }

func (alsoGslb) Build(*input) (built, error) {
	resources, err := toComposedResources(map[resource.Name]any{keyGslb: map[string]any{"kind": "Other"}})
	return built{resources: resources}, err
}

func TestSameResourceTwiceIsAnError(t *testing.T) {
	host := "cache.example.net"
	_, err := compose(&input{name: "shop", cacheHost: &host}, []component{gslb{}, alsoGslb{}}, nil)
	want := "more than one component builds the resource gslb-resource"
	if err == nil || err.Error() != want {
		t.Errorf("error: want %q, got %v", want, err)
	}
}
