# Tries a bucket the way its users do: writes, reads, lists and deletes a small file. The first that
# fails ends it, with what the storage said and what to look at. The keys are never printed.
cd "${WORK:-/tmp}" || exit 1
file="${PREFIX}petasus-check-$(hostname)"
text="A file of the platform's check of this bucket. It can be deleted."

fail() {
  echo "The storage outside cannot be used: $*"
  exit 1
}

[ -n "$ACCESS_KEY" ] && [ -n "$SECRET_KEY" ] ||
  fail "the Secret $SECRET is not in this project, or has no accessKey and secretKey."
if [ -n "$CA_CONFIGMAP" ]; then
  [ -s /ca/ca.crt ] || fail "the ConfigMap $CA_CONFIGMAP is not in this project, or has no ca.crt."
  # Beside the public authorities, as the storage's users have them.
  cat /etc/ssl/certs/ca-certificates.crt /ca/ca.crt > ./ca.crt
  export CURL_CA_BUNDLE="$PWD/ca.crt"
fi

# s3 <what it does> <path> [curl's options]: the answer is in the file answer, its status in $status.
s3() {
  doing=$1 path=$2 try=1
  shift 2
  while :; do
    # The keys go through a file that only this user reads, not through the command line.
    (umask 077; printf 'user = "%s:%s"\n' "$(quoted "$ACCESS_KEY")" "$(quoted "$SECRET_KEY")" > keys)
    : > answer
    status=$(curl -sS --connect-timeout 6 -m 20 -K keys --aws-sigv4 "aws:amz:$REGION:s3" -o answer -w '%{http_code}' \
      "$@" "$ENDPOINT/$BUCKET$path" 2> error)
    code=$?
    # No answer, or the storage's own trouble, may pass.
    case $code:$status in
    0:5??|5:*|6:*|7:*|28:*|52:*|56:*) [ "$try" -lt 5 ] || break ;;
    *) break ;;
    esac
    try=$((try + 1))
    sleep "${WAIT:-3}"
  done
  [ "$code" = 0 ] || unreachable
}

quoted() { printf %s "$1" | sed 's/[\\"]/\\&/g'; }

unreachable() {
  case $code in
  5|6) hint="The cluster does not know the name. See the address, and the cluster's DNS." ;;
  7|28|52|56) hint="Nothing answers there. See the address, its port, and the firewalls between the cluster and it." ;;
  35) hint="See whether the address has to begin with http, not https." ;;
  60) hint="The storage's certificate is of an authority that is not known, or for another name. Give the authority's certificate in a ConfigMap." ;;
  *) hint="" ;;
  esac
  fail "$ENDPOINT cannot be reached. $(head -1 error). $hint"
}

# What the storage says, from its XML.
said() { tr -d '\n' < answer | sed -n "s/.*<$1>\([^<]*\)<.*/\1/p" | head -c 300; }

refused() {
  name=$(said Code)
  case $name:$status in
  NoSuchBucket:*) hint="Make the bucket $BUCKET, or see its name." ;;
  InvalidAccessKeyId:*) hint="The storage does not know the accessKey of the Secret $SECRET." ;;
  SignatureDoesNotMatch:*) hint="See the secretKey of the Secret $SECRET, and the region $REGION." ;;
  AuthorizationHeaderMalformed:*|PermanentRedirect:*|*:301|*:307) hint="The bucket is in another region than $REGION, or at another address." ;;
  RequestTimeTooSkewed:*) hint="The clocks of the cluster and the storage differ too much." ;;
  *:403) hint="The keys of the Secret $SECRET may not do that." ;;
  *:400) hint="See whether the address has to begin with https, and the region $REGION." ;;
  *) hint="" ;;
  esac
  words=$(said Message)
  fail "$doing answered $status${name:+ $name}. ${words:+${words%.}. }$hint"
}

echo "The bucket $BUCKET at $ENDPOINT, region $REGION:"
printf %s "$text" > file
s3 "writing a file" "/$file" -T file
[ "$status" = 200 ] || refused
s3 "reading the file" "/$file"
[ "$status" = 200 ] || refused
[ "$(cat answer)" = "$text" ] || fail "reading the file gave something else than what was written. See the address."
s3 "listing the files" "?list-type=2&max-keys=1&prefix=$(printf %s "$PREFIX" | sed 's|/|%2F|g')"
[ "$status" = 200 ] || refused
grep -q '<ListBucketResult' answer || fail "listing the files gave no list. See the address."
s3 "deleting the file" "/$file" -X DELETE
case $status in
2??) echo "Written, read, listed and deleted. It can be used." ;;
*) echo "Written, read and listed: it can be used. But deleting answered $status $(said Code): what is deleted in the app stays in the bucket, and so does the file $file." ;;
esac
