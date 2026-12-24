package com.hvduong.identity;

import java.sql.DriverManager;
import java.sql.Statement;
import java.nio.file.Files;
import java.nio.file.Path;
import org.flywaydb.core.Flyway;
import org.flywaydb.core.api.FlywayException;
import org.junit.jupiter.api.Test;
import static org.junit.jupiter.api.Assertions.*;

class IdentityUpgradeDrillTest {
    private static final String URL = "jdbc:postgresql://127.0.0.1:5432/identity_drill";
    private static final String USER = "fixture";
    private static final String PASSWORD = System.getenv("DRILL_PASSWORD");

    private Flyway engine(String schema, String... locations) {
        return Flyway.configure().dataSource(URL, USER, PASSWORD).schemas(schema)
                .locations(locations).load();
    }

    private int value(Statement s, String sql) throws Exception {
        try (var rows = s.executeQuery(sql)) {
            assertTrue(rows.next());
            return rows.getInt(1);
        }
    }

    private void verify(Statement s) throws Exception {
        assertEquals(-966965660, value(s, "SELECT checksum FROM flyway_schema_history WHERE version='7' AND success"));
        assertEquals(1, value(s, "SELECT count(*) FROM flyway_schema_history WHERE version='47' AND success"));
        assertEquals(1, value(s, "SELECT count(*) FROM iam_permissions WHERE permission_code='EMPLOYEE_ACCOUNT_VIEW' AND resource_code='EMPLOYEE' AND action_code='VIEW' AND risk_level='MEDIUM' AND scope_required"));
        assertEquals(1, value(s, "SELECT count(*) FROM iam_role_permissions WHERE permission_code='EMPLOYEE_ACCOUNT_VIEW'"));
        assertEquals(1, value(s, "SELECT count(*) FROM iam_role_permissions WHERE permission_code='EMPLOYEE_ACCOUNT_VIEW' AND role_id='a0000000-0000-0000-0000-000000000001'"));
    }

    @Test void freshAndUpgrade() throws Exception {
        for (String schema : new String[]{"fresh", "upgrade"}) {
            try (var db = DriverManager.getConnection(URL, USER, PASSWORD); var s = db.createStatement()) {
                if (schema.equals("upgrade")) {
                    assertEquals("46", engine(schema, "filesystem:prior").migrate().targetSchemaVersion);
                    s.execute("SET search_path TO upgrade");
                    assertEquals(0, value(s,"SELECT count(*) FROM iam_permissions WHERE permission_code='EMPLOYEE_ACCOUNT_VIEW'"));
                }
                var fw = engine(schema, "classpath:db/migration");
                var result = fw.migrate();
                assertEquals("47", result.targetSchemaVersion);
                assertEquals(schema.equals("upgrade") ? 1 : 40, result.migrationsExecuted);
                fw.validate();
                assertEquals(0, fw.migrate().migrationsExecuted);
                s.execute("SET search_path TO " + schema);
                verify(s);
                s.execute(Files.readString(Path.of("src/main/resources/db/migration/V47__seed_employee_account_view_permission.sql")));
                verify(s);
                System.out.println("PASS " + schema + " V7, V47, scoped permission, single ADMIN grant, repeated seed");
            }
        }
    }

    @Test void duplicateReviewsVersion() {
        var ex = assertThrows(FlywayException.class, () ->
                engine("collision", "classpath:db/migration", "filesystem:reviews").migrate());
        assertTrue(ex.getMessage().contains("more than one migration with version 47"), ex.getMessage());
        System.out.println("PASS reproduced Flyway duplicate V47 from Reviews");
    }
}
