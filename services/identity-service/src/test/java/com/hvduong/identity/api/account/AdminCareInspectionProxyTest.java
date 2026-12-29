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
import java.time.Instant;
import java.util.List;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicReference;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

class AdminCareInspectionProxyTest {
    private final String caseID = "11111111-1111-4111-8111-111111111111";
    private final String decisionID = "22222222-2222-4222-8222-222222222222";
    private final String path = "/api/v1/admin/care-returns-api/cases/" + caseID + "/inspection-request";
    private final String command = "{\"decision_id\":\"" + decisionID + "\"}";
    private final String originalKey = "inspection-original-key-001";
    private final UUID actorID = UUID.randomUUID();
    private final IdentityPrincipalMapper principals = mock(IdentityPrincipalMapper.class);
    private final AdminCareApiProxyController controller = new AdminCareApiProxyController(principals);

    private Jwt token(String... grants) {
        return Jwt.withTokenValue("trusted-inspection-staff-token").header("alg", "RS256")
                .issuer("https://identity.test/realm").subject("staff")
                .claim("user_id", actorID.toString()).claim("principal_type", "EMPLOYEE")
                .claim("permission_grants", List.of(grants)).build();
    }

    private void enable() {
        ReflectionTestUtils.setField(controller, "enabled", true);
        ReflectionTestUtils.setField(controller, "staffReturnsEnabled", true);
        ReflectionTestUtils.setField(controller, "staffInspectionRequestsEnabled", true);
        ReflectionTestUtils.setField(controller, "upstreamUrl", "https://care.internal");
        var row = new IdentityPrincipalRow();
        row.setPrincipalId(actorID); row.setPrincipalType("EMPLOYEE"); row.setProvisioningStatus("ACTIVE");
        when(principals.findByIssuerAndSubject("https://identity.test/realm", "staff")).thenReturn(row);
    }

    private MockHttpServletRequest request(String body) {
        var request = new MockHttpServletRequest(body == null ? "GET" : "POST", path);
        if (body != null) {
            request.setContentType("application/json"); request.addHeader("Idempotency-Key", originalKey);
            request.setContent(body.getBytes(StandardCharsets.UTF_8));
        }
        return request;
    }

    private String receipt() {
        return """
                {"data":{"contract_version":"inventory-return-inspection-receipt.v1",
                "request_id":"66666666-6666-4666-8666-666666666666",
                "case_id":"%s","decision_id":"%s","decision_version":1,
                "order_id":"33333333-3333-4333-8333-333333333333",
                "reverse_shipment_id":"44444444-4444-4444-8444-444444444444",
                "scope_hash":"%s","status":"REQUESTED","revision":1,"created_at":"2026-01-01T00:00:00Z"}}
                """.formatted(caseID, decisionID, "a".repeat(64));
    }

    @Test void requiresIndependentGatesActiveEmployeeAndExactGlobalPermissions() throws Exception {
        var reviewer = token("RETURN_CASE_VIEW#GLOBAL", "RETURN_CASE_REVIEW#GLOBAL");
        assertThat(controller.forwardReturns(reviewer, request(null)).getStatusCode().value()).isEqualTo(404);
        enable();
        for (String field : List.of("enabled", "staffReturnsEnabled", "staffInspectionRequestsEnabled")) {
            ReflectionTestUtils.setField(controller, field, false);
            assertThat(controller.forwardReturns(reviewer, request(null)).getStatusCode().value()).isEqualTo(404);
            ReflectionTestUtils.setField(controller, field, true);
        }
        assertThat(controller.forwardReturns(null, request(null)).getStatusCode().value()).isEqualTo(401);
        for (String grant : List.of("ROLE_ADMIN", "RETURN_CASE_VIEW", "RETURN_CASE_VIEW#WAREHOUSE#WH1", "RETURN_CASE_REVIEW#GLOBAL"))
            assertThat(controller.forwardReturns(token(grant), request(null)).getStatusCode().value()).isEqualTo(403);
        for (String grant : List.of("RETURN_CASE_DECIDE#GLOBAL", "RETURN_CASE_REVIEW#BRANCH#BR-01", "ROLE_ADMIN"))
            assertThat(controller.forwardReturns(token("RETURN_CASE_VIEW#GLOBAL", grant), request(command)).getStatusCode().value()).isEqualTo(403);
        var row = new IdentityPrincipalRow(); row.setPrincipalId(actorID); row.setPrincipalType("CUSTOMER"); row.setProvisioningStatus("ACTIVE");
        when(principals.findByIssuerAndSubject("https://identity.test/realm", "staff")).thenReturn(row);
        assertThat(controller.forwardReturns(reviewer, request(null)).getStatusCode().value()).isEqualTo(403);
        row.setPrincipalType("EMPLOYEE"); row.setProvisioningStatus("SUSPENDED");
        assertThat(controller.forwardReturns(reviewer, request(null)).getStatusCode().value()).isEqualTo(403);
        row.setProvisioningStatus("ACTIVE"); row.setPrincipalId(UUID.randomUUID());
        assertThat(controller.forwardReturns(reviewer, request(null)).getStatusCode().value()).isEqualTo(403);
    }

    @Test void rejectsForgedAmbiguousOversizedOrUnscopedCommandsBeforeNetworkAccess() throws Exception {
        enable(); var jwt = token("RETURN_CASE_VIEW#GLOBAL", "RETURN_CASE_REVIEW#GLOBAL");
        for (String body : List.of("{}", "null", "[]", command + " {}", command.replace("decision_id", "actor_id"),
                command.replace(decisionID, "00000000-0000-0000-0000-000000000000"),
                command.replace("}", ",\"decision_id\":\"" + decisionID + "\"}"),
                command.replace("}", ",\"lines\":[]}"), command.replace("}", ",\"warehouse_id\":\"WH1\"}"))) {
            assertThat(controller.forwardReturns(jwt, request(body)).getStatusCode().value()).isEqualTo(400);
        }
        assertThat(controller.forwardReturns(jwt, request(command.replace(decisionID, "AAAAAAAA-aaaa-4aaa-8aaa-aaaaaaaaaaaa"))).getStatusCode().value()).isEqualTo(400);
        for (String query : List.of("", "actor_id=spoof", "page=1")) {
            var r = request(null); r.setQueryString(query);
            assertThat(controller.forwardReturns(jwt, r).getStatusCode().value()).isEqualTo(400);
        }
        var get = request(null); get.setContent("{}".getBytes(StandardCharsets.UTF_8));
        assertThat(controller.forwardReturns(jwt, get).getStatusCode().value()).isEqualTo(400);
        var duplicate = request(command); duplicate.addHeader("Idempotency-Key", "another-key-00000001");
        assertThat(controller.forwardReturns(jwt, duplicate).getStatusCode().value()).isEqualTo(400);
        var absent = request(command); absent.removeHeader("Idempotency-Key");
        assertThat(controller.forwardReturns(jwt, absent).getStatusCode().value()).isEqualTo(400);
        var media = request(command); media.setContentType("text/plain");
        assertThat(controller.forwardReturns(jwt, media).getStatusCode().value()).isEqualTo(415);
        var duplicateMedia = request(command); duplicateMedia.addHeader("Content-Type", "application/json");
        assertThat(controller.forwardReturns(jwt, duplicateMedia).getStatusCode().value()).isEqualTo(415);
        assertThat(controller.forwardReturns(jwt, request(" ".repeat(2049))).getStatusCode().value()).isEqualTo(413);
        for (String suffix : List.of("/retry", "/", "/../inspection-request", "%2fretry")) {
            var r = request(null); r.setRequestURI(path + suffix);
            assertThat(controller.forwardReturns(jwt, r).getStatusCode().value()).isEqualTo(404);
        }
        for (String method : List.of("PATCH", "PUT", "DELETE")) {
            var r = request(command); r.setMethod(method);
            assertThat(controller.forwardReturns(jwt, r).getStatusCode().value()).isEqualTo(404);
        }
    }

    @Test void relaysOriginalKeyAndTrustedBearerOnceAndValidatesClosedBoundReceipts() throws Exception {
        enable(); ReflectionTestUtils.setField(controller, "allowInsecureHttp", true);
        var payload = new AtomicReference<>(receipt()); var status = new AtomicInteger(201);
        var count = new AtomicInteger(); var seen = new AtomicReference<String>(); var key = new AtomicReference<String>();
        var auth = new AtomicReference<String>(); var forbidden = new AtomicReference<String>();
        var server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/api/v1/admin/returns/cases/" + caseID + "/inspection-request", exchange -> {
            count.incrementAndGet(); seen.set(new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8));
            key.set(exchange.getRequestHeaders().getFirst("Idempotency-Key")); auth.set(exchange.getRequestHeaders().getFirst("Authorization"));
            for (String name : List.of("Cookie", "X-User-Id", "X-Internal-Token", "X-User-Permissions"))
                if (exchange.getRequestHeaders().getFirst(name) != null) forbidden.set(name);
            byte[] bytes = payload.get().getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type", "application/json"); exchange.getResponseHeaders().set("Set-Cookie", "private");
            exchange.sendResponseHeaders(status.get(), bytes.length); exchange.getResponseBody().write(bytes); exchange.close();
        }); server.start();
        try {
            ReflectionTestUtils.setField(controller, "upstreamUrl", "http://127.0.0.1:" + server.getAddress().getPort());
            var jwt = token("RETURN_CASE_VIEW#GLOBAL", "RETURN_CASE_REVIEW#GLOBAL", "ORDER_VIEW#BRANCH#BR-01");
            var r = request(command); r.addHeader("Cookie", "private"); r.addHeader("X-User-Id", "spoof");
            r.addHeader("Authorization", "Bearer spoof"); r.addHeader("X-Internal-Token", "private");
            var response = controller.forwardReturns(jwt, r);
            assertThat(response.getStatusCode().value()).isEqualTo(201);
            assertThat(response.getHeaders().getCacheControl()).isEqualTo("no-store"); assertThat(response.getHeaders().getFirst("Set-Cookie")).isNull();
            assertThat(seen.get()).isEqualTo(command); assertThat(key.get()).isEqualTo(originalKey);
            assertThat(auth.get()).isEqualTo("Bearer trusted-inspection-staff-token"); assertThat(forbidden.get()).isNull();
            status.set(200);
            assertThat(controller.forwardReturns(jwt, request(command)).getBody()).isEqualTo(response.getBody());
            assertThat(key.get()).isEqualTo(originalKey);
            assertThat(controller.forwardReturns(token("RETURN_CASE_VIEW#GLOBAL"), request(null)).getStatusCode().value()).isEqualTo(200);
            assertThat(key.get()).isNull(); assertThat(seen.get()).isEmpty();
            for (String invalid : List.of(receipt().replace(caseID, UUID.randomUUID().toString()),
                    receipt().replace(decisionID, UUID.randomUUID().toString()), receipt().replace("REQUESTED", "RECEIVED"),
                    receipt().replace("\"revision\":1", "\"revision\":2"), receipt().replace("\"revision\":1", "\"revision\":1,\"revision\":1"),
                    receipt().replace("\"decision_version\":1", "\"decision_version\":2147483648"),
                    receipt().replace("a".repeat(64), "A".repeat(64)), receipt().replace("2026-01-01T00:00:00Z", Instant.now().plusSeconds(600).toString()),
                    receipt().replace("\"data\":{", "\"data\":{\"address\":\"private\","), receipt().replace("\"data\":{", "\"private\":true,\"data\":{") ,
                    receipt() + "{}", "{\"data\":null}", "{}", " ".repeat(8193))) {
                payload.set(invalid);
                response = controller.forwardReturns(jwt, request(command));
                assertThat(response.getStatusCode().value()).isEqualTo(502);
                assertThat(new String(response.getBody(), StandardCharsets.UTF_8)).doesNotContain("private");
            }
            payload.set(receipt()); status.set(201);
            assertThat(controller.forwardReturns(jwt, request(null)).getStatusCode().value()).isEqualTo(502);
            status.set(202); assertThat(controller.forwardReturns(jwt, request(command)).getStatusCode().value()).isEqualTo(502);
            payload.set("{\"error\":{\"code\":\"CONFLICT\",\"message\":\"private\"}}"); status.set(409);
            int before = count.get(); response = controller.forwardReturns(jwt, request(command));
            assertThat(response.getStatusCode().value()).isEqualTo(409); assertThat(count.get()).isEqualTo(before + 1);
            assertThat(new String(response.getBody(), StandardCharsets.UTF_8)).contains("CONFLICT").doesNotContain("private");
        } finally { server.stop(0); }
    }

    @Test void rejectsRedirectsAndRedactsUncertainErrorsWithoutRetrying() throws Exception {
        enable(); ReflectionTestUtils.setField(controller, "allowInsecureHttp", true);
        var calls = new AtomicInteger(); var trap = new AtomicInteger(); var status = new AtomicInteger(302);
        var server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/trap", exchange -> { trap.incrementAndGet(); exchange.close(); });
        server.createContext("/api/v1/admin/returns/cases/" + caseID + "/inspection-request", exchange -> {
            calls.incrementAndGet(); exchange.getRequestBody().readAllBytes();
            byte[] body = "{\"code\":\"DEPENDENCY_UNAVAILABLE\",\"message\":\"private-provider-detail\"}".getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type", "application/json"); exchange.getResponseHeaders().set("Location", "/trap");
            exchange.getResponseHeaders().set("Retry-After", "2");
            exchange.sendResponseHeaders(status.get(), body.length); exchange.getResponseBody().write(body); exchange.close();
        }); server.start();
        try {
            ReflectionTestUtils.setField(controller, "upstreamUrl", "http://127.0.0.1:" + server.getAddress().getPort());
            var jwt = token("RETURN_CASE_VIEW#GLOBAL", "RETURN_CASE_REVIEW#GLOBAL");
            assertThat(controller.forwardReturns(jwt, request(command)).getStatusCode().value()).isEqualTo(502);
            assertThat(trap.get()).isZero(); assertThat(calls.get()).isEqualTo(1);
            for (int code : List.of(503, 429, 401, 403)) {
                status.set(code); int before = calls.get();
                var response = controller.forwardReturns(jwt, request(command));
                // Upstream 401 is an internal Care auth fault, not an expired
                // employee session: the relay maps it to 502.
                assertThat(response.getStatusCode().value()).isEqualTo(code == 401 ? 502 : code); assertThat(calls.get()).isEqualTo(before + 1);
                if (code == 401) assertThat(new String(response.getBody(), StandardCharsets.UTF_8)).contains("CARE_UPSTREAM_AUTH_REJECTED");
                assertThat(response.getHeaders().getCacheControl()).isEqualTo("no-store");
                assertThat(new String(response.getBody(), StandardCharsets.UTF_8)).doesNotContain("private-provider-detail");
                if (code == 429) assertThat(response.getHeaders().getFirst("Retry-After")).isEqualTo("2");
            }
        } finally { server.stop(0); }
    }
}
