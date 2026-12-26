package com.hvduong.identity;

import static org.junit.jupiter.api.Assertions.assertEquals;

import java.sql.DriverManager;
import java.sql.SQLException;
import java.sql.Statement;
import java.util.UUID;

import org.flywaydb.core.Flyway;

import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.condition.EnabledIfEnvironmentVariable;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.jdbc.core.JdbcTemplate;

@SpringBootTest(properties = {"grpc.server.port=-1", "app.permission-sync.startup-enabled=false"})
class InventoryWorkbenchPermissionMigrationTest {
    @Autowired private JdbcTemplate database;

    @Test void inventoryWorkbenchPermissionsExistAndRequireExplicitScope() {
        assertEquals(2, database.queryForObject("""
                SELECT count(*) FROM iam_permissions
                WHERE permission_code IN ('INVENTORY_VIEW', 'WAREHOUSE_WORKBENCH_VIEW')
                  AND scope_required = TRUE AND action_code = 'VIEW'
                """, Integer.class));
    }

    @Test
    @EnabledIfEnvironmentVariable(named = "IDENTITY_TEST_JDBC_URL", matches = ".+")
    void upgradesAnIdentityDatabaseAlreadyAtV32() throws Exception {
        String url = System.getenv("IDENTITY_TEST_JDBC_URL");
        String user = System.getenv("IDENTITY_TEST_DB_USER");
        String password = System.getenv("IDENTITY_TEST_DB_PASSWORD");
        String schema = "traceability_upgrade_" + UUID.randomUUID().toString().replace("-", "");
        var config = Flyway.configure()
                .dataSource(url, user, password)
                .schemas(schema)
                .locations("classpath:db/migration");

        try (var connection = DriverManager.getConnection(url, user, password);
             var statement = connection.createStatement()) {
            try {
                assertEquals("32", config.target("32").load().migrate().targetSchemaVersion);
                statement.execute("SET search_path TO " + schema);
                assertEquals(0, countWorkbenchPermissions(statement));
                assertEquals("44", config.target("44").load().migrate().targetSchemaVersion);
                assertEquals(2, countWorkbenchPermissions(statement));
                try (var grants = statement.executeQuery("""
                        SELECT count(*) FROM iam_role_permissions
                        WHERE permission_code IN ('INVENTORY_VIEW', 'WAREHOUSE_WORKBENCH_VIEW')
                        """)) {
                    grants.next();
                    assertEquals(0, grants.getInt(1));
                }
            } finally {
                statement.execute("DROP SCHEMA IF EXISTS " + schema + " CASCADE");
            }
        }
    }

    private int countWorkbenchPermissions(Statement statement) throws SQLException {
        try (var rows = statement.executeQuery("""
                SELECT count(*) FROM iam_permissions
                WHERE permission_code IN ('INVENTORY_VIEW', 'WAREHOUSE_WORKBENCH_VIEW')
                  AND scope_required = TRUE AND action_code = 'VIEW'
                """)) {
            rows.next();
            return rows.getInt(1);
        }
    }
}
