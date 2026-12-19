package delivery

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/notification"
)

type confirmingProvider struct {
	errorRecorderProvider
	takes bool
}

func (p *confirmingProvider) TakesConfirmations() bool { return p.takes }

func confirmationJob() deliverJob {
	job := incidentJob("k", "default")
	job.incident.Confirmation, job.incident.SkipPaging = true, true
	return job
}

// A fix confirmation reaches only a provider that adds it to the thread
// of the incident: not a chat that would show it as a message of its own,
// a pager, an issue tracker or a structured receiver.
func TestConfirmationGoesOnlyToThreadedProviders(t *testing.T) {
	threaded := providerEntry{provider: &confirmingProvider{
		errorRecorderProvider{name: "Slack"}, true}}
	switchedOff := providerEntry{provider: &confirmingProvider{
		errorRecorderProvider{name: "Flat"}, false}}
	chat := providerEntry{provider: &errorRecorderProvider{name: "Chat"}}
	pager := providerEntry{provider: &skippingProvider{
		errorRecorderProvider{name: "Pager"}}}
	hook := providerEntry{provider: &structuredProvider{
		errorRecorderProvider{name: "Hook"}}}

	job := confirmationJob()
	assert.True(t, acceptsPagingOnly(threaded, job))
	assert.False(t, acceptsPagingOnly(switchedOff, job))
	assert.False(t, acceptsPagingOnly(chat, job))
	assert.False(t, acceptsPagingOnly(pager, job))
	assert.False(t, acceptsPagingOnly(hook, job))
}

// A confirmation never takes the place of a queued resolve of its
// conversation, and is not itself a resolve, an opening or a page.
func TestConfirmationDoesNotReplaceAQueuedResolve(t *testing.T) {
	resolve := incidentJob("k", "default")
	resolve.incident.Status = notification.StatusResolved
	resolve.target = "Slack"
	job := confirmationJob()
	job.incident.Revision = 1
	job.target = "Slack"

	assert.Equal(t, -1, replacementIndex([]deliverJob{resolve}, job))
	assert.False(t, job.isResolve())
	assert.False(t, job.opens())
	assert.False(t, job.urgent())
}
