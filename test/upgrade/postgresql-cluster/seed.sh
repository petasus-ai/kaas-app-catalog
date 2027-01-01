primary() { kubectl get cluster.postgresql.cnpg.io postgresql-cluster -n "$NAMESPACE" -o "jsonpath={.status.currentPrimary}"; }
sql() { in_pod "$(primary)" env PGPASSWORD="$(secret postgresql-cluster password)" psql -h postgresql-cluster-rw -U app -d app -v ON_ERROR_STOP=1 -Atc "$1"; }
healthy() { [ "$(kubectl get cluster.postgresql.cnpg.io postgresql-cluster -n "$NAMESPACE" -o "jsonpath={.status.readyInstances} {.status.phase}")" = "3 Cluster in healthy state" ]; }
# Three nodes start one after the other.
for _ in 1 2 3 4; do retry healthy 2>/dev/null && break; done
healthy
retry sql 'SELECT 1'
sql "CREATE TABLE kept AS SELECT n, md5(n::text) AS word FROM generate_series(1, 10000) n"
