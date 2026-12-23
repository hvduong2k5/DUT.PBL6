package com.hvduong.marketing;

import java.util.List;
import java.util.UUID;
import java.util.concurrent.TimeUnit;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.kafka.core.KafkaTemplate;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

/**
 * Relays committed audit_outbox rows to audit.events.v1. It is disabled by
 * default because it requires a configured Kafka broker; rows stay PENDING
 * until a relay runs, never lost.
 */
@Component
@ConditionalOnProperty(name = "marketing.audit-relay-enabled", havingValue = "true")
class AuditOutboxRelay {
    private static final Logger LOG = LoggerFactory.getLogger(AuditOutboxRelay.class);

    record Message(UUID id, String topic, String key, String payload) {}

    private final JdbcClient jdbc;
    private final KafkaTemplate<String, String> kafka;

    AuditOutboxRelay(JdbcClient jdbc, KafkaTemplate<String, String> kafka) {
        this.jdbc = jdbc;
        this.kafka = kafka;
    }

    @Scheduled(fixedDelayString = "${marketing.audit-relay-poll-ms:2000}")
    public void dispatch() {
        List<Message> messages = jdbc.sql("""
                WITH candidate AS (
                    SELECT id FROM audit_outbox
                    WHERE status = 'PENDING' AND retry_at <= now()
                    ORDER BY created_at, id
                    FOR UPDATE SKIP LOCKED LIMIT 20
                )
                UPDATE audit_outbox o SET attempts = o.attempts + 1,
                    retry_at = now() + interval '60 seconds'
                FROM candidate WHERE o.id = candidate.id
                RETURNING o.id, o.topic, o.partition_key, o.payload::text
                """).query((rs, n) -> new Message(CampaignStore.uuid(rs, "id"), rs.getString("topic"),
                rs.getString("partition_key"), rs.getString("payload"))).list();
        for (Message message : messages) {
            try {
                kafka.send(message.topic(), message.key(), message.payload()).get(5, TimeUnit.SECONDS);
                jdbc.sql("""
                        UPDATE audit_outbox SET status = 'PUBLISHED', published_at = now(), last_error = ''
                        WHERE id = :id AND status = 'PENDING'
                        """).param("id", message.id()).update();
            } catch (Exception error) {
                String failure = String.valueOf(error.getMessage());
                if (failure.length() > 2000) {
                    failure = failure.substring(0, 2000);
                }
                LOG.warn("audit outbox {} delivery failed: {}", message.id(), failure);
                jdbc.sql("""
                        UPDATE audit_outbox SET
                            status = CASE WHEN attempts >= 10 THEN 'FAILED' ELSE 'PENDING' END,
                            retry_at = now() + interval '30 seconds', last_error = :error
                        WHERE id = :id AND status = 'PENDING'
                        """).param("id", message.id()).param("error", failure).update();
            }
        }
    }
}
