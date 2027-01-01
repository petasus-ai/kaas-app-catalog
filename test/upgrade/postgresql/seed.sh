sql() { in_pod postgresql-0 env PGPASSWORD="$(secret postgresql password)" psql -h postgresql -U app -d app -v ON_ERROR_STOP=1 -Atc "$1"; }
retry sql 'SELECT 1'
sql "CREATE TABLE kept AS SELECT n, md5(n::text) AS word FROM generate_series(1, 10000) n; CREATE INDEX ON kept (word)"
