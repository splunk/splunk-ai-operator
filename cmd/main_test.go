package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func listenerFields(t *testing.T, kv []any) map[string]any {
	t.Helper()
	require.Zero(t, len(kv)%2, "key/value pairs")
	fields := map[string]any{}
	for i := 0; i < len(kv); i += 2 {
		fields[kv[i].(string)] = kv[i+1]
	}
	return fields
}

// PSB SEC-OFF-DEFT-5 FR7 (CCF-18273): the start-up line names every listener
// of the operator process.
func TestOperatorListenerFields(t *testing.T) {
	t.Run("default deployment", func(t *testing.T) {
		f := listenerFields(t, operatorListenerFields(true, ":8443", true, ":8081", false, true))
		assert.Equal(t, ":9443 (HTTPS)", f["webhookServer"])
		assert.Equal(t, ":8443 (HTTPS, authentication and authorization required)", f["metricsServer"])
		assert.Equal(t, ":8081 (HTTP, /healthz and /readyz)", f["healthProbe"])
		assert.Equal(t, false, f["http2"])
		assert.Equal(t, true, f["leaderElection"])
		assert.Equal(t, "off", f["pprof"])
	})

	t.Run("servers turned off", func(t *testing.T) {
		f := listenerFields(t, operatorListenerFields(false, "0", true, "0", false, false))
		assert.Equal(t, "off", f["webhookServer"])
		assert.Equal(t, "off", f["metricsServer"])
		assert.Equal(t, "off", f["healthProbe"])
	})

	t.Run("plain HTTP metrics and no health probe", func(t *testing.T) {
		f := listenerFields(t, operatorListenerFields(true, ":8080", false, "", false, false))
		assert.Equal(t, ":8080 (HTTP)", f["metricsServer"])
		assert.Equal(t, "off", f["healthProbe"])
	})
}
