#!/bin/sh
# Run once by the Kafka operator, not by an application instance. Care never creates topics.
set -eu
: "${KAFKA_BOOTSTRAP_SERVERS:?Set Kafka bootstrap servers}"
: "${KAFKA_REPLICATION_FACTOR:?Set replication factor for this cluster}"
# kafka-topics.sh must be on PATH (Apache Kafka distribution). Keys: order_id for Care topics, case_id for Inventory topics.
for topic in care.return-holds.v1 care.return-decisions.v1 inventory.return-examinations.v1 inventory.return-dispositions.v1; do
  kafka-topics.sh --bootstrap-server "$KAFKA_BOOTSTRAP_SERVERS" --create --if-not-exists --topic "$topic" --partitions 3 --replication-factor "$KAFKA_REPLICATION_FACTOR"
done
