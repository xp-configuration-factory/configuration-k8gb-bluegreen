package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/errors"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/request"
	"github.com/crossplane/function-sdk-go/resource"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	examplev1alpha1 "dev.upbound.io/models/io/upbound/example/v1alpha1"
)

// keyRedisCache is the composition resource name that the pipeline's first step
// gives the cache.
const keyRedisCache resource.Name = "redis-cache"

// input is everything a run needs, read once from the request and never
// changed.
type input struct {
	name      string  // the XR's, which decides the names of both resources
	namespace *string // the XR's, which is nil only in a local render

	hostname      string
	primaryGeoTag string
	// geoTag is from the XR's status: the next pipeline step read it from the Gslb
	// in an earlier reconcile.
	geoTag string

	// cacheHost is nil as long as the cache has no host name. Nothing is created
	// then, and what exists already stays. A cache that had one loses it when its
	// object is deleted, until the provider has observed the new object.
	cacheHost *string

	podinfo observedPodinfo
	gslb    observedGslb
}

type observedPodinfo struct {
	exists   bool
	deployed bool // Helm has deployed the release
	// cacheAddress is the address of the cache in the release's values, nil if they
	// have none.
	cacheAddress *string
}

type observedGslb struct {
	exists  bool
	healthy bool // it has hosts, and every one is healthy
}

func newInput(req *fnv1.RunFunctionRequest) (*input, error) {
	oxr, err := request.GetObservedCompositeResource(req)
	if err != nil {
		return nil, errors.Wrap(err, "cannot get observed composite resource")
	}
	var xr examplev1alpha1.GlobalApp
	if err := convertViaJSON(&xr, oxr.Resource); err != nil {
		return nil, errors.Wrap(err, "cannot convert composite resource")
	}
	observed, err := request.GetObservedComposedResources(req)
	if err != nil {
		return nil, errors.Wrap(err, "cannot get observed composed resources")
	}

	spec := ptr.Deref(xr.Spec, examplev1alpha1.GlobalAppSpec{})
	status := ptr.Deref(xr.Status, examplev1alpha1.GlobalAppStatus{})
	return &input{
		name:          oxr.Resource.GetName(),
		namespace:     ptr.Deref(xr.Metadata, metav1.ObjectMeta{}).Namespace,
		hostname:      textOr(spec.Hostname, "globalapp.cloud.example.com"),
		primaryGeoTag: textOr(spec.PrimaryGeoTag, "eu"),
		geoTag:        textOr(ptr.Deref(status.Gslb, examplev1alpha1.GlobalAppStatusGslb{}).GeoTag, "unknown"),
		cacheHost:     cacheHost(observed),
		podinfo:       podinfoOf(observed),
		gslb:          gslbOf(observed),
	}, nil
}

// textOr is the text, or fallback when it isn't set. An empty text counts as
// not set.
func textOr(text *string, fallback string) string {
	if text == nil || *text == "" {
		return fallback
	}
	return *text
}

func cacheHost(observed map[resource.Name]resource.ObservedComposed) *string {
	o, ok := observed[keyRedisCache]
	if !ok {
		return nil
	}
	// The error says that the cache has no host name yet.
	host, err := o.Resource.GetString("status.atProvider.hostname")
	if err != nil || host == "" {
		return nil
	}
	return &host
}

func podinfoOf(observed map[resource.Name]resource.ObservedComposed) observedPodinfo {
	o, ok := observed[keyPodinfo]
	if !ok {
		return observedPodinfo{}
	}
	state, err := o.Resource.GetString("status.atProvider.state")
	podinfo := observedPodinfo{exists: true, deployed: err == nil && state == "deployed"}
	// The error says that the values have no address.
	if address, err := o.Resource.GetString("spec.forProvider.values.cache"); err == nil {
		podinfo.cacheAddress = &address
	}
	return podinfo
}

func gslbOf(observed map[resource.Name]resource.ObservedComposed) observedGslb {
	o, ok := observed[keyGslb]
	if !ok {
		return observedGslb{}
	}
	// serviceHealth has the health of each host by its name. Without it, or
	// without a host in it, nothing is known to be healthy.
	value, err := o.Resource.GetValue("status.serviceHealth")
	hosts, isMap := value.(map[string]any)
	healthy := err == nil && isMap && len(hosts) > 0
	for _, health := range hosts {
		healthy = healthy && health == "Healthy"
	}
	return observedGslb{exists: true, healthy: healthy}
}
