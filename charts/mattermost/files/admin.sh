# Runs in Mattermost's image before Mattermost, with the shell of database.sh: makes the first
# administrator, the team and its slash commands, those that are not there, on a server that only this
# container reaches.
set -eu
busybox() { /tools/ld.so /tools/busybox "$@"; }
read_file() { if [ -e "$1" ]; then busybox cat "$1"; fi; }

admin=$(read_file /tools/admin)
team=$(read_file /tools/team)
there=" $(read_file /tools/commands | busybox tr '\n' ' ') "
missing=""
slash() { case "$there" in *" $1 "*) ;; *) missing="$missing $1" ;; esac; }
if [ -n "${TEAM_NAME:-}" ] && [ "$team" != deleted ]; then . /setup/commands.sh; fi
if [ -n "$admin" ] && { [ -z "${TEAM_NAME:-}" ] || [ -n "$team" ]; } && [ -z "$missing" ]; then
  echo "the administrator is there"
  exit 0
fi

mattermost &
server=$!
until mmctl --local system version >/dev/null 2>&1; do
  kill -0 $server || exit 1
  busybox sleep 2
done
if [ -z "$admin" ]; then
  # The user is there without the role when an earlier try stopped between the two.
  mmctl --local user create --system-admin --email-verified --disable-welcome-email \
    --username "$ADMIN_USERNAME" --email "$ADMIN_EMAIL" --password "$ADMIN_PASSWORD" >/dev/null ||
    mmctl --local roles system-admin "$ADMIN_USERNAME"
  mmctl --local config patch /setup/config.json >/dev/null
  admin=$ADMIN_USERNAME
  echo "made the administrator"
fi
if [ -n "${TEAM_NAME:-}" ] && [ -z "$team" ]; then
  mmctl --local team create --private --name "$TEAM_NAME" --display-name "$TEAM_DISPLAY_NAME" >/dev/null
  mmctl --local team users add "$TEAM_NAME" "$admin" >/dev/null
  echo "made the team $TEAM_NAME"
fi
slash() {
  case "$missing " in *" $1 "*) ;; *) return 0 ;; esac
  mmctl --local command create "$TEAM_NAME" --creator "$admin" --trigger-word "$1" --url "$2?token=$COMMANDS_TOKEN" --post \
    --title "$3" --description "$5" --autocomplete --autocompleteHint "$4" --autocompleteDesc "$5" >/dev/null
  echo "made the command /$1"
}
if [ -n "$missing" ]; then . /setup/commands.sh; fi
kill $server
wait $server || true
