{{/*
The pod of every kwatch replica. Call it with root (the chart's context)
and legacy (true for the migration seat, legacy-deployment.yaml: the v2.0
Deployment kept for one upgrade, which differs in its volume and the two
v2.0 replica variables).
*/}}
{{- define "kwatch.pod" -}}
{{- $root := .root }}
{{- $legacy := .legacy }}
{{- with .root }}
{{- $replicas := include "kwatch.replicas" . | int }}
metadata:
  annotations:
    {{- if .Values.configSecretName }}
    {{- /* Roll the pod when the config Secret changes. lookup needs a
    live cluster; an offline render (helm template, Argo CD) hashes only
    the name, so a change to the Secret does not roll the pod. Restart
    the StatefulSet after such a change, set a checksum value of your own
    in podAnnotations, or run a reloader. */}}
    {{- $configSecret := lookup "v1" "Secret" .Release.Namespace .Values.configSecretName }}
    {{- if $configSecret }}
    checksum/config-secret: {{ toJson $configSecret.data | sha256sum }}
    {{- else }}
    checksum/config-secret: {{ .Values.configSecretName | sha256sum }}
    {{- end }}
    {{- else }}
    checksum/config: {{ include (print $root.Template.BasePath "/configmap.yaml") . | sha256sum }}
    {{- end }}
    {{- $license := default dict .Values.license }}
    {{- if $license.existingSecret }}
    {{- /* Roll the pod when the key in the existing Secret changes: the
    key is read once, at start. lookup needs a live cluster; an offline
    render (helm template, Argo CD) hashes the name instead and the pod
    must be restarted by hand after the key changes. */}}
    {{- $licenseSecret := lookup "v1" "Secret" .Release.Namespace $license.existingSecret }}
    {{- if $licenseSecret }}
    checksum/license-secret: {{ toJson $licenseSecret.data | sha256sum }}
    {{- else }}
    checksum/license-secret: {{ $license.existingSecret | sha256sum }}
    {{- end }}
    {{- else if $license.key }}
    checksum/license: {{ $license.key | sha256sum }}
    {{- end }}
    {{- $annotations := include "kwatch.dep" (list . "podAnnotations") | fromYaml }}
    {{- if ge $replicas 2 }}
    {{- /* With standbys, a node scale-down only moves one pod and the
    lead hands over: the autoscaler may take the node. */}}
    {{- $_ := unset $annotations "cluster-autoscaler.kubernetes.io/safe-to-evict" }}
    {{- end }}
    {{- with $annotations }}
      {{- toYaml . | nindent 4 }}
    {{- end }}
  labels:
    {{- include "kwatch.podLabels" . | nindent 4 }}
    {{- with (include "kwatch.dep" (list . "podLabels") | fromYaml) }}
      {{- toYaml . | nindent 4 }}
    {{- end }}
spec:
  restartPolicy: Always
  # The last part lets a pod that leads stay until another has its state.
  terminationGracePeriodSeconds: {{ add .Values.terminationGracePeriodSeconds (include "kwatch.handoverSeconds" . | int) }}
  serviceAccountName:  {{ .Release.Name }}
  automountServiceAccountToken: true
  {{- with include "kwatch.priorityClassName" . }}
  priorityClassName: {{ . | quote }}
  {{- end }}
  {{- with .Values.imagePullSecrets }}
  imagePullSecrets:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- with .Values.podSecurityContext }}
  securityContext:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  containers:
    - name: {{ .Chart.Name }}
      securityContext:
        {{- toYaml .Values.securityContext | nindent 8 }}
      image: "{{ .Values.image.repository }}:{{ .Values.image.tag | default .Chart.AppVersion }}"
      imagePullPolicy: {{ .Values.image.pullPolicy }}
      ports:
        - name: health
          containerPort: {{ include "kwatch.healthPort" . }}
        - name: replica
          containerPort: {{ include "kwatch.replicaPort" . }}
        {{- $dash := default dict .Values.dashboard -}}
        {{- if $dash.enabled }}
        - name: dashboard
          containerPort: {{ $dash.port | default 8061 }}
        {{- end }}
        {{- $am := default dict .Values.alertmanager }}
        {{- if $am.enabled }}
        - name: alertmanager
          containerPort: {{ $am.port | default 8062 }}
        {{- end }}
      volumeMounts:
      - name: config-volume
        mountPath: /config
      - name: data
        mountPath: /var/lib/kwatch
      {{- if and (default dict .Values.dashboard).enabled (default dict (default dict .Values.dashboard).tls).secretName }}
      - name: dashboard-tls
        mountPath: /etc/kwatch/dashboard-tls
        readOnly: true
      {{- end }}
      {{- if (default dict .Values.alertmanager).enabled }}
      - name: alertmanager-token
        mountPath: /var/run/secrets/kwatch
        readOnly: true
      {{- end }}
      {{- if and (default dict .Values.dashboard).enabled (default dict (default dict (default dict .Values.dashboard).auth).oidc).existingSecret }}
      - name: dashboard-oidc
        mountPath: /var/run/secrets/kwatch-dashboard
        readOnly: true
      {{- end }}
      {{- if and (default dict .Values.dashboard).enabled (default dict (default dict (default dict .Values.dashboard).auth).github).existingSecret }}
      - name: dashboard-github
        mountPath: /var/run/secrets/kwatch-dashboard-github
        readOnly: true
      {{- end }}
      {{- if and (default dict .Values.dashboard).enabled (default dict (default dict (default dict .Values.dashboard).auth).proxy).existingSecret }}
      - name: dashboard-proxy
        mountPath: /var/run/secrets/kwatch-dashboard-proxy
        readOnly: true
      {{- end }}
      {{- if or (default dict (default dict .Values.observability).metrics).existingSecret (default dict (default dict .Values.observability).logs).existingSecret }}
      - name: observability-tokens
        mountPath: /var/run/secrets/kwatch-observability
        readOnly: true
      {{- end }}
      {{- with (include "kwatch.depList" (list . "extraVolumeMounts") | fromYamlArray) }}
      {{- toYaml . | nindent 6 }}
      {{- end }}
      env:
        - name: CONFIG_FILE
          value: "/config/config.yaml"
        {{- include "kwatch.replicaEnv" (dict "root" . "legacy" $legacy) | trim | nindent 8 }}
        - name: POD_NAMESPACE
          valueFrom:
            fieldRef:
              fieldPath: metadata.namespace
        - name: POD_NAME
          valueFrom:
            fieldRef:
              fieldPath: metadata.name
        - name: POD_UID
          valueFrom:
            fieldRef:
              fieldPath: metadata.uid
        - name: NODE_NAME
          valueFrom:
            fieldRef:
              fieldPath: spec.nodeName
        - name: KWATCH_LEADER_ELECTION_NAME
          value: {{ include "kwatch.leaseName" . | quote }}
        - name: KWATCH_DATA_DIR
          value: "/var/lib/kwatch"
        # Scrubbed text in the flight recording (replay-export).
        - name: KWATCH_FLIGHT_TEXT
          value: {{ ternary "true" "false" (ne .Values.persistence.flightRecorderText false) | quote }}
        {{- if (include "kwatch.emptyDir" .) }}
        # Tells kwatch the real size cap of the emptyDir volume, so
        # its storage limits follow it.
        - name: KWATCH_VOLUME_LIMIT
          value: {{ .Values.persistence.emptyDirSizeLimit | default "2Gi" | quote }}
        {{- end }}
        # kwatch sets the Go soft memory limit to 90% of this
        # container limit, unless GOMEMLIMIT is set explicitly.
        - name: KWATCH_MEMORY_LIMIT
          valueFrom:
            resourceFieldRef:
              resource: limits.memory
              divisor: "1"
        # config.crd.enabled reaches kwatch even when config.yaml
        # comes from configSecretName, so the overlay matches the CRD
        # and RBAC this chart installs.
        - name: KWATCH_CRD_ENABLED
          value: {{ dig "crd" "enabled" true (default dict .Values.config) | toString | quote }}
        # The license key. optional: true lets the pod start and say
        # what is missing when the Secret does not exist.
        - name: KWATCH_LICENSE_KEY
          valueFrom:
            secretKeyRef:
              name: {{ include "kwatch.licenseSecretName" . }}
              key: license-key
              optional: true
        {{- if (default dict .Values.metrics).tokenSecret }}
        # Bearer token /metrics requires; /healthz and /readyz stay open.
        - name: KWATCH_METRICS_TOKEN
          valueFrom:
            secretKeyRef:
              name: {{ .Values.metrics.tokenSecret.name }}
              key: {{ .Values.metrics.tokenSecret.key | default "token" }}
        {{- end }}
        # The dashboard settings and its Secret. optional: true lets
        # the pod start without the dashboard.
        {{- $dashEnv := default dict .Values.dashboard }}
        # ENABLED and TRUSTED_PROXIES are always set, on or off: the
        # environment wins over the config file, so the chart values
        # decide both ways.
        # The receiver is on or off by the chart values, both ways.
        - name: KWATCH_ALERTMANAGER_ENABLED
          value: {{ if (default dict .Values.alertmanager).enabled }}"true"{{ else }}"false"{{ end }}
        {{- if (default dict .Values.alertmanager).enabled }}
        - name: KWATCH_ALERTMANAGER_PORT
          value: {{ (default dict .Values.alertmanager).port | default 8062 | quote }}
        {{- end }}
        - name: KWATCH_DASHBOARD_ENABLED
          value: {{ if $dashEnv.enabled }}"true"{{ else }}"false"{{ end }}
        - name: KWATCH_DASHBOARD_TRUSTED_PROXIES
          value: {{ if $dashEnv.enabled }}{{ join "," ($dashEnv.trustedProxies | default list) | quote }}{{ else }}""{{ end }}
        {{- if $dashEnv.enabled }}
        - name: KWATCH_DASHBOARD_PORT
          value: {{ $dashEnv.port | default 8061 | quote }}
        {{- if (default dict $dashEnv.tls).secretName }}
        - name: KWATCH_DASHBOARD_TLS_CERT
          value: /etc/kwatch/dashboard-tls/tls.crt
        - name: KWATCH_DASHBOARD_TLS_KEY
          value: /etc/kwatch/dashboard-tls/tls.key
        {{- end }}
        {{- if $dashEnv.sessionLifetime }}
        - name: KWATCH_DASHBOARD_SESSION_LIFETIME
          value: {{ $dashEnv.sessionLifetime | quote }}
        {{- end }}
        {{- if $dashEnv.signInHelp }}
        - name: KWATCH_DASHBOARD_SIGNIN_HELP
          value: {{ $dashEnv.signInHelp | quote }}
        {{- end }}
        - name: KWATCH_DEPLOYMENT_NAME
          value: {{ include "kwatch.fullname" . | quote }}
        {{- if $dashEnv.existingSecret }}
        - name: KWATCH_DASHBOARD_TOKEN
          valueFrom:
            secretKeyRef:
              name: {{ $dashEnv.existingSecret }}
              key: token
              optional: true
        - name: KWATCH_DASHBOARD_PASSWORD
          valueFrom:
            secretKeyRef:
              name: {{ $dashEnv.existingSecret }}
              key: password
              optional: true
        {{- else }}
        # kwatch fills the chart's empty Secret itself (get/update on
        # that one name) and reads the values through the API.
        - name: KWATCH_DASHBOARD_SECRET
          value: {{ include "kwatch.dashboardSecretName" . | quote }}
        {{- end }}
        {{- end }}
        {{- if eq (include "kwatch.watchConfigMaps" .) "false" }}
        # watch.configmaps=false: matches the RBAC, which grants no
        # ConfigMap access, even when config.yaml comes from a Secret.
        - name: KWATCH_WATCH_CONFIGMAPS
          value: "false"
        {{- end }}
        {{- if eq (include "kwatch.watchSecrets" .) "false" }}
        # watch.secrets=false: matches the RBAC, which grants no
        # Secret access, even when config.yaml comes from a Secret.
        - name: KWATCH_WATCH_SECRETS
          value: "false"
        {{- end }}
      # A slow cold start (large cluster, first sync) must not be
      # killed by liveness: up to 30 x 10s before liveness begins.
      startupProbe:
        httpGet:
          path: /healthz
          port: health
        periodSeconds: 10
        timeoutSeconds: 3
        failureThreshold: 30
      livenessProbe:
        httpGet:
          path: /healthz
          port: health
        initialDelaySeconds: 10
        periodSeconds: 15
        timeoutSeconds: 3
        failureThreshold: 3
      readinessProbe:
        httpGet:
          path: /availabilityz
          port: health
        initialDelaySeconds: 5
        periodSeconds: 10
        timeoutSeconds: 3
        failureThreshold: 3
      resources:
        {{- include "kwatch.resources" . | nindent 8 }}
  {{- with (include "kwatch.dep" (list . "nodeSelector") | fromYaml) }}
  nodeSelector:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- with (include "kwatch.dep" (list . "affinity") | fromYaml) }}
  affinity:
    {{- toYaml . | nindent 4 }}
  {{- else }}
  {{- with (include "kwatch.defaultAffinity" . | trim) }}
  affinity:
    {{- . | nindent 4 }}
  {{- end }}
  {{- end }}
  {{- with (include "kwatch.tolerations" . | trim) }}
  tolerations:
    {{- . | nindent 4 }}
  {{- end }}
  {{- if dig "topologySpread" true (default dict .Values.replica) }}
  # One pod per node and zone where the cluster has room; never a reason
  # to stay Pending.
  topologySpreadConstraints:
    {{- range list "topology.kubernetes.io/zone" "kubernetes.io/hostname" }}
    - maxSkew: 1
      topologyKey: {{ . }}
      whenUnsatisfiable: ScheduleAnyway
      labelSelector:
        matchLabels:
          {{- include "kwatch.selectorLabels" $root | nindent 10 }}
    {{- end }}
  {{- end }}
  volumes:
    {{- if and (default dict .Values.dashboard).enabled (default dict (default dict (default dict .Values.dashboard).auth).oidc).existingSecret }}
    - name: dashboard-oidc
      secret:
        secretName: {{ .Values.dashboard.auth.oidc.existingSecret }}
        defaultMode: 0400
        items:
          - key: {{ .Values.dashboard.auth.oidc.secretKey | default "client-secret" }}
            path: oidc-client-secret
    {{- end }}
    {{- if and (default dict .Values.dashboard).enabled (default dict (default dict (default dict .Values.dashboard).auth).github).existingSecret }}
    - name: dashboard-github
      secret:
        secretName: {{ .Values.dashboard.auth.github.existingSecret }}
        defaultMode: 0400
        items:
          - key: {{ .Values.dashboard.auth.github.secretKey | default "client-secret" }}
            path: client-secret
    {{- end }}
    {{- if and (default dict .Values.dashboard).enabled (default dict (default dict (default dict .Values.dashboard).auth).proxy).existingSecret }}
    - name: dashboard-proxy
      secret:
        secretName: {{ .Values.dashboard.auth.proxy.existingSecret }}
        defaultMode: 0400
        items:
          - key: {{ .Values.dashboard.auth.proxy.secretKey | default "proxy-secret" }}
            path: proxy-secret
    {{- end }}
    {{- $obsM := default dict (default dict .Values.observability).metrics }}
    {{- $obsL := default dict (default dict .Values.observability).logs }}
    {{- if or $obsM.existingSecret $obsL.existingSecret }}
    - name: observability-tokens
      projected:
        defaultMode: 0400
        sources:
          {{- if $obsM.existingSecret }}
          - secret:
              name: {{ $obsM.existingSecret }}
              items:
                - key: {{ $obsM.secretKey | default "token" }}
                  path: metrics-token
          {{- end }}
          {{- if $obsL.existingSecret }}
          - secret:
              name: {{ $obsL.existingSecret }}
              items:
                - key: {{ $obsL.secretKey | default "token" }}
                  path: logs-token
          {{- end }}
    {{- end }}
    {{- if (default dict .Values.alertmanager).enabled }}
    - name: alertmanager-token
      secret:
        secretName: {{ .Values.alertmanager.existingSecret }}
        defaultMode: 0400
        items:
          - key: {{ .Values.alertmanager.secretKey | default "token" }}
            path: alertmanager-token
    {{- end }}
    {{- if and (default dict .Values.dashboard).enabled (default dict (default dict .Values.dashboard).tls).secretName }}
    - name: dashboard-tls
      secret:
        secretName: {{ .Values.dashboard.tls.secretName }}
    {{- end }}
    {{- /* Otherwise each pod has its own claim from the StatefulSet's
    volumeClaimTemplates. */}}
    {{- if (include "kwatch.emptyDir" .) }}
    - name: data
      emptyDir:
        sizeLimit: {{ .Values.persistence.emptyDirSizeLimit | default "2Gi" | quote }}
    {{- else if or $legacy .Values.persistence.existingClaim }}
    - name: data
      persistentVolumeClaim:
        claimName: {{ ternary (printf "%s-data" (include "kwatch.fullname" .)) .Values.persistence.existingClaim $legacy }}
    {{- end }}
    - name: config-volume
      {{- if .Values.configSecretName }}
      secret:
        secretName: {{ .Values.configSecretName }}
        defaultMode: 0400
      {{- else }}
      configMap:
        name: {{ .Release.Name }}
        defaultMode: 0444
      {{- end }}
    {{- with (include "kwatch.depList" (list . "extraVolumes") | fromYamlArray) }}
    {{- toYaml . | nindent 4 }}
    {{- end }}
{{- end }}
{{- end }}

{{/*
The variables of replica mode: how the pods find and reach each other,
the handover time, the role label and the repairs. The migration seat
also gets the two v2.0 variables, which make it the first pod.
*/}}
{{- define "kwatch.replicaEnv" -}}
{{- $legacy := .legacy }}
{{- with .root }}
{{- $replica := default dict .Values.replica }}
- name: POD_IP
  valueFrom:
    fieldRef:
      fieldPath: status.podIP
# The ordinal. Kubernetes sets the label from 1.28; before
# that kwatch reads it from the pod name.
- name: KWATCH_POD_INDEX
  valueFrom:
    fieldRef:
      fieldPath: metadata.labels['apps.kubernetes.io/pod-index']
- name: KWATCH_POD_REVISION
  valueFrom:
    fieldRef:
      fieldPath: metadata.labels['controller-revision-hash']
- name: KWATCH_REPLICA_PORT
  value: {{ include "kwatch.replicaPort" . | quote }}
- name: KWATCH_STOP_WAIT_SECONDS
  value: {{ include "kwatch.handoverSeconds" . | quote }}
- name: KWATCH_REPLICA_ROLE_LABEL
  value: {{ include "kwatch.roleLabel" . | eq "true" | toString | quote }}
- name: KWATCH_REPLICA_DISK_REPLACE
  value: {{ include "kwatch.diskReplace" . | eq "true" | toString | quote }}
- name: KWATCH_REPLICA_DISK_REPLACE_AFTER
  value: {{ dig "replaceStuckDisks" "after" "10m" $replica | quote }}
- name: KWATCH_REPLICA_FORCE_DELETE
  value: {{ include "kwatch.forceDelete" . | eq "true" | toString | quote }}
- name: KWATCH_REPLICA_FORCE_DELETE_AFTER
  value: {{ dig "forceDeleteStuck" "after" "5m" $replica | quote }}
{{- if $legacy }}
- name: KWATCH_STANDBYS
  value: {{ max 1 (sub (include "kwatch.replicas" . | int) 1) | quote }}
- name: KWATCH_STANDBY
  value: "false"
{{- end }}
{{- end }}
{{- end }}
