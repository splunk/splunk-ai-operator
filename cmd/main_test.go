package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func listenerValues(fields []any) map[string]any {
	values := make(map[string]any, len(fields)/2)
	for i := 0; i < len(fields); i += 2 {
		values[fields[i].(string)] = fields[i+1]
	}
	return values
}

func TestOperatorListenerFields(t *testing.T) {
	assert.Equal(t, map[string]any{
		"webhookServer":  ":9443 (HTTPS)",
		"metricsServer":  ":8443 (HTTPS, authentication and authorization required)",
		"healthProbe":    ":8081 (HTTP, /healthz and /readyz)",
		"http2":          false,
		"leaderElection": true,
		"pprof":          "off",
	}, listenerValues(operatorListenerFields(true, ":8443", true, ":8081", false, true)))

	assert.Subset(t, listenerValues(operatorListenerFields(false, "0", true, "", false, false)), map[string]any{
		"webhookServer": "off",
		"metricsServer": "off",
		"healthProbe":   "off",
	})
}
