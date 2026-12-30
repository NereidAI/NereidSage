{{/*
Copyright (C) 2026 NereidAI
SPDX-License-Identifier: Apache-2.0
*/}}

{{- define "nereidsage-cloud.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" | lower -}}
{{- end -}}

{{- define "nereidsage-cloud.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" | lower -}}
{{- else -}}
{{- include "nereidsage-cloud.name" . -}}
{{- end -}}
{{- end -}}

{{- define "nereidsage-cloud.labels" -}}
app.kubernetes.io/name: {{ include "nereidsage-cloud.name" . }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" | lower }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/part-of: nereidsage-cloud
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- with .Values.podLabels -}}
{{ toYaml . }}
{{- end -}}
{{- end -}}

{{- define "nereidsage-cloud.selectorLabels" -}}
app.kubernetes.io/name: {{ include "nereidsage-cloud.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "nereidsage-cloud.image" -}}
{{- $tag := .Values.image.tag | default .Chart.AppVersion -}}
{{- printf "%s/%s:%s" .Values.image.registry .Values.image.repository $tag -}}
{{- end -}}

{{- define "nereidsage-cloud.serviceAccountName" -}}
{{- if .Values.serviceAccount.create -}}
{{- default (include "nereidsage-cloud.fullname" .) .Values.serviceAccount.name -}}
{{- else -}}
{{- default "default" .Values.serviceAccount.name -}}
{{- end -}}
{{- end -}}

{{- define "nereidsage-cloud.apiSecretName" -}}
{{- if .Values.auth.managed.enabled -}}
{{- printf "%s-api" (include "nereidsage-cloud.fullname" .) -}}
{{- else -}}
{{- .Values.auth.existingSecret -}}
{{- end -}}
{{- end -}}

{{- define "nereidsage-cloud.pgFullname" -}}
{{- if .Values.postgresql.nameOverride -}}
{{- .Values.postgresql.nameOverride | trunc 63 | trimSuffix "-" | lower -}}
{{- else -}}
{{- printf "%s-pg" (include "nereidsage-cloud.fullname" .) | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}

{{- define "nereidsage-cloud.pgSecretName" -}}
{{- if .Values.postgresql.managed.enabled -}}
{{- printf "%s-pg-credentials" (include "nereidsage-cloud.fullname" .) -}}
{{- else -}}
{{- .Values.postgresql.existingSecret -}}
{{- end -}}
{{- end -}}

{{- define "nereidsage-cloud.databaseHost" -}}
{{- printf "%s-rw.%s.svc.cluster.local" (include "nereidsage-cloud.pgFullname" .) .Release.Namespace -}}
{{- end -}}
