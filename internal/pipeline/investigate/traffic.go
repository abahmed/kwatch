package investigate

import (
	"context"
	"strconv"
	"time"

	"github.com/abahmed/kwatch/internal/detection/detectors"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const (
	checkGatewayTraffic = "gateway-traffic"
	checkAppTraffic     = "application-metrics"
	// appReadGap is between the two readings of an application's page.
	appReadGap    = 3 * time.Second
	appReadBudget = 12 * time.Second
	// maxAppPods bounds the pods whose pages one incident reads.
	maxAppPods = 2
)

// PageRead reads a metrics page of a pod (kube.PageReader.Read).
type PageRead func(
	ctx context.Context, scheme, ip, port, path string,
) ([]byte, bool)

// trafficChecks quote what gateways counted for the incident's
// Services and what its pods say about themselves.
func trafficChecks(s Sources, p incident.Incident) []check {
	var out []check
	always := func(incident.Incident, inventory.Reader) bool { return true }
	if len(gatewaySections(s.Model, p)) > 0 {
		out = append(out, check{name: checkGatewayTraffic,
			title: "Requests, from the gateway", budget: modelReadBudget,
			quiet: true, applies: always, read: readGatewayTraffic})
	}
	if s.Pages != nil && s.Wait != nil && len(appPods(s.Model, p)) > 0 {
		out = append(out, check{name: checkAppTraffic,
			title: "Requests, from the application", budget: appReadBudget,
			quiet: true, applies: always, read: readAppTraffic})
	}
	return out
}

func readGatewayTraffic(
	_ context.Context, s Sources, p incident.Incident,
) []incident.Section {
	return gatewaySections(s.Model, p)
}

func gatewaySections(
	model inventory.Reader, p incident.Incident,
) []incident.Section {
	var out []incident.Section
	seen := map[inventory.EntityID]bool{}
	for _, id := range append([]inventory.EntityID{p.Root}, p.Impact...) {
		for _, service := range gatewayServices(model, id) {
			e, ok := model.Entity(service)
			if !ok || seen[service] {
				continue
			}
			seen[service] = true
			evidence := detectors.GatewayEvidence(e)
			if len(evidence) == 0 {
				continue
			}
			sec := newSection(service.Name)
			for _, ev := range evidence {
				sec.fact(ev.Label, ev.Value)
			}
			out = append(out, sec.done())
		}
	}
	return out
}

// gatewayServices is id itself, or the Services that select its workload.
func gatewayServices(
	model inventory.Reader, id inventory.EntityID,
) []inventory.EntityID {
	if id.Kind == kube.KindService {
		return []inventory.EntityID{id}
	}
	e, ok := model.Entity(id)
	if !ok || !incident.IsWorkload(id.Kind) {
		return nil
	}
	return kube.ServicesSelecting(model, e)
}

// appPods are Running pods of the incident's root that ask to be
// scraped.
func appPods(
	model inventory.Reader, p incident.Incident,
) []inventory.EntityID {
	var out []inventory.EntityID
	for _, pod := range kube.OwnedPods(model, p.Root) {
		scrape, _ := model.Attribute(pod, kube.AttrScrape)
		phase, _ := model.Attribute(pod, kube.AttrPhase)
		if _, _, _, ok := kube.ScrapeTarget(scrape.Value.AsText()); ok &&
			phase.Value.AsText() == "Running" && len(out) < maxAppPods {
			out = append(out, pod)
		}
	}
	return out
}

func readAppTraffic(
	ctx context.Context, s Sources, p incident.Incident,
) []incident.Section {
	pods := appPods(s.Model, p)
	first := map[inventory.EntityID]kube.AppTraffic{}
	for _, pod := range pods {
		if t, ok := readApp(ctx, s, pod); ok {
			first[pod] = t
		}
	}
	if len(first) == 0 || s.Wait(ctx, appReadGap) != nil {
		return nil
	}
	var out []incident.Section
	for _, pod := range pods {
		before, ok := first[pod]
		after, again := readApp(ctx, s, pod)
		if d, counted := after.Since(before); ok && again && counted {
			out = append(out, appSection(pod, after, d))
		}
	}
	return out
}

func readApp(
	ctx context.Context, s Sources, pod inventory.EntityID,
) (kube.AppTraffic, bool) {
	scrape, _ := s.Model.Attribute(pod, kube.AttrScrape)
	scheme, port, path, ok := kube.ScrapeTarget(scrape.Value.AsText())
	if !ok {
		return kube.AppTraffic{}, false
	}
	ip, _ := s.Model.Attribute(pod, kube.AttrPodIP)
	body, ok := s.Pages(ctx, scheme, ip.Value.AsText(), port, path)
	if !ok {
		return kube.AppTraffic{}, false
	}
	return kube.ReadAppTraffic(body)
}

// appSection words what a pod counted since it started and during the
// gap between the readings.
func appSection(
	pod inventory.EntityID, total, recent kube.AppTraffic,
) incident.Section {
	sec := newSection(pod.Name)
	sec.fact("5xx since start", of(total.Errors, total.Requests))
	sec.fact("5xx in the last "+appReadGap.String(),
		of(recent.Errors, recent.Requests))
	if recent.Timed > 0 {
		mean := time.Duration(recent.Seconds / recent.Timed *
			float64(time.Second))
		sec.fact("Mean request time in that window",
			mean.Round(time.Millisecond).String())
	}
	return sec.done()
}

func of(part, whole float64) string {
	return strconv.Itoa(int(part)) + " of " + strconv.Itoa(int(whole))
}
