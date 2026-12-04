package com.hvduong.marketing;

import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.time.OffsetDateTime;
import java.time.format.DateTimeParseException;
import java.util.UUID;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Bean;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.kafka.annotation.KafkaListener;
import org.springframework.kafka.listener.DefaultErrorHandler;
import org.springframework.stereotype.Component;
import org.springframework.util.backoff.FixedBackOff;

@Component
@ConditionalOnProperty(name = "marketing.order-attribution-enabled", havingValue = "true")
class CampaignPaidOrders {
    private static final Logger log = LoggerFactory.getLogger(CampaignPaidOrders.class);
    private final JdbcClient jdbc;
    private final ObjectMapper json;

    CampaignPaidOrders(JdbcClient jdbc, ObjectMapper json) {
        this.jdbc = jdbc;
        this.json = json;
    }

    @Bean
    DefaultErrorHandler campaignPaidOrderErrors() {
        return new DefaultErrorHandler(new FixedBackOff(5000, FixedBackOff.UNLIMITED_ATTEMPTS));
    }

    @KafkaListener(topics = "order.marketing.events.v1", groupId = "marketing-paid-orders-v1",
            properties = {"auto.offset.reset=earliest", "enable.auto.commit=false"})
    void consume(String message) {
        UUID orderId;
        UUID campaignId;
        OffsetDateTime occurredAt;
        JsonNode data;
        String type;
        try {
            var event = json.readTree(message);
            if (event == null || !"1.0".equals(event.path("specversion").asText())
                    || !"https://omama.vn/services/order-service".equals(event.path("source").asText())) {
                log.warn("Ignored unexpected campaign payment event");
                return;
            }
            data = event.path("data");
            type = event.path("type").asText();
            orderId = UUID.fromString(data.path("order_id").asText());
            campaignId = UUID.fromString(data.path("campaign_id").asText());
            occurredAt = OffsetDateTime.parse(event.path("time").asText());
            if (!("order:" + orderId).equals(event.path("subject").asText())) {
                log.warn("Ignored campaign payment event with invalid subject");
                return;
            }
        } catch (JsonProcessingException | IllegalArgumentException | DateTimeParseException error) {
            log.warn("Ignored malformed campaign payment event");
            return;
        }
        switch (type) {
            case "vn.omama.order.campaign_paid.v1" -> recordPaidOrder(orderId, campaignId, occurredAt);
            case "vn.omama.order.campaign_payment_balance.v1" -> recordBalance(orderId, campaignId, data);
            default -> log.warn("Ignored unexpected campaign payment event type");
        }
    }

    private void recordPaidOrder(UUID orderId, UUID campaignId, OffsetDateTime paidAt) {
        jdbc.sql("""
                INSERT INTO campaign_paid_orders (order_id, campaign_id, paid_at)
                VALUES (:order, :campaign, :paidAt)
                ON CONFLICT (order_id) DO NOTHING
                """).param("order", orderId).param("campaign", campaignId).param("paidAt", paidAt).update();
    }

    private void recordBalance(UUID orderId, UUID campaignId, JsonNode data) {
        long version = integer(data.path("version"));
        long paid = integer(data.path("paid_amount"));
        long refunded = integer(data.path("refunded_amount"));
        if (!"VND".equals(data.path("currency").asText()) || version < 1 || paid < 1
                || refunded < 0 || refunded > paid || paid > 9_007_199_254_740_991L) {
            log.warn("Ignored malformed campaign payment balance");
            return;
        }
        jdbc.sql("""
                INSERT INTO campaign_payment_balances (order_id, campaign_id, source_version, paid_amount, refunded_amount)
                VALUES (:order, :campaign, :version, :paid, :refunded)
                ON CONFLICT (order_id) DO UPDATE SET
                    source_version = EXCLUDED.source_version,
                    paid_amount = EXCLUDED.paid_amount,
                    refunded_amount = EXCLUDED.refunded_amount
                WHERE campaign_payment_balances.campaign_id = EXCLUDED.campaign_id
                  AND campaign_payment_balances.source_version < EXCLUDED.source_version
                """).param("order", orderId).param("campaign", campaignId).param("version", version)
                .param("paid", paid).param("refunded", refunded).update();
    }

    private static long integer(JsonNode value) {
        return value.isIntegralNumber() && value.canConvertToLong() ? value.longValue() : -1;
    }
}
