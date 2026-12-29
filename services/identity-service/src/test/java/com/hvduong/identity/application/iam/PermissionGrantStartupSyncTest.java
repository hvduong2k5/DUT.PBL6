package com.hvduong.identity.application.iam;

import static org.mockito.Mockito.doThrow;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.test.util.ReflectionTestUtils;

@ExtendWith(MockitoExtension.class)
class PermissionGrantStartupSyncTest {

    @Mock
    private PermissionSyncService permissionSyncService;

    private PermissionGrantStartupSync startupSync(boolean enabled) {
        var sync = new PermissionGrantStartupSync(permissionSyncService);
        ReflectionTestUtils.setField(sync, "startupEnabled", enabled);
        return sync;
    }

    @Test
    void resyncsActiveEmployeesOnStartupWhenEnabled() {
        when(permissionSyncService.syncAllActiveEmployees()).thenReturn(3);

        startupSync(true).resyncPermissionGrantsOnStartup();

        verify(permissionSyncService).syncAllActiveEmployees();
    }

    @Test
    void skipsStartupResyncWhenDisabled() {
        startupSync(false).resyncPermissionGrantsOnStartup();

        verify(permissionSyncService, never()).syncAllActiveEmployees();
    }

    @Test
    void startupResyncFailureNeverBlocksStartup() {
        doThrow(new RuntimeException("keycloak unavailable"))
                .when(permissionSyncService).syncAllActiveEmployees();

        startupSync(true).resyncPermissionGrantsOnStartup();
    }
}
