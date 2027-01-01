package main

// The GlobalApp of the examples, one that sets nothing, and one whose region, geo
// tag, host name and namespace differ from the examples and the defaults.
var (
	example = app{name: "blue-green", namespace: "default"}
	plain   = app{name: "plain", namespace: "default"}
	shop    = app{name: "shop", namespace: "web"}

	shopParameters = object{
		"region":                     "North Europe",
		"primaryGeoTag":              "us",
		"hostname":                   "shop.example.net",
		"managementPolicies":         []string{"*"},
		"autoApplyRecommendedPolicy": false,
	}
)

const (
	shopCacheHost = "shop.redis.example.net"
	// earlierCacheHost is in the values of a podinfo whose cache has no host name.
	earlierCacheHost = "earlier.redis.example.net"
)

// shopAzure and shopAll are the composed objects of the GlobalApp shop before and
// after the cache has a host name.
func shopAzure(policies ...string) []object {
	return []object{
		resourceGroup(shop, "North Europe", policies...),
		redisCache(shop, "North Europe", policies...),
	}
}

func shopAll(geoTag string, policies ...string) []object {
	return append(shopAzure(policies...),
		podinfo(shop, "shop.example.net", shopCacheHost, geoTag),
		gslb(shop, "us"),
	)
}

// shopObserved has everything but the Gslb ready, so the Gslb alone decides
// whether the GlobalApp is ready.
func shopObserved(gslbStatus object) []object {
	return []object{
		observedResourceGroup(shop, "True"),
		observedCache(shop, "True", shopCacheHost),
		observedPodinfo(shop, "True", "deployed"),
		observedGslb(shop, gslbStatus),
	}
}

// Parts of the expected status.
var (
	azureNotFound     = object{"resourceGroup": "Resource group not found", "redis": "Redis cache not found"}
	azureProvisioning = object{"resourceGroup": "Resource group provisioning", "redis": "Redis cache provisioning"}
	azureReady        = object{"resourceGroup": "Resource group ready", "redis": "Redis cache ready"}

	waitingForCache = object{"podinfo": "Waiting for Redis hostname", "gslb": "Waiting for application deployment"}
	creating        = object{"podinfo": "Creating Podinfo with Redis: shop.redis.example.net", "gslb": "Waiting for Podinfo"}
	deployed        = object{"podinfo": "Podinfo deployed with Redis: shop.redis.example.net", "gslb": "GSLB resource created"}

	active = object{
		"isActiveCluster":   true,
		"recommendedPolicy": "*",
		"policyReason":      "GSLB healthy and cluster is active",
	}
	passive = object{
		"isActiveCluster":   false,
		"recommendedPolicy": "Observe",
		"policyReason":      "GSLB unhealthy or traffic routed elsewhere",
	}
)

func manual(policy string) object {
	return object{
		"autoApplyEnabled": false,
		"appliedPolicy":    policy,
		"autoApplyStatus":  "Manual policy used: " + policy,
	}
}

func automatic(policy string) object {
	return object{
		"autoApplyEnabled": true,
		"appliedPolicy":    policy,
		"autoApplyStatus":  "Policy automatically applied: " + policy,
	}
}

func gslbNotFound(policy string) object {
	return object{
		"healthy":           "GSLB resource not found",
		"isActiveCluster":   false,
		"recommendedPolicy": policy,
		"policyReason":      "GSLB not available",
	}
}

// gslbFound is what the status says about an observed Gslb.
func gslbFound(healthy, geoTag, healthyRecords, exposedIPs string) object {
	return object{
		"healthy":             healthy,
		"geoTag":              geoTag,
		"debugHealthyRecords": healthyRecords,
		"debugExposedIps":     exposedIPs,
	}
}

// exampleCases are the examples, with nothing observed.
func exampleCases() []testCase {
	newCase := func(name, file, policy string, autoApply bool, gslbStatus object) testCase {
		return testCase{
			name: name,
			app:  example,
			file: file,
			want: []object{
				resourceGroup(example, "West Europe", policy),
				redisCache(example, "West Europe", policy),
			},
			wantParameters: object{
				"region":                     "West Europe",
				"primaryGeoTag":              "eu",
				"hostname":                   "globalapp.cloud.example.com",
				"managementPolicies":         []string{policy},
				"autoApplyRecommendedPolicy": autoApply,
			},
			wantStatus: status{
				infrastructure: azureNotFound,
				application:    waitingForCache,
				gslb:           merge(gslbNotFound(policy), gslbStatus),
			},
			wantReady: "False",
		}
	}
	return []testCase{
		newCase("test-globalapp-auto", "examples/globalapp/blue-active.yaml", "*", true, automatic("*")),
		newCase("test-globalapp-manual", "examples/globalapp/blue-manual.yaml", "*", false, manual("*")),
		// The passive example observes from its first reconcile on: the Azure
		// resources belong to the active cluster.
		newCase("test-globalapp-auto-passive", "examples/globalapp/green-passive.yaml", "Observe", true, automatic("Observe")),
	}
}

// defaultsCases are a GlobalApp that sets nothing, and one whose texts are empty.
// Both are active under the default host name.
func defaultsCases() []testCase {
	newCase := func(name string, parameters, wantParameters object) testCase {
		return testCase{
			name:       name,
			app:        plain,
			parameters: parameters,
			observed: []object{
				observedCache(plain, "True", "plain.redis.example.net"),
				observedGslb(plain, object{
					"geoTag":         "eu",
					"serviceHealth":  object{"globalapp.cloud.example.com": "Healthy"},
					"healthyRecords": object{"globalapp.cloud.example.com": []string{"10.0.0.1"}},
					"loadBalancer":   object{"exposedIps": []string{"10.0.0.1"}},
				}),
			},
			want: []object{
				resourceGroup(plain, "West US", "*"),
				redisCache(plain, "West US", "*"),
				podinfo(plain, "globalapp.cloud.example.com", "plain.redis.example.net", "unknown"),
				gslb(plain, "eu"),
			},
			wantParameters: wantParameters,
			wantStatus: status{
				infrastructure: object{"resourceGroup": "Resource group not found", "redis": "Redis cache ready"},
				application:    object{"podinfo": "Creating Podinfo with Redis: plain.redis.example.net", "gslb": "GSLB resource created"},
				gslb: merge(
					gslbFound("All 1 GSLB domains are healthy", "eu", "[10.0.0.1]", "[10.0.0.1]"),
					active,
					manual("*"),
				),
			},
			wantReady: "False",
		}
	}
	return []testCase{
		newCase("test-globalapp-defaults", object{}, object{
			"region":                     "West US",
			"primaryGeoTag":              "eu",
			"hostname":                   "globalapp.cloud.example.com",
			"managementPolicies":         []string{"*"},
			"autoApplyRecommendedPolicy": false,
		}),
		newCase("test-globalapp-empty-texts", object{"region": "", "primaryGeoTag": "", "hostname": ""}, nil),
	}
}

// applicationCases are the application, step by step: podinfo and the Gslb are
// composed as soon as the cache has a host name, and stay when it has none any
// more.
func applicationCases() []testCase {
	return []testCase{
		{
			name:       "test-globalapp-cache-without-hostname",
			app:        shop,
			parameters: shopParameters,
			observed: []object{
				observedResourceGroup(shop, "True"),
				observedCache(shop, "False", ""),
			},
			want: shopAzure("*"),
			wantStatus: status{
				infrastructure: object{"resourceGroup": "Resource group ready", "redis": "Redis cache provisioning"},
				application:    waitingForCache,
				gslb:           merge(gslbNotFound("*"), manual("*")),
			},
			wantReady: "False",
		},
		{
			name:       "test-globalapp-cache-with-hostname",
			app:        shop,
			parameters: shopParameters,
			observed: []object{
				observedResourceGroup(shop, "False"),
				observedCache(shop, "False", shopCacheHost),
			},
			want: shopAll("unknown", "*"),
			wantStatus: status{
				infrastructure: azureProvisioning,
				application:    creating,
				gslb:           merge(gslbNotFound("*"), manual("*")),
			},
			wantReady: "False",
		},
		podinfoWithoutGslb("deployed"),
		podinfoWithoutGslb("failed"),
		{
			name:       "test-globalapp-podinfo-pending-with-gslb",
			app:        shop,
			parameters: shopParameters,
			observed: []object{
				observedResourceGroup(shop, "True"),
				observedCache(shop, "True", shopCacheHost),
				observedPodinfo(shop, "False", "pending-install"),
				observedGslb(shop, nil),
			},
			want: shopAll("unknown", "*"),
			wantStatus: status{
				infrastructure: azureReady,
				application:    object{"podinfo": "Podinfo deploying with Redis: shop.redis.example.net", "gslb": "GSLB resource created"},
				gslb: merge(
					gslbFound("No GSLB serviceHealth data available", "unknown", "[]", "[]"),
					passive,
					manual("*"),
				),
			},
			wantReady: "False",
		},
		cacheWithoutHost("cache-deleted", nil, "Redis cache not found", "False"),
		cacheWithoutHost("cache-recreated", observed(shop, redisCacheType, nil), "Redis cache provisioning", "False"),
		cacheWithoutHost("cache-lost-hostname", observedCache(shop, "True", ""), "Redis cache ready", "True"),
		cacheWithoutHost("cache-with-empty-hostname",
			observed(shop, redisCacheType, merge(conditions("True"), object{"atProvider": object{"hostname": ""}})),
			"Redis cache ready", "True",
		),
		// Each of the two stays for itself. The one that isn't there waits.
		{
			name:       "test-globalapp-cache-deleted-without-gslb",
			app:        shop,
			parameters: shopParameters,
			observed: []object{
				observedResourceGroup(shop, "True"),
				observedPodinfoWithCache(shop, earlierCacheHost),
			},
			want: append(shopAzure("*"), podinfo(shop, "shop.example.net", earlierCacheHost, "unknown")),
			wantStatus: status{
				infrastructure: object{"resourceGroup": "Resource group ready", "redis": "Redis cache not found"},
				application:    object{"podinfo": "Podinfo deployed, waiting for Redis hostname", "gslb": "Waiting for Redis hostname"},
				gslb:           merge(gslbNotFound("*"), manual("*")),
			},
			wantReady: "False",
		},
		{
			name:       "test-globalapp-cache-deleted-without-podinfo",
			app:        shop,
			parameters: shopParameters,
			observed: []object{
				observedResourceGroup(shop, "True"),
				observedGslb(shop, object{"geoTag": "us"}),
			},
			want: append(shopAzure("*"), gslb(shop, "us")),
			wantStatus: status{
				infrastructure: object{"resourceGroup": "Resource group ready", "redis": "Redis cache not found"},
				application:    object{"podinfo": "Waiting for Redis hostname", "gslb": "GSLB resource created"},
				gslb: merge(
					gslbFound("No GSLB serviceHealth data available", "us", "[]", "[]"),
					passive,
					manual("*"),
				),
			},
			wantReady: "False",
		},
	}
}

// cacheWithoutHost: the cache has no host name any more, or isn't there, if
// cache is nil. podinfo and the Gslb stay, podinfo with the address it has.
func cacheWithoutHost(name string, cache object, wantRedis, wantReady string) testCase {
	observed := []object{
		observedResourceGroup(shop, "True"),
		observedPodinfoWithCache(shop, earlierCacheHost),
		observedGslb(shop, object{"geoTag": "us", "serviceHealth": object{"shop.example.net": "Healthy"}}),
	}
	if cache != nil {
		observed = append(observed, cache)
	}
	return testCase{
		name:       "test-globalapp-" + name,
		app:        shop,
		parameters: shopParameters,
		observed:   observed,
		want: append(shopAzure("*"),
			podinfo(shop, "shop.example.net", earlierCacheHost, "unknown"),
			gslb(shop, "us"),
		),
		wantStatus: status{
			infrastructure: object{"resourceGroup": "Resource group ready", "redis": wantRedis},
			application:    object{"podinfo": "Podinfo deployed, waiting for Redis hostname", "gslb": "GSLB resource created"},
			gslb: merge(
				gslbFound("All 1 GSLB domains are healthy", "us", "[]", "[]"),
				passive,
				manual("*"),
			),
		},
		wantReady: wantReady,
	}
}

// podinfoWithoutGslb: without a Gslb the state of podinfo makes no difference.
func podinfoWithoutGslb(helmState string) testCase {
	return testCase{
		name:       "test-globalapp-podinfo-" + helmState + "-without-gslb",
		app:        shop,
		parameters: shopParameters,
		observed: []object{
			observedResourceGroup(shop, "True"),
			observedCache(shop, "True", shopCacheHost),
			observedPodinfo(shop, "True", helmState),
		},
		want: shopAll("unknown", "*"),
		wantStatus: status{
			infrastructure: azureReady,
			application:    object{"podinfo": "Podinfo ready, creating GSLB", "gslb": "Creating GSLB resource"},
			gslb:           merge(gslbNotFound("*"), manual("*")),
		},
		wantReady: "False",
	}
}

// gslbCases are what the Gslb reports, with everything else ready. The cluster is
// active when the healthy records of the GlobalApp's host name are its own
// addresses. The GlobalApp is ready when every host of the Gslb is healthy,
// active or not.
func gslbCases() []testCase {
	newCase := func(name string, gslbStatus, wantGslb object, wantReady string) testCase {
		return testCase{
			name:       "test-globalapp-gslb-" + name,
			app:        shop,
			parameters: shopParameters,
			observed:   shopObserved(gslbStatus),
			want:       shopAll("unknown", "*"),
			wantStatus: status{
				infrastructure: azureReady,
				application:    deployed,
				gslb:           merge(wantGslb, manual("*")),
			},
			wantReady: wantReady,
		}
	}
	return []testCase{
		newCase("active",
			object{
				"geoTag":         "us",
				"serviceHealth":  object{"shop.example.net": "Healthy"},
				"healthyRecords": object{"shop.example.net": []string{"10.0.0.2", "10.0.0.1"}},
				"loadBalancer":   object{"exposedIps": []string{"10.0.0.2", "10.0.0.1"}},
			},
			merge(gslbFound("All 1 GSLB domains are healthy", "us", "[10.0.0.2, 10.0.0.1]", "[10.0.0.2, 10.0.0.1]"), active),
			"True",
		),
		newCase("records-of-another-cluster",
			object{
				"geoTag":         "us",
				"serviceHealth":  object{"shop.example.net": "Healthy", "www.example.net": "Healthy"},
				"healthyRecords": object{"shop.example.net": []string{"10.9.0.1"}, "www.example.net": []string{"10.0.0.1"}},
				"loadBalancer":   object{"exposedIps": []string{"10.0.0.1"}},
			},
			merge(gslbFound("All 2 GSLB domains are healthy", "us", "[10.9.0.1]", "[10.0.0.1]"), passive),
			"True",
		),
		// The same addresses in another order don't count as the cluster's own.
		newCase("records-in-another-order",
			object{
				"geoTag":         "us",
				"serviceHealth":  object{"shop.example.net": "Healthy"},
				"healthyRecords": object{"shop.example.net": []string{"10.0.0.1", "10.0.0.2"}},
				"loadBalancer":   object{"exposedIps": []string{"10.0.0.2", "10.0.0.1"}},
			},
			merge(gslbFound("All 1 GSLB domains are healthy", "us", "[10.0.0.1, 10.0.0.2]", "[10.0.0.2, 10.0.0.1]"), passive),
			"True",
		),
		// No records and no addresses are equal, but nobody's.
		newCase("without-addresses",
			object{
				"geoTag":         "us",
				"serviceHealth":  object{"shop.example.net": "Healthy"},
				"healthyRecords": object{"www.example.net": []string{"10.0.0.1"}},
			},
			merge(gslbFound("All 1 GSLB domains are healthy", "us", "[]", "[]"), passive),
			"True",
		),
		// Active, but one host is unhealthy: the recommendation is Observe.
		newCase("one-host-unhealthy",
			object{
				"geoTag":         "us",
				"serviceHealth":  object{"shop.example.net": "Healthy", "a.example.com": "Healthy", "b.example.com": "NotFound"},
				"healthyRecords": object{"shop.example.net": []string{"10.0.0.1"}},
				"loadBalancer":   object{"exposedIps": []string{"10.0.0.1"}},
			},
			merge(
				gslbFound("GSLB UNHEALTHY: [b.example.com] (1/3 unhealthy)", "us", "[10.0.0.1]", "[10.0.0.1]"),
				passive,
				object{"isActiveCluster": true},
			),
			"False",
		),
		// The unhealthy hosts are sorted.
		newCase("two-hosts-unhealthy",
			object{
				"geoTag":         "us",
				"serviceHealth":  object{"shop.example.net": "Healthy", "b.example.com": "Unhealthy", "a.example.com": "Unhealthy"},
				"healthyRecords": object{"shop.example.net": []string{"10.9.0.1"}},
				"loadBalancer":   object{"exposedIps": []string{"10.0.0.1"}},
			},
			merge(
				gslbFound("GSLB UNHEALTHY: [a.example.com, b.example.com] (2/3 unhealthy)", "us", "[10.9.0.1]", "[10.0.0.1]"),
				passive,
			),
			"False",
		),
		newCase("without-service-health",
			object{
				"geoTag":         "us",
				"healthyRecords": object{"shop.example.net": []string{"10.0.0.1"}},
				"loadBalancer":   object{"exposedIps": []string{"10.0.0.1"}},
			},
			merge(
				gslbFound("No GSLB serviceHealth data available", "us", "[10.0.0.1]", "[10.0.0.1]"),
				passive,
				object{"isActiveCluster": true},
			),
			"False",
		),
		// No host at all isn't "all hosts healthy".
		newCase("empty-service-health",
			object{"geoTag": "us", "serviceHealth": object{}},
			merge(gslbFound("No GSLB serviceHealth data available", "us", "[]", "[]"), passive),
			"False",
		),
		newCase("without-status",
			nil,
			merge(gslbFound("No GSLB serviceHealth data available", "unknown", "[]", "[]"), passive),
			"False",
		),
	}
}

// policyCases are the policy of the two Azure resources. status.gslb.appliedPolicy
// names the first one only when the policies are set by hand.
func policyCases() []testCase {
	return []testCase{
		{
			name:       "test-globalapp-manual-one-policy",
			app:        shop,
			parameters: merge(shopParameters, object{"managementPolicies": []string{"Observe"}}),
			want:       shopAzure("Observe"),
			wantStatus: status{
				infrastructure: azureNotFound,
				application:    waitingForCache,
				gslb:           merge(gslbNotFound("Observe"), manual("Observe")),
			},
			wantReady: "False",
		},
		// A recommendation is there, but it isn't applied. The Gslb is gone, and with
		// it what the earlier status said about it.
		{
			name:          "test-globalapp-manual-several-policies",
			app:           shop,
			parameters:    merge(shopParameters, object{"managementPolicies": []string{"Create", "Observe", "Update"}}),
			earlierStatus: earlierStatus("*"),
			observed: []object{
				observedResourceGroup(shop, "True"),
				observedCache(shop, "True", shopCacheHost),
			},
			want: shopAll("eu", "Create", "Observe", "Update"),
			wantStatus: status{
				infrastructure: azureReady,
				application:    creating,
				gslb:           merge(gslbNotFound("Create"), manual("Create")),
			},
			wantReady: "False",
		},
		// Without an earlier recommendation all of managementPolicies apply.
		{
			name: "test-globalapp-auto-several-policies",
			app:  shop,
			parameters: merge(shopParameters, object{
				"managementPolicies":         []string{"Create", "Observe", "Update"},
				"autoApplyRecommendedPolicy": true,
			}),
			want: shopAzure("Create", "Observe", "Update"),
			wantStatus: status{
				infrastructure: azureNotFound,
				application:    waitingForCache,
				gslb:           merge(gslbNotFound("Create"), automatic("Create")),
			},
			wantReady: "False",
		},
		emptyPolicies("test-globalapp-manual-empty-policies", false, manual("*")),
		emptyPolicies("test-globalapp-auto-empty-policies", true, automatic("*")),
		// Applied is what the earlier status recommends, not managementPolicies and
		// not yet what the Gslb says now. podinfo shows the geo tag of the earlier
		// status, too.
		{
			name: "test-globalapp-auto-recommended-all",
			app:  shop,
			parameters: merge(shopParameters, object{
				"managementPolicies":         []string{"Observe"},
				"autoApplyRecommendedPolicy": true,
			}),
			earlierStatus: earlierStatus("*"),
			observed: shopObserved(object{
				"geoTag":         "us",
				"serviceHealth":  object{"shop.example.net": "Healthy"},
				"healthyRecords": object{"shop.example.net": []string{"10.9.0.1"}},
				"loadBalancer":   object{"exposedIps": []string{"10.0.0.1"}},
			}),
			want: shopAll("eu", "*"),
			wantStatus: status{
				infrastructure: azureReady,
				application:    deployed,
				gslb: merge(
					gslbFound("All 1 GSLB domains are healthy", "us", "[10.9.0.1]", "[10.0.0.1]"),
					passive,
					automatic("Observe"),
				),
			},
			wantReady: "True",
		},
		{
			name:          "test-globalapp-auto-recommended-observe",
			app:           shop,
			parameters:    merge(shopParameters, object{"autoApplyRecommendedPolicy": true}),
			earlierStatus: earlierStatus("Observe"),
			observed: shopObserved(object{
				"geoTag":         "us",
				"serviceHealth":  object{"shop.example.net": "Healthy"},
				"healthyRecords": object{"shop.example.net": []string{"10.0.0.1"}},
				"loadBalancer":   object{"exposedIps": []string{"10.0.0.1"}},
			}),
			want: shopAll("eu", "Observe"),
			wantStatus: status{
				infrastructure: azureReady,
				application:    deployed,
				gslb: merge(
					gslbFound("All 1 GSLB domains are healthy", "us", "[10.0.0.1]", "[10.0.0.1]"),
					active,
					automatic("*"),
				),
			},
			wantReady: "True",
		},
	}
}

// emptyPolicies: the API accepts an empty list and keeps it. It means the same as
// ["*"].
func emptyPolicies(name string, autoApply bool, gslbStatus object) testCase {
	return testCase{
		name: name,
		app:  shop,
		parameters: merge(shopParameters, object{
			"managementPolicies":         []string{},
			"autoApplyRecommendedPolicy": autoApply,
		}),
		want:           shopAzure("*"),
		wantParameters: object{"managementPolicies": []string{}},
		wantStatus: status{
			infrastructure: azureNotFound,
			application:    waitingForCache,
			gslb:           merge(gslbNotFound("*"), gslbStatus),
		},
		wantReady: "False",
	}
}

// earlierStatus is a status of the GlobalApp shop that recommends policy. Its geo
// tag and its addresses are none that the Gslb of shop reports.
func earlierStatus(policy string) object {
	return status{
		infrastructure: azureReady,
		application:    deployed,
		gslb: merge(
			gslbFound("All 1 GSLB domains are healthy", "eu", "[10.0.0.7]", "[10.0.0.7]"),
			object{
				"isActiveCluster":   policy == "*",
				"recommendedPolicy": policy,
				"policyReason":      "an earlier reason",
			},
			automatic(policy),
		),
	}.object()
}
