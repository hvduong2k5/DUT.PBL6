package com.hvduong.identity.infrastructure.persistence;

import org.junit.jupiter.api.Test;

import java.nio.charset.StandardCharsets;
import java.sql.DriverManager;
import java.util.Objects;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;
import static org.junit.jupiter.api.Assumptions.assumeTrue;

class ReturnGoodsPermissionMigrationTest {
    private static String sql(String file) throws Exception {
        try (var stream = Objects.requireNonNull(ReturnGoodsPermissionMigrationTest.class.getResourceAsStream("/db/migration/" + file))) {
            return new String(stream.readAllBytes(), StandardCharsets.UTF_8);
        }
    }

    @Test void addsOnlyScopedCataloguePermissionsWithoutImplicitExecutionGrants() throws Exception {
        String migration = sql("V36__seed_return_goods_custody_permissions.sql");
        assertThat(migration).contains("RETURN_GOODS_VIEW", "RETURN_GOODS_RECEIVE", "ON CONFLICT", "PermissionSync", "WAREHOUSE", "true");
        assertThat(migration).doesNotContain("INSERT INTO iam_role_permissions", "INSERT INTO iam_roles", "INSERT INTO iam_role_assignments", "INSERT INTO identity_principals", "DELETE FROM", "UPDATE iam_permissions");
    }

    @Test void postgresSeedIsRepeatableAndDoesNotAssignWarehouseExecution() throws Exception {
        String url = System.getenv("IDENTITY_TEST_JDBC_URL");
        assumeTrue(url != null && !url.isBlank(), "Requires disposable PostgreSQL");
        try (var connection = DriverManager.getConnection(url, System.getenv("IDENTITY_TEST_DB_USER"),
                System.getenv("IDENTITY_TEST_DB_PASSWORD"))) {
            connection.setAutoCommit(false);
            try {
                String schema = "return_goods_seed_" + UUID.randomUUID().toString().replace("-", "");
                try (var statement = connection.createStatement()) {
                    statement.execute("CREATE SCHEMA " + schema);
                    statement.execute("SET LOCAL search_path TO " + schema);
                    for (String migration : new String[]{"V1__create_principals_and_provisioning.sql", "V2__create_iam_role_permission_model.sql", "V9__partial_unique_role_code_on_iam_roles.sql", "V13__separate_disabled_and_archived_roles.sql"}) statement.execute(sql(migration));
                    statement.execute("INSERT INTO iam_roles(role_id,role_code,role_name,is_enabled) VALUES ('" + UUID.randomUUID() + "','ADMIN','Existing Admin',true)");
                    statement.execute("INSERT INTO iam_permissions(permission_code,resource_code,action_code,risk_level,scope_required) VALUES('EXISTING_VIEW','EXISTING','VIEW','MEDIUM',true)");
                    statement.execute("INSERT INTO iam_role_permissions(role_id,permission_code) SELECT role_id,'EXISTING_VIEW' FROM iam_roles");
                    statement.execute(sql("V36__seed_return_goods_custody_permissions.sql"));
                    statement.execute(sql("V36__seed_return_goods_custody_permissions.sql"));
                    try (var rows = statement.executeQuery("SELECT count(*) FROM iam_permissions WHERE permission_code IN ('RETURN_GOODS_VIEW','RETURN_GOODS_RECEIVE') AND scope_required=true")) {
                        assertThat(rows.next()).isTrue(); assertThat(rows.getInt(1)).isEqualTo(2);
                    }
                    try (var rows = statement.executeQuery("SELECT count(*),count(*) FILTER (WHERE permission_code='EXISTING_VIEW') FROM iam_role_permissions")) {
                        assertThat(rows.next()).isTrue(); assertThat(rows.getInt(1)).isEqualTo(1); assertThat(rows.getInt(2)).isEqualTo(1);
                    }
                    try (var rows = statement.executeQuery("SELECT count(*) FROM iam_role_assignments")) {
                        assertThat(rows.next()).isTrue(); assertThat(rows.getInt(1)).isZero();
                    }
                }
            } finally { connection.rollback(); }
        }
    }
}
