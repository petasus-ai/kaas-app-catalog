{{- define "gitlab.checkConfig.gitlabShell.proxyPolicy" -}}
{{- $config := (index .Values "gitlab" "gitlab-shell").config -}}
{{/*
We enable ProxyProtocol between nginx-ingress and gitlab-shell whenever
gitlab-sshd is enabled to ensure the right remote IPs are seen by SSH.
By default, gitlab-sshd will optionally use the ProxyProtocol if
available. Setting the proxy policy to "reject" would prevent
gitlab-shell from working, so we check that this can't be done.
*/}}
{{- if and $config.proxyProtocol (eq $config.proxyPolicy "reject") }}
gitlab-shell:
  gitlab.gitlab-shell.config.proxyProtocol is enabled, but gitlab.gitlab-shell.config.proxyPolicy is set to "reject".
  gitlab-shell will not accept connections since these settings conflict with each other.
  Either disable proxyProtocol or set proxyPolicy to "use", "require", or "ignore".
{{- end -}}
{{- end -}}
{{/* END "gitlab.checkConfig.gitlabShell.proxyPolicy" */}}

{{- define "gitlab.checkConfig.gitlabShell.metrics" -}}
{{- $shell := (index .Values "gitlab" "gitlab-shell") -}}
{{/*
Metrics are only supported for "gitlab-shell" when "gitlab-sshd"
is used as the SSH daemon, as the OpenSSH daemon does not provide
viable collectable metrics.
*/}}
{{-   if and $shell.metrics.enabled (not (eq $shell.sshDaemon "gitlab-sshd")) }}
gitlab-shell:
  gitlab.gitlab-shell.metrics.enabled is true, but gitlab.gitlab-shell.sshDaemon is set to "{{- $shell.sshDaemon -}}".
  Metrics are not supported for the "{{- $shell.sshDaemon -}}".
  Either disable metrics or set sshDaemon to "gitlab-sshd".
{{-   end -}} 
{{- end -}}
{{/* END "gitlab.checkConfig.gitlabShell.metrics" */}}

{{- define "gitlab.checkConfig.gitlabShell.metricsService" -}}
{{- $shell := (index .Values "gitlab" "gitlab-shell") -}}
{{/*
The dedicated metrics Service is only rendered when
"service.renderMetricsPort" is false. Its type and external traffic
policy would otherwise be ignored without notice.
*/}}
{{-   $metricsType := dig "metrics" "type" "ClusterIP" $shell.service -}}
{{-   $metricsPolicy := dig "metrics" "externalTrafficPolicy" "" $shell.service -}}
{{-   if and $shell.metrics.enabled $shell.service.renderMetricsPort (or (ne $metricsType "ClusterIP") $metricsPolicy) }}
gitlab-shell:
  gitlab.gitlab-shell.service.metrics.type or gitlab.gitlab-shell.service.metrics.externalTrafficPolicy is set, but gitlab.gitlab-shell.service.renderMetricsPort is true.
  The dedicated metrics service is only rendered when gitlab.gitlab-shell.service.renderMetricsPort is false.
  Either set gitlab.gitlab-shell.service.renderMetricsPort to false or remove gitlab.gitlab-shell.service.metrics.type and gitlab.gitlab-shell.service.metrics.externalTrafficPolicy.
{{-   end -}}
{{- end -}}
{{/* END "gitlab.checkConfig.gitlabShell.metricsService" */}}
