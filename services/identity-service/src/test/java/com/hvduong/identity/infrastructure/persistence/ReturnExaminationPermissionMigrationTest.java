package com.hvduong.identity.infrastructure.persistence;

import org.junit.jupiter.api.Test;
import java.nio.charset.StandardCharsets;
import java.sql.DriverManager;
import java.util.Objects;
import java.util.UUID;
import static org.assertj.core.api.Assertions.assertThat;
import static org.junit.jupiter.api.Assumptions.assumeTrue;

class ReturnExaminationPermissionMigrationTest {
    private static String sql(String name) throws Exception {
        try (var input = Objects.requireNonNull(ReturnExaminationPermissionMigrationTest.class.getResourceAsStream("/db/migration/" + name))) {
            return new String(input.readAllBytes(), StandardCharsets.UTF_8);
        }
    }
    @Test void addsOnlyDedicatedScopedCatalogueWithoutImplicitRolesOrGrants() throws Exception {
        String migration = sql("V37__seed_return_examination_permissions.sql");
        assertThat(migration).contains("RETURN_GOODS_INSPECTION_VIEW", "RETURN_GOODS_INSPECT", "ON CONFLICT", "PermissionSync", "WAREHOUSE", "true");
        assertThat(migration).doesNotContain("INSERT INTO iam_roles", "INSERT INTO iam_role_permissions", "INSERT INTO iam_role_assignments", "INSERT INTO identity_principals", "UPDATE iam_permissions", "DELETE FROM");
    }
    @Test void postgresSeedIsRepeatableAndDoesNotGiveReceiversReviewersOrAdminInspectionAuthority() throws Exception {
        String url = System.getenv("IDENTITY_TEST_JDBC_URL");
        assumeTrue(url != null && !url.isBlank(), "Requires disposable PostgreSQL");
        try (var connection = DriverManager.getConnection(url, System.getenv("IDENTITY_TEST_DB_USER"),
                System.getenv("IDENTITY_TEST_DB_PASSWORD"))) {
            connection.setAutoCommit(false);
            try (var statement = connection.createStatement()) {
                String schema = "examination_permissions_" + UUID.randomUUID().toString().replace("-", "");
                statement.execute("CREATE SCHEMA " + schema);
                statement.execute("SET LOCAL search_path TO " + schema);
                for (String name : new String[]{"V1__create_principals_and_provisioning.sql", "V2__create_iam_role_permission_model.sql", "V9__partial_unique_role_code_on_iam_roles.sql", "V13__separate_disabled_and_archived_roles.sql", "V36__seed_return_goods_custody_permissions.sql"}) statement.execute(sql(name));
                statement.execute("INSERT INTO iam_roles(role_id,role_code,role_name,is_enabled) VALUES ('" + UUID.randomUUID() + "','ADMIN','Existing Admin',true)");
                statement.execute("INSERT INTO iam_role_permissions(role_id,permission_code) SELECT role_id,'RETURN_GOODS_RECEIVE' FROM iam_roles");
                for (int run = 0; run < 2; run++) statement.execute(sql("V37__seed_return_examination_permissions.sql"));
                try (var rows = statement.executeQuery("SELECT count(*) FROM iam_permissions WHERE permission_code IN ('RETURN_GOODS_INSPECTION_VIEW','RETURN_GOODS_INSPECT') AND resource_code='INVENTORY_RETURN_EXAMINATION' AND scope_required=true")) {
                    assertThat(rows.next()).isTrue(); assertThat(rows.getInt(1)).isEqualTo(2);
                }
                try (var rows = statement.executeQuery("SELECT count(*),count(*) FILTER (WHERE permission_code='RETURN_GOODS_RECEIVE') FROM iam_role_permissions")) {
                    assertThat(rows.next()).isTrue(); assertThat(rows.getInt(1)).isEqualTo(1); assertThat(rows.getInt(2)).isEqualTo(1);
                }
                try (var rows = statement.executeQuery("SELECT count(*) FROM iam_role_assignments")) { assertThat(rows.next()).isTrue(); assertThat(rows.getInt(1)).isZero(); }
            } finally { connection.rollback(); }
        }
    }
}
