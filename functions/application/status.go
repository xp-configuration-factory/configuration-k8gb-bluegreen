package main

// statusOf is the XR's status by field path: how far podinfo and the Gslb are.
func statusOf(in *input) map[string]any {
	var podinfoText, gslbText string
	switch {
	case in.cacheHost == nil && in.podinfo.exists:
		podinfoText = "Podinfo deploying, waiting for Redis hostname"
		if in.podinfo.deployed {
			podinfoText = "Podinfo deployed, waiting for Redis hostname"
		}
		gslbText = "Waiting for Redis hostname"
		if in.gslb.exists {
			gslbText = "GSLB resource created"
		}
	case in.cacheHost == nil:
		podinfoText = "Waiting for Redis hostname"
		gslbText = "Waiting for application deployment"
	case !in.podinfo.exists:
		podinfoText = "Creating Podinfo with Redis: " + *in.cacheHost
		gslbText = "Waiting for Podinfo"
	case !in.gslb.exists:
		podinfoText = "Podinfo ready, creating GSLB"
		gslbText = "Creating GSLB resource"
	case !in.podinfo.deployed:
		podinfoText = "Podinfo deploying with Redis: " + *in.cacheHost
		gslbText = "GSLB resource created"
	default:
		podinfoText = "Podinfo deployed with Redis: " + *in.cacheHost
		gslbText = "GSLB resource created"
	}
	return map[string]any{
		"status.application.podinfo": podinfoText,
		"status.application.gslb":    gslbText,
	}
}
