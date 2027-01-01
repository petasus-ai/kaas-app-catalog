up http://grafana/api/health
user=$(secret grafana-admin username):$(secret grafana-admin password)
probe curl -fsS http://grafana/api/health | tr -d ' \n' | expect '"database":"ok"'
probe curl -fsS http://grafana/api/health | expect "\"$APP_VERSION\""
probe curl -fsS -u "$user" http://grafana/api/dashboards/uid/try | expect 'Kept by the upgrade'
probe curl -fsS -u "$user" http://grafana/api/datasources/name/try | expect '"httpHeaderValue1":true'
probe curl -fsS http://grafana/login | expect '<title>Grafana</title>'
# Without the password there is no way in.
probe curl -s -o /dev/null -w '%{http_code}' http://grafana/api/dashboards/uid/try | expect 401
