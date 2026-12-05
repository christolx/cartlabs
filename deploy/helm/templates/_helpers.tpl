{{- define "cartlabs.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "cartlabs.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- $name := include "cartlabs.name" . -}}
{{- if contains $name .Release.Name -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- define "cartlabs.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | quote }}
app.kubernetes.io/name: {{ include "cartlabs.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/part-of: cartlabs
{{- end -}}

{{- define "cartlabs.selectorLabels" -}}
app.kubernetes.io/name: {{ include "cartlabs.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "cartlabs.serviceAccountName" -}}
{{- if .Values.serviceAccount.create -}}
{{- default (include "cartlabs.fullname" .) .Values.serviceAccount.name -}}
{{- else -}}
{{- default "default" .Values.serviceAccount.name -}}
{{- end -}}
{{- end -}}

{{- define "cartlabs.image" -}}
{{- $root := index . 0 -}}
{{- $repository := index . 1 -}}
{{- if $root.Values.global.imageRegistry -}}
{{- printf "%s/%s:%s" ($root.Values.global.imageRegistry | trimSuffix "/") $repository $root.Values.global.imageTag -}}
{{- else -}}
{{- printf "%s:%s" $repository $root.Values.global.imageTag -}}
{{- end -}}
{{- end -}}

{{- define "cartlabs.otlpTraceEndpoint" -}}
{{- if .Values.observability.enabled -}}
{{- printf "http://%s-tempo:4318/v1/traces" (include "cartlabs.fullname" .) -}}
{{- else -}}
{{- .Values.observability.otlpTraceEndpoint -}}
{{- end -}}
{{- end -}}

{{- define "cartlabs.componentLabels" -}}
{{ include "cartlabs.selectorLabels" .root }}
app.kubernetes.io/component: {{ .component }}
{{- end -}}

{{/*
Lifecycle hook annotations for one-shot Jobs/Pods.
Args: dict root, helm (helm.sh/hook list), weight (Helm hook weight),
argo (Argo CD hook phase), wave (Argo CD sync wave).
hooks.mode=helm keeps Helm install/upgrade semantics (helm, make k3s-e2e).
hooks.mode=argocd emits Argo CD hooks; Argo cannot tell install from upgrade,
so mapped Helm hooks would run twice or in the wrong phase.
*/}}
{{- define "cartlabs.hookAnnotations" -}}
{{- if eq .root.Values.hooks.mode "argocd" -}}
argocd.argoproj.io/hook: {{ .argo }}
argocd.argoproj.io/sync-wave: {{ .wave | quote }}
argocd.argoproj.io/hook-delete-policy: BeforeHookCreation
{{- else -}}
helm.sh/hook: {{ .helm }}
helm.sh/hook-weight: {{ .weight | quote }}
helm.sh/hook-delete-policy: before-hook-creation,hook-succeeded
{{- end -}}
{{- end -}}

{{/*
Argo CD sync wave: data stores -1, migrations 0, apps 1. Ignored by Helm.
*/}}
{{- define "cartlabs.syncWave" -}}
argocd.argoproj.io/sync-wave: {{ . | quote }}
{{- end -}}

{{/* Hardened container securityContext shared by every container. */}}
{{- define "cartlabs.containerSecurityContext" -}}
allowPrivilegeEscalation: false
capabilities: { drop: ["ALL"] }
readOnlyRootFilesystem: true
{{- end -}}

{{/* Pod-level identity, non-root security context and pull secrets for app workloads. */}}
{{- define "cartlabs.podSecurity" -}}
serviceAccountName: {{ include "cartlabs.serviceAccountName" . }}
automountServiceAccountToken: false
securityContext:
  runAsNonRoot: true
  runAsUser: 100
  runAsGroup: 101
  fsGroup: 101
  seccompProfile: { type: RuntimeDefault }
{{- with .Values.global.imagePullSecrets }}
imagePullSecrets: {{ toYaml . | nindent 2 }}
{{- end }}
{{- end -}}

{{/* Init container that blocks until the PostgreSQL URL in env var .urlVar accepts connections. */}}
{{- define "cartlabs.waitForPostgres" -}}
- name: wait-postgresql
  image: {{ .root.Values.postgresql.image }}
  command: ["sh", "-ec", "until pg_isready -d \"${{ .urlVar }}\"; do sleep 2; done"]
  envFrom:
    - secretRef: { name: {{ .root.Values.global.existingSecret }} }
  securityContext: {{- include "cartlabs.containerSecurityContext" . | nindent 4 }}
{{- end -}}
