# Runs inside the Splunk pod. Reads MCP_PW and NOMCP_PW from stdin lines 1-2. Prints statuses only.
set -u; read -r MCP_PW; read -r NOMCP_PW
umask 077; T=/tmp/mpr196; rm -rf $T; mkdir -p $T
printf 'machine localhost login admin password %s\n' "$(cat /mnt/splunk-secrets/password)" > $T/admin.netrc
A="curl -sk --netrc-file $T/admin.netrc -o $T/out -w %{http_code}"
st() { echo "$1: HTTP $2"; }
st "token auth enable" $($A -X POST https://localhost:8089/services/admin/token-auth/tokens_auth -d disabled=false)
code=$($A https://localhost:8089/services/data/indexes/mpr196_fixture); [ "$code" = 200 ] && echo "index exists" || st "index create" $($A -X POST https://localhost:8089/services/data/indexes -d name=mpr196_fixture)
for i in 1 2 3 4 5; do printf 'ts=%s fixture=mpr196 event=%s status=ok component=agentruntime-probe\n' "$(date -u +%FT%TZ)" "$i"; done > $T/events
# Ingest the 5 fixture events only into an empty index, so a rerun (token renewal) keeps the count at 5.
n=$(curl -sk --netrc-file $T/admin.netrc https://localhost:8089/services/search/jobs/export -d output_mode=csv --data-urlencode "search=search index=mpr196_fixture earliest=0 | stats count" | tail -n 1 | tr -dc 0-9)
if [ -z "$n" ]; then
  echo "cannot count fixture events: not ingesting"
elif [ "$n" = 0 ]; then
  st "ingest 5 events" $($A -X POST "https://localhost:8089/services/receivers/simple?index=mpr196_fixture&sourcetype=mpr196:probe&source=mpr196-fixture&host=mpr196" --data-binary @$T/events)
else
  echo "fixture events already present: $n (not re-ingested)"
fi
role() { n=$1; shift; code=$($A https://localhost:8089/services/authorization/roles/$n); ep=https://localhost:8089/services/authorization/roles; [ "$code" = 200 ] && ep=$ep/$n || set -- -d name=$n "$@"; st "role $n" $($A -X POST $ep "$@" -d srchIndexesAllowed=mpr196_fixture -d srchIndexesDefault=mpr196_fixture -d srchJobsQuota=3 -d srchDiskQuota=100); }
role mpr196_mcp_reader -d capabilities=search -d capabilities=mcp_tool_execute -d capabilities=mcp_edit_tokens_own -d capabilities=edit_tokens_own -d capabilities=rest_properties_get
role mpr196_no_mcp -d capabilities=search -d capabilities=edit_tokens_own
user() { n=$1; pw=$2; r=$3; code=$($A https://localhost:8089/services/authentication/users/$n); if [ "$code" = 200 ]; then st "user $n update" $($A -X POST https://localhost:8089/services/authentication/users/$n --data-urlencode "password=$pw" -d roles=$r -d force-change-pass=0); else st "user $n create" $($A -X POST https://localhost:8089/services/authentication/users -d name=$n --data-urlencode "password=$pw" -d roles=$r -d force-change-pass=0); fi; }
user mpr196-mcp "$MCP_PW" mpr196_mcp_reader
user mpr196-nomcp "$NOMCP_PW" mpr196_no_mcp
code=$($A -X POST https://localhost:8089/services/mcp_token/key-pair -H "Content-Type: application/json" -d '{"key_size":2048}'); st "MCP key-pair" $code; [ "$code" != 201 ] && head -c 200 $T/out && echo
printf 'machine localhost login mpr196-mcp password %s\n' "$MCP_PW" > $T/user.netrc
code=$(curl -sk --netrc-file $T/user.netrc -o $T/tok.json -w %{http_code} -X POST https://localhost:8089/services/mcp_token/tokens -H "Content-Type: application/json" -d '{"expires_on":"+30d"}'); st "mint token (as mpr196-mcp)" $code
[ "$code" = 200 ] || [ "$code" = 201 ] && python3 -c 'import json,sys;t=json.load(open(sys.argv[1]))["token"];open(sys.argv[2],"w").write(t);print("token length",len(t))' $T/tok.json $T/mcp.token || head -c 300 $T/tok.json
code=$($A -X POST https://localhost:8089/services/mcp_token/tokens -H "Content-Type: application/json" -d '{"expires_on":"+30d","username":"mpr196-nomcp"}'); st "mint token for mpr196-nomcp (as admin)" $code
[ "$code" = 200 ] || [ "$code" = 201 ] && python3 -c 'import json,sys;t=json.load(open(sys.argv[1]))["token"];open(sys.argv[2],"w").write(t);print("nomcp token length",len(t))' $T/out $T/nomcp.token || head -c 300 $T/out
rm -f $T/admin.netrc $T/user.netrc $T/tok.json $T/out $T/events; ls $T
[ -s $T/mcp.token ] && [ -s $T/nomcp.token ] || { echo "token minting failed"; exit 1; }
