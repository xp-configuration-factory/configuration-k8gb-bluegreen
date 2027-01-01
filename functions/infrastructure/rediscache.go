package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	cachev1beta1 "dev.upbound.io/models/io/upbound/m/azure/cache/v1beta1"
)

// keyRedisCache is the composition resource name. Crossplane deletes a resource
// whose name is no longer composed, so a rename can delete a cache in use. The
// next pipeline step finds the cache's host name by it.
const keyRedisCache resource.Name = "redis-cache"

// redisCache is the Redis cache in the composed resource group.
type redisCache struct{ noValidate }

func (redisCache) Build(in *input) (built, error) {
	policies := make([]cachev1beta1.RedisCacheSpecManagementPoliciesItem, len(in.managementPolicies))
	for i, p := range in.managementPolicies {
		policies[i] = cachev1beta1.RedisCacheSpecManagementPoliciesItem(p)
	}
	resources, err := toComposedResources(map[resource.Name]any{
		keyRedisCache: &cachev1beta1.RedisCache{
			APIVersion: ptr.To(cachev1beta1.RedisCacheAPIVersioncacheAzureMUpboundIoV1Beta1),
			Kind:       ptr.To(cachev1beta1.RedisCacheKindRedisCache),
			Metadata: &metav1.ObjectMeta{
				Name: ptr.To("redis-cache-" + in.name),
				Annotations: &map[string]string{
					// The GlobalApps of the same name in all clusters share this
					// cache. Under another name it is another, empty one.
					"crossplane.io/external-name": "redis-cache-" + in.name,
				},
			},
			Spec: &cachev1beta1.RedisCacheSpec{
				ManagementPolicies: &policies,
				ForProvider: &cachev1beta1.RedisCacheSpecForProvider{
					Location: ptr.To(in.region),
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
			},
		},
	})
	return built{resources: resources}, err
}
