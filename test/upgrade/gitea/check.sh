up http://gitea-http:3000/api/healthz
name=$(secret gitea-admin username)
user=$name:$(secret gitea-admin password)
web=http://gitea-http:3000
probe curl -fsS "$web/api/healthz" | tr -d ' \n' | expect '"status":"pass"'
probe curl -fsS "$web/api/v1/version" | expect "\"$APP_VERSION\""
probe curl -fsS -u "$user" "$web/api/v1/repos/$name/try/raw/kept.txt" | expect 'kept by the upgrade'
probe curl -fsS -u "$user" "$web/api/v1/repos/$name/try/issues" | expect 'An issue that stays'
# What git clone asks first.
probe curl -fsS -u "$user" "$web/$name/try.git/info/refs?service=git-upload-pack" | tr -d '\0' | expect 'refs/heads/main'
# A push writes to the volume and to the database.
probe curl -fsS -u "$user" -H 'Content-Type: application/json' "$web/api/v1/repos/$name/try/contents/$PHASE.txt" \
  -d '{"message":"another file","content":"bmV3"}' | expect "\"$PHASE.txt\""
# A private repository is nobody else's.
probe curl -s -o /dev/null -w '%{http_code}' "$web/api/v1/repos/$name/try" | expect 404
