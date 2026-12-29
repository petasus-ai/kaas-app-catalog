{{- define "signoz.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "signoz.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "signoz.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "signoz.image" -}}
image: {{ .registry }}/{{ .repository }}:{{ .tag }}
imagePullPolicy: {{ .pullPolicy }}
{{- end }}

{{- /*
A key of a Secret of ours, called with (list $ <Secret> <key> <new value>): the Secret's when there is
one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of whoever
installs; the console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "signoz.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /* Where ClickHouse is, for SigNoz, the collector and the steps before them. */ -}}
{{- define "signoz.clickhouse" -}}
{{- $ch := .Values.externalClickhouse }}
{{- if .Values.clickhouse.enabled }}
{{- $name := printf "%s%s" .Release.Name .Values.clickhouse.nameSuffix }}
{{- $ch = dict "host" (printf "%s.%s.svc" $name .Release.Namespace) "port" 9000 "cluster" "cluster" "replication" false "username" .Values.clickhouse.auth.username "passwordSecret" (dict "name" $name "key" "password") }}
{{- else if not $ch.host }}
{{- fail "clickhouse.enabled is false: set externalClickhouse.host" }}
{{- end -}}
- name: CLICKHOUSE_HOST
  value: {{ $ch.host | quote }}
- name: CLICKHOUSE_PORT
  value: {{ $ch.port | quote }}
- name: CLICKHOUSE_CLUSTER
  value: {{ $ch.cluster | quote }}
- name: CLICKHOUSE_USER
  value: {{ $ch.username | quote }}
- name: CLICKHOUSE_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ required "externalClickhouse.passwordSecret.name is empty: it is the Secret with ClickHouse's password" $ch.passwordSecret.name }}
      key: {{ $ch.passwordSecret.key }}
- name: CLICKHOUSE_DSN
  value: "tcp://$(CLICKHOUSE_USER):$(CLICKHOUSE_PASSWORD)@$(CLICKHOUSE_HOST):$(CLICKHOUSE_PORT)"
- name: SIGNOZ_OTEL_COLLECTOR_CLICKHOUSE_DSN
  value: $(CLICKHOUSE_DSN)
- name: SIGNOZ_OTEL_COLLECTOR_CLICKHOUSE_CLUSTER
  value: $(CLICKHOUSE_CLUSTER)
- name: SIGNOZ_OTEL_COLLECTOR_CLICKHOUSE_REPLICATION
  value: {{ $ch.replication | quote }}
- name: SIGNOZ_OTEL_COLLECTOR_TIMEOUT
  value: 10m
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "signoz.securityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}

{{- /* The pods' own, called with (list $ <user id>). */ -}}
{{- define "signoz.pod" -}}
{{- $root := index . 0 -}}
automountServiceAccountToken: false
enableServiceLinks: false
{{- with $root.Values.imagePullSecrets }}
imagePullSecrets:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with $root.Values.nodeSelector }}
nodeSelector:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with $root.Values.tolerations }}
tolerations:
  {{- toYaml . | nindent 2 }}
{{- end }}
securityContext:
  runAsNonRoot: true
  runAsUser: {{ index . 1 }}
  runAsGroup: {{ index . 1 }}
  fsGroup: {{ index . 1 }}
  fsGroupChangePolicy: OnRootMismatch
  seccompProfile:
    type: RuntimeDefault
{{- end }}
