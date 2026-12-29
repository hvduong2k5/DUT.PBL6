package com.hvduong.identity.application.audit;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.test.context.ActiveProfiles;
import org.springframework.transaction.support.TransactionTemplate;

import java.util.Map;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.catchThrowable;

@SpringBootTest(properties = "grpc.server.port=-1")
@ActiveProfiles("test")
class AuditOutboxIntegrationTest {

    @Autowired private AuditService auditService;
    @Autowired private JdbcTemplate jdbc;
    @Autowired private TransactionTemplate transactionTemplate;
    @Autowired private ObjectMapper json;

    private final UUID actor = UUID.randomUUID();

    @AfterEach
    void cleanup() {
        jdbc.update("DELETE FROM outbox_events WHERE aggregate_id=?", actor.toString());
        jdbc.update("DELETE FROM identity_audit_log WHERE actor_principal_id=?", actor);
        jdbc.update("DELETE FROM identity_principals WHERE principal_id=?", actor);
    }

    @Test
    void auditEventRollsBackWithTheBusinessTransaction() {
        insertActor();

        Throwable thrown = catchThrowable(() -> transactionTemplate.executeWithoutResult(status -> {
            auditService.recordAudit("EMPLOYEE", actor, null, "IAM_ROLE_REVOKE", "IAM_ASSIGNMENT",
                    actor.toString(), "SUCCESS", "Policy violation", "corr-rollback", null,
                    Map.of("roleId", UUID.randomUUID().toString()));
            throw new IllegalStateException("business failure after audit");
        }));

        assertThat(thrown).isInstanceOf(IllegalStateException.class);
        assertThat(count("identity_audit_log")).isZero();
        assertThat(count("outbox_events")).isZero();
    }

    @Test
    void auditEventCommitsWithTheBusinessTransaction() throws Exception {
        insertActor();

        transactionTemplate.executeWithoutResult(status -> auditService.recordAudit(
                "EMPLOYEE", actor, null, "IAM_ROLE_ASSIGN", "IAM_ASSIGNMENT", actor.toString(),
                "SUCCESS", null, "corr-commit", null,
                Map.of("targetPrincipalId", actor.toString(), "scopeType", "GLOBAL")));

        assertThat(count("identity_audit_log")).isEqualTo(1);
        Map<String, Object> outbox = jdbc.queryForMap(
                "SELECT event_type, aggregate_type, partition_key, payload::text AS payload FROM outbox_events WHERE aggregate_id=?",
                actor.toString());
        assertThat(outbox.get("event_type")).isEqualTo("vn.omama.audit.record.v1");
        assertThat(outbox.get("aggregate_type")).isEqualTo("AUDIT");
        assertThat(outbox.get("partition_key")).isEqualTo(actor.toString());

        JsonNode event = json.readTree((String) outbox.get("payload"));
        assertThat(event.path("type").asText()).isEqualTo("vn.omama.audit.record.v1");
        assertThat(event.path("data").path("entity_id").asText()).isEqualTo(actor.toString());
        assertThat(event.path("data").path("actor_id").asText()).isEqualTo(actor.toString());
        assertThat(event.path("data").path("current_entity_hash").asText()).matches("^[a-fA-F0-9]{64}$");
        assertThat(event.path("data").path("after_state").path("scopeType").asText()).isEqualTo("GLOBAL");
    }

    @Test
    void failedOutcomeAliasIsStoredAsFailureInsteadOfViolatingTheCheckConstraint() {
        insertActor();

        transactionTemplate.executeWithoutResult(status -> auditService.recordAudit(
                "SYSTEM", actor, null, "IAM_PERMISSION_SYNC_FAILED", "PRINCIPAL", actor.toString(),
                "FAILED", "KEYCLOAK_SYNC_FAILED", "corr-failed-outcome", null,
                Map.of("trigger", "STARTUP_RESYNC")));

        String outcome = jdbc.queryForObject(
                "SELECT outcome FROM identity_audit_log WHERE actor_principal_id=?", String.class, actor);
        assertThat(outcome).isEqualTo("FAILURE");
        assertThat(count("outbox_events")).isEqualTo(1);
    }

    private void insertActor() {
        jdbc.update("INSERT INTO identity_principals(principal_id,idp_issuer,idp_subject,principal_type,provisioning_status) VALUES(?, 'https://issuer.invalid', ?, 'EMPLOYEE', 'ACTIVE')",
                actor, actor.toString());
    }

    private int count(String table) {
        Integer value = jdbc.queryForObject(
                "SELECT count(*) FROM " + table + " WHERE " + ("outbox_events".equals(table) ? "aggregate_id" : "actor_principal_id") + "::text=?",
                Integer.class, actor.toString());
        return value == null ? 0 : value;
    }
}
