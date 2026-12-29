{{/* ######### Redis related templates */}}

{{/*
Build a dict of redis configuration

- inherit from global.redis, all but sentinels and cluster
- use values within children, if they exist, even if "empty"
*/}}
{{- define "gitlab.redis.configMerge" -}}
{{-   $_ := set $ "redisConfigName" (default "" $.redisConfigName) -}}
{{-   $_ := set $ "usingOverride" (default false $.usingOverride) -}}
{{-   $_ := unset $ "redisMergedConfig" -}}
{{-   $_ := set $ "redisMergedConfig" (dict "redisConfigName" $.redisConfigName) -}}
{{-   $hasOverrideSecret := false -}}
{{-   if and $.Values.global.redis.redisYmlOverride $.redisConfigName -}}
{{-     $hasOverrideSecret = (kindIs "map" (dig $.redisConfigName "password" "" $.Values.global.redis.redisYmlOverride)) -}}
{{-   end -}}
{{-   range $want := list "host" "port" "scheme" "user" "database" "credentialsProvider" -}}
{{-     $_ := set $.redisMergedConfig $want (pluck $want (index $.Values.global.redis $.redisConfigName) $.Values.global.redis | first) -}}
{{-   end -}}
{{-   if and $hasOverrideSecret $.usingOverride -}}
{{-     $_ := set $.redisMergedConfig "password" (get (index $.Values.global.redis.redisYmlOverride $.redisConfigName) "password") -}}
{{-   else if kindIs "map" (get (index $.Values.global.redis $.redisConfigName) "password")  -}}
{{-     $_ := set $.redisMergedConfig "password" (get (index $.Values.global.redis $.redisConfigName) "password") -}}
{{-   else if and $.redisConfigName (kindIs "map" (get (index $.Values.global.redis $.redisConfigName) "auth")) -}}
{{-     $_ := set $.redisMergedConfig "password" (get (index $.Values.global.redis $.redisConfigName) "auth") -}}
{{-   else if (kindIs "map" (get $.Values.global.redis "password")) -}}
{{-     $_ := set $.redisMergedConfig "password" (get $.Values.global.redis "password") -}}
{{-   else -}}
{{-     $_ := set $.redisMergedConfig "password" $.Values.global.redis.auth -}}
{{-   end -}}
{{-   range $key := keys $.Values.global.redis.auth -}}
{{-     if not (hasKey $.redisMergedConfig.password $key) -}}
{{-       $_ := set $.redisMergedConfig.password $key (index $.Values.global.redis.auth $key) -}}
{{-     end -}}
{{-   end -}}
{{/* A credentials provider replaces the static password, so don't render or mount one. */}}
{{-   if (get (default dict $.redisMergedConfig.credentialsProvider) "enabled") -}}
{{-     $_ := set $.redisMergedConfig "password" (deepCopy $.redisMergedConfig.password) -}}
{{-     $_ := set $.redisMergedConfig.password "enabled" false -}}
{{-   end -}}

{{/*
Build a dict of Redis Sentinel configuration

- For simplicity, we do not allow different Sentinel passwords across instances. redisYmlOverride
  cannot be used.
*/}}
{{-   if (kindIs "map" (get $.Values.global.redis "sentinelAuth")) -}}
{{-     $_ := set $.redisMergedConfig "sentinelAuth" (get $.Values.global.redis "sentinelAuth") -}}
{{-   end -}}
{{-   if (kindIs "map" (get (index $.Values.global.redis $.redisConfigName) "sentinelTLS"))  -}}
{{-     $_ := set $.redisMergedConfig "sentinelTLS" (get (index $.Values.global.redis $.redisConfigName) "sentinelTLS") -}}
{{-   else if (kindIs "map" (get $.Values.global.redis "sentinelTLS")) -}}
{{-     $_ := set $.redisMergedConfig "sentinelTLS" $.Values.global.redis.sentinelTLS -}}
{{-   end -}}
{{-   if (kindIs "map" (get (index $.Values.global.redis $.redisConfigName) "redisTLS"))  -}}
{{-     $_ := set $.redisMergedConfig "redisTLS" (get (index $.Values.global.redis $.redisConfigName) "redisTLS") -}}
{{-   else if (kindIs "map" (get $.Values.global.redis "redisTLS")) -}}
{{-     $_ := set $.redisMergedConfig "redisTLS" $.Values.global.redis.redisTLS -}}
{{-   end -}}
{{- end -}}

{{/*
Return the redis password secret name
*/}}
{{- define "gitlab.redis.password.secret" -}}
{{- include "gitlab.redis.configMerge" . -}}
{{- tpl (default (printf "%s-redis-secret" .Release.Name) .redisMergedConfig.password.secret) (dict "Release" .Release) | quote -}}
{{- end -}}

{{/*
Return the redis password secret key
*/}}
{{- define "gitlab.redis.password.key" -}}
{{- include "gitlab.redis.configMerge" . -}}
{{- default "secret" .redisMergedConfig.password.key | quote -}}
{{- end -}}

{{/*
Return a merged setting between global.redis.password.enabled,
global.redis.[subkey/"redisConfigName"].password.enabled, or
global.redis.auth.enabled
*/}}
{{- define "gitlab.redis.password.enabled" -}}
{{- include "gitlab.redis.configMerge" . -}}
{{ ternary "true" "" .redisMergedConfig.password.enabled }}
{{- end -}}

{{/*
Return the Redis Sentinel auth secret name
*/}}
{{- define "gitlab.redis.sentinelAuth.secret" -}}
{{- include "gitlab.redis.configMerge" . -}}
{{- default (printf "%s-redis-sentinel-secret" .Release.Name) .redisMergedConfig.sentinelAuth.secret | quote -}}
{{- end -}}

{{/*
Return the Redis Sentinel password secret key
*/}}
{{- define "gitlab.redis.sentinelAuth.key" -}}
{{- include "gitlab.redis.configMerge" . -}}
{{- default "secret" .redisMergedConfig.sentinelAuth.key | quote -}}
{{- end -}}

{{/*
Return the Redis Sentinel auth username, if available.

The username is only returned when Sentinel auth is enabled, so it is never
rendered without the matching Sentinel password.
*/}}
{{- define "gitlab.redis.sentinelAuth.username" -}}
{{- if $.Values.global.redis.sentinelAuth.enabled -}}
{{- $.Values.global.redis.sentinelAuth.username | default "" -}}
{{- end -}}
{{- end -}}

{{/*
Return a merged setting between global.redis.sentinelAuth.enabled,
global.redis.[subkey/"redisConfigName"].sentinelAuth.enabled, or
global.redis.sentinelAuth.enabled
*/}}
{{- define "gitlab.redis.sentinelAuth.enabled" -}}
{{- include "gitlab.redis.configMerge" . -}}
{{ ternary "true" "" .redisMergedConfig.sentinelAuth.enabled }}
{{- end -}}
