package main

import (
	"maps"
	"slices"

	"k8s.io/utils/ptr"

	helmv1beta1 "dev.upbound.io/models/io/crossplane/m/helm/v1beta1"
	cachev1beta1 "dev.upbound.io/models/io/upbound/m/azure/cache/v1beta1"
	azurev1beta1 "dev.upbound.io/models/io/upbound/m/azure/v1beta1"
)

const (
	resourceNameAnnotation = "crossplane.io/composition-resource-name"
	externalNameAnnotation = "crossplane.io/external-name"
)

// An objectType is what the composed objects of one kind have in common. Their
// names are the prefix with the GlobalApp's name after it.
type objectType struct{ resourceName, apiVersion, kind, namePrefix string }

var (
	resourceGroupType = objectType{
		resourceName: "resource-group",
		apiVersion:   string(azurev1beta1.ResourceGroupAPIVersionazureMUpboundIoV1Beta1),
		kind:         string(azurev1beta1.ResourceGroupKindResourceGroup),
		namePrefix:   "resource-group-",
	}
	redisCacheType = objectType{
		resourceName: "redis-cache",
		apiVersion:   string(cachev1beta1.RedisCacheAPIVersioncacheAzureMUpboundIoV1Beta1),
		kind:         string(cachev1beta1.RedisCacheKindRedisCache),
		namePrefix:   "redis-cache-",
	}
	podinfoType = objectType{
		resourceName: "podinfo",
		apiVersion:   string(helmv1beta1.ReleaseAPIVersionhelmMCrossplaneIoV1Beta1),
		kind:         string(helmv1beta1.ReleaseKindRelease),
		namePrefix:   "podinfo-",
	}
	// The project has no model of a Gslb.
	gslbType = objectType{
		resourceName: "gslb-resource",
		apiVersion:   "k8gb.absa.oss/v1beta1",
		kind:         "Gslb",
		namePrefix:   "failover-ingress-",
	}
)

// composed is a composed object, whole: its spec, and no annotation or label
// besides the given ones and Crossplane's own.
func composed(a app, t objectType, externalName string, extraLabels object, spec any) object {
	annotations := object{resourceNameAnnotation: t.resourceName}
	if externalName != "" {
		annotations[externalNameAnnotation] = externalName
	}
	labels := merge(object{"crossplane.io/composite": a.name}, extraLabels)
	return object{
		"apiVersion": t.apiVersion,
		"kind":       t.kind,
		"metadata": object{
			"name":                      t.namePrefix + a.name,
			"namespace":                 a.namespace,
			"annotations":               annotations,
			"(sort(keys(annotations)))": slices.Sorted(maps.Keys(annotations)),
			"labels":                    labels,
			"(sort(keys(labels)))":      slices.Sorted(maps.Keys(labels)),
		},
		"spec": exact(spec),
	}
}

// The composed objects of a GlobalApp. The values that Crossplane or a provider
// would default (managementPolicies, maxHistory) are written out by the
// functions, so they are expected here.

func resourceGroup(a app, region string, policies ...string) object {
	return composed(a, resourceGroupType, "gslb-demo-rg-"+a.name, object{"demo": "gslb"}, azurev1beta1.ResourceGroupSpec{
		ManagementPolicies: items[azurev1beta1.ResourceGroupSpecManagementPoliciesItem](policies),
		ForProvider:        &azurev1beta1.ResourceGroupSpecForProvider{Location: &region},
	})
}

func redisCache(a app, region string, policies ...string) object {
	return composed(a, redisCacheType, "redis-cache-"+a.name, nil, cachev1beta1.RedisCacheSpec{
		ManagementPolicies: items[cachev1beta1.RedisCacheSpecManagementPoliciesItem](policies),
		ForProvider: &cachev1beta1.RedisCacheSpecForProvider{
			Location: &region,
			ResourceGroupNameSelector: &cachev1beta1.RedisCacheSpecForProviderResourceGroupNameSelector{
				MatchControllerRef: ptr.To(true),
			},
			Capacity:          ptr.To[float32](2),
			Family:            ptr.To("C"),
			SkuName:           ptr.To("Standard"),
			RedisVersion:      ptr.To("6"),
			NonSslPortEnabled: ptr.To(false),
			MinimumTLSVersion: ptr.To("1.2"),
		},
	})
}

// podinfo is installed into the GlobalApp's own namespace. provider-helm creates
// that namespace first, and without forProvider.namespace it fails to.
func podinfo(a app, hostname, cacheHost, geoTag string) object {
	return composed(a, podinfoType, "", nil, helmv1beta1.ReleaseSpec{
		ManagementPolicies: items[helmv1beta1.ReleaseSpecManagementPoliciesItem]([]string{"*"}),
		ForProvider: &helmv1beta1.ReleaseSpecForProvider{
			Chart: &helmv1beta1.ReleaseSpecForProviderChart{
				Name:       ptr.To("podinfo"),
				Repository: ptr.To("https://stefanprodan.github.io/podinfo"),
				Version:    ptr.To("6.5.4"),
			},
			MaxHistory: ptr.To(20),
			Namespace:  &a.namespace,
			Values: &helmv1beta1.ReleaseSpecForProviderValues{
				"ingress": object{
					"enabled":          true,
					"className":        "nginx",
					"additionalLabels": object{"gslb": "failover-ingress"},
					"hosts": []object{{
						"host":  hostname,
						"paths": []object{{"path": "/", "pathType": "Prefix"}},
					}},
				},
				"cache": "tcp://" + cacheHost + ":6380",
				"ui":    object{"message": "Region: " + geoTag},
			},
		},
	})
}

// gslb finds the Ingress of its own podinfo: every GlobalApp gives its Ingress
// the label gslb, and podinfo's chart adds the name of the release.
func gslb(a app, primaryGeoTag string) object {
	return composed(a, gslbType, "", nil, object{
		"strategy": object{"type": "failover", "primaryGeoTag": primaryGeoTag},
		"resourceRef": object{
			"apiVersion": "networking.k8s.io/v1",
			"kind":       "Ingress",
			"matchLabels": object{
				"gslb":                   "failover-ingress",
				"app.kubernetes.io/name": "podinfo-" + a.name,
			},
		},
	})
}

// items are the values as a list of a model's type, which is never left out.
func items[T ~string](values []string) *[]T {
	out := make([]T, 0, len(values))
	for _, v := range values {
		out = append(out, T(v))
	}
	return &out
}

// observed is an observed object. It has a status, unless that is nil, and
// nothing of what the functions set, so whatever a test finds in the composed
// object comes from the functions. Only observedPodinfoWithCache has a part of
// its spec, which the functions read.
func observed(a app, t objectType, status object) object {
	o := object{
		"apiVersion": t.apiVersion,
		"kind":       t.kind,
		"metadata": object{
			"name":        t.namePrefix + a.name,
			"namespace":   a.namespace,
			"annotations": object{resourceNameAnnotation: t.resourceName},
		},
	}
	if status != nil {
		o["status"] = status
	}
	return o
}

// conditions is the status of an observed object that has been synced and whose
// condition Ready is ready.
func conditions(ready string) object {
	const at = "2026-01-01T00:00:00Z"
	reason := "Creating"
	if ready == "True" {
		reason = "Available"
	}
	return object{"conditions": []object{
		{"type": "Synced", "status": "True", "reason": "ReconcileSuccess", "lastTransitionTime": at},
		{"type": "Ready", "status": ready, "reason": reason, "lastTransitionTime": at},
	}}
}

func observedResourceGroup(a app, ready string) object {
	return observed(a, resourceGroupType, conditions(ready))
}

// observedCache has no host name if cacheHost is empty.
func observedCache(a app, ready, cacheHost string) object {
	status := conditions(ready)
	if cacheHost != "" {
		status["atProvider"] = object{"hostname": cacheHost}
	}
	return observed(a, redisCacheType, status)
}

func observedPodinfo(a app, ready, helmState string) object {
	return observed(a, podinfoType, merge(conditions(ready), object{"atProvider": object{"state": helmState}}))
}

// observedPodinfoWithCache is a deployed podinfo whose values have the address of
// this cache.
func observedPodinfoWithCache(a app, cacheHost string) object {
	return merge(observedPodinfo(a, "True", "deployed"), object{
		"spec": object{"forProvider": object{"values": object{"cache": "tcp://" + cacheHost + ":6380"}}},
	})
}

func observedGslb(a app, status object) object {
	return observed(a, gslbType, status)
}
