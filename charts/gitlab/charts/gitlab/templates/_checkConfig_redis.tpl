
{{/*
Ensure that `global.redis.host` is present when not using redis.yml override
*/}}
{{- define "gitlab.checkConfig.redis" -}}
{{-   if and (empty .Values.global.redis.host) (empty .Values.global.redis.redisYmlOverride) }}
redis:
  You must configure a Redis connection. Please set `global.redis.host`. Since chart v10.0.0,
  external Redis became required. If you were using the bundled Redis chart refer to
  https://docs.gitlab.com/charts/installation/migration/bundled_chart_migration/.
{{-   end -}}
{{-   $credentialsProvider := .Values.global.redis.credentialsProvider | default dict -}}
{{-   if and $credentialsProvider.enabled (ne (default "redis" .Values.global.redis.scheme) "rediss") }}
redis:
  `global.redis.credentialsProvider` requires a TLS Redis connection. Please set
  `global.redis.scheme` to `rediss`.
{{-   end -}}
{{-   if and $credentialsProvider.enabled .Values.global.redis.sentinels }}
redis:
  `global.redis.credentialsProvider` is not supported with Redis Sentinel. Connect to the
  managed Redis endpoint directly, without `global.redis.sentinels`.
{{-   end -}}
{{-   if and $credentialsProvider.clientId $credentialsProvider.objectId }}
redis:
  `global.redis.credentialsProvider` can't set both `clientId` and `objectId`. Set one of them.
{{-   end -}}
{{-   range $instance := list "cache" "clusterCache" "sharedState" "queues" "actioncable" "traceChunks" "rateLimiting" "clusterRateLimiting" "sessions" "repositoryCache" "workhorse" "kas" -}}
{{-     $config := index $.Values.global.redis $instance -}}
{{-     if kindIs "map" $config -}}
{{-       $instanceProvider := pluck "credentialsProvider" $config $.Values.global.redis | first | default dict -}}
{{-       $scheme := pluck "scheme" $config $.Values.global.redis | first | default "redis" -}}
{{-       if and $instanceProvider.enabled (ne $scheme "rediss") }}
redis:
  The credentials provider for `global.redis.{{ $instance }}` requires a TLS Redis connection.
  Please set `global.redis.{{ $instance }}.scheme` to `rediss`.
{{-       end -}}
{{-       if and $instanceProvider.enabled $config.sentinels }}
redis:
  The credentials provider for `global.redis.{{ $instance }}` is not supported with Redis Sentinel.
  Connect to the managed Redis endpoint directly, without `global.redis.{{ $instance }}.sentinels`.
{{-       end -}}
{{-       if and $instanceProvider.enabled $config.cluster }}
redis:
  The credentials provider for `global.redis.{{ $instance }}` is not supported with Redis Cluster.
  Connect to the managed Redis endpoint directly, without `global.redis.{{ $instance }}.cluster`.
{{-       end -}}
{{-       if and (kindIs "map" (index $config "credentialsProvider")) $instanceProvider.clientId $instanceProvider.objectId }}
redis:
  `global.redis.{{ $instance }}.credentialsProvider` can't set both `clientId` and `objectId`. Set one of them.
{{-       end -}}
{{-     end -}}
{{-   end -}}
{{- end -}}
