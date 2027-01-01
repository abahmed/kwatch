package dashboard

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/question"
)

// rankReader reads every question with these shares, and a picked topic as it.
type rankReader struct{ fixedReader }

func (rankReader) AsTopic(_, topic string) question.Kind {
	return question.Kind{Name: "state", Lead: 1, Topic: topic, TopicLead: 1}
}

func ranked(shares ...question.Ranked) rankReader {
	return rankReader{fixedReader{question.Kind{Name: shares[0].Kind, Lead: .9,
		Topic: shares[0].Topic, TopicLead: shares[0].Share - shares[1].Share,
		Ranked: shares}}}
}

func TestAskOffersTopicsWhenNotCertain(t *testing.T) {
	const q = "what about web"
	three := func(a, b, c float64) rankReader {
		return ranked(question.Ranked{Topic: "netpol", Kind: "state", Share: a},
			question.Ranked{Topic: "volume", Kind: "state", Share: b},
			question.Ranked{Topic: "dns", Kind: "problems", Share: c})
	}
	got := askQuestion(t, askServer(t, three(.4, .3, .2)), q)
	if got.Sure || len(got.Choices) != 3 || got.Choices[1].Kind != "volume" ||
		!strings.HasPrefix(got.Answer, "What do you want to know about shop/web: "+
			"network policies, volumes and their claims, or DNS problems?") {
		t.Errorf("not certain: %+v", got)
	}
	got = askQuestion(t, askServer(t, three(.8, .1, .05)), q)
	if !got.Sure || len(got.Choices) != 2 || got.Choices[0].Kind != "volume" {
		t.Errorf("fairly certain: %+v", got)
	}
	got = askQuestion(t, askServer(t, three(.98, .01, .005)), q)
	if !got.Sure || len(got.Choices) != 0 {
		t.Errorf("certain: %+v", got)
	}
}

// Two topics that get the same words are no reason to ask.
func TestAskJoinsTopicsAnsweredAlike(t *testing.T) {
	got := sameAnswer([]question.Ranked{
		{Topic: "dns", Kind: "problems", Share: .35},
		{Topic: "open", Kind: "problems", Share: .3},
		{Topic: "one_health", Kind: "problems", Share: .2}})
	if len(got) != 2 || got[0].Topic != "open" || got[0].Share != .5 {
		t.Errorf("got %+v", got)
	}
}

func TestEveryTopicAnswerHasAName(t *testing.T) {
	for topic := range topicAnswers {
		// Two topics of an older model file are never offered.
		if topicPhrases[topic] == "" && topic != "alerts" &&
			topic != "kwatch_self" {
			t.Errorf("%s has no name for its button", topic)
		}
	}
}

func TestAskAnswersThePickedTopic(t *testing.T) {
	s := askServer(t, nil)
	r := chosen{ranked(question.Ranked{Topic: "dns", Kind: "problems"},
		question.Ranked{Topic: "open", Kind: "problems"}), "netpol"}
	s.SetQuestions(r)
	wantAnswer(t, askQuestion(t, s, "who may talk in there"),
		"kwatch sees no network policy in the cluster.")
}
