#!/usr/bin/env bash
set -euo pipefail
: "${RUNNER_TEMP:?requires a disposable Actions runner}"
[[ "${RUNNER_ENVIRONMENT:-}" == github-hosted ]]
umask 077
dir=$(mktemp -d "$RUNNER_TEMP/kafka-tls.XXXXXXXX")
mkdir "$dir/broker"
(
  cd "$dir"
  openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=fixture-ca -keyout ca.key -out ca.pem
  for name in server client; do
    openssl req -newkey rsa:2048 -nodes -subj "/CN=fixture-$name" -keyout "$name.key" -out "$name.csr"
    echo "extendedKeyUsage=${name}Auth" > "$name.ext"
    if [[ "$name" == server ]]; then echo 'subjectAltName=IP:127.0.0.1' >> "$name.ext"; fi
    openssl x509 -req -in "$name.csr" -CA ca.pem -CAkey ca.key -CAcreateserial -days 1 -extfile "$name.ext" -out "$name.pem"
  done
  openssl pkcs12 -export -in server.pem -inkey server.key -certfile ca.pem -out broker/server.p12 -passout pass:fixture
  keytool -importcert -noprompt -alias fixture -file ca.pem -keystore broker/trust.p12 -storetype PKCS12 -storepass fixture
  cat > broker/server.properties <<'PROPS'
node.id=1
process.roles=broker,controller
controller.quorum.voters=1@localhost:9093
controller.listener.names=CONTROLLER
listeners=INTERNAL://:9092,CONTROLLER://:9093,EXTERNAL://:9094,MUTUAL://:9095
advertised.listeners=INTERNAL://localhost:9092,EXTERNAL://127.0.0.1:9094,MUTUAL://127.0.0.1:9095
listener.security.protocol.map=INTERNAL:PLAINTEXT,CONTROLLER:PLAINTEXT,EXTERNAL:SSL,MUTUAL:SSL
inter.broker.listener.name=INTERNAL
ssl.keystore.type=PKCS12
ssl.keystore.location=/fixture/server.p12
ssl.keystore.password=fixture
ssl.key.password=fixture
ssl.truststore.type=PKCS12
ssl.truststore.location=/fixture/trust.p12
ssl.truststore.password=fixture
listener.name.mutual.ssl.client.auth=required
auto.create.topics.enable=false
offsets.topic.replication.factor=1
group.initial.rebalance.delay.ms=0
log.dirs=/tmp/drill-log
PROPS
)
broker=$(docker run -d -e LOG_DIR=/tmp/kafka-logs -e KAFKA_HEAP_OPTS="-Xms256m -Xmx512m" --user "$(id -u):$(id -g)" --entrypoint /bin/bash \
  -v "$dir/broker:/fixture:ro" -p 127.0.0.1:9094:9094 -p 127.0.0.1:9095:9095 \
  apache/kafka@sha256:77e3df9054047a88b520d0cc46e16696d3b22022e1d580aeccd2632df6532837 \
  -ec 'cd /opt/kafka/bin
  ./kafka-storage.sh format -t "$(./kafka-storage.sh random-uuid)" -c /fixture/server.properties
  exec ./kafka-server-start.sh /fixture/server.properties')
cleanup() {
  if [[ "$?" != 0 ]]; then
    docker logs --tail 80 "$broker" 2>&1 | grep -Ei 'error|exception|fatal|denied|caused by' | tail -20 || true
  fi
  docker rm -f "$broker" >/dev/null
}
trap cleanup EXIT
# Wait for the broker to finish formatting storage and start the internal listener.
for _ in {1..60}; do
  [[ $(docker inspect --format '{{.State.Running}}' "$broker") == true ]] || exit 1
  if docker exec "$broker" /bin/bash -c 'exec 3<>/dev/tcp/127.0.0.1/9092' 2>/dev/null; then break; fi
  sleep 1
done
for topic in order-tls shipping-tls order-mtls shipping-mtls order.events.v3; do
  docker exec "$broker" /opt/kafka/bin/kafka-topics.sh --bootstrap-server localhost:9092 --create --topic "$topic" --partitions 1 --replication-factor 1
done

export APP_MODE=sandbox ORDER_AUTH_MODE=sandbox DATABASE_URL=fixture REDIS_ADDR=fixture DEPENDENCY_URL=fixture
export ORDER_INTERNAL_TOKEN=order-fixture-internal ORDER_JWT_SECRET=fixture-only-long-enough-for-order-tests
export CALLBACK_SECRET=fixture-callback-only-for-order-tests PAYMENT_RECEIVER=fixture
export SHIPPING_ENV=local SHIPPING_INTERNAL_TOKEN=fixture-only-long-enough-for-shipping SHIPPING_FAKE_WEBHOOK_SECRET=fixture
export ORDER_KAFKA_TLS_ENABLED=true SHIPPING_KAFKA_TLS_ENABLED=true
export ORDER_KAFKA_CA_FILE="$dir/ca.pem" SHIPPING_KAFKA_CA_FILE="$dir/ca.pem"
for mode in tls mtls; do
  export DRILL_MODE="$mode"
  port=9094
  if [[ "$mode" == mtls ]]; then
    port=9095
    export ORDER_KAFKA_CERT_FILE="$dir/client.pem" SHIPPING_KAFKA_CERT_FILE="$dir/client.pem"
    export ORDER_KAFKA_KEY_FILE="$dir/client.key" SHIPPING_KAFKA_KEY_FILE="$dir/client.key"
  fi
  export KAFKA_BROKERS="127.0.0.1:$port" SHIPPING_KAFKA_BROKERS="127.0.0.1:$port"
  export FULFILLMENT_KAFKA_TLS_ENABLED=true FULFILLMENT_KAFKA_BROKERS="$KAFKA_BROKERS"
  export FULFILLMENT_KAFKA_CA_FILE="$dir/ca.pem"
  export FULFILLMENT_KAFKA_CERT_FILE="${ORDER_KAFKA_CERT_FILE:-}" FULFILLMENT_KAFKA_KEY_FILE="${ORDER_KAFKA_KEY_FILE:-}"
  echo "Testing $mode"
  (cd services/fulfillment-service && go test -tags kafkatls -count=1 -v -run '^TestFulfillmentKafkaTLSRoundTrip$' ./internal/worker) | tee "$dir/fulfillment.log"
  grep -q '^--- PASS: TestFulfillmentKafkaTLSRoundTrip ' "$dir/fulfillment.log"
  (cd services/order-service && go test -tags kafkatls -count=1 -v -run '^TestOrderKafkaTLSRoundTrip$' ./internal/app) | tee "$dir/order.log"
  grep -q '^--- PASS: TestOrderKafkaTLSRoundTrip ' "$dir/order.log"
  (cd services/shipping-service && go test -tags kafkatls -count=1 -v -run '^TestShippingKafkaTLSRoundTrip$' ./internal/worker) | tee "$dir/shipping.log"
  grep -q '^--- PASS: TestShippingKafkaTLSRoundTrip ' "$dir/shipping.log"
done
