{{- define "pgadmin.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "pgadmin.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "pgadmin.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
A key of the Secret <release>-admin, called with (list $ <key> <new value>): the Secret's when there
is one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of whoever
installs; the console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "pgadmin.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (printf "%s-admin" $root.Release.Name) -}}
{{- if and $existing $existing.data (index $existing.data (index . 1)) -}}
{{- index $existing.data (index . 1) | b64dec -}}
{{- else -}}
{{- index . 2 -}}
{{- end -}}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "pgadmin.containerSecurityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}

{{- /* The servers, in the form of pgAdmin's import, and the script for their passwords. */ -}}
{{- define "pgadmin.setup" -}}
{{- $servers := dict }}
{{- range $i, $s := .Values.servers }}
{{- $params := dict "sslmode" "prefer" "connect_timeout" 10 }}
{{- if $s.passwordSecret }}
{{- $_ := set $params "passfile" "/.pgpass" }}
{{- end }}
{{- $server := dict "Name" (required "a server of servers has no name" $s.name) "Group" "Servers" "Host" (required "a server of servers has no host" $s.host) "Port" (int ($s.port | default 5432)) "MaintenanceDB" ($s.database | default "postgres") "Username" ($s.username | default "postgres") "ConnectionParameters" $params }}
{{- $_ := set $servers (toString (add1 $i)) $server }}
{{- end }}
servers.json: |
  {{- dict "Servers" $servers | toPrettyJson | nindent 2 }}
pgpass.py: |
  {{- .Files.Get "files/pgpass.py" | nindent 2 }}
{{- end }}
