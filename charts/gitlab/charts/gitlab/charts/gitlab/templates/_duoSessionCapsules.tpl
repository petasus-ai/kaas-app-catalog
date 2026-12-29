{{/*
Generates a templated config for duo_session_capsules key in gitlab.yml.

Usage:
{{ include "gitlab.appConfig.duoSessionCapsules.configuration" ( \
     dict                                                        \
         "config" .Values.path.to.duo_session_capsules.config    \
         "context" $                                             \
     ) }}
*/}}
{{- define "gitlab.appConfig.duoSessionCapsules.configuration" -}}
duo_session_capsules:
  enabled: {{ if kindIs "bool" .config.enabled }}{{ eq .config.enabled true }}{{ end }}
  {{- if not .context.Values.global.appConfig.object_store.enabled }}
  {{-   include "gitlab.appConfig.objectStorage.configuration" (dict "name" "duo_session_capsules" "config" .config "context" .context) | nindent 2 }}
  {{- end }}
{{- end -}}{{/* "gitlab.appConfig.duoSessionCapsules.configuration" */}}
