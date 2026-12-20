package kube

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/cache"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/kubeclient"
)

// Event reasons the cluster autoscaler and Karpenter use, in Normal
// events, to say what they decided for a pod. They are kept as notes
// beside the Warning events: the scheduling explainer quotes them.
const (
	ReasonTriggeredScaleUp  = "TriggeredScaleUp"
	ReasonNotTriggerScaleUp = "NotTriggerScaleUp"
	ReasonNominated         = "Nominated"
)

// NodeProvisionerSource is the event source of Karpenter, which writes
// its own FailedScheduling Warning when it can make no node for a pod:
// "Failed to schedule pod, incompatible requirements, key role, ...".
// That event is the autoscaler's verdict, not the scheduler's.
const NodeProvisionerSource = "karpenter"

// AutoscalerRefused reports a note in which an autoscaler says it can
// make no node for the pod.
func AutoscalerRefused(note inventory.Note) bool {
	return note.Reason == "FailedScheduling" &&
		note.Source == NodeProvisionerSource
}

// autoscalerNormalReasons are the Normal event reasons EventNote keeps.
var autoscalerNormalReasons = []string{
	ReasonTriggeredScaleUp, ReasonNotTriggerScaleUp, ReasonNominated,
}

// keptNormalReasons are every Normal reason EventNote keeps: the
// autoscalers' scale-up decisions and the DisruptionEvents.
var keptNormalReasons = uniqueReasons(append(
	append([]string(nil), autoscalerNormalReasons...),
	disruptionReasons()...))

func uniqueReasons(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, r := range in {
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	return out
}

func autoscalerReason(reason string) bool {
	for _, r := range keptNormalReasons {
		if r == reason {
			return true
		}
	}
	return false
}

// scaleEventFactories makes one Event informer per kept Normal reason:
// the autoscalers' scale-up decisions and the disruption events. The
// API server cannot select several reasons at once, and a factory holds
// one Event informer, so each reason gets its own factory. One informer
// over every Normal event would filter in kwatch but make the API server
// send every Pulled, Created and Started event of the cluster; these
// narrow ones carry only a few events per pending pod or disruption.
func scaleEventFactories(
	cfg SourceConfig, handler cache.ResourceEventHandler,
) ([]informers.SharedInformerFactory, error) {
	var out []informers.SharedInformerFactory
	for _, reason := range keptNormalReasons {
		factory, err := scaleEventFactory(cfg, reason, handler)
		if err != nil {
			return nil, err
		}
		out = append(out, factory)
	}
	return out, nil
}

// scaleEventFactory makes the Event informer of one reason.
func scaleEventFactory(
	cfg SourceConfig, reason string, handler cache.ResourceEventHandler,
) (informers.SharedInformerFactory, error) {
	selector := fields.OneTermEqualSelector("reason", reason).String()
	factory := informers.NewSharedInformerFactoryWithOptions(
		kubernetes.Interface(cfg.Client), cfg.Resync,
		informers.WithTweakListOptions(func(o *metav1.ListOptions) {
			o.FieldSelector = selector
		}))
	_, err := factory.Core().V1().Events().Informer().
		AddEventHandler(kubeclient.SafeEventHandler(
			"inventory", "autoscaler-events", handler))
	if err != nil {
		return nil, err
	}
	return factory, nil
}
