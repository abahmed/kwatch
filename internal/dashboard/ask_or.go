package dashboard

import (
	"strings"

	"github.com/abahmed/kwatch/internal/question"
)

const (
	// askBelow is the lead under which kwatch asks what is meant and tells
	// nothing: on 450 new questions the reading was right 88 times in 100
	// above it.
	askBelow = .5
	// sureTopic is the lead from which no other reading is offered: there
	// it was right 97 times in 100.
	sureTopic = .95
	// maxOffered is how many readings kwatch asks between.
	maxOffered = 3
)

// orAsk asks which topic is meant when the model is not certain, or puts
// the next likeliest beside an answer it is fairly certain of.
func (q asked) orAsk(kind question.Kind, out *AskResponse) {
	groups := sameAnswer(kind.Ranked)
	if len(groups) < maxOffered {
		return
	}
	lead := groups[0].Share - groups[1].Share
	var offered []AskChoice
	for _, g := range groups[:maxOffered] {
		offered = append(offered, AskChoice{Kind: g.Topic,
			Text: topicPhrases[g.Topic]})
	}
	switch {
	case lead >= sureTopic:
		out.Choices = nil
	case lead >= askBelow:
		out.Choices = offered[1:]
	default:
		of := ""
		if !q.subject.whole() {
			of = " about " + q.subject.label()
		}
		*out = AskResponse{Kind: kind.Name, Period: out.Period,
			Links: []AskLink{}, Choices: offered,
			Answer: "What do you want to know" + of + ": " +
				offered[0].Text + ", " + offered[1].Text + ", or " +
				offered[2].Text + "?"}
	}
}

// sameAnswer joins the topics that kwatch answers alike, for which it makes
// no difference which was meant, and leaves out those without a name.
func sameAnswer(ranked []question.Ranked) []question.Ranked {
	var out []question.Ranked
	at := map[string]int{}
	for _, r := range ranked {
		if topicPhrases[r.Topic] == "" {
			continue
		}
		key := r.Topic
		if _, own := topicAnswers[key]; !own && key != "other" {
			key = "kind " + r.Kind
		}
		if i, ok := at[key]; ok {
			out[i].Share += r.Share
			continue
		}
		at[key] = len(out)
		out = append(out, r)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Share > out[j-1].Share; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// topicPhrases name the topics on the buttons.
var topicPhrases = func() map[string]string {
	out := map[string]string{}
	for line := range strings.Lines(topicNames) {
		topic, phrase, _ := strings.Cut(strings.TrimSpace(line), " ")
		out[topic] = phrase
	}
	return out
}()

const topicNames = `open what is broken now
one_health whether it is healthy
why why it fails
past_issues what went wrong before
first_last what broke first
how_long since when it lasts
recovered whether it is over
flapping whether it comes and goes
plain_summary a summary in plain words
restarts the restarts
oom memory kills
image_pull image pull errors
config_missing missing configuration
probe the health probes
pending pods that wait for a node
terminating what is stuck in deleting
eviction evicted pods
dns DNS problems
connect connection problems
http_error HTTP errors
tls the certificates
quota the resource quotas
permission refused permissions
slow slowness
changes what changed or was released
who who made a change
config_changed edited ConfigMaps and Secrets
rollout whether the rollout finished
impact what it affects
fix how to fix it
rollback how to roll back
do_it how to do it yourself
workloads what runs in the cluster
replicas the replicas
image the image version
images_old outdated images
env the environment variables
limits requests and limits
where which node it runs on
on_node what runs on a node
node_state whether the nodes are ready
node_count the number of nodes
exposed ports and how it is reached
netpol network policies
autoscaler the autoscaler
pdb disruption budgets
volume volumes and their claims
jobs jobs and cron jobs
owner which team owns it
single what has only one replica
created how old it is
logs the log lines
events Kubernetes events
cpu_mem CPU and memory now
use_trend how the use has grown
use_vs_set use against requests and limits
node_use free room on the nodes
disk_use how full the disks are
traffic traffic and queues
cost costs
compare a comparison
security security
explain what a term means
safe whether it is safe to do
other something else
self_health whether kwatch itself works
self_what what kwatch can do
self_acts whether kwatch changes anything
self_install installing or updating kwatch
self_licence kwatch's license
self_privacy what kwatch reads and sends
self_keeps how long kwatch keeps history
self_clusters kwatch with several clusters
self_works_with other tools next to kwatch
self_dashboard opening the dashboard
self_decides how kwatch finds a cause
self_chat what you can ask here
self_settings kwatch's settings
alert_mute muting alerts
alert_where where alerts are sent
alert_watch being told when something fails
alert_missing why no alert came
alert_many too many alerts
alert_meaning what an alert means
alert_list the latest alerts
`
