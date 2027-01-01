sql() { in_pod postgresql-0 env PGPASSWORD="$(secret postgresql password)" psql -h postgresql -U app -d app -v ON_ERROR_STOP=1 -Atc "$1"; }
retry sql 'SELECT 1'
sql "SELECT 'rows=' || count(*) FROM kept WHERE word = md5(n::text)" | expect rows=10000
sql "CREATE TABLE new_$PHASE (n int); INSERT INTO new_$PHASE VALUES (1); SELECT 'new=' || count(*) FROM new_$PHASE" | expect new=1
if in_pod postgresql-0 env PGPASSWORD=wrong psql -h postgresql -U app -d app -c 'SELECT 1' 2>/dev/null; then
  echo "a wrong password was let in" >&2
  exit 1
fi
