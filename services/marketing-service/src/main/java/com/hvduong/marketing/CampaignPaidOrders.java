package com.hvduong.marketing;

import com.fasterxml.jackson.core.JsonProcessingException;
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
        OffsetDateTime paidAt;
        try {
            var event = json.readTree(message);
            if (event == null || !"1.0".equals(event.path("specversion").asText())
                    || !"https://omama.vn/services/order-service".equals(event.path("source").asText())
                    || !"vn.omama.order.campaign_paid.v1".equals(event.path("type").asText())) {
                log.warn("Ignored unexpected campaign payment event");
                return;
            }
            orderId = UUID.fromString(event.path("data").path("order_id").asText());
            campaignId = UUID.fromString(event.path("data").path("campaign_id").asText());
            paidAt = OffsetDateTime.parse(event.path("time").asText());
            if (!("order:" + orderId).equals(event.path("subject").asText())) {
                log.warn("Ignored campaign payment event with invalid subject");
                return;
            }
        } catch (JsonProcessingException | IllegalArgumentException | DateTimeParseException error) {
            log.warn("Ignored malformed campaign payment event");
            return;
        }
        jdbc.sql("""
                INSERT INTO campaign_paid_orders (order_id, campaign_id, paid_at)
                VALUES (:order, :campaign, :paidAt)
                ON CONFLICT (order_id) DO NOTHING
                """).param("order", orderId).param("campaign", campaignId).param("paidAt", paidAt).update();
    }
}
