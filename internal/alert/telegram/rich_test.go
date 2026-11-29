package telegram

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/delivery/providertest"
)

func TestTelegramIncidentIsHTML(t *testing.T) {
	text := incidentText(providertest.Rich(), telegramTextLimit)
	require.Equal(t, "🔴 <b>service-b</b> in <b>shop</b> is crash-looping.\n"+
		"It said <code>boom *x* @​channel</code>.\n"+
		"Service <b>service-a</b> can&#39;t serve traffic. Run\n"+
		"<pre>kubectl logs service-b -n shop</pre>", text)
}
