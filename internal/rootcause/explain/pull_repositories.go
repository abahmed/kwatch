package explain

import (
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A registry answers a refused login, a rate limit or an error status
// for one repository as it does for all of them: a repository that this
// login may not read, or that is private, reads the same as a registry
// that refuses everyone. So those answers blame the registry only when
// they come for several repositories, and not when the same credentials
// just pulled another repository from it.

// MinRefusedRepositories is how many distinct repositories a registry
// must refuse with such an answer before kwatch blames it: replicas of
// one image are one repository however many fail.
const MinRefusedRepositories = 2

// repositoryClasses are the answers a registry gives one repository as
// well as all of them.
var repositoryClasses = map[detection.Mode]bool{
	pullAuth: true, pullRateLimit: true, pullStatus: true,
}

// hostRepos is what the pulls at one registry host show: how many
// repositories it refuses with a repository class, and the containers
// that started from it.
type hostRepos struct {
	refused int
	started []startedPull
}

// startedPull is a container that started from a repository at the
// host, with the credentials of its pod.
type startedPull struct {
	repo, login string
	at          time.Time
}

// repositoryRefused reports a refusal of effect's pull that is one
// repository's, not the registry's: its class is one a repository gets
// alone, and fewer than MinRefusedRepositories repositories are refused
// at the host, or a pod with the same credentials started from another
// repository there since the pull of effect began to fail. The registry
// is then rejected, not cleared: it does answer with the refusal.
func (v *view) repositoryRefused(
	effect inventory.EntityID, host string,
) bool {
	text, ok := v.pullText(effect)
	if !ok || !repositoryClasses[classifyRegistryPull(text)] {
		return false
	}
	at := v.reposAt(host)
	return at.refused < MinRefusedRepositories ||
		v.otherRepoPulled(effect, host, at.started)
}

// otherRepoPulled reports a container of a pod with effect's
// credentials that started from another repository at the host since
// effect's pull began to fail, less TemporalSlack.
func (v *view) otherRepoPulled(
	effect inventory.EntityID, host string, started []startedPull,
) bool {
	pod, ok := v.podOf(effect)
	since := v.pullFailingSince(effect)
	if !ok || since.IsZero() {
		return false
	}
	own := v.reposOf(effect, host)
	login := v.loginOf(pod)
	for _, s := range started {
		if s.login == login && !slices.Contains(own, s.repo) &&
			!s.at.Before(since.Add(-TemporalSlack)) {
			return true
		}
	}
	return false
}

// reposAt reads the pulls at the registry host once.
func (v *view) reposAt(host string) hostRepos {
	if at, ok := v.repos[host]; ok {
		return at
	}
	refused := map[string]bool{}
	for id := range v.s.Findings {
		text, ok := v.pullText(id)
		if !ok || !repositoryClasses[classifyRegistryPull(text)] {
			continue
		}
		for _, repo := range v.reposOf(id, host) {
			refused[repo] = true
		}
	}
	at := hostRepos{refused: len(refused), started: v.startedAt(host)}
	if v.repos == nil {
		v.repos = map[string]hostRepos{}
	}
	v.repos[host] = at
	return at
}

// startedAt lists the containers that started from the registry host for
// the first time and do not fail to pull. A container that restarts in
// its pod runs from the image already on the node, so its newer start
// says nothing about what the registry answers.
func (v *view) startedAt(host string) []startedPull {
	var out []startedPull
	for _, c := range v.s.Model.Entities(kube.KindContainer) {
		e, ok := v.s.Model.Entity(c)
		at, started := attrTime(e, kube.AttrStartedAt)
		pod, found := v.podOf(c)
		restarts, _ := attrNumber(e, kube.AttrRestarts)
		if !ok || !started || !found || restarts > 0 ||
			v.hasMode(c, []detection.Mode{detection.ModeImagePull}) {
			continue
		}
		for _, image := range v.s.Model.Related(
			c, inventory.Pulls, inventory.Outgoing) {
			if registryOf(image).Name == host {
				out = append(out, startedPull{repo: repository(image.Name),
					login: v.loginOf(pod), at: at})
			}
		}
	}
	return out
}

// reposOf are the repositories at the host that id pulls.
func (v *view) reposOf(id inventory.EntityID, host string) []string {
	var out []string
	for _, image := range v.pullImages(id) {
		if registryOf(image).Name == host {
			out = append(out, repository(image.Name))
		}
	}
	return out
}

// loginOf names the credentials a pod pulls with: its image pull
// Secrets, or none.
func (v *view) loginOf(pod inventory.EntityID) string {
	var keys []string
	for _, key := range v.s.secretKeys(pod) {
		keys = append(keys, key[0]+"/"+key[1])
	}
	slices.Sort(keys)
	return strings.Join(keys, ",")
}

// repository is an image reference without its tag or digest.
func repository(image string) string {
	image, _, _ = strings.Cut(image, "@")
	if i := strings.LastIndex(image, ":"); i > strings.LastIndex(image, "/") {
		return image[:i]
	}
	return image
}
