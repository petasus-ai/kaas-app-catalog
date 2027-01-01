web=http://open-webui:8080
up $web/health/db
json=(-H "Content-Type: application/json")
login=$(probe curl -fsS "${json[@]}" $web/api/v1/auths/signin -d "{\"email\":\"$(secret open-webui-admin email)\",\"password\":\"$(secret open-webui-admin password)\"}")
token=$(sed -E "s/.*\"token\": *\"([^\"]+)\".*/\1/" <<< "$login")
ask() { probe curl -fsS -H "Authorization: Bearer $token" "${json[@]}" "$@"; }
ask $web/api/v1/chats/new -d '{"chat":{"title":"A talk that stays","models":["try"],"messages":[],"history":{"messages":{},"currentId":null}}}' | expect 'A talk that stays'
