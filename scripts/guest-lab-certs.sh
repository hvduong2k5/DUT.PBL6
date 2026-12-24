#!/usr/bin/env bash
set -euo pipefail
: "${RUNNER_TEMP:?requires a disposable Actions runner}"
[[ "${RUNNER_ENVIRONMENT:-}" == github-hosted ]]
umask 077
dir="$RUNNER_TEMP/guest-mtls"
mkdir "$dir"
mkdir "$dir/broker"
(
  cd "$dir"
  openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=fixture-ca -keyout ca.key -out ca.pem
  for name in server order shipping fulfillment; do
    openssl req -newkey rsa:2048 -nodes -subj "/CN=fixture-$name" -keyout "$name.key" -out "$name.csr"
    usage=clientAuth
    if [[ "$name" == server ]]; then usage=serverAuth; fi
    echo "extendedKeyUsage=$usage" > "$name.ext"
    if [[ "$name" == server ]]; then echo 'subjectAltName=IP:127.0.0.1,DNS:packing-broker' >> "$name.ext"; fi
    openssl x509 -req -in "$name.csr" -CA ca.pem -CAkey ca.key -CAcreateserial -days 1 -extfile "$name.ext" -out "$name.pem"
  done
  openssl pkcs12 -export -in server.pem -inkey server.key -certfile ca.pem -out broker/server.p12 -passout pass:fixture
  keytool -importcert -noprompt -alias fixture -file ca.pem -keystore broker/trust.p12 -storetype PKCS12 -storepass fixture
  cat > broker/server.properties <<'PROPS'
node.id=1
process.roles=broker,controller
controller.quorum.voters=1@localhost:9093
controller.listener.names=CONTROLLER
listeners=INTERNAL://:9092,CONTROLLER://:9093,EXTERNAL://:9094,MUTUAL://:9095,PACKING://:9096
advertised.listeners=INTERNAL://localhost:9092,EXTERNAL://127.0.0.1:PLAINPORT,MUTUAL://127.0.0.1:TLS_PORT,PACKING://packing-broker:9096
listener.security.protocol.map=INTERNAL:PLAINTEXT,CONTROLLER:PLAINTEXT,EXTERNAL:PLAINTEXT,MUTUAL:SSL,PACKING:SSL
inter.broker.listener.name=INTERNAL
ssl.keystore.type=PKCS12
ssl.keystore.location=/fixture/server.p12
ssl.keystore.password=fixture
ssl.key.password=fixture
ssl.truststore.type=PKCS12
ssl.truststore.location=/fixture/trust.p12
ssl.truststore.password=fixture
listener.name.mutual.ssl.client.auth=required
listener.name.packing.ssl.client.auth=required
transaction.state.log.replication.factor=1
transaction.state.log.min.isr=1
offsets.topic.replication.factor=1
group.initial.rebalance.delay.ms=0
log.dirs=/tmp/drill-log
PROPS
)
# Only this read-only subdirectory is mounted for the unprivileged Fulfillment container.
mkdir "$dir/packing"
cp "$dir/ca.pem" "$dir/fulfillment.pem" "$dir/fulfillment.key" "$dir/packing/"
chmod 755 "$dir/packing"
chmod 444 "$dir/packing/"*
