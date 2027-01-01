package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/errors"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/request"
	"github.com/crossplane/function-sdk-go/resource"

	examplev1alpha1 "dev.upbound.io/models/io/upbound/example/v1alpha1"
)

// input is everything a run needs, read once from the request and never
// changed.
type input struct {
	name string // the XR's, which decides the names of both resources

	region             string
	managementPolicies []string // of both resources, never empty

	resourceGroup observation
	redisCache    observation
}

// An observation is what the XR's status says about a composed resource.
type observation struct {
	exists bool
	ready  bool // its condition Ready is True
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
	in := &input{
		name:               oxr.Resource.GetName(),
		region:             ptr.Deref(spec.Region, ""),
		managementPolicies: managementPolicies(&xr),
		resourceGroup:      observationOf(observed, keyResourceGroup),
		redisCache:         observationOf(observed, keyRedisCache),
	}
	if in.region == "" { // an empty region counts as not set
		in.region = "West US"
	}
	return in, nil
}

// managementPolicies are the recommended policy when the XR wants it applied, or
// else the XR's own ones.
func managementPolicies(xr *examplev1alpha1.GlobalApp) []string {
	spec := ptr.Deref(xr.Spec, examplev1alpha1.GlobalAppSpec{})
	status := ptr.Deref(xr.Status, examplev1alpha1.GlobalAppStatus{})
	gslb := ptr.Deref(status.Gslb, examplev1alpha1.GlobalAppStatusGslb{})

	// The first reconcile has no recommendation yet. It must not take control of
	// Azure resources that another cluster manages, so the XR's own policies decide.
	recommended := ptr.Deref(gslb.RecommendedPolicy, "")
	if ptr.Deref(spec.AutoApplyRecommendedPolicy, false) && recommended != "" {
		return []string{recommended}
	}
	if own := ptr.Deref(spec.ManagementPolicies, nil); len(own) > 0 {
		return own
	}
	return []string{"*"}
}

func observationOf(observed map[resource.Name]resource.ObservedComposed, name resource.Name) observation {
	o, ok := observed[name]
	if !ok {
		return observation{}
	}
	return observation{exists: true, ready: o.Resource.GetCondition("Ready").Status == "True"}
}
