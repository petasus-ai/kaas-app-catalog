api=http://litellm:4000
up $api/health/readiness
master=$(secret litellm master-key)
ask() { probe curl -sS -H "Authorization: Bearer $1" -H "Content-Type: application/json" "${@:2}"; }
ask "$master" "$api/key/info?key=sk-kept-by-the-upgrade" | tr -d ' ' | expect '"max_budget":5.0'
# The key that was there, and the app's own, reach the model.
for key in sk-kept-by-the-upgrade "$(secret litellm-api-key api-key)"; do
  answers() { ask "$key" $api/v1/chat/completions -d '{"model":"try","messages":[{"role":"user","content":"Hello"}]}' | expect 'The gateway answers.'; }
  retry answers # it reads the models of the database from time to time
done
ask "$master" $api/key/generate -d "{\"key_alias\":\"new-$PHASE\"}" | expect "new-$PHASE"
ask sk-wrong $api/v1/models -o /dev/null -w '%{http_code}' | expect 401
