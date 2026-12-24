package com.hvduong.identity.infrastructure.persistence;

import static org.assertj.core.api.Assertions.assertThat;
import static org.junit.jupiter.api.Assumptions.assumeTrue;

import java.nio.charset.StandardCharsets;
import java.sql.Connection;
import java.sql.DriverManager;
import java.sql.ResultSet;
import java.sql.Statement;
import java.util.UUID;

import org.junit.jupiter.api.Test;
import org.springframework.core.io.ClassPathResource;
import org.springframework.jdbc.datasource.init.ScriptUtils;

class SuperAdminRoleMigrationTest {

    private static final String MIGRATION = "db/migration/V48__seed_super_admin_role.sql";

    @Test
    void superAdminSeedIsPackagedAsANewMigration() throws Exception {
        String sql = new ClassPathResource(MIGRATION).getContentAsString(StandardCharsets.UTF_8);
        assertThat(sql).contains("'SUPER_ADMIN'", "is_protected", "CROSS JOIN iam_permissions",
                "INSERT INTO iam_role_permissions", "ON CONFLICT (role_id, permission_code) DO NOTHING");
        assertThat(sql).doesNotContain("INSERT INTO identity_principals", "INSERT INTO iam_role_assignments");
    }

    @Test
    void superAdminSeedIsIdempotentAndGrantsTheWholeCatalogue() throws Exception {
        String jdbcUrl = System.getenv("IDENTITY_TEST_JDBC_URL");
        assumeTrue(jdbcUrl != null && !jdbcUrl.isBlank(), "IDENTITY_TEST_JDBC_URL is required for PostgreSQL seed coverage");
        try (Connection connection = DriverManager.getConnection(jdbcUrl, System.getenv("IDENTITY_TEST_DB_USER"),
                System.getenv("IDENTITY_TEST_DB_PASSWORD"))) {
            connection.setAutoCommit(false);
            try (Statement statement = connection.createStatement()) {
                String schema = "super_admin_seed_" + UUID.randomUUID().toString().replace("-", "");
                statement.execute("CREATE SCHEMA " + schema);
                statement.execute("SET LOCAL search_path TO " + schema);
                statement.execute("CREATE TABLE iam_permissions(permission_code text PRIMARY KEY)");
                statement.execute("CREATE TABLE iam_roles(role_id uuid PRIMARY KEY, role_code text, role_name text, description text, is_protected boolean, is_enabled boolean, archived_at timestamptz)");
                statement.execute("CREATE TABLE iam_role_permissions(role_id uuid REFERENCES iam_roles, permission_code text REFERENCES iam_permissions, PRIMARY KEY(role_id,permission_code))");
                statement.execute("INSERT INTO iam_permissions VALUES ('ROLE_VIEW'),('AUDIT_VIEW'),('FUTURE_PERMISSION')");
                ScriptUtils.executeSqlScript(connection, new ClassPathResource(MIGRATION));
                ScriptUtils.executeSqlScript(connection, new ClassPathResource(MIGRATION));
                try (ResultSet rows = statement.executeQuery(
                        "SELECT count(*) FROM iam_roles WHERE role_code='SUPER_ADMIN' AND is_protected AND is_enabled")) {
                    assertThat(rows.next()).isTrue();
                    assertThat(rows.getInt(1)).isEqualTo(1);
                }
                try (ResultSet rows = statement.executeQuery("SELECT count(*) FROM iam_role_permissions")) {
                    assertThat(rows.next()).isTrue();
                    assertThat(rows.getInt(1)).isEqualTo(3);
                }
            } finally {
                connection.rollback();
            }
        }
    }
}
