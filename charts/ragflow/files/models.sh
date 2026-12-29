#!/bin/bash
# Gives every account the chart's default models (defaultModels). RAGFlow keeps models per account, and
# its open-source build ignores the defaults of its configuration file.
#
# It sees in the database which accounts there are, and asks RAGFlow's own API for the rest, as the page
# does, with an API key of the account's that it puts into the database and takes away again at once: no
# API makes one for somebody else, and a sign-in as the administrator would end the administrator's own.
# It runs in MariaDB's image, which has the client but no curl.
set -uo pipefail

provider=VLLM # RAGFlow's name for any server with an OpenAI-compatible API.
declare -A finished=()
answer=

log() { echo "$(date -u +%FT%TZ) $*"; }

sql() { # The password is in MYSQL_PWD. The server's certificate, if it has one, is its own.
  mariadb --host="$DB_HOST" --port="$DB_PORT" --user="$DB_USER" --disable-ssl-verify-server-cert \
    --connect-timeout=10 --batch --skip-column-names "$DB_NAME" -e "$1"
}

json() { # A text as a JSON string.
  local s=${1//\\/\\\\}
  printf '"%s"' "${s//\"/\\\"}"
}

# api <key> <method> <path> [body]: the body of the answer is in $answer. True when RAGFlow says so: its
# errors come with the HTTP status 200.
api() {
  local body=${4-} fd LC_ALL=C
  answer=
  exec {fd}<>/dev/tcp/127.0.0.1/9380 || return 1
  printf '%s /api/v1%s HTTP/1.0\r\nHost: 127.0.0.1\r\nAuthorization: Bearer %s\r\nContent-Type: application/json\r\nContent-Length: %d\r\n\r\n%s' \
    "$2" "$3" "$1" "${#body}" "$body" >&"$fd"
  answer=$(timeout 60 cat <&"$fd")
  exec {fd}>&-
  answer=${answer#*$'\r\n\r\n'}
  [[ $answer =~ \"code\":0[,}] ]]
}

# give <key> <chat|embedding> <model> <base URL> <model's API key> <context length>
give() {
  local key=$1 type=$2 model=$3 instance=default-$2 body
  [ -n "$model" ] || return 0
  body="{\"instance_name\":\"$instance\",\"api_key\":$(json "$5"),\"base_url\":$(json "$4"),\"model_info\":[{\"model_name\":$(json "$model"),\"model_type\":[\"$type\"],\"max_tokens\":$6}]}"
  api "$key" GET "/providers/$provider/instances" || return 1
  if [[ $answer == *"\"instance_name\":\"$instance\""* ]]; then
    api "$key" PUT "/providers/$provider/instances/$instance" "$body" || return 1
  else
    api "$key" POST "/providers/$provider/instances" "$body" || return 1
  fi
  api "$key" GET /models/default || return 1
  # What the account's owner chose stays.
  [[ $answer == *"\"model_type\":\"$type\""* ]] && return 0
  api "$key" PATCH /models/default "{\"model_provider\":\"$provider\",\"model_instance\":\"$instance\",\"model_name\":$(json "$model"),\"model_type\":\"$type\"}"
}

account() { # account <user> <tenant>, both 32 hexadecimal digits.
  local key ok=0
  key=ragflow-$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')
  sql "INSERT INTO api_token (tenant_id, user_id, token, create_time, create_date, update_time, update_date)
    VALUES ('$2', '$1', '$key', UNIX_TIMESTAMP()*1000, NOW(), UNIX_TIMESTAMP()*1000, NOW())" || return 1
  api "$key" PUT /providers "{\"provider_name\":\"$provider\"}" &&
    give "$key" chat "$CHAT_MODEL" "$CHAT_URL" "$CHAT_KEY" "$CHAT_CONTEXT" &&
    give "$key" embedding "$EMBEDDING_MODEL" "$EMBEDDING_URL" "$EMBEDDING_KEY" "$EMBEDDING_CONTEXT" || ok=1
  sql "DELETE FROM api_token WHERE tenant_id = '$2' AND token = '$key'" || log "$1: this script's API key is still there"
  return $ok
}

trap 'exit 0' TERM INT
while true; do
  if (exec 3<>/dev/tcp/127.0.0.1/9380) 2>/dev/null; then
    # Not the administrators: the page and the API refuse them.
    while read -r user tenant; do
      [[ $user$tenant =~ ^[0-9a-f]{64}$ ]] && [ -z "${finished[$user]-}" ] || continue
      if account "$user" "$tenant"; then
        finished[$user]=1
        log "The account $user has the default models"
      else
        log "The account $user does not have the default models yet: $answer"
      fi
    done < <(sql "SELECT u.id, t.tenant_id FROM \`user\` u JOIN user_tenant t ON t.user_id = u.id AND t.role = 'owner'
      WHERE u.is_active = '1' AND COALESCE(u.is_superuser, 0) = 0")
  fi
  sleep 10 &
  wait $!
done
