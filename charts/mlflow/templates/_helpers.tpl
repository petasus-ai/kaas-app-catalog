{{- define "mlflow.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "mlflow.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "mlflow.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
A key of a Secret of the release, called with (list $ <Secret> <key> <new value>): the Secret's when
there is one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of
whoever installs; the console's project roles that may install an app may read the project's
Secrets.
*/ -}}
{{- define "mlflow.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /* The path of the value url, which everything is served under: "" or /mlflow. */ -}}
{{- define "mlflow.prefix" -}}
{{- with .Values.url }}{{ (urlParse .).path | trimSuffix "/" }}{{ end -}}
{{- end }}

{{- /*
The hostnames to answer to. Giving any replaces MLflow's own list, so localhost is here too, and
0.0.0.0, by which the server's jobs reach it.
*/ -}}
{{- define "mlflow.allowedHosts" -}}
{{- $hosts := list "localhost" "localhost:*" "127.0.0.1" "127.0.0.1:*" "0.0.0.0:5000" -}}
{{- $svc := printf "%s.%s.svc" .Release.Name .Release.Namespace -}}
{{- range list .Release.Name (printf "%s.%s" .Release.Name .Release.Namespace) $svc (printf "%s.cluster.local" $svc) -}}
{{- $hosts = append $hosts (printf "%s:5000" .) -}}
{{- end -}}
{{- with .Values.url -}}
{{- $hosts = append $hosts (urlParse .).host -}}
{{- end -}}
{{- join "," (concat $hosts .Values.allowedHosts) -}}
{{- end }}

{{- /*
The database's address, without the password: the PostgreSQL driver takes that from PGPASSWORD,
whatever characters it has.
*/ -}}
{{- define "mlflow.databaseURI" -}}
{{- if .Values.database.host -}}
postgresql://{{ .Values.database.username | urlquery | replace "+" "%20" }}@{{ .Values.database.host }}:{{ .Values.database.port }}/{{ .Values.database.name | urlquery | replace "+" "%20" }}
{{- else -}}
sqlite:////mlflow/mlflow.db
{{- end -}}
{{- end }}

{{- /* The sign-in's settings: its tables are beside MLflow's in a PostgreSQL, else in a file of their own. */ -}}
{{- define "mlflow.authConfig" -}}
[mlflow]
default_permission = {{ .Values.auth.defaultPermission }}
{{- /* A percent sign is this file's own, so it is doubled. */}}
database_uri = {{ if .Values.database.host }}{{ include "mlflow.databaseURI" . | replace "%" "%%" }}{{ else }}sqlite:////mlflow/auth.db{{ end }}
authorization_function = mlflow.server.auth:authenticate_request_basic_auth
# Checking a password takes a tenth of a second, and a client sends it with every request: one that was
# right is right for a minute more.
auth_cache_ttl_seconds = 60
{{- end }}

{{- /* The files on the ConfigMap. */ -}}
{{- define "mlflow.files" -}}
auth.ini: |
  {{- include "mlflow.authConfig" . | nindent 2 }}
accounts.py: |
  {{- .Files.Get "files/accounts.py" | nindent 2 }}
{{- end }}

{{- /* What every container has: the image, the settings of the database and the profile. */ -}}
{{- define "mlflow.container" -}}
image: {{ .Values.image.registry }}/{{ .Values.image.repository }}:{{ .Values.image.tag }}
imagePullPolicy: {{ .Values.image.pullPolicy }}
resources:
  {{- toYaml .Values.resources | nindent 2 }}
securityContext:
  allowPrivilegeEscalation: false
  capabilities:
    drop: [ALL]
volumeMounts:
- name: tmp
  mountPath: /tmp
{{- if include "mlflow.hasVolume" . }}
- name: data
  mountPath: /mlflow
{{- end }}
{{- if .Values.auth.enabled }}
- name: config
  mountPath: /etc/mlflow
{{- end }}
{{- end }}

{{- define "mlflow.databaseEnv" -}}
- name: HOME
  value: /tmp
# No usage reports, from the server or the page.
- name: MLFLOW_DISABLE_TELEMETRY
  value: "true"
{{- if .Values.database.host }}
- name: PGPASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ required "database.passwordSecret.name is needed with database.host" .Values.database.passwordSecret.name | quote }}
      key: {{ .Values.database.passwordSecret.key }}
{{- end }}
{{- if .Values.auth.enabled }}
- name: MLFLOW_AUTH_CONFIG_PATH
  value: /etc/mlflow/auth.ini
{{- end }}
{{- end }}

{{- /* "true" when the database or the files are on the volume. */ -}}
{{- define "mlflow.hasVolume" -}}
{{- if not (and .Values.database.host .Values.s3.bucket) -}}true{{- end -}}
{{- end }}
