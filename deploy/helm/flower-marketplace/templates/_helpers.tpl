{{- define "fm.labels" -}}
app.kubernetes.io/part-of: flower-marketplace
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}
{{- define "fm.image" -}}
{{- $g := .root.Values.global -}}
{{- if contains "/" .image -}}{{ .image }}{{- else -}}{{ $g.imageRegistry }}/{{ .image }}:{{ .tag | default $g.imageTag }}{{- end -}}
{{- end }}
{{- define "fm.ipfamily" -}}
ipFamilyPolicy: {{ .Values.global.ipFamilyPolicy }}
ipFamilies: {{ toJson .Values.global.ipFamilies }}
{{- end }}
{{- define "fm.secretEnv" -}}
{{- $s := .root.Values.secrets.name -}}
{{- range .list }}
- name: {{ . }}
  valueFrom: { secretKeyRef: { name: {{ $s }}, key: {{ . }} } }
{{- end }}
{{- range $k, $v := .map }}
- name: {{ $k }}
  valueFrom: { secretKeyRef: { name: {{ $s }}, key: {{ $v }} } }
{{- end }}
{{- end }}
{{- define "fm.podSecurity" -}}
securityContext:
  runAsNonRoot: true
  seccompProfile: { type: RuntimeDefault }
{{- end }}
{{- define "fm.containerSecurity" -}}
securityContext:
  allowPrivilegeEscalation: false
  readOnlyRootFilesystem: true
  capabilities: { drop: [ALL] }
{{- end }}
