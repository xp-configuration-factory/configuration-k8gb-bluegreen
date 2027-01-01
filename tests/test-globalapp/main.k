"""
Composition tests of GlobalApp. Every test expects all composed objects and the
whole status; objects.k has the objects and says how a test is put together.
"""

# The files of a directory see each other without an import, too. But then KCL
# reads objects.k after this file, and a lambda can return an object made from
# the arguments of an earlier call.
import objects

# The GlobalApp of the examples, and one whose region, geo tag, host name and
# namespace differ from the examples and the defaults.
_example = {name = "blue-green", namespace = "default"}
_shop = {name = "shop", namespace = "web"}
_shopParameters = {
    region = "North Europe"
    primaryGeoTag = "us"
    hostname = "shop.example.net"
    managementPolicies = ["*"]
    autoApplyRecommendedPolicy = False
}
_cacheHost = "shop.redis.example.net"

# The composed objects of the GlobalApp shop, before and after the cache has a
# host name.
_shopAzure = lambda policies: [str] -> any {
    [objects.resourceGroup(_shop, "North Europe", policies), objects.redisCache(_shop, "North Europe", policies)]
}
_shopAll = lambda policies: [str], geoTagText: str -> any {
    _shopAzure(policies) + [objects.podinfo(_shop, "shop.example.net", _cacheHost, geoTagText), objects.gslb(_shop, "us")]
}

# Everything but the Gslb is observed and ready, so the Gslb alone decides
# whether the GlobalApp is ready.
_shopObserved = lambda gslbStatus: any -> any {
    [
        objects.observedResourceGroup(_shop, "True")
        objects.observedCache(_shop, "True", _cacheHost)
        objects.observedPodinfo(_shop, "True", "deployed")
        objects.observedGslb(_shop, gslbStatus)
    ]
}

# Parts of the expected status.
_azureNotFound = {resourceGroup = "Resource group not found", redis = "Redis cache not found"}
_azureProvisioning = {resourceGroup = "Resource group provisioning", redis = "Redis cache provisioning"}
_azureReady = {resourceGroup = "Resource group ready", redis = "Redis cache ready"}
_waitingForCache = {podinfo = "Waiting for Redis hostname", gslb = "Waiting for application deployment"}
_deployed = {podinfo = "Podinfo deployed with Redis: shop.redis.example.net", gslb = "GSLB resource created"}

_manual = lambda policy: str -> any {
    {autoApplyEnabled = False, appliedPolicy = policy, autoApplyStatus = "Manual policy used: ${policy}"}
}
_automatic = lambda policy: str -> any {
    {autoApplyEnabled = True, appliedPolicy = policy, autoApplyStatus = "Policy automatically applied: ${policy}"}
}
_gslbNotFound = lambda policy: str -> any {
    {
        healthy = "GSLB resource not found"
        isActiveCluster = False
        recommendedPolicy = policy
        policyReason = "GSLB not available"
    }
}
_active = {
    isActiveCluster = True
    recommendedPolicy = "*"
    policyReason = "GSLB healthy and cluster is active"
}
_passive = {
    isActiveCluster = False
    recommendedPolicy = "Observe"
    policyReason = "GSLB unhealthy or traffic routed elsewhere"
}

# The examples, with nothing observed.
_exampleCase = {
    app = _example
    want = [objects.resourceGroup(_example, "West Europe", ["*"]), objects.redisCache(_example, "West Europe", ["*"])]
    wantReady = "False"
    wantParameters = {
        region = "West Europe"
        primaryGeoTag = "eu"
        hostname = "globalapp.cloud.example.com"
        managementPolicies = ["*"]
    }
}
_exampleCases = [
    _exampleCase | {
        test = "test-globalapp-auto"
        file = "examples/globalapp/blue-active.yaml"
        wantParameters: {autoApplyRecommendedPolicy = True}
        wantStatus = {
            infrastructure = _azureNotFound
            application = _waitingForCache
            gslb = _gslbNotFound("*") | _automatic("*")
        }
    }
    _exampleCase | {
        test = "test-globalapp-manual"
        file = "examples/globalapp/blue-manual.yaml"
        wantParameters: {autoApplyRecommendedPolicy = False}
        wantStatus = {
            infrastructure = _azureNotFound
            application = _waitingForCache
            gslb = _gslbNotFound("*") | _manual("*")
        }
    }
    # The passive example observes from its first reconcile on: the Azure
    # resources belong to the active cluster.
    _exampleCase | {
        test = "test-globalapp-auto-passive"
        file = "examples/globalapp/green-passive.yaml"
        want = [objects.resourceGroup(_example, "West Europe", ["Observe"]), objects.redisCache(_example, "West Europe", ["Observe"])]
        wantParameters: {managementPolicies = ["Observe"], autoApplyRecommendedPolicy = True}
        wantStatus = {
            infrastructure = _azureNotFound
            application = _waitingForCache
            gslb = _gslbNotFound("Observe") | _automatic("Observe")
        }
    }
]

# The defaults: a GlobalApp that sets nothing, and one whose texts are empty.
# Both are active under the default host name.
_plain = {name = "plain", namespace = "default"}
_defaultsCase = {
    app = _plain
    observed = [
        objects.observedCache(_plain, "True", "plain.redis.example.net")
        objects.observedGslb(_plain, {
            geoTag = "eu"
            serviceHealth = {"globalapp.cloud.example.com" = "Healthy"}
            healthyRecords = {"globalapp.cloud.example.com" = ["10.0.0.1"]}
            loadBalancer = {exposedIps = ["10.0.0.1"]}
        })
    ]
    want = [
        objects.resourceGroup(_plain, "West US", ["*"])
        objects.redisCache(_plain, "West US", ["*"])
        objects.podinfo(_plain, "globalapp.cloud.example.com", "plain.redis.example.net", "unknown")
        objects.gslb(_plain, "eu")
    ]
    wantReady = "False"
    wantStatus = {
        infrastructure = {resourceGroup = "Resource group not found", redis = "Redis cache ready"}
        application = {podinfo = "Creating Podinfo with Redis: plain.redis.example.net", gslb = "Waiting for Podinfo"}
        gslb = {
            healthy = "All 1 GSLB domains are healthy"
            geoTag = "eu"
            debugHealthyRecords = "[10.0.0.1]"
            debugExposedIps = "[10.0.0.1]"
        } | _active | _manual("*")
    }
}
_defaultsCases = [
    _defaultsCase | {
        test = "test-globalapp-defaults"
        parameters = {}
        wantParameters = {
            region = "West US"
            primaryGeoTag = "eu"
            hostname = "globalapp.cloud.example.com"
            managementPolicies = ["*"]
            autoApplyRecommendedPolicy = False
        }
    }
    _defaultsCase | {
        test = "test-globalapp-empty-texts"
        parameters = {region = "", primaryGeoTag = "", hostname = ""}
    }
]

# The application, step by step: podinfo and the Gslb are composed as soon as
# the cache has a host name, and only as long as it has one.
_applicationCase = {
    app = _shop
    parameters = _shopParameters
    wantReady = "False"
}
_applicationCases = [
    _applicationCase | {
        test = "test-globalapp-cache-without-hostname"
        observed = [objects.observedResourceGroup(_shop, "True"), objects.observedCache(_shop, "False", "")]
        want = _shopAzure(["*"])
        wantStatus = {
            infrastructure = {resourceGroup = "Resource group ready", redis = "Redis cache provisioning"}
            application = _waitingForCache
            gslb = _gslbNotFound("*") | _manual("*")
        }
    }
    _applicationCase | {
        test = "test-globalapp-cache-with-hostname"
        observed = [objects.observedResourceGroup(_shop, "False"), objects.observedCache(_shop, "False", _cacheHost)]
        want = _shopAll(["*"], "unknown")
        wantStatus = {
            infrastructure = _azureProvisioning
            application = {podinfo = "Creating Podinfo with Redis: shop.redis.example.net", gslb = "Waiting for Podinfo"}
            gslb = _gslbNotFound("*") | _manual("*")
        }
    }
] + [
    # Without a Gslb the state of podinfo makes no difference.
    _applicationCase | {
        test = "test-globalapp-podinfo-${helmState}-without-gslb"
        observed = [
            objects.observedResourceGroup(_shop, "True")
            objects.observedCache(_shop, "True", _cacheHost)
            objects.observedPodinfo(_shop, "True", helmState)
        ]
        want = _shopAll(["*"], "unknown")
        wantStatus = {
            infrastructure = _azureReady
            application = {podinfo = "Podinfo ready, creating GSLB", gslb = "Creating GSLB resource"}
            gslb = _gslbNotFound("*") | _manual("*")
        }
    } for helmState in ["deployed", "failed"]
] + [
    _applicationCase | {
        test = "test-globalapp-podinfo-pending-with-gslb"
        observed = [
            objects.observedResourceGroup(_shop, "True")
            objects.observedCache(_shop, "True", _cacheHost)
            objects.observedPodinfo(_shop, "False", "pending-install")
            objects.observedGslb(_shop, None)
        ]
        want = _shopAll(["*"], "unknown")
        wantStatus = {
            infrastructure = _azureReady
            application = {podinfo = "Podinfo deploying with Redis: shop.redis.example.net", gslb = "GSLB resource created"}
            gslb = {
                healthy = "No GSLB serviceHealth data available"
                geoTag = "unknown"
                debugHealthyRecords = "[]"
                debugExposedIps = "[]"
            } | _passive | _manual("*")
        }
    }
    # The cache has lost its host name: podinfo and the Gslb go.
    _applicationCase | {
        test = "test-globalapp-cache-lost-hostname"
        observed = [
            objects.observedResourceGroup(_shop, "True")
            objects.observedCache(_shop, "True", "")
            objects.observedPodinfo(_shop, "True", "deployed")
            objects.observedGslb(_shop, {geoTag = "us"})
        ]
        want = _shopAzure(["*"])
        wantReady = "True"
        wantStatus = {
            infrastructure = _azureReady
            application = _waitingForCache
            gslb = {
                healthy = "No GSLB serviceHealth data available"
                geoTag = "us"
                debugHealthyRecords = "[]"
                debugExposedIps = "[]"
            } | _passive | _manual("*")
        }
    }
]

# What the Gslb reports, with everything else ready. The cluster is active when
# the healthy records of the GlobalApp's host name are its own addresses. The
# GlobalApp is ready when every host of the Gslb is healthy, active or not.
_gslbCases = [
    {
        app = _shop
        parameters = _shopParameters
        test = "test-globalapp-gslb-${c.test}"
        observed = _shopObserved(c.gslbStatus)
        want = _shopAll(["*"], "unknown")
        wantReady = c.wantReady
        wantStatus = {
            infrastructure = _azureReady
            application = _deployed
            gslb = c.wantGslb | _manual("*")
        }
    } for c in [
        {
            test = "active"
            gslbStatus = {
                geoTag = "us"
                serviceHealth = {"shop.example.net" = "Healthy"}
                healthyRecords = {"shop.example.net" = ["10.0.0.2", "10.0.0.1"]}
                loadBalancer = {exposedIps = ["10.0.0.2", "10.0.0.1"]}
            }
            wantReady = "True"
            wantGslb = {
                healthy = "All 1 GSLB domains are healthy"
                geoTag = "us"
                debugHealthyRecords = "[10.0.0.2, 10.0.0.1]"
                debugExposedIps = "[10.0.0.2, 10.0.0.1]"
            } | _active
        }
        {
            test = "records-of-another-cluster"
            gslbStatus = {
                geoTag = "us"
                serviceHealth = {"shop.example.net" = "Healthy", "www.example.net" = "Healthy"}
                healthyRecords = {"shop.example.net" = ["10.9.0.1"], "www.example.net" = ["10.0.0.1"]}
                loadBalancer = {exposedIps = ["10.0.0.1"]}
            }
            wantReady = "True"
            wantGslb = {
                healthy = "All 2 GSLB domains are healthy"
                geoTag = "us"
                debugHealthyRecords = "[10.9.0.1]"
                debugExposedIps = "[10.0.0.1]"
            } | _passive
        }
        # The same addresses in another order don't count as the cluster's own.
        {
            test = "records-in-another-order"
            gslbStatus = {
                geoTag = "us"
                serviceHealth = {"shop.example.net" = "Healthy"}
                healthyRecords = {"shop.example.net" = ["10.0.0.1", "10.0.0.2"]}
                loadBalancer = {exposedIps = ["10.0.0.2", "10.0.0.1"]}
            }
            wantReady = "True"
            wantGslb = {
                healthy = "All 1 GSLB domains are healthy"
                geoTag = "us"
                debugHealthyRecords = "[10.0.0.1, 10.0.0.2]"
                debugExposedIps = "[10.0.0.2, 10.0.0.1]"
            } | _passive
        }
        # No records and no addresses are equal, but nobody's.
        {
            test = "without-addresses"
            gslbStatus = {
                geoTag = "us"
                serviceHealth = {"shop.example.net" = "Healthy"}
                healthyRecords = {"www.example.net" = ["10.0.0.1"]}
            }
            wantReady = "True"
            wantGslb = {
                healthy = "All 1 GSLB domains are healthy"
                geoTag = "us"
                debugHealthyRecords = "[]"
                debugExposedIps = "[]"
            } | _passive
        }
        # Active, but one host is unhealthy: the recommendation is Observe.
        {
            test = "one-host-unhealthy"
            gslbStatus = {
                geoTag = "us"
                serviceHealth = {"shop.example.net" = "Healthy", "a.example.com" = "Healthy", "b.example.com" = "NotFound"}
                healthyRecords = {"shop.example.net" = ["10.0.0.1"]}
                loadBalancer = {exposedIps = ["10.0.0.1"]}
            }
            wantReady = "False"
            wantGslb = _passive | {
                healthy = "GSLB UNHEALTHY: [b.example.com] (1/3 unhealthy)"
                geoTag = "us"
                isActiveCluster = True
                debugHealthyRecords = "[10.0.0.1]"
                debugExposedIps = "[10.0.0.1]"
            }
        }
        # The unhealthy hosts are sorted.
        {
            test = "two-hosts-unhealthy"
            gslbStatus = {
                geoTag = "us"
                serviceHealth = {"shop.example.net" = "Healthy", "b.example.com" = "Unhealthy", "a.example.com" = "Unhealthy"}
                healthyRecords = {"shop.example.net" = ["10.9.0.1"]}
                loadBalancer = {exposedIps = ["10.0.0.1"]}
            }
            wantReady = "False"
            wantGslb = {
                healthy = "GSLB UNHEALTHY: [a.example.com, b.example.com] (2/3 unhealthy)"
                geoTag = "us"
                debugHealthyRecords = "[10.9.0.1]"
                debugExposedIps = "[10.0.0.1]"
            } | _passive
        }
        {
            test = "without-service-health"
            gslbStatus = {
                geoTag = "us"
                healthyRecords = {"shop.example.net" = ["10.0.0.1"]}
                loadBalancer = {exposedIps = ["10.0.0.1"]}
            }
            wantReady = "False"
            wantGslb = _passive | {
                healthy = "No GSLB serviceHealth data available"
                geoTag = "us"
                isActiveCluster = True
                debugHealthyRecords = "[10.0.0.1]"
                debugExposedIps = "[10.0.0.1]"
            }
        }
        # No host at all isn't "all hosts healthy".
        {
            test = "empty-service-health"
            gslbStatus = {geoTag = "us", serviceHealth = {}}
            wantReady = "False"
            wantGslb = {
                healthy = "No GSLB serviceHealth data available"
                geoTag = "us"
                debugHealthyRecords = "[]"
                debugExposedIps = "[]"
            } | _passive
        }
        {
            test = "without-status"
            gslbStatus = None
            wantReady = "False"
            wantGslb = {
                healthy = "No GSLB serviceHealth data available"
                geoTag = "unknown"
                debugHealthyRecords = "[]"
                debugExposedIps = "[]"
            } | _passive
        }
    ]
]

# The policy of the two Azure resources. status.gslb.appliedPolicy names the
# first one only when the policies are set by hand.
_earlierStatus = lambda policy: str -> any {
    {
        infrastructure = _azureReady
        application = _deployed
        gslb = {
            healthy = "All 1 GSLB domains are healthy"
            geoTag = "eu"
            debugHealthyRecords = "[10.0.0.7]"
            debugExposedIps = "[10.0.0.7]"
            isActiveCluster = policy == "*"
            recommendedPolicy = policy
            policyReason = "an earlier reason"
        } | _automatic(policy)
    }
}
_policyCases = [
    {
        test = "test-globalapp-manual-one-policy"
        app = _shop
        parameters = _shopParameters | {managementPolicies = ["Observe"]}
        want = _shopAzure(["Observe"])
        wantReady = "False"
        wantStatus = {
            infrastructure = _azureNotFound
            application = _waitingForCache
            gslb = _gslbNotFound("Observe") | _manual("Observe")
        }
    }
    # A recommendation is there, but it isn't applied. The Gslb is gone, and with
    # it what the earlier status said about it.
    {
        test = "test-globalapp-manual-several-policies"
        app = _shop
        parameters = _shopParameters | {managementPolicies = ["Create", "Observe", "Update"]}
        earlierStatus = _earlierStatus("*")
        observed = [objects.observedResourceGroup(_shop, "True"), objects.observedCache(_shop, "True", _cacheHost)]
        want = _shopAll(["Create", "Observe", "Update"], "eu")
        wantReady = "False"
        wantStatus = {
            infrastructure = _azureReady
            application = {podinfo = "Creating Podinfo with Redis: shop.redis.example.net", gslb = "Waiting for Podinfo"}
            gslb = _gslbNotFound("Create") | _manual("Create")
        }
    }
    # Without an earlier recommendation all of managementPolicies apply.
    {
        test = "test-globalapp-auto-several-policies"
        app = _shop
        parameters = _shopParameters | {managementPolicies = ["Create", "Observe", "Update"], autoApplyRecommendedPolicy = True}
        want = _shopAzure(["Create", "Observe", "Update"])
        wantReady = "False"
        wantStatus = {
            infrastructure = _azureNotFound
            application = _waitingForCache
            gslb = _gslbNotFound("Create") | _automatic("Create")
        }
    }
] + [
    # The API accepts an empty list and keeps it. It means the same as ["*"].
    {
        test = "test-globalapp-${c.test}-empty-policies"
        app = _shop
        parameters = _shopParameters | {managementPolicies = [], autoApplyRecommendedPolicy = c.automatic}
        want = _shopAzure(["*"])
        wantReady = "False"
        wantParameters = {managementPolicies = []}
        wantStatus = {
            infrastructure = _azureNotFound
            application = _waitingForCache
            gslb = _gslbNotFound("*") | c.wantGslb
        }
    } for c in [
        {test = "manual", automatic = False, wantGslb = _manual("*")}
        {test = "auto", automatic = True, wantGslb = _automatic("*")}
    ]
] + [
    # Applied is what the earlier status recommends, not managementPolicies and
    # not yet what the Gslb says now. podinfo shows the geo tag of the earlier
    # status, too.
    {
        test = "test-globalapp-auto-recommended-all"
        app = _shop
        parameters = _shopParameters | {managementPolicies = ["Observe"], autoApplyRecommendedPolicy = True}
        earlierStatus = _earlierStatus("*")
        observed = _shopObserved({
            geoTag = "us"
            serviceHealth = {"shop.example.net" = "Healthy"}
            healthyRecords = {"shop.example.net" = ["10.9.0.1"]}
            loadBalancer = {exposedIps = ["10.0.0.1"]}
        })
        want = _shopAll(["*"], "eu")
        wantReady = "True"
        wantStatus = {
            infrastructure = _azureReady
            application = _deployed
            gslb = {
                healthy = "All 1 GSLB domains are healthy"
                geoTag = "us"
                debugHealthyRecords = "[10.9.0.1]"
                debugExposedIps = "[10.0.0.1]"
            } | _passive | _automatic("Observe")
        }
    }
    {
        test = "test-globalapp-auto-recommended-observe"
        app = _shop
        parameters = _shopParameters | {autoApplyRecommendedPolicy = True}
        earlierStatus = _earlierStatus("Observe")
        observed = _shopObserved({
            geoTag = "us"
            serviceHealth = {"shop.example.net" = "Healthy"}
            healthyRecords = {"shop.example.net" = ["10.0.0.1"]}
            loadBalancer = {exposedIps = ["10.0.0.1"]}
        })
        want = _shopAll(["Observe"], "eu")
        wantReady = "True"
        wantStatus = {
            infrastructure = _azureReady
            application = _deployed
            gslb = {
                healthy = "All 1 GSLB domains are healthy"
                geoTag = "us"
                debugHealthyRecords = "[10.0.0.1]"
                debugExposedIps = "[10.0.0.1]"
            } | _active | _automatic("*")
        }
    }
]

items = [objects.buildTest(c) for c in _exampleCases + _defaultsCases + _applicationCases + _gslbCases + _policyCases]
