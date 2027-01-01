{{/*
Replicas: one StatefulSet of kwatch pods. The pod that holds the Lease
leads; the others are standbys that copy its state over the replica port.
Every helper here reads its values through default dict, so a release
upgraded with --reuse-values from 2.0, whose values lack the keys below,
still renders.
*/}}

{{/*
How many pods, at least 1: replicas, raised to standby.replicas + 1 when
that deprecated value is set (a v2.0 values file).
*/}}
{{- define "kwatch.replicas" -}}
{{- $n := 1 -}}
{{- if not (kindIs "invalid" .Values.replicas) -}}
{{- $n = int .Values.replicas -}}
{{- end -}}
{{- $standby := default dict .Values.standby -}}
{{- if not (kindIs "invalid" $standby.replicas) -}}
{{- $n = max $n (add1 (int $standby.replicas)) -}}
{{- end -}}
{{- max $n 1 -}}
{{- end }}

{{/*
"true" when the StatefulSet renders its replicas field. Without replicas
and standby.replicas (--set replicas=null, as the release manifests are
rendered) the field is left out, so kubectl scale survives kubectl apply.
*/}}
{{- define "kwatch.replicasSet" -}}
{{- $standby := default dict .Values.standby -}}
{{- if not (kindIs "invalid" .Values.replicas) -}}
true
{{- else if not (kindIs "invalid" $standby.replicas) -}}
true
{{- end -}}
{{- end }}

{{/*
The replica port and the handover time: replica.*, then the deprecated
standby.*, then the defaults.
*/}}
{{- define "kwatch.replicaPort" -}}
{{- $replica := default dict .Values.replica -}}
{{- $standby := default dict .Values.standby -}}
{{- if not (kindIs "invalid" $replica.port) -}}
{{- int $replica.port -}}
{{- else if not (kindIs "invalid" $standby.port) -}}
{{- int $standby.port -}}
{{- else -}}
8063
{{- end -}}
{{- end }}

{{- define "kwatch.handoverSeconds" -}}
{{- $replica := default dict .Values.replica -}}
{{- $standby := default dict .Values.standby -}}
{{- if not (kindIs "invalid" $replica.handoverSeconds) -}}
{{- int $replica.handoverSeconds -}}
{{- else if not (kindIs "invalid" $standby.handoverSeconds) -}}
{{- int $standby.handoverSeconds -}}
{{- else -}}
90
{{- end -}}
{{- end }}

{{/* "true" when a deprecated standby.* value is set. */}}
{{- define "kwatch.standbyDeprecated" -}}
{{- if default dict .Values.standby -}}
true
{{- end -}}
{{- end }}

{{/*
"true" when each pod gets its own claim from volumeClaimTemplates: not
with persistence.emptyDir or persistence.existingClaim.
*/}}
{{- define "kwatch.claimTemplates" -}}
{{- if and (not (include "kwatch.emptyDir" .)) (not .Values.persistence.existingClaim) -}}
true
{{- end -}}
{{- end }}

{{/*
"true" when kwatch replaces a standby's stuck disk: only on the claims of
its own volumeClaimTemplates.
*/}}
{{- define "kwatch.diskReplace" -}}
{{- $replica := default dict .Values.replica -}}
{{- if and (include "kwatch.claimTemplates" .) (dig "replaceStuckDisks" "enabled" true $replica) -}}
true
{{- end -}}
{{- end }}

{{- define "kwatch.forceDelete" -}}
{{- $replica := default dict .Values.replica -}}
{{- if dig "forceDeleteStuck" "enabled" false $replica -}}
true
{{- end -}}
{{- end }}

{{- define "kwatch.roleLabel" -}}
{{- $replica := default dict .Values.replica -}}
{{- if dig "roleLabel" true $replica -}}
true
{{- end -}}
{{- end }}

{{/*
"true" on Kubernetes 1.27 and newer, where the StatefulSet's claim
retention policy and the PodDisruptionBudget's unhealthyPodEvictionPolicy
are on by default. Older API servers reject or drop them.
*/}}
{{- define "kwatch.kube127" -}}
{{- if semverCompare ">=1.27-0" .Capabilities.KubeVersion.Version -}}
true
{{- end -}}
{{- end }}

{{/*
Labels of every kwatch pod: the selector, app (the raw manifests' older
selector) and kwatch.dev/replica-of. kwatch.dev/role is not here: kwatch
sets it on the pods itself.
*/}}
{{- define "kwatch.podLabels" -}}
{{ include "kwatch.selectorLabels" . }}
app: {{ include "kwatch.name" . }}
kwatch.dev/replica-of: {{ .Release.Name }}
{{- end }}

{{/*
What the NetworkPolicy selects: the release label only, so it covers the
pods of every generation during a migration (a v2.0 Deployment's and
standby's pods too).
*/}}
{{- define "kwatch.peerSelector" -}}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/*
The names of the pods (or claims) of ordinals 0 to 9 as a flow list:
call with (list prefix name). The Roles name them one by one, so kwatch
can touch its own pods only; replicas is at most 10.
*/}}
{{- define "kwatch.ordinalNames" -}}
{{- $prefix := index . 0 -}}
{{- $name := index . 1 -}}
{{- $out := list -}}
{{- range $i := until 10 -}}
{{- $out = append $out (printf "%s%s-%d" $prefix $name $i | quote) -}}
{{- end -}}
[{{ join ", " $out }}]
{{- end }}

{{/*
"true" when the chart renders the migration seat (legacy-deployment.yaml):
migration.legacyDeployment true, or auto and a lookup finds the Deployment
of a v2.0 install on the chart's claim while the StatefulSet is absent or
has no ready pod. An offline render (helm template, Argo CD) cannot look
it up: set true there for one sync.
*/}}
{{- define "kwatch.legacySeat" -}}
{{- $mode := toString (dig "legacyDeployment" "auto" (default dict .Values.migration)) -}}
{{- if eq $mode "true" -}}
{{- if not (include "kwatch.claimTemplates" .) -}}
{{- fail "migration.legacyDeployment=true needs the chart's own claim: with persistence.existingClaim or persistence.emptyDir the StatefulSet takes the volume over directly, so leave it at auto" -}}
{{- end -}}
true
{{- else if and (eq $mode "auto") (include "kwatch.claimTemplates" .) -}}
{{- $name := include "kwatch.fullname" . -}}
{{- $claim := printf "%s-data" $name -}}
{{- $deployment := lookup "apps/v1" "Deployment" .Release.Namespace $name | default dict -}}
{{- $onClaim := false -}}
{{- range (dig "spec" "template" "spec" "volumes" list $deployment) -}}
{{- if eq (dig "persistentVolumeClaim" "claimName" "" .) $claim -}}
{{- $onClaim = true -}}
{{- end -}}
{{- end -}}
{{- if $onClaim -}}
{{- $set := lookup "apps/v1" "StatefulSet" .Release.Namespace $name | default dict -}}
{{- if eq (int (dig "status" "readyReplicas" 0 $set)) 0 -}}
true
{{- end -}}
{{- end -}}
{{- end -}}
{{- end }}

{{/*
A Kubernetes quantity as a plain number, so that two spellings of one size
compare equal: the API server rewrites 2048Mi as 2Gi. Text that is no
quantity comes back as it is.
*/}}
{{- define "kwatch.quantity" -}}
{{- $text := toString . -}}
{{- $number := regexFind "^[0-9]*[.]?[0-9]+([eE][+-]?[0-9]+)?" $text -}}
{{- $units := dict "" 1.0 "m" 0.001 "k" 1e3 "M" 1e6 "G" 1e9 "T" 1e12 "P" 1e15 "Ki" 1024.0 "Mi" 1048576.0 "Gi" 1073741824.0 "Ti" 1099511627776.0 "Pi" 1125899906842624.0 -}}
{{- $unit := trimPrefix $number $text -}}
{{- if and $number (hasKey $units $unit) -}}
{{- printf "%.0f" (mulf (float64 $number) (get $units $unit)) -}}
{{- else -}}
{{- $text -}}
{{- end -}}
{{- end }}

{{/*
volumeClaimTemplates cannot change once the StatefulSet exists. When a
lookup finds the live one with another size, class or volume kind than
the values, fail with what to do instead of the API server's "spec:
Forbidden" error.
*/}}
{{- define "kwatch.claimTemplateGuard" -}}
{{- $name := include "kwatch.fullname" . -}}
{{- $set := lookup "apps/v1" "StatefulSet" .Release.Namespace $name | default dict -}}
{{- if $set -}}
{{- $live := dict -}}
{{- range (dig "spec" "volumeClaimTemplates" list $set) -}}
{{- if eq (dig "metadata" "name" "" .) "data" -}}
{{- $live = . -}}
{{- end -}}
{{- end -}}
{{- $want := include "kwatch.claimTemplates" . -}}
{{- $liveSize := toString (dig "spec" "resources" "requests" "storage" "" $live) -}}
{{- $liveClass := toString (dig "spec" "storageClassName" "" $live) -}}
{{- $size := toString .Values.persistence.size -}}
{{- $class := toString (.Values.persistence.storageClass | default "") -}}
{{- $differs := ne (empty $live) (empty $want) -}}
{{- if and $live $want -}}
{{- $differs = or (ne (include "kwatch.quantity" $liveSize) (include "kwatch.quantity" $size)) (ne $liveClass $class) -}}
{{- end -}}
{{- if $differs -}}
{{- fail (printf "\n\nThe StatefulSet %s keeps its volumes as they were created (size %q, class %q, claim templates %t), and Kubernetes does not let volumeClaimTemplates change. Set persistence.size, persistence.storageClass, persistence.emptyDir and persistence.existingClaim back to match it, or change the volumes first: expand each claim data-%s-N (kubectl -n %s patch pvc), then run\n  kubectl -n %s delete statefulset %s --cascade=orphan\nand upgrade again. The pods keep running meanwhile. See docs/production-operations.md.\n" $name $liveSize $liveClass (not (empty $live)) $name .Release.Namespace .Release.Namespace $name) -}}
{{- end -}}
{{- end -}}
{{- end }}
