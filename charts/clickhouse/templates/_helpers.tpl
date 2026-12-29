{{- define "clickhouse.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "clickhouse.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "clickhouse.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
The password in a Secret, called with (list $ <Secret>): the Secret's when there is one, so an upgrade
keeps it, else a new one. Helm's lookup reads with the rights of whoever installs; the console's project roles that may install
an app may read the project's Secrets.
*/ -}}
{{- define "clickhouse.password" -}}
{{- $existing := lookup "v1" "Secret" (index . 0).Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data "password") -}}
{{- index $existing.data "password" | b64dec -}}
{{- else -}}
{{- randAlphaNum 32 -}}
{{- end -}}
{{- end }}

{{- /* A name that goes into SQL and into the configuration as it is. */ -}}
{{- define "clickhouse.name" -}}
{{- if not (regexMatch "^[A-Za-z_][A-Za-z0-9_]*$" (index . 1)) -}}
{{- fail (printf "%s is %q: use letters, digits and underscores, and no digit first" (index . 0) (index . 1)) -}}
{{- end -}}
{{- index . 1 -}}
{{- end }}

{{- /*
The server's configuration, over the image's config.xml. What is in it and not here is the image's
default. "@remove" takes a part of the image's out.
*/ -}}
{{- define "clickhouse.config" -}}
{{- $off := dict "@remove" "1" }}
{{- $ttl := printf "event_date + INTERVAL %d DAY DELETE" (int .Values.systemLogDays) }}
{{- $config := dict
  "listen_host" (list "::" "0.0.0.0")
  "listen_try" 1
  "logger" (dict "level" "information" "console" 1 "log" $off "errorlog" $off)
  "mysql_port" $off
  "postgresql_port" $off
  "interserver_http_port" $off
  "send_crash_reports" (dict "enabled" false "send_logical_errors" false "endpoint" "")
  "default_database" "default"
  "startup_scripts" (dict "throw_on_error" true "scripts" (dict "query" (printf "CREATE DATABASE IF NOT EXISTS `%s`" (include "clickhouse.name" (list "auth.database" .Values.auth.database)))))
}}
{{- range list "trace_log" "text_log" "metric_log" "asynchronous_metric_log" "query_metric_log" "processors_profile_log" "background_schedule_pool_log" "query_thread_log" "instrumentation_trace_log" "opentelemetry_span_log" }}
{{- $_ := set $config . $off }}
{{- end }}
{{- range list "query_log" "query_views_log" "part_log" "error_log" "asynchronous_insert_log" }}
{{- $_ := set $config . (dict "ttl" $ttl) }}
{{- end }}
{{- if .Values.metrics.enabled }}
{{- $_ := set $config "prometheus" (dict "endpoint" "/metrics" "port" 9363 "metrics" true "events" true "asynchronous_metrics" true "errors" true) }}
{{- end }}
{{- mergeOverwrite $config (deepCopy .Values.config) | toYaml }}
{{- end }}

{{- /*
The user in place of the image's default, which has no password. The password's SHA-256 comes from
the environment: ClickHouse writes the configuration it has read to its volume.
*/ -}}
{{- define "clickhouse.users" -}}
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
{{- $users := dict "default" (dict "@remove" "1") }}
{{- $_ := set $users (include "clickhouse.name" (list "auth.username" .Values.auth.username)) $user }}
{{- $profiles := dict "default" .Values.settings }}
{{- /* The grants are all it may do. The profile is over that: no writes, and settings of its queries, which drivers send. */}}
{{- with .Values.readOnlyUser }}
{{- if .enabled }}
{{- $reader := include "clickhouse.name" (list "readOnlyUser.username" .username) }}
{{- if has $reader (list $.Values.auth.username "default") }}
{{- fail "readOnlyUser.username is auth.username's, or default: give another name" }}
{{- end }}
{{- $grants := list }}
{{- range .databases | default (list $.Values.auth.database) }}
{{- $grants = append $grants (printf "GRANT SELECT ON `%s`.*" (include "clickhouse.name" (list "readOnlyUser.databases" .))) }}
{{- end }}
{{- $_ := set $profiles "catalog_reader" (dict "profile" "default" "readonly" 2) }}
{{- $_ := set $users $reader (dict
  "password_sha256_hex" (dict "@from_env" "CLICKHOUSE_READER_PASSWORD_SHA256")
  "networks" (dict "ip" "::/0")
  "profile" "catalog_reader"
  "quota" "default"
  "grants" (dict "query" $grants)
) }}
{{- end }}
{{- end }}
{{- dict "profiles" $profiles "users" $users | toYaml }}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "clickhouse.containerSecurityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}
