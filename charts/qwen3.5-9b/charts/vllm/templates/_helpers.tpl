{{- define "vllm.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "vllm.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "vllm.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
The values the templates go by, as JSON: .Values, and with a profile the settings of
files/run-defaults.yaml from the chart's defaults, modelDefaults, the profile and overrides, a
later one over an earlier one. extraArgs add up, but for the chart's own, which are of another
model; extraEnv add up by name. What would count for nothing stops the install.
*/ -}}
{{- define "vllm.values" -}}
{{- $values := deepCopy .Values -}}
{{- $name := .Values.profile | default "" -}}
{{- $profiles := .Values.profiles | default dict -}}
{{- if or $name $profiles .Values.modelDefaults .Values.overrides -}}
{{- if not $profiles -}}
{{- fail "profile, modelDefaults and overrides are for an app that brings profiles, and this one has none: set the values themselves, such as maxModelLen" -}}
{{- end -}}
{{- if not (hasKey $profiles $name) -}}
{{- fail (printf "profile is one of %s, not %q" (keys $profiles | sortAlpha | join ", ") $name) -}}
{{- end -}}
{{- $defaults := .Files.Get "files/run-defaults.yaml" | fromYaml -}}
{{- $keys := keys $defaults | sortAlpha -}}
{{- $changed := list -}}
{{- range $keys -}}
{{- if ne (index $.Values . | toJson) (index $defaults . | toJson) -}}
{{- $changed = append $changed . -}}
{{- end -}}
{{- end -}}
{{- if $changed -}}
{{- fail (printf "with a profile (%s), %s cannot be set at the top: put it under overrides" $name (join ", " $changed)) -}}
{{- end -}}
{{- $run := omit $defaults "extraArgs" "extraEnv" -}}
{{- $args := list -}}
{{- $env := list -}}
{{- $layers := list
  (list "modelDefaults" (.Values.modelDefaults | default dict))
  (list (printf "profiles.%s" $name) (index $profiles $name | default dict))
  (list "overrides" (.Values.overrides | default dict)) -}}
{{- range $layers -}}
{{- $where := index . 0 -}}
{{- $layer := index . 1 -}}
{{- range $key, $value := $layer -}}
{{- if not (hasKey $defaults $key) -}}
{{- fail (printf "%s.%s: a profile has only %s" $where $key (join ", " $keys)) -}}
{{- end -}}
{{- if eq $key "extraArgs" -}}
{{- $args = concat $args (include "vllm.argList" $value | fromJsonArray) -}}
{{- else if eq $key "extraEnv" -}}
{{- range $new := $value -}}
{{- $kept := list -}}
{{- range $env -}}
{{- if ne .name $new.name -}}
{{- $kept = append $kept . -}}
{{- end -}}
{{- end -}}
{{- $env = append $kept $new -}}
{{- end -}}
{{- else if kindIs "map" (index $defaults $key) -}}
{{- /* Two levels, as resources.limits.memory; an empty value counts too, as selectors: []. */ -}}
{{- $have := index $run $key -}}
{{- range $k, $v := $value -}}
{{- if and (eq $key "gpu") (not (hasKey $defaults.gpu $k)) -}}
{{- fail (printf "%s.gpu.%s: gpu has only %s" $where $k (keys $defaults.gpu | sortAlpha | join ", ")) -}}
{{- end -}}
{{- if and (kindIs "map" $v) (kindIs "map" (index $have $k)) -}}
{{- range $kk, $vv := $v -}}
{{- $_ := set (index $have $k) $kk $vv -}}
{{- end -}}
{{- else -}}
{{- $_ := set $have $k (deepCopy $v) -}}
{{- end -}}
{{- end -}}
{{- else -}}
{{- $_ := set $run $key $value -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- range $key, $value := $run -}}
{{- $_ := set $values $key $value -}}
{{- end -}}
{{- $_ := set $values "extraArgs" $args -}}
{{- $_ := set $values "extraEnv" $env -}}
{{- end -}}
{{- toJson $values -}}
{{- end }}

{{- /* A value as an argument has it: a whole number without an exponent, 1048576 and not 1.048576e+06. */ -}}
{{- define "vllm.arg" -}}
{{- if and (kindIs "float64" .) (eq (toString .) (toString (floor .))) -}}
{{- int64 . -}}
{{- else -}}
{{- . -}}
{{- end -}}
{{- end }}

{{- /* Arguments, given as a list or as one string split at its spaces, as a JSON list. */ -}}
{{- define "vllm.argList" -}}
{{- $list := . | default list -}}
{{- if kindIs "string" $list -}}
{{- $list = regexSplit "\\s+" (trim $list) -1 | compact -}}
{{- end -}}
{{- $out := list -}}
{{- range $list -}}
{{- $out = append $out (include "vllm.arg" .) -}}
{{- end -}}
{{- toJson $out -}}
{{- end }}

{{- /* The Secret with the API key: the release's own, or the one apps share. */ -}}
{{- define "vllm.keySecret" -}}
{{- (.Values.apiKeySecret | default dict).name | default .Release.Name -}}
{{- end }}

{{- /*
Whether the release makes that Secret: its own always, a shared one when there is none, or it is
the release that made it. Of another's it needs only the key in it.
*/ -}}
{{- define "vllm.makesKeySecret" -}}
{{- $name := include "vllm.keySecret" . -}}
{{- $existing := lookup "v1" "Secret" .Release.Namespace $name -}}
{{- if or (eq $name .Release.Name) (not $existing) -}}
true
{{- else if eq (dig "metadata" "annotations" "meta.helm.sh/release-name" "" $existing) .Release.Name -}}
true
{{- else if not (dig "data" "api-key" "" $existing) -}}
{{- fail (printf "the Secret %s of apiKeySecret has no key api-key" $name) -}}
{{- end -}}
{{- end }}

{{- /*
The API key: the Secret's when there is one, so an upgrade keeps it, else a new one. Helm's
lookup reads with the rights of whoever installs; the console's project roles that may install
an app may read the project's Secrets.
*/ -}}
{{- define "vllm.apiKey" -}}
{{- $existing := lookup "v1" "Secret" .Release.Namespace (include "vllm.keySecret" .) -}}
{{- if and $existing $existing.data (index $existing.data "api-key") -}}
{{- index $existing.data "api-key" | b64dec -}}
{{- else -}}
{{- printf "sk-%s" (randAlphaNum 40) -}}
{{- end -}}
{{- end }}

{{- define "vllm.servedName" -}}
{{- .Values.model.servedName | default .Values.model.id -}}
{{- end }}

{{- /* The claim of the model's volume; none when the model comes from an image. */ -}}
{{- define "vllm.claimName" -}}
{{- .Values.persistence.existingClaim | default (printf "%s-models" .Release.Name) -}}
{{- end }}

{{- /*
The size of the model's volume, in Gi alone: the wanted one, or the claim's when that is
larger, as a claim cannot shrink. A size in another unit is the claim's own from then on.
*/ -}}
{{- define "vllm.volumeSize" -}}
{{- $want := .Values.persistence.size | toString -}}
{{- $existing := lookup "v1" "PersistentVolumeClaim" .Release.Namespace (include "vllm.claimName" .) -}}
{{- if $existing -}}
{{- $have := $existing.spec.resources.requests.storage -}}
{{- if and (hasSuffix "Gi" $want) (hasSuffix "Gi" $have) (gt (trimSuffix "Gi" $want | int) (trimSuffix "Gi" $have | int)) -}}
{{- $want -}}
{{- else -}}
{{- $have -}}
{{- end -}}
{{- else -}}
{{- $want -}}
{{- end -}}
{{- end }}

{{- /*
What the pod claims, as a ResourceClaimTemplate's spec. The request has the container's name, as
the ones the console writes do.
*/ -}}
{{- define "vllm.claimSpec" -}}
devices:
  requests:
  - name: vllm
    exactly:
      deviceClassName: {{ .Values.gpu.deviceClass | quote }}
      allocationMode: ExactCount
      count: {{ int .Values.gpu.count }}
      {{- with .Values.gpu.selectors }}
      selectors:
      {{- range . }}
      - cel:
          expression: {{ . | quote }}
      {{- end }}
      {{- end }}
{{- end }}

{{- /*
A ResourceClaimTemplate cannot change, so its name has the hash of what it asks for: an upgrade
that asks for something else makes a new one, and the pod is made again on it.
*/ -}}
{{- define "vllm.claimTemplateName" -}}
{{- printf "%s-gpu-%s" .Release.Name (include "vllm.claimSpec" . | sha256sum | trunc 8) -}}
{{- end }}

{{- /* The settings of vLLM, for vllm serve and for the check before it. */ -}}
{{- define "vllm.engineEnv" -}}
# The model is in the pod: nothing is looked up on Hugging Face, and no usage statistics go
# to vLLM's makers.
- name: HF_HUB_OFFLINE
  value: "1"
- name: TRANSFORMERS_OFFLINE
  value: "1"
- name: VLLM_NO_USAGE_STATS
  value: "1"
- name: HOME
  value: /home/vllm
# The CPU image has no name for the user 2000, which Python looks for.
- name: USER
  value: vllm
{{- with .Values.extraEnv }}
{{- toYaml . | nindent 0 }}
{{- end }}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "vllm.containerSecurityContext" -}}
allowPrivilegeEscalation: false
capabilities:
  drop: [ALL]
{{- end }}

{{- /* A NetworkPolicy's peer, called with (list <project> <app>): the app's pods there, or all without one. */ -}}
{{- define "vllm.peer" -}}
namespaceSelector:
  matchLabels:
    kubernetes.io/metadata.name: {{ index . 0 }}
{{- with index . 1 }}
podSelector:
  matchLabels:
    app.kubernetes.io/name: {{ . }}
{{- end }}
{{- end }}
