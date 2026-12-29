{{- define "clickhouse-cluster.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "clickhouse-cluster.image" -}}
{{ .registry }}/{{ .repository }}:{{ .tag }}
{{- end }}

{{- /*
A value of the Secret, called with (list $ <key>): the Secret's when there is one, so an upgrade keeps it,
else a new one. Helm's lookup reads with the rights of whoever installs; the console's project roles that may
install an app may read the project's Secrets.
*/ -}}
{{- define "clickhouse-cluster.password" -}}
{{- $release := (index . 0).Release }}
{{- $existing := lookup "v1" "Secret" $release.Namespace $release.Name -}}
{{- if and $existing $existing.data (index $existing.data (index . 1)) -}}
{{- index $existing.data (index . 1) | b64dec -}}
{{- else -}}
{{- randAlphaNum 32 -}}
{{- end -}}
{{- end }}

{{- /* A name that goes into SQL and into the configuration as it is. */ -}}
{{- define "clickhouse-cluster.name" -}}
{{- if not (regexMatch "^[A-Za-z_][A-Za-z0-9_]*$" (index . 1)) -}}
{{- fail (printf "%s is %q: use letters, digits and underscores, and no digit first" (index . 0) (index . 1)) -}}
{{- end -}}
{{- index . 1 -}}
{{- end }}

{{- /* The endpoint of the metrics, the same in the servers' and the Keepers' configuration. */ -}}
{{- define "clickhouse-cluster.prometheus" -}}
endpoint: /metrics
port: 9363
metrics: true
events: true
asynchronous_metrics: true
errors: true
{{- end }}

{{- /* The Keepers' configuration, over the image's and the operator's: the log goes to the container's output alone. */ -}}
{{- define "clickhouse-cluster.keeperConfig" -}}
{{- $off := dict "@remove" "1" }}
{{- $config := dict "logger" (dict "log" $off "errorlog" $off) }}
{{- if .Values.metrics.enabled }}
{{- $_ := set $config "prometheus" (include "clickhouse-cluster.prometheus" . | fromYaml) }}
{{- end }}
{{- toYaml $config }}
{{- end }}

{{- /*
The servers' configuration, over the image's config.xml and the operator's files 01-*. "@remove" takes a part
of theirs out, "@replace" puts this in its place. The operator's own files on the cluster's hosts, its Keepers
and the macros come after it.
*/ -}}
{{- define "clickhouse-cluster.config" -}}
{{- $off := dict "@remove" "1" }}
{{- $ttl := printf "event_date + INTERVAL %d DAY DELETE" (int .Values.systemLogDays) }}
{{- $database := include "clickhouse-cluster.name" (list "auth.database" .Values.auth.database) }}
{{- $config := dict
  "logger" (dict "level" "information" "console" 1 "log" $off "errorlog" $off)
  "mysql_port" $off
  "postgresql_port" $off
  "send_crash_reports" (dict "enabled" false "send_logical_errors" false "endpoint" "")
  "default_database" "default"
  "interserver_http_credentials" (dict "user" "interserver" "password" (dict "@from_env" "CLICKHOUSE_INTERSERVER_PASSWORD"))
  "user_directories" (dict "local_directory" $off "replicated" (dict "zookeeper_path" "/clickhouse/access"))
  "user_defined_zookeeper_path" "/clickhouse/functions"
  "named_collections_storage" (dict "type" "keeper" "path" "/clickhouse/named_collections")
  "startup_scripts" (dict "throw_on_error" true "scripts" (dict "query" (printf "CREATE DATABASE IF NOT EXISTS `%s` ENGINE = Replicated('/clickhouse/databases/%s', '{shard}', '{replica}')" $database $database)))
}}
{{- range list "trace_log" "text_log" "metric_log" "asynchronous_metric_log" "query_metric_log" "processors_profile_log" "background_schedule_pool_log" "query_thread_log" "instrumentation_trace_log" "opentelemetry_span_log" }}
{{- $_ := set $config . $off }}
{{- end }}
{{- range list "query_log" "query_views_log" "part_log" "error_log" "asynchronous_insert_log" }}
{{- $_ := set $config . (dict "@replace" "1" "database" "system" "table" . "ttl" $ttl) }}
{{- end }}
{{- if .Values.metrics.enabled }}
{{- $_ := set $config "prometheus" (include "clickhouse-cluster.prometheus" . | fromYaml) }}
{{- end }}
{{- mergeOverwrite $config (deepCopy .Values.config) | toYaml }}
{{- end }}

{{- /*
The user. The password's SHA-256 comes from the environment: ClickHouse writes the configuration it has read
to its volume. The user default, without a password, is the operator's, for the servers' own hosts alone.

The operator makes the tables on a new server itself, those of a replicated database too, which has them
already, and names what such a database does not let one name (their UUID and path). Refused, it would try for
minutes; 2 has ClickHouse take the statement and leave these out.
*/ -}}
{{- define "clickhouse-cluster.users" -}}
{{- $user := dict
  "password_sha256_hex" (dict "@from_env" "CLICKHOUSE_PASSWORD_SHA256")
  "networks" (dict "ip" "::/0")
  "profile" "default"
  "quota" "default"
  "access_management" 1
  "named_collection_control" 1
  "show_named_collections" 1
  "show_named_collections_secrets" 1
}}
{{- $settings := merge (deepCopy .Values.settings) (dict "database_replicated_allow_only_replicated_engine" 1 "default_table_engine" "ReplicatedMergeTree") }}
{{- dict
  "profiles" (dict "default" $settings "clickhouse_operator" (dict "database_replicated_allow_explicit_uuid" 2 "database_replicated_allow_replicated_engine_arguments" 2))
  "users" (dict (include "clickhouse-cluster.name" (list "auth.username" .Values.auth.username)) $user) | toYaml }}
{{- end }}

{{- /*
What the pods of the servers and the Keepers share: the image's clickhouse user, and where they run, away
from their own kind where there are machines enough. Called with (list $ <label of the pods>).
*/ -}}
{{- define "clickhouse-cluster.pod" -}}
{{- $ := index . 0 -}}
automountServiceAccountToken: false
enableServiceLinks: false
securityContext:
  runAsNonRoot: true
  runAsUser: 101
  runAsGroup: 101
  fsGroup: 101
  fsGroupChangePolicy: OnRootMismatch
  seccompProfile:
    type: RuntimeDefault
{{- with $.Values.imagePullSecrets }}
imagePullSecrets:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with $.Values.nodeSelector }}
nodeSelector:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with $.Values.tolerations }}
tolerations:
  {{- toYaml . | nindent 2 }}
{{- end }}
affinity:
  podAntiAffinity:
    preferredDuringSchedulingIgnoredDuringExecution:
    - weight: 100
      podAffinityTerm:
        topologyKey: kubernetes.io/hostname
        labelSelector:
          matchLabels:
            {{ index . 1 }}: {{ $.Release.Name }}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "clickhouse-cluster.containerSecurityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}
