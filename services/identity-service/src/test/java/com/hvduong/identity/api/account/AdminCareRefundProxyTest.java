package com.hvduong.identity.api.account;

import com.hvduong.identity.api.account.impl.AdminCareApiProxyController;
import com.hvduong.identity.domain.entity.IdentityPrincipalRow;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IdentityPrincipalMapper;
import com.sun.net.httpserver.HttpServer;
import org.junit.jupiter.api.Test;
import org.springframework.mock.web.MockHttpServletRequest;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.test.util.ReflectionTestUtils;

import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicReference;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

class AdminCareRefundProxyTest {
    private final String caseID = "11111111-1111-4111-8111-111111111111";
    private final String path = "/api/v1/admin/care-returns-api/cases/" + caseID + "/refund";
    private final UUID actor = UUID.randomUUID();
    private final IdentityPrincipalMapper principals = mock(IdentityPrincipalMapper.class);
    private final AdminCareApiProxyController controller = new AdminCareApiProxyController(principals);

    private Jwt jwt(String grant) {
        return Jwt.withTokenValue("trusted-refund-token").header("alg", "RS256").issuer("https://issuer.test/realm").subject("staff")
                .claim("user_id", actor.toString()).claim("principal_type", "EMPLOYEE").claim("permission_grants", List.of(grant)).build();
    }
    private MockHttpServletRequest request() { return new MockHttpServletRequest("GET", path); }
    private void enable() {
        for (String flag : List.of("enabled", "staffReturnsEnabled", "staffRefundReadEnabled")) ReflectionTestUtils.setField(controller, flag, true);
        var row = new IdentityPrincipalRow();
        row.setPrincipalId(actor); row.setPrincipalType("EMPLOYEE"); row.setProvisioningStatus("ACTIVE");
        when(principals.findByIssuerAndSubject("https://issuer.test/realm", "staff")).thenReturn(row);
    }
    private String payload(String status) {
        return "{\"data\":{\"case_id\":\"" + caseID + "\",\"decision_id\":\"22222222-2222-4222-8222-222222222222\",\"status\":\"" + status
                + "\",\"amount_minor\":45000,\"currency\":\"VND\",\"attempts\":1,\"history\":[{\"to\":\"PENDING_APPROVAL\",\"created_at\":\"2026-01-01T00:00:00Z\"}]}}";
    }

    @Test void defaultOffAndStrictRequests() throws Exception {
        assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"), request()).getStatusCode().value()).isEqualTo(404);
        enable();
        ReflectionTestUtils.setField(controller, "staffRefundReadEnabled", false);
        assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"), request()).getStatusCode().value()).isEqualTo(404);
        ReflectionTestUtils.setField(controller, "staffRefundReadEnabled", true);
        assertThat(controller.forwardReturns(jwt("RETURN_CASE_REVIEW#GLOBAL"), request()).getStatusCode().value()).isEqualTo(403);
        var query = request(); query.setQueryString("x=1");
        assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"), query).getStatusCode().value()).isEqualTo(400);
        var post = request(); post.setMethod("POST"); post.setContent("{}".getBytes(StandardCharsets.UTF_8));
        assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"), post).getStatusCode().value()).isEqualTo(404);
    }

    @Test void relaysOnlyAClosedValidProjection() throws Exception {
        enable();
        var body = new AtomicReference<>(payload("PROCESSING"));
        var server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/api/v1/admin/returns/cases/" + caseID + "/refund", e -> {
            assertThat(e.getRequestHeaders().getFirst("Authorization")).isEqualTo("Bearer trusted-refund-token");
            assertThat(e.getRequestHeaders().getFirst("Cookie")).isNull();
            byte[] bytes = body.get().getBytes(StandardCharsets.UTF_8);
            e.getResponseHeaders().set("Content-Type", "application/json");
            e.sendResponseHeaders(200, bytes.length); e.getResponseBody().write(bytes); e.close();
        });
        server.start();
        try {
            ReflectionTestUtils.setField(controller, "upstreamUrl", "http://127.0.0.1:" + server.getAddress().getPort());
            ReflectionTestUtils.setField(controller, "allowInsecureHttp", true);
            var ok = controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"), request());
            assertThat(ok.getStatusCode().value()).isEqualTo(200);
            assertThat(ok.getHeaders().getFirst("Cache-Control")).isEqualTo("no-store");
            for (String bad : List.of(payload("UNKNOWN"), payload("FAILED").replace("\"attempts\":1", "\"attempts\":1,\"bank_account\":\"x\""),
                    payload("FAILED").replace(caseID, "66666666-6666-4666-8666-666666666666"))) {
                body.set(bad);
                assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"), request()).getStatusCode().value()).isEqualTo(502);
            }
        } finally { server.stop(0); }
    }
}
