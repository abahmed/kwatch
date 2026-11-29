package delivery

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/notification"
)

func ownerRoute(owners ...string) config.AlertRoute {
	return config.AlertRoute{Owners: owners}
}

func TestOwnerRouteMatchesTheOwnerIgnoringCase(t *testing.T) {
	subject := routeSubject{owners: []string{"Service-b"}}

	assert.True(t, matchesRoute(ownerRoute("service-b"), subject))
	assert.False(t, matchesRoute(ownerRoute("search"), subject))
	assert.True(t, matchesRoute(ownerRoute("search", "service-b"), subject))
}

func TestOwnerlessIncidentTakesTheRoutesWithoutOwners(t *testing.T) {
	subject := routeSubject{namespaces: []string{"shop"}}

	assert.False(t, matchesRoute(ownerRoute("service-b"), subject),
		"an owner route wants an owner")
	assert.True(t, matchesRoute(config.AlertRoute{}, subject),
		"the default route takes whatever has no owner route")
}

func TestOwnerAndNamespaceMustBothMatch(t *testing.T) {
	route := config.AlertRoute{Namespaces: []string{"shop"},
		Owners: []string{"service-b"}}

	assert.True(t, matchesRoute(route, routeSubject{
		namespaces: []string{"shop"}, owners: []string{"service-b"}}))
	assert.False(t, matchesRoute(route, routeSubject{
		namespaces: []string{"ops"}, owners: []string{"service-b"}}))
}

func TestOwnerOfASummaryMatchesWhenOneProblemDoes(t *testing.T) {
	subject := routeSubject{anyOf: []routeSubject{
		{owners: []string{"search"}}, {owners: []string{"service-b"}}}}

	assert.True(t, matchesRoute(ownerRoute("service-b"), subject))
	assert.False(t, matchesRoute(ownerRoute("service-c"), subject))
}

func TestUnknownOwnerOfAPartialSubjectMatches(t *testing.T) {
	subject := routeSubject{partial: true}

	assert.True(t, matchesRoute(ownerRoute("service-b"), subject),
		"a resolve that carries no owner is unknown, not ownerless")
}

func TestIncidentSubjectCarriesTheMessageOwners(t *testing.T) {
	msg := notification.Message{Route: notification.Route{
		Owners: []string{"service-b"},
		AnyOf:  []notification.Route{{Owners: []string{"search"}}},
	}}

	subject := incidentSubject(&msg)

	assert.Equal(t, []string{"service-b"}, subject.owners)
	assert.Equal(t, []string{"search"}, subject.anyOf[0].owners)
}

func TestOwnerRoutesSendEachIncidentToItsOwnersProvider(t *testing.T) {
	s := newRoutedSetup(t, []config.AlertRoute{ownerRoute("service-b")},
		nil)

	s.manager.NotifyIncident(routeMsg("other", 1,
		notification.StatusWarning, notification.Route{
			Owners: []string{"search"}, Severity: "warning"}))
	s.manager.NotifyIncident(routeMsg("mine", 1,
		notification.StatusWarning, notification.Route{
			Owners: []string{"service-b"}, Severity: "warning"}))

	got := s.chat.receive(t)
	assert.Equal(t, "mine", got.Key)
}
