up http://grafana/api/health
user=$(secret grafana-admin username):$(secret grafana-admin password)
probe curl -fsS -u "$user" -H 'Content-Type: application/json' http://grafana/api/datasources \
  -d '{"name":"try","type":"prometheus","url":"http://prometheus.example:9090","access":"proxy","secureJsonData":{"httpHeaderValue1":"kept"}}' | expect '"Datasource added"'
probe curl -fsS -u "$user" -H 'Content-Type: application/json' http://grafana/api/dashboards/db \
  -d '{"dashboard":{"uid":"try","title":"Kept by the upgrade","panels":[]},"overwrite":true}' | expect '"success"'
