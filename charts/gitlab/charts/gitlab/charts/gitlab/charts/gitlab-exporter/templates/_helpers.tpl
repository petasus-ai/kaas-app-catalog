{{/* vim: set filetype=mustache: */}}

{{/*
Return the URL desired by GitLab Exporter

If global.redis.queues is present, use this. If not present, use global.redis
*/}}
{{- define "gitlab.gitlab-exporter.redis.url" -}}
{{- if $.Values.global.redis.queues -}}
{{- $_ := set $ "redisConfigName" "queues" }}
{{- end -}}
{{- include "gitlab.redis.url" $ -}}
{{- end -}}

{{- define "gitlab.gitlab-exporter.redis.sentinelsList" -}}
{{- if $.Values.global.redis.queues -}}
{{-   $_ := set $ "redisConfigName" "queues" }}
{{- end -}}
{{- include "gitlab.redis.sentinelsList" . }}
{{- end -}}

{{- define "gitlab.redis.exporter.sslParams" -}}
{{- if $.Values.global.redis.queues -}}
{{-   $_ := set $ "redisConfigName" "queues" }}
{{- end -}}
{{- $_ := set $ "sslParamName" "redis_ssl_params" }}
{{- include "gitlab.redis.sslParams" . -}}
{{- end -}}

{{- define "gitlab.gitlab-exporter.redis.credentialsProvider" -}}
{{- if $.Values.global.redis.queues -}}
{{-   $_ := set $ "redisConfigName" "queues" }}
{{- end -}}
{{- include "gitlab.redis.configMerge" . -}}
{{- if eq (include "gitlab.redis.credentialsProvider.enabled" .) "true" }}
{{-   if .redisMergedConfig.user }}
redis_username: {{ .redisMergedConfig.user | quote }}
{{-   end }}
redis_credentials_provider:
  {{- include "gitlab.redis.credentialsProvider.descriptor" . | nindent 2 }}
{{- end }}
{{- end -}}
