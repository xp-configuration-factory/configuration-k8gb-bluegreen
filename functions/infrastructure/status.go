package main

// statusOf is the XR's status by field path.
func statusOf(in *input) map[string]any {
	return map[string]any{
		"status.infrastructure.resourceGroup": in.resourceGroup.text("Resource group"),
		"status.infrastructure.redis":         in.redisCache.text("Redis cache"),
	}
}

// text says how far the resource called what is.
func (o observation) text(what string) string {
	switch {
	case !o.exists:
		return what + " not found"
	case !o.ready:
		return what + " provisioning"
	default:
		return what + " ready"
	}
}
