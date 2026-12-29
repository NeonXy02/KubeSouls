{{- define "kubesouls.labels" -}}
app.kubernetes.io/name: kubesouls
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "kubesouls.tag" -}}
{{ .Values.image.tag | default .Chart.AppVersion }}
{{- end }}

{{/* Call with (list $ "server"). */}}
{{- define "kubesouls.repo" -}}
{{- $root := index . 0 -}}{{- $image := index $root.Values.image (index . 1) -}}
{{ $root.Values.image.registry }}/{{ $image.repository }}
{{- end }}

{{- define "kubesouls.image" -}}
{{- $root := index . 0 -}}{{- $image := index $root.Values.image (index . 1) -}}
{{- include "kubesouls.repo" . -}}
{{- if $image.digest }}@{{ $image.digest }}{{ else }}:{{ include "kubesouls.tag" $root }}{{ end }}
{{- end }}

{{- define "kubesouls.containerSecurity" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}

{{- define "kubesouls.podSecurity" -}}
runAsNonRoot: true
runAsUser: 65532
runAsGroup: 65532
fsGroup: 65532
fsGroupChangePolicy: OnRootMismatch
seccompProfile:
  type: RuntimeDefault
{{- end }}
