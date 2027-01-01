web=http://open-webui:8080
up $web/health/db
json=(-H "Content-Type: application/json")
login=$(probe curl -fsS "${json[@]}" $web/api/v1/auths/signin -d "{\"email\":\"$(secret open-webui-admin email)\",\"password\":\"$(secret open-webui-admin password)\"}")
token=$(sed -E "s/.*\"token\": *\"([^\"]+)\".*/\1/" <<< "$login")
ask() { probe curl -fsS -H "Authorization: Bearer $token" "${json[@]}" "$@"; }
ask $web/api/v1/chats/ | expect 'A talk that stays'
ask $web/api/version | expect "\"$APP_VERSION\""
ask $web/api/v1/chats/new -d "{\"chat\":{\"title\":\"new $PHASE\",\"models\":[],\"messages\":[]}}" | expect "new $PHASE"
probe curl -fsS $web/ | expect '<title>Open WebUI'
probe curl -s -o /dev/null -w '%{http_code}' $web/api/v1/chats/ | expect 40
