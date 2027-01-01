file="/models/$MODEL_ID/$MODEL_FILE"
want="$MODEL_ID@$MODEL_REVISION $MODEL_SHA256"
mkdir -p "$(dirname "$file")"
# Of several pods with one volume one downloads, and the others wait.
exec 9>"$file.lock"
flock -n 9 || { echo "waiting for the pod that downloads $MODEL_FILE"; flock 9 || echo "the volume has no locks: going on without"; }
if [ -f "$file" ] && [ "$(cat "$file.downloaded" 2>/dev/null)" = "$want" ]; then
  echo "$MODEL_FILE is on the volume"
  exit 0
fi
url="$HF_ENDPOINT/$MODEL_ID/resolve/$MODEL_REVISION/$MODEL_FILE"
# What is there of another revision is no beginning of this one.
part="$file.$(printf %s "$want" | sha256sum | cut -c1-12).part"
get() {
  if [ -n "${HF_TOKEN:-}" ]; then
    # By a file, so that the token is in no list of processes.
    curl -fsSL --retry 5 --retry-connrefused -H @<(printf 'Authorization: Bearer %s' "$HF_TOKEN") "$@"
  else
    curl -fsSL --retry 5 --retry-connrefused "$@"
  fi
}
if [ -n "$PROGRESS" ]; then
  total=$(get -I "$url" | tr -d '\r' | sed -n 's/^[Cc]ontent-[Ll]ength: *//p' | tail -1) || total=
  while [ -n "$total" ] && sleep 3; do
    echo "downloaded $(stat -c %s "$part" 2>/dev/null || echo 0) of $total bytes"
  done &
  trap 'kill %1 2>/dev/null || true' EXIT
fi
sum() { sha256sum "$part" 2>/dev/null | cut -d' ' -f1; }
# A pod that ended right after the last byte leaves the whole file here, of which there is nothing more to ask for.
if [ -z "$MODEL_SHA256" ] || [ "$(sum)" != "$MODEL_SHA256" ]; then
  get -C - -o "$part" "$url"
fi
if [ -n "$MODEL_SHA256" ] && [ "$(sum)" != "$MODEL_SHA256" ]; then
  rm -f "$part"
  echo "$url is not the file with the sum $MODEL_SHA256" | tee /dev/termination-log
  exit 1
fi
mv "$part" "$file"
echo "$want" > "$file.downloaded"
echo "downloaded $MODEL_FILE"
