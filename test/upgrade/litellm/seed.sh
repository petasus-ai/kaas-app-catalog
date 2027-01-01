api=http://litellm:4000
up $api/health/readiness
master=$(secret litellm master-key)
ask() { probe curl -sS -H "Authorization: Bearer $1" -H "Content-Type: application/json" "${@:2}"; }
ask "$master" $api/key/generate -d '{"key":"sk-kept-by-the-upgrade","key_alias":"kept","max_budget":5,"models":["try"]}' | expect '"kept"'
# Its server's key is encrypted in the database, with the salt of the app's Secret.
ask "$master" $api/model/new -d '{"model_name":"try","litellm_params":{"model":"openai/try","api_key":"none","api_base":"http://nowhere.example","mock_response":"The gateway answers."}}' | expect '"try"'
