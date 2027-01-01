package main

import "slices"

// healthy says whether the Gslb has hosts and every one is healthy.
func (g *observedGslb) healthy() bool {
	return g.hosts > 0 && len(g.unhealthyHosts) == 0
}

// active says whether this cluster gets the traffic: k8gb's DNS answers with
// exactly this cluster's addresses. The order counts, too.
func (g *observedGslb) active() bool {
	return len(g.healthyRecords) > 0 && slices.Equal(g.healthyRecords, g.exposedIPs)
}

// A recommendation is the management policy that fits what the Gslb says. The
// Azure resources are shared with the other clusters: "*" takes control of them,
// "Observe" leaves it to another cluster.
type recommendation struct{ policy, reason string }

func recommend(in *input) recommendation {
	switch {
	case in.gslb == nil:
		return recommendation{textOr(in.firstPolicy, "*"), "GSLB not available"}
	case in.gslb.healthy() && in.gslb.active():
		return recommendation{"*", "GSLB healthy and cluster is active"}
	default:
		return recommendation{"Observe", "GSLB unhealthy or traffic routed elsewhere"}
	}
}
