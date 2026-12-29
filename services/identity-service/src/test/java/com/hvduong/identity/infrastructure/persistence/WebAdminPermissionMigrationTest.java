package com.hvduong.identity.infrastructure.persistence;

import static org.assertj.core.api.Assertions.assertThat;

import java.nio.charset.StandardCharsets;

import org.junit.jupiter.api.Test;
import org.springframework.core.io.ClassPathResource;

class WebAdminPermissionMigrationTest {

    private static final String MIGRATION =
            "db/migration/V52__seed_web_admin_permissions_and_repair_super_admin.sql";

    @Test
    void seedsWebAdminVocabularyAndRepairsSuperAdminGrants() throws Exception {
        String sql = new ClassPathResource(MIGRATION).getContentAsString(StandardCharsets.UTF_8);
        assertThat(sql).contains(
                "'ACCESS_REVIEW_VIEW'", "'ADMIN_DASHBOARD_VIEW'",
                "'B2B_REQUEST_VIEW'", "'B2B_QUOTE_ISSUE'",
                "'EMPLOYEE_ACCOUNT_CREATE'", "'PACKING_TASK_VIEW'",
                "'PRODUCT_VIEW'", "'PRODUCT_MANAGE'",
                "'RETURN_FINANCIAL_VIEW'", "'SHIPMENT_SENSITIVE_VIEW'",
                "CROSS JOIN iam_permissions",
                "r.role_code = 'SUPER_ADMIN'",
                "ON CONFLICT DO NOTHING",
                "ON CONFLICT (role_id, permission_code) DO NOTHING");
        assertThat(sql).doesNotContain(
                "INSERT INTO identity_principals", "INSERT INTO iam_role_assignments",
                "INSERT INTO iam_roles", "UPDATE iam_permissions", "DELETE FROM");
    }
}
