package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	helmv1beta1 "dev.upbound.io/models/io/crossplane/m/helm/v1beta1"
	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
)

// keyPodinfo is the composition resource name. Crossplane deletes a resource
// whose name is no longer composed, so a rename reinstalls the application.
const keyPodinfo resource.Name = "podinfo"

// The label that podinfo's Ingress gets for the Gslb to find it by.
const (
	ingressLabel      = "gslb"
	ingressLabelValue = "failover-ingress"
)

// podinfo is the demo application, installed by Helm. It is composed only as
// long as the cache has a host name. While it waits, status.application says so,
// without a message that would become an event of the XR.
type podinfo struct{ noValidate }

func (podinfo) Build(in *input) (built, error) {
	if in.cacheHost == nil {
		return built{}, nil
	}
	resources, err := toComposedResources(map[resource.Name]any{
		keyPodinfo: &helmv1beta1.Release{
			APIVersion: ptr.To(helmv1beta1.ReleaseAPIVersionhelmMCrossplaneIoV1Beta1),
			Kind:       ptr.To(helmv1beta1.ReleaseKindRelease),
			Metadata:   &metav1.ObjectMeta{Name: ptr.To(podinfoName(in))},
			Spec: &helmv1beta1.ReleaseSpec{
				ManagementPolicies: &[]helmv1beta1.ReleaseSpecManagementPoliciesItem{"*"},
				ForProvider: &helmv1beta1.ReleaseSpecForProvider{
					// provider-helm creates this namespace before it installs the
					// chart, and fails if the field is empty.
					Namespace: in.namespace,
					Chart: &helmv1beta1.ReleaseSpecForProviderChart{
						Name:       ptr.To("podinfo"),
						Repository: ptr.To("https://stefanprodan.github.io/podinfo"),
						Version:    ptr.To("6.5.4"),
					},
					MaxHistory: ptr.To(20),
					Values: &helmv1beta1.ReleaseSpecForProviderValues{
						"ingress": map[string]any{
							"enabled":          true,
							"className":        "nginx",
							"additionalLabels": map[string]any{ingressLabel: ingressLabelValue},
							"hosts": []any{map[string]any{
								"host":  in.hostname,
								"paths": []any{map[string]any{"path": "/", "pathType": "Prefix"}},
							}},
						},
						"cache": "tcp://" + *in.cacheHost + ":6380",
						"ui":    map[string]any{"message": "Region: " + in.geoTag},
					},
				},
			},
		},
	})
	return built{resources: resources}, err
}

// podinfoName is the name of the Release object and of the Helm release.
func podinfoName(in *input) string { return "podinfo-" + in.name }
