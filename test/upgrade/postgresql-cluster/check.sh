primary() { kubectl get cluster.postgresql.cnpg.io postgresql-cluster -n "$NAMESPACE" -o "jsonpath={.status.currentPrimary}"; }
sql() { in_pod "$(primary)" env PGPASSWORD="$(secret postgresql-cluster password)" psql -h postgresql-cluster-rw -U app -d app -v ON_ERROR_STOP=1 -Atc "$1"; }
healthy() { [ "$(kubectl get cluster.postgresql.cnpg.io postgresql-cluster -n "$NAMESPACE" -o "jsonpath={.status.readyInstances} {.status.phase}")" = "3 Cluster in healthy state" ]; }
# Three nodes start one after the other.
for _ in 1 2 3 4; do retry healthy 2>/dev/null && break; done
healthy
retry sql 'SELECT 1'
sql "SELECT 'rows=' || count(*) FROM kept WHERE word = md5(n::text)" | expect rows=10000
# The operator puts another in the place of a primary that is lost, with all rows.
before=$(primary)
kubectl delete pod -n "$NAMESPACE" "$before" --grace-period=0 --force
other() { [ "$(primary)" != "$before" ]; }
retry other
retry sql "CREATE TABLE IF NOT EXISTS new_$PHASE (n int)"
sql "SELECT 'rows=' || count(*) FROM kept" | expect rows=10000
for _ in 1 2 3; do retry healthy 2>/dev/null && break; done
healthy
