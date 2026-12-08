#!/usr/bin/env bash
set -euo pipefail

work="$(mktemp -d)"
name="mercury-mysql-tls-$$"
port=27487

cleanup() {
    local status=$?
    if (( status != 0 )); then
        docker logs --tail 50 "$name" >&2 || true
    fi
    docker rm -f "$name" >/dev/null 2>&1 || true
    rm -f "$work/ca.pem" "$work/ca.srl" "$work/ca.key" "$work/unrelated.key" \
        "$work/unrelated.pem" "$work/server.csr" "$work/server.ext" "$work/server.key" "$work/server.pem"
    rmdir "$work"
}
trap cleanup EXIT

openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj '/CN=Mercury CI MySQL CA' \
    -keyout "$work/ca.key" -out "$work/ca.pem"
openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj '/CN=Unrelated Mercury CI CA' \
    -keyout "$work/unrelated.key" -out "$work/unrelated.pem"
openssl req -newkey rsa:2048 -nodes -subj '/CN=Mercury CI MySQL' \
    -keyout "$work/server.key" -out "$work/server.csr"
printf 'subjectAltName=IP:127.0.0.1\nextendedKeyUsage=serverAuth\n' > "$work/server.ext"
openssl x509 -req -in "$work/server.csr" -CA "$work/ca.pem" -CAkey "$work/ca.key" \
    -CAcreateserial -days 2 -extfile "$work/server.ext" -out "$work/server.pem"
chmod 755 "$work"
chmod 644 "$work/ca.pem" "$work/server.pem" "$work/server.key"

docker run -d --name "$name" -p "127.0.0.1:$port:3306" \
    -e MYSQL_ROOT_PASSWORD=mercury-tls-root-test \
    -e MYSQL_DATABASE=mercury_tls -e MYSQL_USER=mercury -e MYSQL_PASSWORD=mercury-tls-test \
    -v "$work/ca.pem:/certs/ca.pem:ro" -v "$work/server.pem:/certs/server.pem:ro" \
    -v "$work/server.key:/certs/server.key:ro" mysql:8.4 \
    --ssl-ca=/certs/ca.pem --ssl-cert=/certs/server.pem --ssl-key=/certs/server.key \
    --require-secure-transport=ON >/dev/null

timeout 90 bash -c 'until docker exec -e MYSQL_PWD=mercury-tls-test "$1" mysql \
    --protocol=TCP -h 127.0.0.1 -umercury --ssl-mode=VERIFY_CA \
    --ssl-ca=/certs/ca.pem mercury_tls -e "SELECT 1" >/dev/null 2>&1; do sleep 1; done' _ "$name"

export IM_TEST_MYSQL_TLS_DSN="mercury:mercury-tls-test@tcp(127.0.0.1:$port)/mercury_tls?tls=skip-verify"
export IM_TEST_MYSQL_TLS_MISMATCH_DSN="mercury:mercury-tls-test@tcp(localhost:$port)/mercury_tls?tls=skip-verify"
export IM_TEST_MYSQL_TLS_CA_FILE="$work/ca.pem"
export IM_TEST_MYSQL_UNRELATED_CA_FILE="$work/unrelated.pem"
go test -count=1 -v -run '^TestMigrateMySQLWithPrivateCA$' ./internal/storage
