{{- define "gitlab.appConfig.ldap.configuration" -}}
{{- if not .Values.global.appConfig.ldap.servers -}}
ldap:
  enabled: false
{{- else -}}
ldap:
  enabled: true
  prevent_ldap_sign_in: {{ eq true ( default false .Values.global.appConfig.ldap.preventSignin ) }}
  servers:
    {{- range $serverName, $serverConfig := .Values.global.appConfig.ldap.servers -}}
      {{- include "gitlab.appConfig.ldap.servers.configuration" (dict "name" $serverName "config" $serverConfig) | nindent 4 -}}
    {{- end -}}
{{- end -}}
{{- end -}}{{/* "gitlab.appConfig.ldap.configuration" */}}

{{/*
Usage example:

{{ include "gitlab.appConfig.ldap.servers.configuration" (\
    dict \
        "name" <ServerName>
        "config" <ServerConfig>
    ) }}
*/}}
{{- define "gitlab.appConfig.ldap.servers.configuration" -}}
{{- $config := omit $.config "password" -}}
{{- if kindIs "map" $.config.bind_dn -}}
{{-   $config = omit $config "bind_dn" -}}
{{- end -}}
{{- $.name }}:
{{- toYaml $config | replace "\r\n" "\n" | trimSuffix "\n" | nindent 2 -}}
{{- /* password and bind_dn can be read from a Secret: a non-empty map with `secret` and optionally `key` */ -}}
{{- range $key := list "bind_dn" "password" -}}
{{-   $ref := get $.config $key -}}
{{-   if and $ref (kindIs "map" $ref) }}
  {{ $key }}: <%= File.read('/etc/gitlab/ldap/{{ $.name }}/{{ $key }}').strip.to_json %>
{{-   end -}}
{{- end -}}
{{- end -}}{{/* gitlab.appConfig.ldap.servers.configuration */}}

{{- define "gitlab.appConfig.ldap.servers.mountSecrets" -}}
# mount secrets for LDAP
{{- range $name, $config := .Values.global.appConfig.ldap.servers -}}
{{-   range $key := list "bind_dn" "password" -}}
{{-     $ref := get $config $key -}}
{{-     if and $ref (kindIs "map" $ref) }}
- secret:
    name: {{ $ref.secret }}
    items:
      - key: {{ default $key $ref.key }}
        path: ldap/{{ $name }}/{{ $key }}
{{-     end -}}
{{-   end -}}
{{- end -}}
{{- end -}}{{/* "gitlab.appConfig.ldap.servers.mountSecrets" "*/}}
