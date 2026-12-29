package com.hvduong.identity.infrastructure.persistence;

import org.junit.jupiter.api.Test;
import org.springframework.core.io.ClassPathResource;
import org.springframework.core.io.support.PathMatchingResourcePatternResolver;

import java.nio.charset.StandardCharsets;
import java.sql.Connection;
import java.sql.DriverManager;
import java.util.HashSet;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;
import static org.junit.jupiter.api.Assumptions.assumeTrue;

class CareTicketPermissionMigrationTest {
    @Test void mergedMigrationArtifactHasUniqueVersions() throws Exception {
        var versions = new HashSet<String>();
        var resources = new PathMatchingResourcePatternResolver().getResources("classpath*:db/migration/V*__*.sql");
        assertThat(resources).isNotEmpty();
        for (var resource : resources) {
            String filename = resource.getFilename();
            assertThat(filename).isNotNull();
            String version = filename.substring(1, filename.indexOf("__"));
            assertThat(versions.add(version)).as("Duplicate Flyway version in %s", filename).isTrue();
        }
        assertThat(versions).contains("29", "30", "31", "32", "38", "39", "40", "41", "42", "43");
    }
    private static String sql(String name) throws Exception {
        return new ClassPathResource("db/migration/" + name).getContentAsString(StandardCharsets.UTF_8);
    }
    private static void execute(Connection connection, String name) throws Exception {
        try (var statement = connection.createStatement()) { statement.execute(sql(name)); }
    }
    @Test void seedIsAdditiveAndDoesNotCreateAssignments() throws Exception {
        String seed = sql("V38__seed_care_ticket_permissions.sql");
        assertThat(seed).contains("ON CONFLICT", "r.is_enabled=true", "r.archived_at IS NULL");
        assertThat(seed).doesNotContain("INSERT INTO iam_role_assignments", "INSERT INTO identity_principals", "DELETE FROM", "UPDATE iam_permissions");
    }
    @Test void realPostgresSeedIsRepeatableAndOnlyGrantsActiveAdmins() throws Exception {
        String url = System.getenv("IDENTITY_TEST_JDBC_URL");
        assumeTrue(url != null && !url.isBlank(), "Set IDENTITY_TEST_JDBC_URL for migration integration tests");
        try (var connection = DriverManager.getConnection(url, System.getenv("IDENTITY_TEST_DB_USER"),
                System.getenv("IDENTITY_TEST_DB_PASSWORD"))) {
            connection.setAutoCommit(false);
            try {
                try (var statement = connection.createStatement()) {
                    String schema = "care_seed_" + UUID.randomUUID().toString().replace("-", "");
                    statement.execute("CREATE SCHEMA " + schema); statement.execute("SET LOCAL search_path TO " + schema);
                }
                for (String migration : new String[]{"V1__create_principals_and_provisioning.sql", "V2__create_iam_role_permission_model.sql", "V9__partial_unique_role_code_on_iam_roles.sql", "V13__separate_disabled_and_archived_roles.sql"}) execute(connection, migration);
                UUID active = UUID.randomUUID();
                try (var statement = connection.createStatement()) {
                    statement.execute("INSERT INTO iam_roles(role_id,role_code,role_name,is_enabled,archived_at) VALUES ('" + active + "','ADMIN','Active',true,NULL),('" + UUID.randomUUID() + "','ADMIN','Archived',false,now()),('" + UUID.randomUUID() + "','FINANCE','Other',true,NULL)");
                }
                execute(connection, "V38__seed_care_ticket_permissions.sql"); execute(connection, "V38__seed_care_ticket_permissions.sql");
                try (var statement = connection.createStatement(); var rows = statement.executeQuery("SELECT count(*),count(*) FILTER (WHERE role_id='" + active + "') FROM iam_role_permissions WHERE permission_code LIKE 'TICKET_%'")) {
                    assertThat(rows.next()).isTrue(); assertThat(rows.getInt(1)).isEqualTo(8); assertThat(rows.getInt(2)).isEqualTo(8);
                }
                try (var statement = connection.createStatement(); var rows = statement.executeQuery("SELECT count(*) FROM iam_role_assignments")) {
                    assertThat(rows.next()).isTrue(); assertThat(rows.getInt(1)).isZero();
                }
            } finally { connection.rollback(); }
        }
    }

    @Test void returnSeedIsAdditiveAndKeepsWaiverUnassigned() throws Exception {
        String seed = sql("V39__seed_care_return_permissions.sql");
        assertThat(seed).contains("ON CONFLICT", "r.is_enabled=true", "r.archived_at IS NULL", "PermissionSync");
        assertThat(seed).doesNotContain("INSERT INTO iam_role_assignments", "INSERT INTO identity_principals", "DELETE FROM", "UPDATE iam_permissions");
        String grants = seed.substring(seed.indexOf("INSERT INTO iam_role_permissions"), seed.indexOf("-- RETURN_CASE_REFUND_WITHOUT_RETURN"));
        assertThat(grants).contains("RETURN_CASE_VIEW", "RETURN_CASE_REVIEW", "RETURN_CASE_DECIDE").doesNotContain("RETURN_CASE_REFUND_WITHOUT_RETURN");
    }

    @Test void realPostgresReturnSeedIsRepeatableAndDoesNotGrantWaiver() throws Exception {
        String url = System.getenv("IDENTITY_TEST_JDBC_URL");
        assumeTrue(url != null && !url.isBlank(), "Set IDENTITY_TEST_JDBC_URL for migration integration tests");
        try (var connection = DriverManager.getConnection(url, System.getenv("IDENTITY_TEST_DB_USER"),
                System.getenv("IDENTITY_TEST_DB_PASSWORD"))) {
            connection.setAutoCommit(false);
            try {
                try (var statement = connection.createStatement()) {
                    String schema = "care_return_seed_" + UUID.randomUUID().toString().replace("-", "");
                    statement.execute("CREATE SCHEMA " + schema); statement.execute("SET LOCAL search_path TO " + schema);
                }
                for (String migration : new String[]{"V1__create_principals_and_provisioning.sql", "V2__create_iam_role_permission_model.sql", "V9__partial_unique_role_code_on_iam_roles.sql", "V13__separate_disabled_and_archived_roles.sql"}) execute(connection, migration);
                UUID active = UUID.randomUUID();
                try (var statement = connection.createStatement()) {
                    statement.execute("INSERT INTO iam_roles(role_id,role_code,role_name,is_enabled,archived_at) VALUES ('" + active + "','ADMIN','Active',true,NULL),('" + UUID.randomUUID() + "','ADMIN','Archived',false,now()),('" + UUID.randomUUID() + "','OTHER','Other',true,NULL)");
                }
                execute(connection, "V39__seed_care_return_permissions.sql"); execute(connection, "V39__seed_care_return_permissions.sql");
                execute(connection, "V40__seed_care_return_evidence_permission.sql"); execute(connection, "V40__seed_care_return_evidence_permission.sql");
                try (var statement = connection.createStatement(); var rows = statement.executeQuery("SELECT count(*),count(*) FILTER (WHERE role_id='" + active + "') FROM iam_role_permissions WHERE permission_code='RETURN_EVIDENCE_VIEW'")) {
                    assertThat(rows.next()).isTrue(); assertThat(rows.getInt(1)).isEqualTo(1); assertThat(rows.getInt(2)).isEqualTo(1);
                }
                try (var statement = connection.createStatement(); var rows = statement.executeQuery("SELECT count(*),count(*) FILTER (WHERE role_id='" + active + "') FROM iam_role_permissions WHERE permission_code LIKE 'RETURN_CASE_%'")) {
                    assertThat(rows.next()).isTrue(); assertThat(rows.getInt(1)).isEqualTo(3); assertThat(rows.getInt(2)).isEqualTo(3);
                }
                try (var statement = connection.createStatement(); var rows = statement.executeQuery("SELECT count(*) FROM iam_permissions WHERE permission_code LIKE 'RETURN_CASE_%' AND scope_required=true")) {
                    assertThat(rows.next()).isTrue(); assertThat(rows.getInt(1)).isEqualTo(4);
                }
                try (var statement = connection.createStatement(); var rows = statement.executeQuery("SELECT count(*) FROM iam_role_assignments")) {
                    assertThat(rows.next()).isTrue(); assertThat(rows.getInt(1)).isZero();
                }
            } finally { connection.rollback(); }
        }
    }

    @Test void returnEvidenceSeedIsAdditiveAndScoped() throws Exception {
        String seed = sql("V40__seed_care_return_evidence_permission.sql");
        assertThat(seed).contains("ON CONFLICT", "r.is_enabled=true", "r.archived_at IS NULL", "PermissionSync", "'HIGH',true");
        assertThat(seed).doesNotContain("INSERT INTO iam_role_assignments", "INSERT INTO identity_principals", "DELETE FROM", "UPDATE iam_permissions");
    }
}
