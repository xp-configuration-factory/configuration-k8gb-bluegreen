package main

import (
	"slices"

	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/errors"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/request"
	"github.com/crossplane/function-sdk-go/resource"

	examplev1alpha1 "dev.upbound.io/models/io/upbound/example/v1alpha1"
)

// keyGslb is the composition resource name that the previous pipeline step gives
// the Gslb.
const keyGslb resource.Name = "gslb-resource"

// input is everything a run needs, read once from the request and never
// changed.
type input struct {
	// firstPolicy is the first of the XR's managementPolicies, "*" without any. It
	// can be an empty text, which the API accepts.
	firstPolicy string
	autoApply   bool // the recommended policy is applied

	gslb *observedGslb // nil until the Gslb is observed
}

// observedGslb is what k8gb says in the status of the Gslb.
type observedGslb struct {
	geoTag string

	hosts          int      // how many hosts it knows the health of
	unhealthyHosts []string // sorted

	// healthyRecords are the addresses that k8gb's DNS answers with for the
	// GlobalApp's host name, exposedIPs are this cluster's own. Both keep the
	// order that k8gb gives them.
	healthyRecords []string
	exposedIPs     []string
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
	gslb, err := gslbOf(observed, textOr(ptr.Deref(spec.Hostname, ""), "globalapp.cloud.example.com"))
	if err != nil {
		return nil, err
	}
	in := &input{
		firstPolicy: "*",
		autoApply:   ptr.Deref(spec.AutoApplyRecommendedPolicy, false),
		gslb:        gslb,
	}
	if policies := ptr.Deref(spec.ManagementPolicies, nil); len(policies) > 0 {
		in.firstPolicy = policies[0]
	}
	return in, nil
}

// gslbOf reads the observed Gslb; hostname is the GlobalApp's. It returns nil
// when there is none.
func gslbOf(observed map[resource.Name]resource.ObservedComposed, hostname string) (*observedGslb, error) {
	o, ok := observed[keyGslb]
	if !ok {
		return nil, nil
	}
	// There is no generated model of a Gslb. k8gb fills its status step by step, so
	// any part of it can be missing.
	var gslb struct {
		Status struct {
			GeoTag         string              `json:"geoTag"`
			ServiceHealth  map[string]string   `json:"serviceHealth"`
			HealthyRecords map[string][]string `json:"healthyRecords"`
			LoadBalancer   struct {
				ExposedIPs []string `json:"exposedIps"`
			} `json:"loadBalancer"`
		} `json:"status"`
	}
	if err := convertViaJSON(&gslb, o.Resource); err != nil {
		return nil, errors.Wrapf(err, "cannot convert %s", keyGslb)
	}

	var unhealthy []string
	for host, health := range gslb.Status.ServiceHealth {
		if health != "Healthy" {
			unhealthy = append(unhealthy, host)
		}
	}
	slices.Sort(unhealthy) // a map has no order, and the status must not change on its own
	return &observedGslb{
		geoTag:         textOr(gslb.Status.GeoTag, "unknown"),
		hosts:          len(gslb.Status.ServiceHealth),
		unhealthyHosts: unhealthy,
		healthyRecords: gslb.Status.HealthyRecords[hostname],
		exposedIPs:     gslb.Status.LoadBalancer.ExposedIPs,
	}, nil
}

// textOr is the text, or fallback when it is empty.
func textOr(text, fallback string) string {
	if text == "" {
		return fallback
	}
	return text
}
