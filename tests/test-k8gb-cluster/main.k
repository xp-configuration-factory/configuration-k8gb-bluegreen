"""
Composition tests of K8gbCluster. Every test expects all composed objects and the
whole status.
"""

import models.io.upbound.dev.meta.v1alpha1 as metav1alpha1
import models.io.crossplane.helm.v1beta1 as helmv1beta1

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
_composed = lambda cluster: str, key: str, objectNamespace: str, extraLabels: {str:str} -> any {
    _annotations = {"crossplane.io/composition-resource-name" = key}
    _labels = {"crossplane.io/composite" = cluster} | extraLabels
    {
        metadata = {
            name = "${key}-${cluster}"
            if objectNamespace:
                namespace = objectNamespace
            annotations = _annotations
            "(sort(keys(annotations)))" = sorted([k for k in _annotations])
            labels = _labels
            "(sort(keys(labels)))" = sorted([k for k in _labels])
        }
    }
}

# The model has the apiVersion and kind of the Helm releases. What is in them is
# written out below, the model's own defaults too.
_releaseModel = helmv1beta1.Release {
    spec = {forProvider = {chart = {name = ""}, namespace = ""}}
}

# Both Helm releases. The values that the provider would default (maxHistory,
# managementPolicies, deletionPolicy) are written out by the function, so they
# are expected here.
_release = lambda cluster: str, key: str, helmChart: {str:str}, chartValues: any -> any {
    _composed(cluster, key, "", {}) | {
        apiVersion = _releaseModel.apiVersion
        kind = _releaseModel.kind
        spec = exactly({
            deletionPolicy = "Delete"
            managementPolicies = ["*"]
            forProvider = {
                chart = helmChart
                maxHistory = 20
                namespace = "k8gb"
                values = chartValues
                wait = True
                waitTimeout = "600s"
            }
        })
    }
}

# parameters is the spec of the K8gbCluster with the defaults of the API.
# The chart calls the negTTL of a zone dnsZoneNegTTL. domainFilters are the zones
# external-dns is to serve: the chart refuses any that differ from the parents in
# dnsZones.
k8gb = lambda cluster: str, parameters: any, domainFilters: [str] -> any {
    _release(cluster, "k8gb", {
        name = "k8gb"
        repository = "https://www.k8gb.io"
        version = parameters.version
    }, {
        k8gb = {
            deployCrds = True
            deployRbac = True
            clusterGeoTag = parameters.geoTag
            extGslbClustersGeoTags = parameters.externalClustersGeoTags
            dnsZones = [{
                parentZone = z.parentZone
                loadBalancedZone = z.loadBalancedZone
                dnsZoneNegTTL = z.negTTL
            } for z in parameters.dnsZones]
            edgeDNSServers = parameters.edgeDNSServers
            log = {format = "simple", level = parameters.logLevel}
            reconcileRequeueSeconds = 30
            nsRecordTTL = 30
            metricsAddress = "0.0.0.0:8080"
        }
        extdns = {
            enabled = True
            domainFilters = domainFilters
            interval = "20s"
            labelFilter = "k8gb.absa.oss/dnstype=extdns"
            logLevel = "debug"
            policy = "sync"
            txtOwnerId = "k8gb-${parameters.geoTag}"
            txtPrefix = "k8gb-${parameters.geoTag}-"
        }
    })
}

nginxIngress = lambda cluster: str -> any {
    _release(cluster, "nginx-ingress", {
        name = "ingress-nginx"
        repository = "https://kubernetes.github.io/ingress-nginx"
        version = "4.0.15"
    }, {
        controller = {
            admissionWebhooks = {enabled = False, patch = {enabled = False}}
            hostNetwork = True
            publishService = {enabled = False}
            daemonset = {useHostPort = False, hostPorts = {http = 80, https = 443}}
            kind = "DaemonSet"
            service = {enabled = False}
        }
        udp = {"53" = "k8gb/k8gb-coredns:53"}
    })
}

initIngress = lambda cluster: str, ingressHost: str -> any {
    _composed(cluster, "init-ingress", "k8gb", {app = "init-ingress", "k8gb.io/ip-source" = "true"}) | {
        apiVersion = "networking.k8s.io/v1"
        kind = "Ingress"
        spec = exactly({
            ingressClassName = "nginx"
            rules = [{
                host = ingressHost
                http = {
                    paths = [{
                        path = "/"
                        pathType = "Prefix"
                        backend = {service = {name = "k8gb-coredns", port = {name = "udp-5353"}}}
                    }]
                }
            }]
        })
    }
}

# An observed object. It has a status and nothing of what the function sets, so
# whatever a test finds in the composed object comes from the function.
observedRelease = lambda cluster: str, key: str, ready: str, helmState: str -> any {
    _time = "2026-01-01T00:00:00Z"
    {
        apiVersion = _releaseModel.apiVersion
        kind = _releaseModel.kind
        metadata = {
            name = "${key}-${cluster}"
            annotations = {"crossplane.io/composition-resource-name" = key}
        }
        status = {
            atProvider = {state = helmState}
            conditions = [
                {type = "Synced", status = "True", reason = "ReconcileSuccess", lastTransitionTime = _time}
                {type = "Ready", status = ready, reason = "Available" if ready == "True" else "Unavailable", lastTransitionTime = _time}
            ]
        }
    }
}

observedIngress = lambda cluster: str, addresses: [str] -> any {
    {
        apiVersion = "networking.k8s.io/v1"
        kind = "Ingress"
        metadata = {
            name = "init-ingress-${cluster}"
            namespace = "k8gb"
            annotations = {"crossplane.io/composition-resource-name" = "init-ingress"}
        }
        status = {loadBalancer = {ingress = [{ip = a} for a in addresses]} if addresses else {}}
    }
}

# A CompositionTest from a case:
#   test               its name
#   cluster            the name of the K8gbCluster
#   file               the K8gbCluster's file; without one, parameters is its spec
#   observed           the observed composed objects
#   wantParameters     the K8gbCluster's spec with the defaults of the API
#   wantDomainFilters  the zones of external-dns
#   wantIngressHost    the host of the Ingress
#   wantInstalled      status.installation.ready
#   wantReady          the status of the K8gbCluster's condition Ready
buildTest = lambda c: any -> any {
    _xr = {
        apiVersion = "example.upbound.io/v1alpha1"
        kind = "K8gbCluster"
        metadata = {name = c.cluster}
    }
    metav1alpha1.CompositionTest {
        metadata.name = c.test
        spec = {
            compositionPath = "apis/k8gbclusters/composition.yaml"
            xrdPath = "apis/k8gbclusters/definition.yaml"
            timeoutSeconds = 120
            validate = False
            if c?.file:
                xrPath = c.file
            else:
                xr = _xr | {spec = c.parameters}
            if c?.observed:
                observedResources = c.observed
            assertResources = [
                _xr | {
                    # The three composed objects, and no other one.
                    spec = c.wantParameters | {crossplane = {resourceRefs = [
                        {apiVersion = _releaseModel.apiVersion, kind = _releaseModel.kind, name = "k8gb-${c.cluster}"}
                        {apiVersion = _releaseModel.apiVersion, kind = _releaseModel.kind, name = "nginx-ingress-${c.cluster}"}
                        {apiVersion = "networking.k8s.io/v1", kind = "Ingress", name = "init-ingress-${c.cluster}", namespace = "k8gb"}
                    ]}}
                    status = {
                        "(sort(keys(@)))" = ["conditions", "installation"]
                        "(conditions[?type == 'Ready'].status)" = [c.wantReady]
                        installation = exactly({ready = c.wantInstalled})
                    }
                }
                k8gb(c.cluster, c.wantParameters, c.wantDomainFilters)
                nginxIngress(c.cluster)
                initIngress(c.cluster, c.wantIngressHost)
            ]
        }
    }
}

# The defaults of the API, which are the values of the EU example, too.
_defaults = {
    version = "v0.15.0"
    geoTag = "eu"
    externalClustersGeoTags = "eu,us"
    dnsZones = [{parentZone = "example.com", loadBalancedZone = "cloud.example.com", negTTL = 30}]
    edgeDNSServers = ["1.1.1.1"]
    logLevel = "info"
}

# A spec that shares no value with the defaults. The Ingress takes its host from
# the first zone.
_parameters = {
    version = "v0.14.0"
    geoTag = "ap"
    externalClustersGeoTags = "ap,sa,af"
    dnsZones = [
        {parentZone = "corp.test", loadBalancedZone = "gslb.corp.test", negTTL = 60}
        {parentZone = "example.net", loadBalancedZone = "lb.example.net", negTTL = 45}
    ]
    edgeDNSServers = ["9.9.9.9", "8.8.8.8"]
    logLevel = "debug"
}

_ownCase = {
    cluster = "asia"
    parameters = _parameters
    wantParameters = _parameters
    wantDomainFilters = ["corp.test", "example.net"]
    wantIngressHost = "init.gslb.corp.test"
}

_oneZone = _parameters | {
    dnsZones = [{parentZone = "corp.test", loadBalancedZone = "gslb.corp.test", negTTL = 60}]
}

# Two of the zones have the same parent.
_sharedParent = _parameters | {
    dnsZones = [
        {parentZone = "example.org", loadBalancedZone = "lb.example.org", negTTL = 60}
        {parentZone = "corp.test", loadBalancedZone = "gslb.corp.test", negTTL = 45}
        {parentZone = "example.org", loadBalancedZone = "eu.example.org", negTTL = 15}
    ]
}

_cases = [
    {
        test = "test-k8gb-eu-cluster"
        cluster = "eu-cluster"
        file = "examples/k8gb-cluster/eu-cluster.yaml"
        wantParameters = _defaults
        wantDomainFilters = ["example.com"]
        wantIngressHost = "init.cloud.example.com"
        wantInstalled = False
        wantReady = "False"
    }
    {
        test = "test-k8gb-defaults"
        cluster = "plain"
        parameters = {}
        wantParameters = _defaults
        wantDomainFilters = ["example.com"]
        wantIngressHost = "init.cloud.example.com"
        wantInstalled = False
        wantReady = "False"
    }
    # A parent zone other than the chart's default, example.com.
    {
        test = "test-k8gb-one-zone"
        cluster = "corp"
        parameters = _oneZone
        wantParameters = _oneZone
        wantDomainFilters = ["corp.test"]
        wantIngressHost = "init.gslb.corp.test"
        wantInstalled = False
        wantReady = "False"
    }
    # The chart compares the numbers, too, so a parent comes once for each zone.
    {
        test = "test-k8gb-zones-share-a-parent"
        cluster = "org"
        parameters = _sharedParent
        wantParameters = _sharedParent
        wantDomainFilters = ["example.org", "corp.test", "example.org"]
        wantIngressHost = "init.lb.example.org"
        wantInstalled = False
        wantReady = "False"
    }
    # status.installation.ready follows the state of k8gb's Release, not its
    # condition Ready, and not ingress-nginx.
    _ownCase | {
        test = "test-k8gb-not-observed"
        observed = [observedRelease("asia", "nginx-ingress", "True", "deployed")]
        wantInstalled = False
        wantReady = "False"
    }
    _ownCase | {
        test = "test-k8gb-failed"
        observed = [
            observedRelease("asia", "nginx-ingress", "True", "deployed")
            observedRelease("asia", "k8gb", "True", "failed")
            observedIngress("asia", ["10.0.0.1"])
        ]
        wantInstalled = False
        wantReady = "True"
    }
    # With both Releases ready, the Ingress alone decides whether the K8gbCluster
    # is ready.
    _ownCase | {
        test = "test-k8gb-deployed-ingress-without-address"
        observed = [
            observedRelease("asia", "nginx-ingress", "True", "deployed")
            observedRelease("asia", "k8gb", "True", "deployed")
            observedIngress("asia", [])
        ]
        wantInstalled = True
        wantReady = "False"
    }
    _ownCase | {
        test = "test-k8gb-deployed-ingress-with-address"
        observed = [
            observedRelease("asia", "nginx-ingress", "True", "deployed")
            observedRelease("asia", "k8gb", "True", "deployed")
            observedIngress("asia", ["10.0.0.1", "10.0.0.2"])
        ]
        wantInstalled = True
        wantReady = "True"
    }
]

items = [buildTest(c) for c in _cases]
