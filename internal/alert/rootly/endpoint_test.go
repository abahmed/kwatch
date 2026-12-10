package rootly

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/delivery/providertest"
)

func TestRootlyRejectsInvalidURL(t *testing.T) {
	rec := providertest.NewRecorder(t)
	build := func(endpoint string) *Rootly {
		return NewRootly(map[string]interface{}{
			"url": endpoint, "token": "t",
		}, "dev", rec.Dependencies())
	}
	for _, endpoint := range []string{"not a url", "ftp://x", "/relative"} {
		assert.Nil(t, build(endpoint), endpoint)
	}
	assert.NotNil(t, build(rec.URL()))
}

func TestRootlyDefaultsURLAndNeedsToken(t *testing.T) {
	deps := providertest.NewRecorder(t).Dependencies()
	assert.Nil(t, NewRootly(map[string]interface{}{}, "dev", deps))
	c := NewRootly(map[string]interface{}{"token": "t"}, "dev", deps)
	assert.NotNil(t, c)
	assert.Equal(t, defaultURL, c.url)
	assert.Equal(t, "Rootly", c.Name())
}
