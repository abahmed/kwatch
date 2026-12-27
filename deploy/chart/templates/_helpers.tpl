{{/*
Expand the name of the chart.
*/}}
{{- define "kwatch.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create a default fully qualified app name.
We truncate at 63 chars because some Kubernetes name fields are limited to this (by the DNS naming spec).
If release name contains chart name it will be used as a full name.
*/}}
{{- define "kwatch.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Create chart name and version as used by the chart label.
*/}}
{{- define "kwatch.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Common labels
*/}}
{{- define "kwatch.labels" -}}
helm.sh/chart: {{ include "kwatch.chart" . }}
{{ include "kwatch.selectorLabels" . }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{/*
Selector labels
*/}}
{{- define "kwatch.selectorLabels" -}}
app.kubernetes.io/name: {{ include "kwatch.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/*
Tolerations: user entries first, then each default whose key and effect
are not already covered by a user entry, so custom tolerations never
remove fast failover. A user entry with no effect tolerates every effect
of its key and so replaces the defaults for that key.
*/}}
{{- define "kwatch.tolerations" -}}
{{- $seen := dict -}}
{{- $out := list -}}
{{- range (include "kwatch.depList" (list . "tolerations") | fromYamlArray) -}}
{{- if .key }}{{- $_ := set $seen (printf "%s|%s" .key (.effect | default "*")) true -}}{{- end -}}
{{- $out = append $out . -}}
{{- end -}}
{{- range .Values.defaultTolerations -}}
{{- $exact := printf "%s|%s" .key (.effect | default "*") -}}
{{- $any := printf "%s|*" .key -}}
{{- if not (or (hasKey $seen $exact) (hasKey $seen $any)) -}}{{- $out = append $out . -}}{{- end -}}
{{- end -}}
{{- if $out }}{{ toYaml $out }}{{- end -}}
{{- end }}

{{/*
Health port: the port kwatch's health server listens on, taken from
config.healthCheck.port (kwatch's own default is 8060). The liveness and
readiness probes need the health server, so disabling it is rejected.
With configSecretName the chart cannot read the Secret: keep
config.healthCheck.port in values equal to the port in the Secret.
*/}}
{{- define "kwatch.healthPort" -}}
{{- $config := default dict .Values.config -}}
{{- $health := default dict (index $config "healthCheck") -}}
{{- if and (hasKey $health "enabled") (not $health.enabled) -}}
{{- fail "config.healthCheck.enabled=false is not supported: the liveness and readiness probes need the health server" -}}
{{- end -}}
{{- $health.port | default 8060 -}}
{{- end }}

{{/*
Leader-election Lease name. The Role grants get and update on this name
only, and the deployment passes it to kwatch.
*/}}
{{- define "kwatch.leaseName" -}}
{{- printf "%s-leader" (include "kwatch.fullname" .) -}}
{{- end }}

{{/*
watch.secrets as "true" or "false". Missing means true. hasKey is used
because Helm's default treats false as unset.
*/}}
{{- define "kwatch.watchSecrets" -}}
{{- $watch := default dict .Values.watch -}}
{{- if and (hasKey $watch "secrets") (not $watch.secrets) -}}
false
{{- else -}}
true
{{- end -}}
{{- end }}

{{/*
watch.configmaps as "true" or "false". Missing means true.
*/}}
{{- define "kwatch.watchConfigMaps" -}}
{{- $watch := default dict .Values.watch -}}
{{- if and (hasKey $watch "configmaps") (not $watch.configmaps) -}}
false
{{- else -}}
true
{{- end -}}
{{- end }}

{{/*
Name of the cluster-scoped ClusterRole and ClusterRoleBinding. They have
no namespace, so the release namespace is part of the name: two releases
with the same name in different namespaces must not share one role.
*/}}
{{- define "kwatch.clusterRoleName" -}}
{{- $fullname := include "kwatch.fullname" . -}}
{{- printf "%s-%s" $fullname .Release.Namespace | trunc 253 | trimSuffix "-" -}}
{{- end }}

{{/*
Topology label of the StorageClass's CSI driver, when that driver is
registered on only some nodes and the class binds WaitForFirstConsumer. Such
a claim is provisioned for the node the scheduler picks; on a node without
the driver it never binds, and the Pod stays Pending. Nodes carry the
driver's own topology label only once the driver is registered there, so
requiring that label keeps kwatch where its volume can exist. Labels every
node has (kubernetes.io/*, topology.kubernetes.io/*) are skipped. The driver
is learned from the cluster: a CSI class names it as the provisioner; an
in-tree class is served by whatever driver provisioned a volume of that
class before, else by Kubernetes' in-tree-to-CSI translation. Empty when
the driver is everywhere, nowhere or unknown, when the class binds
Immediately, when the volume is not a claim, or when the render cannot look
the cluster up.
*/}}
{{- define "kwatch.storageTopologyKey" -}}
{{- if (include "kwatch.emptyDir" .) -}}
{{- else if .Values.persistence.storageDriverTopologyKey -}}
{{- .Values.persistence.storageDriverTopologyKey -}}
{{- else if and .Values.persistence.pinToStorageDriverNodes (not .Values.persistence.existingClaim) -}}
{{- $class := "" -}}
{{- $provisioner := "" -}}
{{- $binding := "" -}}
{{- with (lookup "storage.k8s.io/v1" "StorageClass" "" "") -}}
{{- range .items -}}
{{- $ann := .metadata.annotations | default dict -}}
{{- $chosen := false -}}
{{- if $.Values.persistence.storageClass -}}
{{- $chosen = eq .metadata.name $.Values.persistence.storageClass -}}
{{- else -}}
{{- $chosen = or (eq (index $ann "storageclass.kubernetes.io/is-default-class" | default "") "true") (eq (index $ann "storageclass.beta.kubernetes.io/is-default-class" | default "") "true") -}}
{{- end -}}
{{- if $chosen -}}
{{- $class = .metadata.name -}}
{{- $provisioner = .provisioner -}}
{{- $binding = .volumeBindingMode | default "Immediate" -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- $registered := dict -}}
{{- $total := 0 -}}
{{- with (lookup "storage.k8s.io/v1" "CSINode" "" "") -}}
{{- range .items -}}
{{- $total = add1 $total -}}
{{- with .spec.drivers -}}
{{- range . -}}
{{- $_ := set $registered .name (append (index $registered .name | default list) .) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- $driver := "" -}}
{{- if hasKey $registered $provisioner -}}
{{- $driver = $provisioner -}}
{{- else if $provisioner -}}
{{- with (lookup "v1" "PersistentVolume" "" "") -}}
{{- range .items -}}
{{- if and (not $driver) (eq (.spec.storageClassName | default "") $class) .spec.csi -}}
{{- $driver = .spec.csi.driver -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- if not $driver -}}
{{- $translation := dict "kubernetes.io/aws-ebs" "ebs.csi.aws.com" "kubernetes.io/gce-pd" "pd.csi.storage.gke.io" "kubernetes.io/azure-disk" "disk.csi.azure.com" "kubernetes.io/azure-file" "file.csi.azure.com" "kubernetes.io/cinder" "cinder.csi.openstack.org" "kubernetes.io/vsphere-volume" "csi.vsphere.vmware.com" "kubernetes.io/portworx-volume" "pxd.portworx.com" "kubernetes.io/rbd" "rbd.csi.ceph.com" -}}
{{- $driver = index $translation $provisioner | default "" -}}
{{- end -}}
{{- end -}}
{{- $key := "" -}}
{{- if and $driver (eq $binding "WaitForFirstConsumer") (hasKey $registered $driver) -}}
{{- $entries := index $registered $driver -}}
{{- if lt (len $entries) $total -}}
{{- range $entries -}}
{{- with .topologyKeys -}}
{{- range . -}}
{{- if and (not $key) (not (hasPrefix "kubernetes.io/" .)) (not (hasPrefix "topology.kubernetes.io/" .)) (not (hasPrefix "node.kubernetes.io/" .)) -}}
{{- $key = . -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- $key -}}
{{- end -}}
{{- end -}}

{{/*
Whether this release renders the cluster-wide KwatchConfig CRD. The CRD is a
singleton: Helm stamps it with the first release that created it and keeps it
on uninstall, so a second release (another name or namespace) or a reinstall
under a new name would fail with "exists and cannot be imported". Render it
when crd.install is true and either no such CRD exists yet or this release
owns it. Offline renders (helm template, Argo CD) cannot look the cluster up
and always render it. Returns "true" or nothing.
*/}}
{{- define "kwatch.renderCRD" -}}
{{- $crd := default dict .Values.crd -}}
{{- if dig "install" true $crd -}}
{{- $existing := lookup "apiextensions.k8s.io/v1" "CustomResourceDefinition" "" "kwatchconfigs.kwatch.abahmed.dev" -}}
{{- if not $existing -}}
true
{{- else if and (eq (dig "metadata" "annotations" "meta.helm.sh/release-name" "" $existing) .Release.Name) (eq (dig "metadata" "annotations" "meta.helm.sh/release-namespace" "" $existing) .Release.Namespace) -}}
true
{{- end -}}
{{- end -}}
{{- end }}

{{/*
True when a KwatchConfig CRD exists that this release does not own, so the
chart left it alone.
*/}}
{{- define "kwatch.crdOwnedElsewhere" -}}
{{- $crd := default dict .Values.crd -}}
{{- if and (dig "install" true $crd) (not (include "kwatch.renderCRD" .)) -}}
true
{{- end -}}
{{- end }}

{{/*
Secret that holds the license key (key license-key). An existing Secret
wins; otherwise it is the Secret this chart creates when license.key is
set. The deployment reads it with optional: true: without it the pod
starts, watches nothing and says why on /readyz.
*/}}
{{- define "kwatch.licenseSecretName" -}}
{{- $license := default dict .Values.license -}}
{{- default (printf "%s-license" .Release.Name) $license.existingSecret -}}
{{- end }}

{{/*
True when a license key reaches kwatch through this chart (license.key or
license.existingSecret) or the operator says it reaches it another way
(license.instanceSecret). The chart does not render without one, see
license-check.yaml.
*/}}
{{- define "kwatch.licenseConfigured" -}}
{{- $license := default dict .Values.license -}}
{{- if or $license.key $license.existingSecret $license.instanceSecret -}}
true
{{- end -}}
{{- end }}

{{/*
What helm prints when no license is set.
*/}}
{{- define "kwatch.licenseMissingText" -}}
{{- printf "\n\nkwatch needs a license key to watch this cluster. It is free during early access.\n\n1. Get a key: https://app.kwatch.dev\n2. Put it in a Secret:\n   kubectl create secret generic kwatch-license -n %s --from-literal=license-key=<your key>\n3. Add this to your helm command or values:\n   --set license.existingSecret=kwatch-license\n\nThe key reaches kwatch another way? Set license.instanceSecret=true.\n" .Release.Namespace -}}
{{- end }}

{{/*
Labels and hook annotations of the license check. Call it with the chart's
context and the hook weight. A failed Job stays, so its log can be read;
the next run replaces it.
*/}}
{{- define "kwatch.licenseCheckMeta" -}}
{{- $root := index . 0 -}}
labels:
  {{- include "kwatch.labels" $root | nindent 2 }}
annotations:
  helm.sh/hook: pre-install,pre-upgrade
  helm.sh/hook-weight: {{ index . 1 | quote }}
  helm.sh/hook-delete-policy: before-hook-creation,hook-succeeded
{{- end }}

{{/*
Secret that holds the dashboard bearer token (key token) and sign-in
password (key password). An existing
Secret wins; otherwise it is the Secret this chart creates when
dashboard.enabled is true. The deployment reads it with optional: true,
so the pod starts without the dashboard when the Secret is missing.
*/}}
{{- define "kwatch.dashboardSecretName" -}}
{{- $dash := default dict .Values.dashboard -}}
{{- default (printf "%s-dashboard" .Release.Name) $dash.existingSecret -}}
{{- end }}

{{/*
Name of the PriorityClass the kwatch pod uses: an explicit
priorityClassName wins, then the class the chart creates, else none.
*/}}
{{- define "kwatch.priorityClassName" -}}
{{- $pcn := include "kwatch.depScalar" (list . "priorityClassName") -}}
{{- if $pcn -}}
{{- $pcn -}}
{{- else if .Values.priorityClass.create -}}
{{- include "kwatch.priorityClassCreatedName" . -}}
{{- end -}}
{{- end }}

{{/*
Name of the PriorityClass the chart creates. A PriorityClass is
cluster-wide, so the default includes the release namespace like the
ClusterRole does; an explicit priorityClass.name wins.
*/}}
{{- define "kwatch.priorityClassCreatedName" -}}
{{- default (include "kwatch.clusterRoleName" .) .Values.priorityClass.name -}}
{{- end }}

{{/*
Name of the control-plane Lease Role and RoleBinding. They live in
kube-system, shared by every release, so the release namespace is part of
the name like the ClusterRole.
*/}}
{{- define "kwatch.controlPlaneLeasesName" -}}
{{- printf "%s-control-plane-leases" (include "kwatch.clusterRoleName" .) | trunc 253 | trimSuffix "-" -}}
{{- end }}

{{/*
Pod plumbing lives under deployment.<key>. The older top-level key of the
same name still works (deprecated); deployment.<key> wins when both are set.
kwatch.dep returns a map as YAML, kwatch.depList a list as YAML,
kwatch.depScalar a string.
*/}}
{{- define "kwatch.dep" -}}
{{- $root := index . 0 -}}{{- $k := index . 1 -}}
{{- $new := index (default dict $root.Values.deployment) $k -}}
{{- $old := index $root.Values $k -}}
{{- toYaml (mergeOverwrite (deepCopy (default dict $old)) (default dict $new)) -}}
{{- end }}
{{- define "kwatch.depList" -}}
{{- $root := index . 0 -}}{{- $k := index . 1 -}}
{{- $new := index (default dict $root.Values.deployment) $k -}}
{{- $old := index $root.Values $k -}}
{{- toYaml (default (default list $old) $new) -}}
{{- end }}
{{- define "kwatch.depScalar" -}}
{{- $root := index . 0 -}}{{- $k := index . 1 -}}
{{- $new := index (default dict $root.Values.deployment) $k -}}
{{- default (default "" (index $root.Values $k)) $new -}}
{{- end }}

{{/*
Container resources: profile (small, standard, large) when set, else the
resources value. The memory limit also sets KWATCH_MEMORY_LIMIT.
*/}}
{{- define "kwatch.resources" -}}
{{- $profiles := dict
  "small" (dict "limits" (dict "memory" "256Mi" "cpu" "250m") "requests" (dict "memory" "128Mi" "cpu" "50m"))
  "standard" (dict "limits" (dict "memory" "512Mi" "cpu" "500m") "requests" (dict "memory" "128Mi" "cpu" "100m"))
  "large" (dict "limits" (dict "memory" "1Gi" "cpu" "1") "requests" (dict "memory" "384Mi" "cpu" "250m")) -}}
{{- if .Values.profile -}}
{{- if not (hasKey $profiles .Values.profile) -}}
{{- fail (printf "profile must be small, standard or large, not %q" .Values.profile) -}}
{{- end -}}
{{- toYaml (index $profiles .Values.profile) -}}
{{- else -}}
{{- toYaml .Values.resources -}}
{{- end -}}
{{- end }}

{{/*
"true" when the state volume is an emptyDir. persistence.emptyDir=auto
looks for a default StorageClass at install time and uses an emptyDir
only when the cluster has none and persistence.storageClass is empty.
An offline render (helm template, Argo CD) cannot look, so it keeps the
PersistentVolumeClaim.
*/}}
{{- define "kwatch.emptyDir" -}}
{{- $e := .Values.persistence.emptyDir -}}
{{- if eq (toString $e) "auto" -}}
{{- if and (not .Values.persistence.storageClass) (not .Values.persistence.existingClaim) -}}
{{- $l := lookup "storage.k8s.io/v1" "StorageClass" "" "" -}}
{{- if $l -}}
{{- $has := false -}}
{{- range $l.items -}}
{{- $a := default dict .metadata.annotations -}}
{{- if or (eq (index $a "storageclass.kubernetes.io/is-default-class") "true") (eq (index $a "storageclass.beta.kubernetes.io/is-default-class") "true") -}}{{- $has = true -}}{{- end -}}
{{- end -}}
{{- if not $has -}}true{{- end -}}
{{- end -}}
{{- end -}}
{{- else if $e -}}true{{- end -}}
{{- end }}

{{/*
Standby replicas: how many, their port, and how long a stopping pod may
stay until another one has its state.
*/}}
{{- define "kwatch.standbys" -}}
{{- (default dict .Values.standby).replicas | default 0 | int }}
{{- end }}

{{- define "kwatch.replicaPort" -}}
{{- (default dict .Values.standby).port | default 8063 | int }}
{{- end }}

{{- define "kwatch.handoverSeconds" -}}
{{- (default dict .Values.standby).handoverSeconds | default 90 | int }}
{{- end }}

{{/*
Affinity when the user sets none: the storage driver's nodes, and with
standbys other nodes, then other zones, than the other kwatch pods.
*/}}
{{- define "kwatch.defaultAffinity" -}}
{{- with (include "kwatch.storageTopologyKey" . | trim) }}
nodeAffinity:
  requiredDuringSchedulingIgnoredDuringExecution:
    nodeSelectorTerms:
      - matchExpressions:
          - key: {{ . }}
            operator: Exists
{{- end }}
{{- if (include "kwatch.standbys" . | int) }}
podAntiAffinity:
  preferredDuringSchedulingIgnoredDuringExecution:
    - weight: 100
      podAffinityTerm:
        topologyKey: kubernetes.io/hostname
        labelSelector:
          matchLabels:
            {{- include "kwatch.podSelector" . | trim | nindent 12 }}
    - weight: 50
      podAffinityTerm:
        topologyKey: topology.kubernetes.io/zone
        labelSelector:
          matchLabels:
            {{- include "kwatch.podSelector" . | trim | nindent 12 }}
{{- end }}
{{- end }}

{{/*
What selects every kwatch pod. The standbys have another name, so that
"kubectl logs deploy/kwatch" finds the first pod only; with them a label of
its own marks all pods.
*/}}
{{- define "kwatch.podSelector" -}}
{{- if (include "kwatch.standbys" . | int) }}
kwatch.dev/replica-of: {{ .Release.Name }}
{{- else }}
{{- include "kwatch.selectorLabels" . }}
{{- end }}
{{- end }}

{{/* What selects the standbys. */}}
{{- define "kwatch.standbyLabels" -}}
app.kubernetes.io/name: {{ include "kwatch.name" . }}-standby
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/*
The proxy's TCP port, for the egress rule: networkPolicy.proxyPort, else the
one in config.app.proxyURL. Empty without a proxy, and when the URL is a
${...} reference, whose port the chart cannot read.
*/}}
{{- define "kwatch.proxyPort" -}}
{{- $url := dig "app" "proxyURL" "" (default dict .Values.config) | toString | lower }}
{{- $defaults := dict "http" "80" "https" "443" "socks5" "1080" "socks5h" "1080" }}
{{- if .Values.networkPolicy.proxyPort }}
{{- .Values.networkPolicy.proxyPort | int }}
{{- else if regexMatch "^(https?|socks5h?)://[^$/?#]+" $url }}
{{- $scheme := regexFind "^[a-z0-9]+" $url }}
{{- $host := regexReplaceAll "^[a-z0-9]+://([^/?#]+).*$" $url "${1}" }}
{{- $port := regexFind ":[0-9]+$" $host | trimPrefix ":" }}
{{- $port | default (get $defaults $scheme) }}
{{- end }}
{{- end }}
