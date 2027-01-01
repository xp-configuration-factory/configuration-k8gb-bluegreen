package main

// statusOf is the XR's status by field path: how far podinfo and the Gslb are.
func statusOf(in *input) map[string]any {
	return map[string]any{
		"status.application.podinfo": podinfoText(in),
		"status.application.gslb":    gslbText(in),
	}
}

func podinfoText(in *input) string {
	switch {
	case in.cacheHost == nil && !in.podinfo.exists:
		return "Waiting for Redis hostname"
	case in.cacheHost == nil && in.podinfo.deployed:
		return "Podinfo deployed, waiting for Redis hostname"
	case in.cacheHost == nil:
		return "Podinfo deploying, waiting for Redis hostname"
	case !in.podinfo.exists:
		return "Creating Podinfo with Redis: " + *in.cacheHost
	case !in.gslb.exists:
		return "Podinfo ready, creating GSLB"
	case in.podinfo.deployed:
		return "Podinfo deployed with Redis: " + *in.cacheHost
	default:
		return "Podinfo deploying with Redis: " + *in.cacheHost
	}
}

// gslbText says that an observed Gslb is there, whatever podinfo and the cache
// do: it stays without them.
func gslbText(in *input) string {
	switch {
	case in.gslb.exists:
		return "GSLB resource created"
	case in.cacheHost == nil && in.podinfo.exists:
		return "Waiting for Redis hostname"
	case in.cacheHost == nil:
		return "Waiting for application deployment"
	case !in.podinfo.exists:
		return "Waiting for Podinfo"
	default:
		return "Creating GSLB resource"
	}
}
