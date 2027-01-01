"""
What a GlobalApp's tests are built from: the composed objects they expect, the
observed objects they give the functions, and the CompositionTest around both.
"""

import models.io.upbound.dev.meta.v1alpha1 as metav1alpha1

# An assertion ignores the keys it doesn't name. exactly() makes it whole: it
# adds to each map, at every level, a check that the map has just these keys.
_exactMap = lambda want: {str:any} -> any {
    {"(sort(keys(@)))" = sorted([k for k in want])} | {k: exactly(v) for k, v in want}
}
exactly = lambda want: any -> any {
    _exactMap(want) if typeof(want) == "dict" else ([exactly(v) for v in want] if typeof(want) == "list" else want)
}

# A composed object, whole: its spec, and no annotation or label besides the
# given ones and Crossplane's own.
_composed = lambda app: any, key: str, objectName: str, externalName: str, extraLabels: {str:str} -> any {
    _annotations = {"crossplane.io/composition-resource-name" = key} | ({"crossplane.io/external-name" = externalName} if externalName else {})
    _labels = {"crossplane.io/composite" = app.name} | extraLabels
    {
        metadata = {
            name = objectName
            namespace = app.namespace
            annotations = _annotations
            "(sort(keys(annotations)))" = sorted([k for k in _annotations])
            labels = _labels
            "(sort(keys(labels)))" = sorted([k for k in _labels])
        }
    }
}

# The composed objects of a GlobalApp. app is {name, namespace}. The values that
# Crossplane or a provider would default (managementPolicies, maxHistory) are
# written out by the functions, so they are expected here.
resourceGroup = lambda app: any, azureRegion: str, policies: [str] -> any {
    _composed(app, "resource-group", "resource-group-" + app.name, "gslb-demo-rg-" + app.name, {demo = "gslb"}) | {
        apiVersion = "azure.m.upbound.io/v1beta1"
        kind = "ResourceGroup"
        spec = exactly({
            managementPolicies = policies
            forProvider = {location = azureRegion}
        })
    }
}

redisCache = lambda app: any, azureRegion: str, policies: [str] -> any {
    _composed(app, "redis-cache", "redis-cache-" + app.name, "redis-cache-" + app.name, {}) | {
        apiVersion = "cache.azure.m.upbound.io/v1beta1"
        kind = "RedisCache"
        spec = exactly({
            managementPolicies = policies
            forProvider = {
                location = azureRegion
                resourceGroupNameSelector = {matchControllerRef = True}
                capacity = 2
                family = "C"
                skuName = "Standard"
                redisVersion = "6"
                nonSslPortEnabled = False
                minimumTlsVersion = "1.2"
            }
        })
    }
}

# podinfo is installed into the GlobalApp's own namespace. provider-helm creates
# that namespace first, and without forProvider.namespace it fails to.
podinfo = lambda app: any, appHost: str, cacheHost: str, geoTagText: str -> any {
    _composed(app, "podinfo", "podinfo-" + app.name, "", {}) | {
        apiVersion = "helm.m.crossplane.io/v1beta1"
        kind = "Release"
        spec = exactly({
            managementPolicies = ["*"]
            forProvider = {
                chart = {
                    name = "podinfo"
                    repository = "https://stefanprodan.github.io/podinfo"
                    version = "6.5.4"
                }
                maxHistory = 20
                namespace = app.namespace
                values = {
                    ingress = {
                        enabled = True
                        className = "nginx"
                        additionalLabels = {gslb = "failover-ingress"}
                        hosts = [{
                            host = appHost
                            paths = [{path = "/", pathType = "Prefix"}]
                        }]
                    }
                    cache = "tcp://${cacheHost}:6380"
                    ui = {message = "Region: ${geoTagText}"}
                }
            }
        })
    }
}

# The Gslb finds the Ingress of its own podinfo: every GlobalApp gives its Ingress
# the label gslb, and podinfo's chart adds the name of the release.
gslb = lambda app: any, primary: str -> any {
    _composed(app, "gslb-resource", "failover-ingress-" + app.name, "", {}) | {
        apiVersion = "k8gb.absa.oss/v1beta1"
        kind = "Gslb"
        spec = exactly({
            strategy = {type = "failover", primaryGeoTag = primary}
            resourceRef = {
                apiVersion = "networking.k8s.io/v1"
                kind = "Ingress"
                matchLabels = {
                    gslb = "failover-ingress"
                    "app.kubernetes.io/name" = "podinfo-" + app.name
                }
            }
        })
    }
}

# An observed object. It has a status and nothing of what the functions set, so
# whatever a test finds in the composed object comes from the functions.
_observed = lambda app: any, key: str, group: str, objectKind: str, objectName: str, objectStatus: any -> any {
    {
        apiVersion = group
        kind = objectKind
        metadata = {
            name = objectName
            namespace = app.namespace
            annotations = {"crossplane.io/composition-resource-name" = key}
        }
        if objectStatus != None:
            status = objectStatus
    }
}

# The status of an observed object that has been synced and may be ready.
_conditions = lambda ready: str -> any {
    _time = "2026-01-01T00:00:00Z"
    {
        conditions = [
            {type = "Synced", status = "True", reason = "ReconcileSuccess", lastTransitionTime = _time}
            {type = "Ready", status = ready, reason = "Available" if ready == "True" else "Creating", lastTransitionTime = _time}
        ]
    }
}

observedResourceGroup = lambda app: any, ready: str -> any {
    _observed(app, "resource-group", "azure.m.upbound.io/v1beta1", "ResourceGroup", "resource-group-" + app.name, _conditions(ready))
}

observedCache = lambda app: any, ready: str, cacheHost: str -> any {
    _observed(app, "redis-cache", "cache.azure.m.upbound.io/v1beta1", "RedisCache", "redis-cache-" + app.name, _conditions(ready) | ({atProvider = {hostname = cacheHost}} if cacheHost else {}))
}

observedPodinfo = lambda app: any, ready: str, helmState: str -> any {
    _observed(app, "podinfo", "helm.m.crossplane.io/v1beta1", "Release", "podinfo-" + app.name, _conditions(ready) | {atProvider = {state = helmState}})
}

observedGslb = lambda app: any, gslbStatus: any -> any {
    _observed(app, "gslb-resource", "k8gb.absa.oss/v1beta1", "Gslb", "failover-ingress-" + app.name, gslbStatus)
}

_reference = lambda object: any -> any {
    {apiVersion = object.apiVersion, kind = object.kind, name = object.metadata.name}
}

# A CompositionTest from a case:
#   test            its name
#   app             name and namespace of the GlobalApp
#   file            the GlobalApp's file; without one, parameters is its spec
#   earlierStatus   the status that an earlier reconcile has left
#   observed        the observed composed objects
#   want            the composed objects, in the order of apiVersion and kind;
#                   there must be no other one
#   wantStatus      the GlobalApp's whole status, without its conditions
#   wantReady       the status of the GlobalApp's condition Ready
#   wantParameters  the GlobalApp's spec with the defaults of the API
buildTest = lambda c: any -> any {
    _xr = {
        apiVersion = "example.upbound.io/v1alpha1"
        kind = "GlobalApp"
        metadata = {name = c.app.name, namespace = c.app.namespace}
    }
    _mocks = c?.observed or []
    metav1alpha1.CompositionTest {
        metadata.name = c.test
        spec = {
            compositionPath = "apis/globalapps/composition.yaml"
            xrdPath = "apis/globalapps/definition.yaml"
            timeoutSeconds = 120
            validate = False
            if c?.file:
                xrPath = c.file
            else:
                xr = _xr | {spec = c.parameters}
            # `up test run` merges the status of xr into the rendered one, which
            # hides what the functions drop. So an earlier status isn't in xr,
            # but in a copy of it in extraResources: the functions get the copy,
            # and the rendered status is exactly what they return. With a copy,
            # observedResources would silently not be observed; the objects go
            # into extraResources too, and the copy refers to them.
            if c?.earlierStatus:
                extraResources = [_xr | {
                    spec = c.parameters | {crossplane = {resourceRefs = [_reference(o) for o in _mocks]}}
                    status = c.earlierStatus
                }] + _mocks
            elif _mocks:
                observedResources = _mocks
            assertResources = [_xr | {
                spec = {crossplane = {resourceRefs = [_reference(o) for o in c.want]}} | (c?.wantParameters or {})
                status = exactly(c.wantStatus) | {
                    "(sort(keys(@)))" = ["application", "conditions", "gslb", "infrastructure"]
                    "(conditions[?type == 'Ready'].status)" = [c.wantReady]
                }
            }] + c.want
        }
    }
}
