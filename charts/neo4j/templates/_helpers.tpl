{{- define "neo4j.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "neo4j.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
The password: the Secret's when there is one, so an upgrade keeps it, else a new one. Neo4j takes it
at the first start only, and keeps it in its data.
*/ -}}
{{- define "neo4j.password" -}}
{{- $existing := lookup "v1" "Secret" .Release.Namespace .Release.Name -}}
{{- if and $existing $existing.data (index $existing.data "password") -}}
{{- index $existing.data "password" | b64dec -}}
{{- else -}}
{{- randAlphaNum 32 -}}
{{- end -}}
{{- end }}

{{- /*
The settings of neo4j.conf, as the image takes them from its environment: NEO4J_, then the setting's
name with __ for _ and _ for a dot. Neo4j reports nothing to its makers, and does not look for other
servers in the network.
*/ -}}
{{- define "neo4j.config" -}}
{{- $config := dict
  "server.memory.heap.initial_size" .Values.memory.heap
  "server.memory.heap.max_size" .Values.memory.heap
  "server.memory.pagecache.size" .Values.memory.pageCache
  "server.http_enabled_modules" (ternary "TRANSACTIONAL_ENDPOINTS,QUERY_API_ENDPOINTS,UNMANAGED_EXTENSIONS,BROWSER" "TRANSACTIONAL_ENDPOINTS,QUERY_API_ENDPOINTS,UNMANAGED_EXTENSIONS" .Values.browser)
  "dbms.usage_report.enabled" "false"
  "client.allow_telemetry" "false"
  "dbms.fleet_manager.enabled" "false"
  "server.fleet_discovery.enabled" "false"
}}
{{- range $setting, $value := merge (deepCopy .Values.config) $config }}
- name: NEO4J_{{ $setting | replace "_" "__" | replace "." "_" }}
  value: {{ $value | toString | quote }}
{{- end }}
{{- end }}
