{{- define "solace-subscriber.fullname" -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "solace-subscriber.labels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | quote }}
{{- end -}}

{{- define "solace-subscriber.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "solace-subscriber.trustStoreSecretName" -}}
{{- if .Values.solace.trustStore.secretName -}}
{{- .Values.solace.trustStore.secretName -}}
{{- else -}}
{{- printf "%s-trust-store" (include "solace-subscriber.fullname" . | trunc 51 | trimSuffix "-") -}}
{{- end -}}
{{- end -}}
