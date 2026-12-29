{{/*
Generates the embed providers configuration.

Usage:
{{ include "gitlab.appConfig.iframeProviders" . }}
*/}}
{{- define "gitlab.appConfig.iframeProviders" -}}
{{- with .iframeProviders }}
iframe_providers: {{ toJson . }}
{{- end -}}
{{- end -}}
