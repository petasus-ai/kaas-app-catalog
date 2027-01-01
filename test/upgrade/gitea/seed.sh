up http://gitea-http:3000/api/healthz
user=$(secret gitea-admin username):$(secret gitea-admin password)
api=http://gitea-http:3000/api/v1
post() { probe curl -fsS -u "$user" -H 'Content-Type: application/json' "$api/$1" -d "$2"; }
post user/repos '{"name":"try","auto_init":true,"private":true}' | expect '"name":"try"'
post "repos/${user%%:*}/try/contents/kept.txt" "{\"message\":\"a file\",\"content\":\"$(printf 'kept by the upgrade' | base64)\"}" | expect '"kept.txt"'
post "repos/${user%%:*}/try/issues" '{"title":"An issue that stays"}' | expect 'An issue that stays'
