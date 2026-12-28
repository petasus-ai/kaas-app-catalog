{{- define "kubeflow-trainer.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /*
Whether this release installs Kubeflow Trainer, and JobSet: "true", or nothing where the cluster has
one of another release. A cluster takes one of each, as the webhooks, whose names are fixed, and the
CustomResourceDefinitions are the cluster's. The vendored templates ask (hack/vendor/charts/
kubeflow-trainer.patch), so the context is the subchart's, whose release is ours.
*/ -}}
{{- define "kubeflow-trainer.installsTrainer" -}}
{{- include "kubeflow-trainer.ours" (dict "release" .Release "webhook" "validator.trainer.kubeflow.org") -}}
{{- end }}

{{- define "kubeflow-trainer.installsJobSet" -}}
{{- include "kubeflow-trainer.ours" (dict "release" .Release "webhook" "jobset-validating-webhook-configuration") -}}
{{- end }}

{{- define "kubeflow-trainer.ours" -}}
{{- $there := lookup "admissionregistration.k8s.io/v1" "ValidatingWebhookConfiguration" "" .webhook -}}
{{- if not $there -}}
true
{{- else -}}
{{- $by := $there.metadata.annotations | default dict -}}
{{- if and (eq (index $by "meta.helm.sh/release-name" | default "") .release.Name) (eq (index $by "meta.helm.sh/release-namespace" | default "") .release.Namespace) -}}
true
{{- end -}}
{{- end -}}
{{- end }}

{{- /* An image of the values. */ -}}
{{- define "kubeflow-trainer.image" -}}
{{ .registry }}/{{ .repository }}:{{ .tag }}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "kubeflow-trainer.containerSecurityContext" -}}
allowPrivilegeEscalation: false
capabilities:
  drop: [ALL]
{{- end }}

{{- /* What the pods of each runtime have in common. */ -}}
{{- define "kubeflow-trainer.runtimePod" -}}
enableServiceLinks: false
securityContext:
  runAsNonRoot: true
  runAsUser: 1000
  runAsGroup: 1000
  fsGroup: 1000
  seccompProfile:
    type: RuntimeDefault
{{- end }}
