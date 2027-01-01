package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
)

// keyGslb is the composition resource name. Crossplane deletes a resource whose
// name is no longer composed, and without its Gslb the cluster gets no traffic
// from k8gb. The next pipeline step finds the Gslb by this name.
const keyGslb resource.Name = "gslb-resource"

// gslb has k8gb send the traffic to podinfo in one of the clusters. It is
// created, like podinfo, when the cache has a host name, and stays from then on.
type gslb struct{ noValidate }

func (gslb) Build(in *input) (built, error) {
	if in.cacheHost == nil && !in.gslb.exists {
		return built{}, nil
	}
	// k8gb is no dependency of the package, so there is no model of a Gslb.
	resources, err := toComposedResources(map[resource.Name]any{
		keyGslb: map[string]any{
			"apiVersion": "k8gb.absa.oss/v1beta1",
			"kind":       "Gslb",
			"metadata": &metav1.ObjectMeta{
				Name:      ptr.To("failover-ingress-" + in.name),
				Namespace: in.namespace,
			},
			"spec": map[string]any{
				"strategy": map[string]any{
					"type":          "failover",
					"primaryGeoTag": in.primaryGeoTag,
				},
				"resourceRef": map[string]any{
					"apiVersion": "networking.k8s.io/v1",
					"kind":       "Ingress",
					// k8gb wants exactly one Ingress. Every GlobalApp's Ingress has the
					// first label; the chart puts the name of its release into the other.
					"matchLabels": map[string]any{
						ingressLabel:             ingressLabelValue,
						"app.kubernetes.io/name": podinfoName(in),
					},
				},
			},
		},
	})
	if err != nil {
		return built{}, err
	}
	// A Gslb has no condition Ready that a later step could judge it by.
	if in.gslb.healthy {
		resources[keyGslb].Ready = resource.ReadyTrue
	}
	return built{resources: resources}, nil
}
