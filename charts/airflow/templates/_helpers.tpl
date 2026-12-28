{{- define "airflow-app.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /*
A key of the Secret, called with (list $ <Secret> <key> <new value>): the Secret's when there is
one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of whoever
installs; the console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "airflow-app.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /*
The database, for every container of Airflow. The official chart includes it from its value
extraEnv, so .Values are that chart's here, with the global ones. PostgreSQL's clients read
PGPASSWORD when the address has no password.
*/ -}}
{{- define "airflow-app.databaseEnv" -}}
{{- $db := .Values.global.database -}}
{{- $own := printf "%s-db" .Release.Name -}}
- name: AIRFLOW__DATABASE__SQL_ALCHEMY_CONN
  value: {{ printf "postgresql+psycopg2://%s@%s:%v/%s" (urlquery $db.username) ($db.host | default (printf "%s.%s.svc" $own .Release.Namespace)) $db.port (urlquery $db.name) | quote }}
- name: PGPASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ $db.passwordSecret.name | default $own | quote }}
      key: {{ $db.passwordSecret.key | quote }}
{{- end }}
