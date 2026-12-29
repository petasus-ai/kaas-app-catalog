# vim: set filetype=sh:

# Fail fast on errors.
set -e
set -o pipefail

namespace={{ .Release.Namespace }}
release={{ .Release.Name }}
env={{ index .Values "shared-secrets" "env" }}

pushd $(mktemp -d)

# Args pattern, length
function gen_random(){
  head -c 4096 /dev/urandom | LC_CTYPE=C tr -cd $1 | head -c $2
}

# Args: length
function gen_random_base64(){
  local len="$1"
  gen_random_bytes "$len" | base64 -w0
}

# Args: length
function gen_random_bytes(){
  local len="$1"
  head -c "$len" /dev/urandom
}

# Args: yaml file, search path
function fetch_rails_value(){
  # Declared apart so yq's exit status survives. Bash clears `set -e` inside the
  # caller's $(...), so the error has to be returned explicitly.
  local value
  value=$(yq --prettyPrint --no-colors ".${2}" $1) || return 1

  # Don't return null values
  if [ "${value}" != "null" ]; then echo "${value}"; fi
}

# Args: secretname
function label_secret(){
  local secret_name=$1
{{ if not .Values.global.application.create -}}
  # Remove application labels if they exist
  kubectl --namespace=$namespace label \
    secret $secret_name $(echo '{{ include "gitlab.application.labels" . | replace ": " "=" | replace "\r\n" " " | replace "\n" " " }}' | sed -E 's/=[^ ]*/-/g')
{{ end }}
  kubectl --namespace=$namespace label \
    --overwrite \
    secret $secret_name {{ include "gitlab.standardLabels" . | replace ": " "=" | replace "\r\n" " " | replace "\n" " " }} {{ include "gitlab.commonLabels" . | replace ": " "=" | replace "\r\n" " " | replace "\n" " " }}
}

# Args: secretname, args
function generate_secret_if_needed(){
  local secret_args=( "${@:2}")
  local secret_name=$1
  local secret_json

  # Read the Secret once. An API error stops the Job; only a Secret that does not exist
  # reads as missing, so an error can never patch over an existing key.
  secret_json=$(kubectl --namespace=$namespace get secret $secret_name --ignore-not-found -o json) || return 1

  if [ -z "$secret_json" ]; then
    kubectl --namespace=$namespace create secret generic $secret_name ${secret_args[@]}
  else
    echo "secret \"$secret_name\" already exists."

    for arg in "${secret_args[@]}"; do
      local from=$(echo -n ${arg} | cut -d '=' -f1)

      if [ -z "${from##*literal*}" ]; then
        local key=$(echo -n ${arg} | cut -d '=' -f2)
        local desiredValue=$(echo -n ${arg} | cut -d '=' -f3-)

        # Read the answer as a value: `yq -e` exits 1 both for false and for an error, such
        # as an expression an older yq in a custom image does not support.
        local has_key
        has_key=$(echo "$secret_json" | KEY="$key" yq '.data // {} | has(strenv(KEY))') || return 1
        if [ "$has_key" != "true" ] && [ "$has_key" != "false" ]; then
          echo "ERROR: could not tell whether ${secret_name} holds ${key}; leaving it unchanged." >&2
          return 1
        fi

        if [ "$has_key" = "false" ]; then
          echo "key \"${key}\" does not exist. patching it in."

          if [ "${desiredValue}" != "" ]; then
            desiredValue=$(echo -n "${desiredValue}" | base64 -w 0)
          fi

          kubectl --namespace=$namespace patch secret ${secret_name} -p "{\"data\":{\"$key\":\"${desiredValue}\"}}"
        fi
      fi
    done
  fi

  label_secret $secret_name
}


{{/*
Every secret below comes from gitlab.secrets.manifest, translated by
gitlab.secrets.shell.*. To add a secret, edit the manifest, not this file.
*/}}
{{- range $secret := include "gitlab.secrets.load" . | fromYamlArray }}
{{-   if eq (first $secret.generators).type "railsSecrets" }}

# {{ $secret.comment }}
{{ include "gitlab.secrets.shell.railsSecrets" $secret }}
{{-   else }}

# {{ $secret.comment }}
{{-     include "gitlab.secrets.shell.prepare" $secret }}
generate_secret_if_needed {{ $secret.name | quote }}{{ include "gitlab.secrets.shell.args" $secret }}
{{-   end }}
{{- end }}
