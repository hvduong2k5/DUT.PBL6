package com.hvduong.identity.infrastructure.persistence.mybatis;

import static org.assertj.core.api.Assertions.assertThat;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.hvduong.identity.application.account.UserLifecycleService;
import com.hvduong.identity.application.iam.PermissionSyncService;
import com.hvduong.identity.infrastructure.keycloak.KeycloakAdminClient;
import java.util.UUID;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.test.context.ActiveProfiles;

@SpringBootTest(properties = "grpc.server.port=-1")
@ActiveProfiles("test")
class AccountLifecycleAuditIntegrationTest {
    @Autowired private UserLifecycleService accounts;
    @Autowired private JdbcTemplate jdbc;
    @Autowired private ObjectMapper json;
    @MockBean private KeycloakAdminClient keycloak;
    @MockBean private PermissionSyncService permissionSync;
    private final UUID actor = UUID.randomUUID();
    private final UUID target = UUID.randomUUID();

    @AfterEach
    void cleanup() {
        jdbc.update("DELETE FROM identity_audit_log WHERE actor_principal_id=?", actor);
        jdbc.update("DELETE FROM outbox_events WHERE aggregate_id::text=?", target.toString());
        jdbc.update("DELETE FROM identity_principals WHERE principal_id IN (?,?)", actor, target);
    }

    @Test
    void suspensionAndReactivationPersistAuditWithValidActorAndStates() throws Exception {
        for (UUID id : new UUID[]{actor, target}) {
            jdbc.update("INSERT INTO identity_principals(principal_id,idp_issuer,idp_subject,principal_type,provisioning_status) VALUES(?, 'https://issuer.invalid', ?, 'EMPLOYEE', 'ACTIVE')", id, id.toString());
        }
        accounts.suspendAccount(target, "Fixture suspension", actor);
        assertAudit("SUSPEND_ACCOUNT", "ACTIVE", "SUSPENDED");
        accounts.reactivateAccount(target, actor);
        assertAudit("REACTIVATE_ACCOUNT", "SUSPENDED", "ACTIVE");
    }

    private void assertAudit(String action, String before, String after) throws Exception {
        var row = jdbc.queryForMap("SELECT actor_kind,target_id,details::text AS details FROM identity_audit_log WHERE actor_principal_id=? AND action_code=?", actor, action);
        assertThat(row.get("actor_kind")).isEqualTo("EMPLOYEE");
        assertThat(row.get("target_id")).isEqualTo(target.toString());
        var details = json.readTree((String) row.get("details"));
        assertThat(details.path("before").path("provisioningStatus").asText()).isEqualTo(before);
        assertThat(details.path("after").path("provisioningStatus").asText()).isEqualTo(after);
    }
}
