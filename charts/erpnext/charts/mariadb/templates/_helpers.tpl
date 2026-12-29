{{- define "mariadb.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "mariadb.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "mariadb.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
A password, called with (list $ <key>), and a third for another Secret than <release>'s, by the end of its name:
the Secret's when there is one, so an upgrade keeps it, else a new one. Helm's lookup reads with the rights of whoever installs; the console's project
roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "mariadb.password" -}}
{{- $root := index . 0 -}}
{{- $end := "" -}}
{{- if gt (len .) 2 -}}{{- $end = index . 2 -}}{{- end -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (printf "%s%s%s" $root.Release.Name $root.Values.nameSuffix $end) -}}
{{- if and $existing $existing.data (index $existing.data (index . 1)) -}}
{{- index $existing.data (index . 1) | b64dec -}}
{{- else -}}
{{- randAlphaNum 32 -}}
{{- end -}}
{{- end }}

{{- /*
What the server does at each start for the user who only reads, called with (list $ <password>). Turned off later, the
user stays, as it may have rights on tables, and cannot sign in.
*/ -}}
{{- define "mariadb.readerSQL" -}}
{{- $root := index . 0 -}}
{{- $reader := $root.Values.readOnlyUser -}}
{{- $user := printf "'%s'@'%%'" $reader.username -}}
{{- $database := $root.Values.auth.database | replace "_" "\\_" -}}
{{- if $reader.enabled -}}
CREATE USER IF NOT EXISTS {{ $user }} IDENTIFIED BY '{{ index . 1 }}';
ALTER USER {{ $user }} IDENTIFIED BY '{{ index . 1 }}' ACCOUNT UNLOCK;
GRANT SELECT, SHOW VIEW ON `{{ $database }}`.* TO {{ $user }};
{{- if not $reader.allTables }}
REVOKE SELECT, SHOW VIEW ON `{{ $database }}`.* FROM {{ $user }};
{{- end }}
{{- else -}}
ALTER USER IF EXISTS {{ $user }} ACCOUNT LOCK;
{{- end }}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "mariadb.containerSecurityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}
