{{/*
Dashboard settings. The chart never exposes the dashboard outside the
cluster: the kwatch.sh Dashboard menu, or you, point an Ingress, route
or Service at the ClusterIP Service <fullname>-dashboard.
  trustedProxies  proxies that end TLS and set X-Forwarded-*; any entry
                  (or tls) makes the dashboard https only
  tls             kwatch serves https itself from a kubernetes.io/tls Secret
*/}}

{{- define "kwatch.dashboardCheck" -}}
{{- $d := default dict .Values.dashboard -}}
{{- $tls := default dict $d.tls -}}
{{- if $d.enabled }}
{{- $hp := include "kwatch.healthPort" . | int }}
{{- $dp := $d.port | default 8061 | int }}
{{- if eq $dp $hp }}
{{- fail (printf "dashboard.port (%d) must differ from config.healthCheck.port (%d): kwatch refuses to start when both are equal" $dp $hp) }}
{{- end }}
{{- with $d.sessionLifetime }}
{{- $s := include "kwatch.durationSeconds" . | float64 }}
{{- if or (lt $s 900.0) (gt $s 604800.0) }}
{{- fail (printf "dashboard.sessionLifetime %q must be between 15m and 168h: kwatch refuses to start otherwise" .) }}
{{- end }}
{{- end }}
{{- with (default dict $d.auth).sessionLifetime }}
{{- $s := include "kwatch.durationSeconds" . | float64 }}
{{- $most := 43200.0 }}
{{- with $d.sessionLifetime }}{{- $most = include "kwatch.durationSeconds" . | float64 }}{{- end }}
{{- if or (lt $s 900.0) (gt $s 604800.0) }}
{{- fail (printf "dashboard.auth.sessionLifetime %q must be between 15m and 168h: kwatch refuses to start otherwise" .) }}
{{- end }}
{{- if gt $s $most }}
{{- fail (printf "dashboard.auth.sessionLifetime %q must not be longer than dashboard.sessionLifetime (12h when empty): kwatch refuses to start otherwise" .) }}
{{- end }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Seconds in a Go duration such as "1h30m" (the schema checks its form).
*/}}
{{- define "kwatch.durationSeconds" -}}
{{- $unit := dict "ns" 1e-9 "us" 1e-6 "µs" 1e-6 "ms" 1e-3 "s" 1.0 "m" 60.0 "h" 3600.0 -}}
{{- $total := 0.0 -}}
{{- range regexFindAll "[0-9]+(\\.[0-9]+)?(ns|us|µs|ms|s|m|h)" (toString .) -1 -}}
{{- $n := regexFind "^[0-9]+(\\.[0-9]+)?" . -}}
{{- $total = addf $total (mulf (float64 $n) (index $unit (trimPrefix $n .))) -}}
{{- end -}}
{{- $total -}}
{{- end }}
