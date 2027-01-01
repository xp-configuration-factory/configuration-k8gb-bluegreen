package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	azurev1beta1 "dev.upbound.io/models/io/upbound/m/azure/v1beta1"
)

// keyResourceGroup is the composition resource name. Crossplane deletes a
// resource whose name is no longer composed, and the group takes the cache with it.
const keyResourceGroup resource.Name = "resource-group"

// resourceGroup is the Azure resource group the cache is in.
type resourceGroup struct{ noValidate }

func (resourceGroup) Build(in *input) (built, error) {
	policies := make([]azurev1beta1.ResourceGroupSpecManagementPoliciesItem, len(in.managementPolicies))
	for i, p := range in.managementPolicies {
		policies[i] = azurev1beta1.ResourceGroupSpecManagementPoliciesItem(p)
	}
	resources, err := toComposedResources(map[resource.Name]any{
		keyResourceGroup: &azurev1beta1.ResourceGroup{
			APIVersion: ptr.To(azurev1beta1.ResourceGroupAPIVersionazureMUpboundIoV1Beta1),
			Kind:       ptr.To(azurev1beta1.ResourceGroupKindResourceGroup),
			Metadata: &metav1.ObjectMeta{
				Name: ptr.To("resource-group-" + in.name),
				Annotations: &map[string]string{
					// The GlobalApps of the same name in all clusters share this group.
					"crossplane.io/external-name": "gslb-demo-rg-" + in.name,
				},
				Labels: &map[string]string{"demo": "gslb"},
			},
			Spec: &azurev1beta1.ResourceGroupSpec{
				ManagementPolicies: &policies,
				ForProvider: &azurev1beta1.ResourceGroupSpecForProvider{
					Location: ptr.To(in.region),
				},
			},
		},
	})
	return built{resources: resources}, err
}
