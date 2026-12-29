{{- define "mattermost.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "mattermost.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "mattermost.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
A key of a Secret of ours, called with (list $ <Secret> <key> <new value>): the Secret's when there is
one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of whoever
installs; the console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "mattermost.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /* The path of url, without a slash at the end: empty, when Mattermost has a host name of its own. */ -}}
{{- define "mattermost.path" -}}
{{- (urlParse (trimSuffix "/" .Values.url)).path -}}
{{- end }}

{{- /* A text as one word of a shell script. */ -}}
{{- define "mattermost.quote" -}}
'{{ . | toString | replace "'" "'\\''" }}'
{{- end }}

{{- /* What the setup makes of values, for admin.sh: the team's slash commands. */ -}}
{{- define "mattermost.commands" -}}
{{- range .Values.team.commands }}
slash {{ include "mattermost.quote" (required "a command of team.commands has no trigger" .trigger) }} {{ include "mattermost.quote" (required "a command of team.commands has no url" .url) }} {{ include "mattermost.quote" (.title | default .trigger) }} {{ include "mattermost.quote" (.hint | default "") }} {{ include "mattermost.quote" (.description | default "") }}
{{- end }}
{{- end }}

{{- /* The database, as YAML: the copy of postgresql, or the one of externalDatabase. */ -}}
{{- define "mattermost.database" -}}
{{- if .Values.postgresql.enabled -}}
{{- $name := printf "%s%s" .Release.Name .Values.postgresql.nameSuffix -}}
host: {{ printf "%s.%s.svc" $name .Release.Namespace }}
port: 5432
name: {{ .Values.postgresql.auth.database }}
username: {{ .Values.postgresql.auth.username }}
sslMode: disable
secret: {{ $name }}
key: password
{{- else -}}
{{- with .Values.externalDatabase -}}
host: {{ required "externalDatabase.host is empty, and postgresql.enabled is false" .host }}
port: {{ .port }}
name: {{ .name }}
username: {{ .username }}
sslMode: {{ .sslMode }}
secret: {{ required "externalDatabase.passwordSecret.name is empty: it is the Secret with the database's password" .passwordSecret.name }}
key: {{ .passwordSecret.key }}
{{- end -}}
{{- end -}}
{{- end }}

{{- /* The environment of Mattermost, in both its containers. */ -}}
{{- define "mattermost.env" -}}
{{- $db := include "mattermost.database" . | fromYaml -}}
{{- $url := printf "postgres://%s:$(DB_PASSWORD)@%s:%v/%s?sslmode=%s&connect_timeout=10" $db.username $db.host $db.port $db.name $db.sslMode -}}
- name: DB_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ $db.secret }}
      key: {{ $db.key }}
# The settings of the System Console are in the database too, not in a file.
- name: MM_CONFIG
  value: {{ $url | quote }}
- name: MM_SQLSETTINGS_DATASOURCE
  value: {{ $url | quote }}
- name: MM_SQLSETTINGS_DRIVERNAME
  value: postgres
# For mmctl --local in the pod, such as for a new password of an administrator who lost theirs.
- name: MM_SERVICESETTINGS_ENABLELOCALMODE
  value: "true"
# The logs of the pod are the ones to read.
- name: MM_LOGSETTINGS_ENABLEFILE
  value: "false"
{{- with .Values.url }}
- name: MM_SERVICESETTINGS_SITEURL
  value: {{ trimSuffix "/" . | quote }}
{{- end }}
{{- if and (include "mattermost.path" .) (not (hasKey .Values.env "MM_SERVICESETTINGS_ENABLEDESKTOPLANDINGPAGE")) }}
# The page that asks whether to open the desktop app: its links lose the path of url.
- name: MM_SERVICESETTINGS_ENABLEDESKTOPLANDINGPAGE
  value: "false"
{{- end }}
{{- range $name, $value := .Values.env }}
- name: {{ $name }}
  value: {{ $value | quote }}
{{- end }}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "mattermost.containerSecurityContext" -}}
allowPrivilegeEscalation: false
capabilities:
  drop: [ALL]
{{- end }}
