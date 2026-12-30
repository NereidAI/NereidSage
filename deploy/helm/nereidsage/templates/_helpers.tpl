{{/*
Copyright (C) 2026 NereidAI
SPDX-License-Identifier: Apache-2.0
*/}}

{{- define "nereidsage.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" | lower -}}
{{- end -}}

{{- define "nereidsage.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" | lower -}}
{{- else -}}
{{- include "nereidsage.name" . -}}
{{- end -}}
{{- end -}}

{{- define "nereidsage.labels" -}}
app.kubernetes.io/name: {{ include "nereidsage.name" . }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" | lower }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/part-of: nereidsage
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- with .Values.podLabels -}}
{{ toYaml . }}
{{- end -}}
{{- end -}}

{{- define "nereidsage.selectorLabels" -}}
app.kubernetes.io/name: {{ include "nereidsage.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "nereidsage.image" -}}
{{- $tag := .Values.image.tag | default .Chart.AppVersion -}}
{{- printf "%s/%s:%s" .Values.image.registry .Values.image.repository $tag -}}
{{- end -}}

{{- define "nereidsage.serviceAccountName" -}}
{{- if .Values.serviceAccount.create -}}
{{- default (include "nereidsage.fullname" .) .Values.serviceAccount.name -}}
{{- else -}}
{{- default "default" .Values.serviceAccount.name -}}
{{- end -}}
{{- end -}}

{{- define "nereidsage.apiSecretName" -}}
{{- if .Values.auth.managed.enabled -}}
{{- printf "%s-api" (include "nereidsage.fullname" .) -}}
{{- else -}}
{{- .Values.auth.existingSecret -}}
{{- end -}}
{{- end -}}

{{- define "nereidsage.actionSecretName" -}}
{{- if .Values.actionTokens.data -}}
{{- printf "%s-action-tokens" (include "nereidsage.fullname" .) -}}
{{- else -}}
{{- .Values.actionTokens.existingSecret -}}
{{- end -}}
{{- end -}}

{{- define "nereidsage.pgFullname" -}}
{{- printf "%s-pg" (include "nereidsage.fullname" .) | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "nereidsage.pgSecretName" -}}
{{- if .Values.postgres.managed.enabled -}}
{{- printf "%s-pg-credentials" (include "nereidsage.fullname" .) -}}
{{- else -}}
{{- .Values.postgres.existingSecret -}}
{{- end -}}
{{- end -}}

{{- define "nereidsage.databaseHost" -}}
{{- printf "%s.%s.svc.cluster.local" (include "nereidsage.pgFullname" .) .Release.Namespace -}}
{{- end -}}
