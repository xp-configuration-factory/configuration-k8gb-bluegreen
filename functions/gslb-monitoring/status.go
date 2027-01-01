package main

import (
	"fmt"
	"strings"
)

// statusOf is the XR's status by field path. The first pipeline step applies
// recommendedPolicy in the next reconcile, and the second one shows geoTag.
func statusOf(in *input) map[string]any {
	recommended := recommend(in)
	status := map[string]any{
		"status.gslb.healthy":           healthText(in.gslb),
		"status.gslb.isActiveCluster":   in.gslb != nil && in.gslb.active(),
		"status.gslb.recommendedPolicy": recommended.policy,
		"status.gslb.policyReason":      recommended.reason,
		"status.gslb.autoApplyEnabled":  in.autoApply,
	}
	if in.autoApply {
		status["status.gslb.appliedPolicy"] = recommended.policy
		status["status.gslb.autoApplyStatus"] = "Policy automatically applied: " + recommended.policy
	} else {
		// Only the first policy is named, although all of them are applied.
		status["status.gslb.appliedPolicy"] = in.firstPolicy
		status["status.gslb.autoApplyStatus"] = "Manual policy used: " + in.firstPolicy
	}
	if in.gslb != nil {
		status["status.gslb.geoTag"] = in.gslb.geoTag
		status["status.gslb.debugHealthyRecords"] = listText(in.gslb.healthyRecords)
		status["status.gslb.debugExposedIps"] = listText(in.gslb.exposedIPs)
	}
	return status
}

func healthText(gslb *observedGslb) string {
	switch {
	case gslb == nil:
		return "GSLB resource not found"
	case gslb.hosts == 0:
		return "No GSLB serviceHealth data available"
	case !gslb.healthy():
		return fmt.Sprintf("GSLB UNHEALTHY: %s (%d/%d unhealthy)", listText(gslb.unhealthyHosts), len(gslb.unhealthyHosts), gslb.hosts)
	default:
		return fmt.Sprintf("All %d GSLB domains are healthy", gslb.hosts)
	}
}

// listText is the list as in [10.0.0.2, 10.0.0.1], and [] when it is empty.
func listText(list []string) string {
	return "[" + strings.Join(list, ", ") + "]"
}
