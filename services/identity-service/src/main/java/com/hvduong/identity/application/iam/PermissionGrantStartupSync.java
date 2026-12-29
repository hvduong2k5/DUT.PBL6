package com.hvduong.identity.application.iam;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.context.event.ApplicationReadyEvent;
import org.springframework.context.event.EventListener;
import org.springframework.stereotype.Component;

import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;

/**
 * Resyncs every active employee's Keycloak {@code permission_grants}
 * attribute once the application is ready. Flyway migrations have applied
 * by then, so permission catalogue seeds shipped with the deploy (for
 * example CUSTOMER_PROFILE_VIEW in V50, granted to ADMIN and resolved for
 * SUPER_ADMIN from the whole catalogue) reach already-existing accounts
 * without a manual per-account resync. Accounts created before such a seed
 * otherwise keep minting tokens from the stale attribute snapshot while
 * /users/me reports the new effective grants, and services that verify the
 * signed claim (profile-service admin customers) keep answering 403.
 *
 * <p>Failures never block startup: each principal sync is audited by
 * {@link PermissionSyncService} and the /users/me drift check reconciles
 * any principal this pass could not reach.</p>
 */
@Slf4j
@Component
@RequiredArgsConstructor
public class PermissionGrantStartupSync {

    private final PermissionSyncService permissionSyncService;

    @Value("${app.permission-sync.startup-enabled:true}")
    private boolean startupEnabled;

    @EventListener(ApplicationReadyEvent.class)
    public void resyncPermissionGrantsOnStartup() {
        if (!startupEnabled) {
            log.info("Startup permission grant resync disabled by configuration");
            return;
        }
        try {
            int synced = permissionSyncService.syncAllActiveEmployees();
            log.info("Startup permission grant resync finished [synced={}]", synced);
        } catch (Exception ex) {
            log.error("Startup permission grant resync failed; /users/me drift check remains as fallback", ex);
        }
    }
}
