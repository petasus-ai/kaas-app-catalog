#!/bin/bash
# Makes the first administrator, whom Metabase would else let the first visitor be, and then adds
# the databases of the values that Metabase does not have. The pod gets no visitors before
# /tmp/setup-done is there.
api=http://127.0.0.1:3000/api

say() { echo "setup: $*"; }

# A text as it goes between the quotes of a JSON string.
escape() {
  local v=${1//\\/\\\\}
  printf %s "${v//\"/\\\"}"
}

# The value of a key whose value is a string, in a JSON answer.
value() { grep -o "\"$1\":\"[^\"]*\"" | head -n 1 | cut -d '"' -f 4; }

until properties=$(curl -fsS "$api/session/properties" 2>/dev/null); do sleep 3; done

account="\"email\":\"$(escape "$ADMIN_EMAIL")\",\"password\":\"$(escape "$ADMIN_PASSWORD")\""
session=
if [[ $properties == *'"has-user-setup":false'* ]]; then
  token=$(value setup-token <<<"$properties")
  site=$(escape "$SITE_NAME")
  until answer=$(curl -sS --fail-with-body -H 'Content-Type: application/json' --data-binary @- "$api/setup" <<JSON
{"token":"$token",
 "user":{"first_name":"$(escape "$ADMIN_FIRST_NAME")","last_name":"$(escape "$ADMIN_LAST_NAME")",$account,"site_name":"$site"},
 "prefs":{"site_name":"$site","allow_tracking":false}}
JSON
  ); do
    say "Metabase did not make the administrator: ${answer:0:300}"
    sleep 10
  done
  session=$(value id <<<"$answer")
  say "made the administrator"
fi
touch /tmp/setup-done

shopt -s nullglob
databases=(/etc/metabase/database-*.json)
[ ${#databases[@]} -eq 0 ] && exit 0

if [ -z "$session" ]; then
  answer=$(curl -sS -H 'Content-Type: application/json' --data-binary @- "$api/session" 2>&1 <<JSON
{"username":"$(escape "$ADMIN_EMAIL")","password":"$(escape "$ADMIN_PASSWORD")"}
JSON
  )
  session=$(value id <<<"$answer")
  if [ -z "$session" ]; then
    say "the administrator has another email or password by now: no databases to add"
    exit 0
  fi
fi

for file in "${databases[@]}"; do
  index=${file//[!0-9]/}
  name=DATABASE_${index}_NAME
  password=DATABASE_${index}_PASSWORD
  body=$(<"$file")
  body=${body/@PASSWORD@/"$(escape "${!password}")"}
  while :; do
    if answer=$(curl -fsS -H "X-Metabase-Session: $session" "$api/database" 2>&1); then
      if [[ $answer == *"\"name\":\"$(escape "${!name}")\""* ]]; then
        say "the database ${!name} is there"
        break
      fi
      if answer=$(curl -sS --fail-with-body -H "X-Metabase-Session: $session" -H 'Content-Type: application/json' \
        --data-binary @- "$api/database" <<<"$body" 2>&1); then
        say "added the database ${!name}"
        break
      fi
    fi
    # It may not have started yet. The whole answer could repeat what was sent; its message does not.
    say "the database ${!name} does not answer yet: $(value message <<<"$answer")"
    sleep 20
  done
done
curl -sS -X DELETE -H "X-Metabase-Session: $session" "$api/session" >/dev/null
