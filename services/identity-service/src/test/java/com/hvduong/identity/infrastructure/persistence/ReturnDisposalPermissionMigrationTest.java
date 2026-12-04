package com.hvduong.identity.infrastructure.persistence;

import org.junit.jupiter.api.Test;
import java.nio.charset.StandardCharsets;
import java.sql.DriverManager;
import java.util.Objects;
import java.util.UUID;
import static org.assertj.core.api.Assertions.assertThat;
import static org.junit.jupiter.api.Assumptions.assumeTrue;

class ReturnDisposalPermissionMigrationTest {
    private static String sql(String name) throws Exception {
        try (var input = Objects.requireNonNull(ReturnDisposalPermissionMigrationTest.class.getResourceAsStream("/db/migration/" + name))) {
            return new String(input.readAllBytes(), StandardCharsets.UTF_8);
        }
    }
    @Test void addsOnlyScopedPlanningCatalogueWithoutCompletionOrAutomaticGrants() throws Exception {
        String migration = sql("V38__seed_return_disposal_planning_permissions.sql");
        assertThat(migration).contains("RETURN_GOODS_DISPOSITION_VIEW", "RETURN_GOODS_DISPOSITION_PROPOSE", "RETURN_GOODS_DISPOSITION_APPROVE", "PermissionSync", "WAREHOUSE", "ON CONFLICT");
        assertThat(migration).doesNotContain("INSERT INTO iam_roles", "INSERT INTO iam_role_permissions", "INSERT INTO iam_role_assignments", "INSERT INTO identity_principals", "UPDATE iam_permissions", "DELETE FROM", "RETURN_GOODS_DISPOSITION_COMPLETE");
    }
    @Test void postgresSeedIsRepeatableAndDoesNotExpandExistingRoleAuthority() throws Exception {
        String url = System.getenv("IDENTITY_TEST_JDBC_URL");
        assumeTrue(url != null && !url.isBlank(), "Requires disposable PostgreSQL");
        try (var connection = DriverManager.getConnection(url, System.getenv("IDENTITY_TEST_DB_USER"), System.getenv("IDENTITY_TEST_DB_PASSWORD"))) {
            connection.setAutoCommit(false);
            try (var statement = connection.createStatement()) {
                String schema = "disposal_permissions_" + UUID.randomUUID().toString().replace("-", "");
                statement.execute("CREATE SCHEMA " + schema);
                statement.execute("SET LOCAL search_path TO " + schema);
                for (String name : new String[]{"V1__create_principals_and_provisioning.sql", "V2__create_iam_role_permission_model.sql", "V9__partial_unique_role_code_on_iam_roles.sql", "V13__separate_disabled_and_archived_roles.sql", "V37__seed_return_examination_permissions.sql"}) statement.execute(sql(name));
                statement.execute("INSERT INTO iam_roles(role_id,role_code,role_name,is_enabled) VALUES ('" + UUID.randomUUID() + "','ADMIN','Existing Admin',true)");
                statement.execute("INSERT INTO iam_role_permissions(role_id,permission_code) SELECT role_id,'RETURN_GOODS_INSPECT' FROM iam_roles");
                for (int run = 0; run < 2; run++) statement.execute(sql("V38__seed_return_disposal_planning_permissions.sql"));
                try (var rows = statement.executeQuery("SELECT count(*) FROM iam_permissions WHERE resource_code='INVENTORY_RETURN_DISPOSAL' AND scope_required=true")) {
                    assertThat(rows.next()).isTrue(); assertThat(rows.getInt(1)).isEqualTo(3);
                }
                try (var rows = statement.executeQuery("SELECT count(*),count(*) FILTER (WHERE permission_code='RETURN_GOODS_INSPECT') FROM iam_role_permissions")) {
                    assertThat(rows.next()).isTrue(); assertThat(rows.getInt(1)).isEqualTo(1); assertThat(rows.getInt(2)).isEqualTo(1);
                }
                try (var rows = statement.executeQuery("SELECT count(*) FROM iam_role_assignments")) { assertThat(rows.next()).isTrue(); assertThat(rows.getInt(1)).isZero(); }
            } finally { connection.rollback(); }
        }
    }
}
