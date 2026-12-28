# Runs beside Coder, in its pod, at each start: Coder is ready, and its Service sends to it, only once it has an
# administrator, as the first visitor of a new one would be that. It ends in a wait, as a container
# has to run on.
set -u
# Process 1 ignores a signal it has no trap for.
trap 'exit 0' INT TERM
coder=http://127.0.0.1:8080

echo "waiting for Coder"
until curl -sf --max-time 10 -o /dev/null "$coder/healthz"; do sleep 2; done

# 200: Coder has a user; 404: it has none.
case "$(curl -s --max-time 30 -o /dev/null -w '%{http_code}' "$coder/api/v2/users/first")" in
  200) echo "the administrator is there" ;;
  404)
    printf '{"username":"%s","email":"%s","password":"%s","trial":false}' "$ADMIN_USERNAME" "$ADMIN_EMAIL" "$ADMIN_PASSWORD" |
      curl -sS --fail -o /dev/null --max-time 60 -H 'Content-Type: application/json' --data @- "$coder/api/v2/users/first" || exit 1
    echo "made the administrator" ;;
  *) echo "Coder does not say whether it has users"; exit 1 ;;
esac

touch /tmp/ready
sleep infinity &
wait $!
