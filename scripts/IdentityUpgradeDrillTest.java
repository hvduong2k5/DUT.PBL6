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
        assertEquals(2, value(s, "SELECT count(*) FROM iam_role_permissions WHERE permission_code='EMPLOYEE_ACCOUNT_VIEW'"));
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
                assertEquals("48", result.targetSchemaVersion);
                assertEquals(schema.equals("upgrade") ? 2 : 41, result.migrationsExecuted);
                fw.validate();
                assertEquals(0, fw.migrate().migrationsExecuted);
                s.execute("SET search_path TO " + schema);
                verify(s);
                s.execute(Files.readString(Path.of("src/main/resources/db/migration/V47__seed_employee_account_view_permission.sql")));
                verify(s);
                System.out.println("PASS " + schema + " V7, V47, scoped permission, ADMIN and SUPER_ADMIN grants, repeated seed");
            }
        }
    }

    @Test void reviewGrantOrder() throws Exception {
        String seed = Files.readString(Path.of("reviews/V47__product_review_permissions.sql"));
        String grants = "SELECT count(*) FROM iam_role_permissions g JOIN iam_roles r USING(role_id) "
                + "WHERE g.permission_code IN ('REVIEW_VIEW','REVIEW_REPLY','REVIEW_PHOTO_MODERATE','REVIEW_MODERATE')";
        for (String schema : new String[]{"early", "late"}) {
            boolean early = schema.equals("early");
            try (var db = DriverManager.getConnection(URL, USER, PASSWORD); var s = db.createStatement()) {
                var before = Flyway.configure().dataSource(URL, USER, PASSWORD).schemas(schema)
                        .locations("classpath:db/migration").target("47").load();
                assertEquals("47", before.migrate().targetSchemaVersion);
                s.execute("SET search_path TO " + schema);
                assertEquals(0, value(s, grants));
                if (early) {
                    // Synthetic pre-existing grants only. Never register the conflicting file in Flyway.
                    s.execute(seed);
                    s.execute("INSERT INTO iam_role_permissions(role_id,permission_code) "
                            + "SELECT r.role_id,p.permission_code FROM (SELECT role_id FROM iam_roles "
                            + "WHERE role_code <> 'ADMIN' ORDER BY role_id LIMIT 3) r CROSS JOIN iam_permissions p "
                            + "WHERE p.resource_code='PRODUCT_REVIEW'");
                    assertEquals(16, value(s, grants));
                }
                var fw = engine(schema, "classpath:db/migration");
                assertEquals(1, fw.migrate().migrationsExecuted);
                fw.validate();
                s.execute(seed);
                s.execute(seed);
                verify(s);
                assertEquals(4, value(s, grants + " AND r.role_code='ADMIN'"));
                assertEquals(early ? 4 : 0, value(s, grants + " AND r.role_code='SUPER_ADMIN'"));
                assertEquals(early ? 20 : 4, value(s, grants));
                assertEquals(0, fw.migrate().migrationsExecuted);
                System.out.println("PASS " + schema + " Reviews seed, stored grants=" + value(s, grants));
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
