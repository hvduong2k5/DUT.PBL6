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
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicReference;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

class AdminCareReturnsProxyTest {
    private MockHttpServletRequest intake(String suffix, String body) {
        var request = new MockHttpServletRequest(body == null ? "GET" : "POST", "/api/v1/admin/care-returns-api/intakes/" + id + "/cancellation" + suffix);
        if (body != null) {
            request.setContentType("application/json"); request.addHeader("Idempotency-Key", "intake-cancel-key-0001");
            request.setContent(body.getBytes(StandardCharsets.UTF_8));
        }
        return request;
    }

    @Test void intakeRequiresIndependentGateExactScopeAndStrictCommand() throws Exception {
        enable(); var jwt = token("RETURN_CASE_VIEW#GLOBAL", "RETURN_CASE_REVIEW#GLOBAL");
        assertThat(controller.forwardReturns(jwt, intake("", null)).getStatusCode().value()).isEqualTo(404);
        ReflectionTestUtils.setField(controller, "staffIntakeCancellationsEnabled", true);
        for (String grant : List.of("ROLE_ADMIN", "RETURN_CASE_VIEW", "RETURN_CASE_VIEW#BRANCH#B1", "RETURN_CASE_REVIEW#GLOBAL"))
            assertThat(controller.forwardReturns(token(grant), intake("", null)).getStatusCode().value()).isEqualTo(403);
        assertThat(controller.forwardReturns(token("RETURN_CASE_VIEW#GLOBAL"), intake("", "{\"reason\":\"Checked\"}")).getStatusCode().value()).isEqualTo(403);
        for (String body : List.of("{}", "{\"reason\":\" \"}", "{\"reason\":\"a\",\"reason\":\"b\"}", "{\"reason\":\"a\",\"actor_id\":\"spoof\"}", "{\"reason\":\"a\"} {}", "{\"reason\":\"a\",\"expected_revision\":1}"))
            assertThat(controller.forwardReturns(jwt, intake("", body)).getStatusCode().value()).isEqualTo(400);
        for (String body : List.of("{\"reason\":\"Checked\"}", "{\"reason\":\"Checked\",\"expected_revision\":0}", "{\"reason\":\"Checked\",\"expected_revision\":1.5}"))
            assertThat(controller.forwardReturns(jwt, intake("/retry", body)).getStatusCode().value()).isEqualTo(400);
        var query = intake("", null); query.setQueryString("order_id=spoof");
        assertThat(controller.forwardReturns(jwt, query).getStatusCode().value()).isEqualTo(400);
        assertThat(controller.forwardReturns(jwt, intake("/retry", null)).getStatusCode().value()).isEqualTo(404);
        var duplicate = intake("", "{\"reason\":\"Checked\"}"); duplicate.addHeader("Idempotency-Key", "other-key-000000001");
        assertThat(controller.forwardReturns(jwt, duplicate).getStatusCode().value()).isEqualTo(400);
    }

    @Test void intakeRelayBindsStatusToCaseAndKeepsOnlyTrustedCredentials() throws Exception {
        enable(); ReflectionTestUtils.setField(controller, "staffIntakeCancellationsEnabled", true);
        ReflectionTestUtils.setField(controller, "allowInsecureHttp", true);
        String valid = "{\"data\":{\"case_id\":\"" + id + "\",\"status\":\"PENDING\",\"revision\":1,\"attempts\":0,\"next_attempt_at\":\"2026-12-03T00:00:00Z\"}}";
        var payload = new AtomicReference<>(valid); var status = new AtomicInteger(202); var count = new AtomicInteger();
        var server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/api/v1/admin/returns/intakes/" + id + "/cancellation", exchange -> {
            count.incrementAndGet();
            assertThat(exchange.getRequestHeaders().getFirst("Authorization")).isEqualTo("Bearer trusted-staff-token");
            for (String name : List.of("Cookie", "X-User-Id", "X-Internal-Token")) assertThat(exchange.getRequestHeaders().getFirst(name)).isNull();
            if (exchange.getRequestMethod().equals("POST")) assertThat(exchange.getRequestHeaders().getFirst("Idempotency-Key")).isEqualTo("intake-cancel-key-0001");
            byte[] body = payload.get().getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type", "application/json"); exchange.getResponseHeaders().set("Set-Cookie", "private");
            exchange.sendResponseHeaders(status.get(), body.length); exchange.getResponseBody().write(body); exchange.close();
        }); server.start();
        try {
            ReflectionTestUtils.setField(controller, "upstreamUrl", "http://127.0.0.1:" + server.getAddress().getPort());
            var jwt = token("RETURN_CASE_VIEW#GLOBAL", "RETURN_CASE_REVIEW#GLOBAL");
            var command = intake("", "{\"reason\":\"Checked\"}"); command.addHeader("Cookie", "private"); command.addHeader("X-Internal-Token", "forged");
            var response = controller.forwardReturns(jwt, command);
            assertThat(response.getStatusCode().value()).isEqualTo(202); assertThat(response.getHeaders().getCacheControl()).isEqualTo("no-store");
            assertThat(response.getHeaders().getFirst("Set-Cookie")).isNull();
            assertThat(controller.forwardReturns(jwt, intake("/retry", "{\"reason\":\"Provider fixed\",\"expected_revision\":2}")).getStatusCode().value()).isEqualTo(202);
            status.set(200); assertThat(controller.forwardReturns(jwt, intake("", null)).getStatusCode().value()).isEqualTo(200);
            for (String bad : List.of(valid.replace(id.toString(), UUID.randomUUID().toString()), valid.replace("\"attempts\":0", "\"attempts\":99"), valid.replace("\"revision\":1", "\"revision\":1,\"revision\":2"), valid.replace("\"status\":\"PENDING\"", "\"status\":\"CONFIRMED\""), valid.replace("\"data\":{", "\"data\":{\"reason\":\"private\","))) {
                payload.set(bad); response = controller.forwardReturns(jwt, intake("", null));
                assertThat(response.getStatusCode().value()).isEqualTo(502); assertThat(new String(response.getBody(), StandardCharsets.UTF_8)).doesNotContain("private");
            }
            payload.set(valid); status.set(200);
            assertThat(controller.forwardReturns(jwt, intake("", "{\"reason\":\"Checked\"}")).getStatusCode().value()).isEqualTo(502);
            assertThat(count.get()).isEqualTo(9);
        } finally { server.stop(0); }
    }

    @Test void reverseShipmentRequiresViewGateExactRouteAndNoQuery() throws Exception {
        String path = "cases/" + id + "/reverse-shipment";
        assertThat(controller.forwardReturns(token("RETURN_CASE_VIEW#GLOBAL"), get(path)).getStatusCode().value()).isEqualTo(404);
        enable();
        for (String grant : List.of("ROLE_ADMIN", "RETURN_CASE_VIEW", "RETURN_CASE_VIEW#BRANCH#BR-01", "RETURN_CASE_DECIDE#GLOBAL"))
            assertThat(controller.forwardReturns(token(grant), get(path)).getStatusCode().value()).isEqualTo(403);
        var query = get(path); query.setQueryString("shipment_id=" + id);
        assertThat(controller.forwardReturns(token("RETURN_CASE_VIEW#GLOBAL"), query).getStatusCode().value()).isEqualTo(400);
        for (String suffix : List.of("/retry", "/progress", "/", "/../reverse-shipment"))
            assertThat(controller.forwardReturns(token("RETURN_CASE_VIEW#GLOBAL"), get(path + suffix)).getStatusCode().value()).isEqualTo(404);
        var post = new MockHttpServletRequest("POST", "/api/v1/admin/care-returns-api/" + path);
        assertThat(controller.forwardReturns(token("RETURN_CASE_VIEW#GLOBAL"), post).getStatusCode().value()).isEqualTo(404);
    }

    @Test void reverseShipmentRelaysOnlyValidatedCreationSnapshots() throws Exception {
        enable();
        String path = "cases/" + id + "/reverse-shipment";
        var body = new AtomicReference<>("{\"data\":null}");
        var status = new AtomicInteger(200);
        var server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/api/v1/admin/returns/" + path, exchange -> {
            assertThat(exchange.getRequestMethod()).isEqualTo("GET");
            assertThat(exchange.getRequestURI().getRawQuery()).isNull();
            assertThat(exchange.getRequestHeaders().getFirst("Authorization")).isEqualTo("Bearer trusted-staff-token");
            for (String header : List.of("Cookie", "X-User-Id", "X-Internal-Token", "X-User-Permissions")) assertThat(exchange.getRequestHeaders().getFirst(header)).isNull();
            byte[] bytes = body.get().getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type", "application/json");
            exchange.getResponseHeaders().set("Set-Cookie", "private");
            exchange.sendResponseHeaders(status.get(), bytes.length); exchange.getResponseBody().write(bytes); exchange.close();
        }); server.start();
        try {
            ReflectionTestUtils.setField(controller, "upstreamUrl", "http://127.0.0.1:" + server.getAddress().getPort());
            ReflectionTestUtils.setField(controller, "allowInsecureHttp", true);
            var jwt = token("RETURN_CASE_VIEW#GLOBAL");
            String valid = "{\"data\":{\"return_shipment_id\":\"" + id + "\",\"status\":\"CREATED\",\"revision\":1}}";
            for (String payload : List.of("{\"data\":null}", valid, valid.replace("CREATED", "CREATING"), valid.replace("CREATED", "CREATION_FAILED"))) {
                body.set(payload);
                var request = get(path); request.addHeader("Cookie", "private"); request.addHeader("X-User-Id", "forged");
                var response = controller.forwardReturns(jwt, request);
                assertThat(response.getStatusCode().value()).isEqualTo(200);
                assertThat(response.getBody()).isEqualTo(payload.getBytes(StandardCharsets.UTF_8));
                assertThat(response.getHeaders().getCacheControl()).isEqualTo("no-store");
                assertThat(response.getHeaders().getFirst("Set-Cookie")).isNull();
            }
            for (String payload : List.of("{}", "{\"data\":null,\"phone\":\"private\"}", valid.replace("CREATED", "DELIVERED"), valid.replace("\"revision\":1", "\"revision\":0"), valid.replace("\"revision\":1", "\"revision\":9007199254740992"), valid.replace("\"revision\":1", "\"revision\":null"), valid.replace("\"revision\":1", "\"revision\":1,\"address\":\"private\""), valid.replace(id.toString(), "not-a-uuid"), "{\"data\":null,\"data\":null}", valid + " {}")) {
                body.set(payload);
                var response = controller.forwardReturns(jwt, get(path));
                assertThat(response.getStatusCode().value()).isEqualTo(502);
                assertThat(new String(response.getBody(), StandardCharsets.UTF_8)).doesNotContain("private");
            }
            body.set(valid); status.set(201);
            assertThat(controller.forwardReturns(jwt, get(path)).getStatusCode().value()).isEqualTo(502);
            status.set(503); body.set("{\"error\":{\"code\":\"DEPENDENCY_UNAVAILABLE\",\"message\":\"private\"}}");
            var failure = controller.forwardReturns(jwt, get(path));
            assertThat(failure.getStatusCode().value()).isEqualTo(503);
            assertThat(new String(failure.getBody(), StandardCharsets.UTF_8)).contains("DEPENDENCY_UNAVAILABLE").doesNotContain("private");
        } finally { server.stop(0); }
    }
    @Test void evidenceRequiresBothExactGlobalGrantsAndDoesNotAcceptQueryOrOwner() throws Exception {
        enable(); String path = "cases/" + id + "/evidence/" + id + "/access";
        for (String grant : List.of("RETURN_EVIDENCE_VIEW", "RETURN_EVIDENCE_VIEW#STORE#S1", "ROLE_ADMIN"))
            assertThat(controller.forwardReturns(token("RETURN_CASE_VIEW#GLOBAL", grant), get(path)).getStatusCode().value()).isEqualTo(403);
        assertThat(controller.forwardReturns(token("RETURN_EVIDENCE_VIEW#GLOBAL"), get(path)).getStatusCode().value()).isEqualTo(403);
        var request = get(path); request.setQueryString("owner_id=" + id);
        assertThat(controller.forwardReturns(token("RETURN_CASE_VIEW#GLOBAL", "RETURN_EVIDENCE_VIEW#GLOBAL"), request).getStatusCode().value()).isEqualTo(400);
        var seen = new AtomicReference<String>();
        var server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/api/v1/admin/returns/" + path, exchange -> {
            seen.set(exchange.getRequestURI().toString());
            assertThat(exchange.getRequestHeaders().getFirst("Authorization")).isEqualTo("Bearer trusted-staff-token");
            assertThat(exchange.getRequestHeaders().getFirst("X-User-Id")).isNull();
            byte[] body = "{\"data\":{\"file_id\":\"verified\",\"access_url\":\"https://storage.test/private\"}}".getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type", "application/json");
            exchange.sendResponseHeaders(200, body.length); exchange.getResponseBody().write(body); exchange.close();
        }); server.start();
        try {
            ReflectionTestUtils.setField(controller, "upstreamUrl", "http://127.0.0.1:" + server.getAddress().getPort());
            ReflectionTestUtils.setField(controller, "allowInsecureHttp", true);
            var response = controller.forwardReturns(token("RETURN_CASE_VIEW#GLOBAL", "RETURN_EVIDENCE_VIEW#GLOBAL"), get(path));
            assertThat(response.getStatusCode().value()).isEqualTo(200); assertThat(response.getHeaders().getCacheControl()).isEqualTo("no-store");
            assertThat(seen.get()).isEqualTo("/api/v1/admin/returns/" + path);
        } finally { server.stop(0); }
    }
    private final UUID id = UUID.randomUUID();
    private final IdentityPrincipalMapper principals = mock(IdentityPrincipalMapper.class);
    private final AdminCareApiProxyController controller = new AdminCareApiProxyController(principals);
    private Jwt token(String... grants) {
        return Jwt.withTokenValue("trusted-staff-token").header("alg", "RS256").issuer("https://identity.test/realm")
                .subject("staff").claim("user_id", id.toString()).claim("principal_type", "EMPLOYEE")
                .claim("permission_grants", List.of(grants)).build();
    }
    private void enable() {
        ReflectionTestUtils.setField(controller, "enabled", true);
        ReflectionTestUtils.setField(controller, "staffReturnsEnabled", true);
        ReflectionTestUtils.setField(controller, "upstreamUrl", "https://care.internal");
        var row = new IdentityPrincipalRow(); row.setPrincipalId(id); row.setPrincipalType("EMPLOYEE"); row.setProvisioningStatus("ACTIVE");
        when(principals.findByIssuerAndSubject("https://identity.test/realm", "staff")).thenReturn(row);
    }
    private MockHttpServletRequest get(String suffix) {
        return new MockHttpServletRequest("GET", "/api/v1/admin/care-returns-api/" + suffix);
    }
    private MockHttpServletRequest action(String body) {
        var request = new MockHttpServletRequest("POST", "/api/v1/admin/care-returns-api/cases/" + id + "/actions");
        request.setContentType("application/json"); request.addHeader("Idempotency-Key", "return-review-key-0001");
        request.setContent(body.getBytes(StandardCharsets.UTF_8)); return request;
    }
    private String decision(boolean required, int quantity) {
        return "{\"action\":\"DECIDE\",\"expected_revision\":2,\"note\":\"Reviewed evidence\",\"reason_code\":\"DAMAGED\",\"return_required\":" + required
                + ",\"lines\":[{\"return_case_line_id\":\"" + id + "\",\"approved_quantity\":" + quantity
                + ",\"approved_amount_minor\":0,\"reason_code\":\"DAMAGED\"}]}";
    }

    @Test void independentGatesAndActiveEmployeeAreRequired() throws Exception {
        var jwt = token("RETURN_CASE_VIEW#GLOBAL");
        assertThat(controller.forwardReturns(jwt, get("cases")).getStatusCode().value()).isEqualTo(404);
        enable(); ReflectionTestUtils.setField(controller, "staffReturnsEnabled", false);
        assertThat(controller.forwardReturns(jwt, get("cases")).getStatusCode().value()).isEqualTo(404);
        ReflectionTestUtils.setField(controller, "staffReturnsEnabled", true);
        ReflectionTestUtils.setField(controller, "enabled", false);
        assertThat(controller.forwardReturns(jwt, get("cases")).getStatusCode().value()).isEqualTo(404);
        enable(); assertThat(controller.forwardReturns(null, get("cases")).getStatusCode().value()).isEqualTo(401);
        var row = new IdentityPrincipalRow(); row.setPrincipalId(id); row.setPrincipalType("EMPLOYEE"); row.setProvisioningStatus("SUSPENDED");
        when(principals.findByIssuerAndSubject("https://identity.test/realm", "staff")).thenReturn(row);
        assertThat(controller.forwardReturns(jwt, get("cases")).getStatusCode().value()).isEqualTo(403);
        row.setProvisioningStatus("ACTIVE"); row.setPrincipalType("CUSTOMER");
        assertThat(controller.forwardReturns(jwt, get("cases")).getStatusCode().value()).isEqualTo(403);
        row.setPrincipalType("EMPLOYEE"); row.setPrincipalId(UUID.randomUUID());
        assertThat(controller.forwardReturns(jwt, get("cases")).getStatusCode().value()).isEqualTo(403);
    }

    @Test void exactGlobalViewAndRouteAllowlistCannotBeBypassed() throws Exception {
        enable();
        for (String grant : List.of("RETURN_CASE_VIEW", "RETURN_CASE_VIEW#WAREHOUSE#WH1", "ROLE_ADMIN", "TICKET_QUEUE_VIEW#GLOBAL", "RETURN_CASE_DECIDE#GLOBAL"))
            assertThat(controller.forwardReturns(token(grant), get("cases")).getStatusCode().value()).isEqualTo(403);
        for (String path : List.of("cases/../tickets", "cases%2f..%2ftickets", "cases/00000000-0000-0000-0000-000000000000", "cases/" + id + "/files", "refunds", "media/" + id + "/access"))
            assertThat(controller.forwardReturns(token("RETURN_CASE_VIEW#GLOBAL"), get(path)).getStatusCode().value()).isEqualTo(404);
        var create = new MockHttpServletRequest("POST", "/api/v1/admin/care-returns-api/cases");
        assertThat(controller.forwardReturns(token("RETURN_CASE_VIEW#GLOBAL"), create).getStatusCode().value()).isEqualTo(404);
        assertThat(controller.forward(token("RETURN_CASE_VIEW#GLOBAL"), get("cases")).getStatusCode().value()).isEqualTo(404);
    }

    @Test void queryAndPayloadAreStrictBeforeNetworkAccess() throws Exception {
        enable(); var jwt = token("RETURN_CASE_VIEW#GLOBAL", "RETURN_CASE_REVIEW#GLOBAL");
        for (String query : List.of("page=0", "pageSize=101", "page=1&page=2", "status=REFUNDED", "customer_id=" + id, "page=%XX", "page=1&")) {
            var request = get("cases"); request.setQueryString(query);
            assertThat(controller.forwardReturns(jwt, request).getStatusCode().value()).isEqualTo(400);
        }
        for (String body : List.of("{}", "[]", "{\"action\":\"START_REVIEW\",\"expected_revision\":0}",
                "{\"action\":\"START_REVIEW\",\"action\":\"DECIDE\",\"expected_revision\":1}",
                "{\"action\":\"START_REVIEW\",\"expected_revision\":1,\"actor_id\":\"forged\"}",
                "{\"action\":\"START_REVIEW\",\"expected_revision\":1,\"return_required\":false}",
                "{\"action\":\"DECIDE\",\"expected_revision\":2,\"lines\":[]}",
                "{\"action\":\"START_REVIEW\",\"expected_revision\":1} {}", decision(true, -1)))
            assertThat(controller.forwardReturns(jwt, action(body)).getStatusCode().value()).isEqualTo(400);
        var duplicate = action("{\"action\":\"START_REVIEW\",\"expected_revision\":1}");
        duplicate.addHeader("Idempotency-Key", "another-return-key-0002");
        assertThat(controller.forwardReturns(jwt, duplicate).getStatusCode().value()).isEqualTo(400);
        var oversized = action("x".repeat(65537));
        assertThat(controller.forwardReturns(jwt, oversized).getStatusCode().value()).isEqualTo(413);
    }

    @Test void eachActionRequiresItsOwnGrantAndWaiverIsSeparate() throws Exception {
        enable();
        var view = token("RETURN_CASE_VIEW#GLOBAL");
        for (String action : List.of("START_REVIEW", "REQUEST_INFORMATION", "CLOSE_REJECTED"))
            assertThat(controller.forwardReturns(view, action("{\"action\":\"" + action + "\",\"expected_revision\":1}")).getStatusCode().value()).isEqualTo(403);
        String closure = "{\"action\":\"CLOSE_REJECTED\",\"expected_revision\":3,\"note\":\"Rejection checked\"}";
        for (String grant : List.of("RETURN_CASE_DECIDE#GLOBAL", "RETURN_CASE_REVIEW#STORE#S1", "RETURN_CASE_REVIEW", "ROLE_ADMIN"))
            assertThat(controller.forwardReturns(token("RETURN_CASE_VIEW#GLOBAL", grant), action(closure)).getStatusCode().value()).isEqualTo(403);
        String approvalOnClosure = "{\"action\":\"CLOSE_REJECTED\",\"expected_revision\":3,\"note\":\"Checked\",\"lines\":[]}";
        assertThat(controller.forwardReturns(token("RETURN_CASE_VIEW#GLOBAL", "RETURN_CASE_REVIEW#GLOBAL"), action(approvalOnClosure)).getStatusCode().value()).isEqualTo(400);
        assertThat(controller.forwardReturns(token("RETURN_CASE_VIEW#GLOBAL", "RETURN_CASE_REVIEW#GLOBAL"), action(decision(true, 1))).getStatusCode().value()).isEqualTo(403);
        assertThat(controller.forwardReturns(token("RETURN_CASE_VIEW#GLOBAL", "RETURN_CASE_DECIDE#GLOBAL"), action(decision(false, 1))).getStatusCode().value()).isEqualTo(403);
        assertThat(controller.forwardReturns(token("RETURN_CASE_VIEW#GLOBAL", "RETURN_CASE_DECIDE#GLOBAL", "RETURN_CASE_REFUND_WITHOUT_RETURN#STORE#S1"), action(decision(false, 1))).getStatusCode().value()).isEqualTo(403);
    }

    @Test void trustedBearerBodyKeyAndNativePathAreForwardedWithoutBrowserHeaders() throws Exception {
        enable(); var received = new AtomicReference<String>(); var requests = new AtomicInteger();
        var server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/api/v1/admin/returns/cases", exchange -> {
            requests.incrementAndGet();
            assertThat(exchange.getRequestHeaders().getFirst("Authorization")).isEqualTo("Bearer trusted-staff-token");
            for (String header : List.of("Cookie", "X-User-Id", "X-Internal-Token", "X-User-Permissions")) assertThat(exchange.getRequestHeaders().getFirst(header)).isNull();
            received.set(new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8));
            if (exchange.getRequestMethod().equals("POST")) assertThat(exchange.getRequestHeaders().getFirst("Idempotency-Key")).isEqualTo("return-review-key-0001");
            byte[] body = "{\"revision\":3}".getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type", "application/json"); exchange.getResponseHeaders().set("Set-Cookie", "secret");
            exchange.sendResponseHeaders(200, body.length); exchange.getResponseBody().write(body); exchange.close();
        }); server.start();
        try {
            ReflectionTestUtils.setField(controller, "upstreamUrl", "http://127.0.0.1:" + server.getAddress().getPort());
            var jwt = token("RETURN_CASE_VIEW#GLOBAL", "RETURN_CASE_REVIEW#GLOBAL", "RETURN_CASE_DECIDE#GLOBAL", "RETURN_CASE_REFUND_WITHOUT_RETURN#GLOBAL");
            assertThat(controller.forwardReturns(jwt, get("cases")).getStatusCode().value()).isEqualTo(503);
            ReflectionTestUtils.setField(controller, "allowInsecureHttp", true);
            for (String body : List.of("{\"action\":\"START_REVIEW\",\"expected_revision\":1,\"note\":\"Begin review\"}",
                    "{\"action\":\"REQUEST_INFORMATION\",\"expected_revision\":2,\"note\":\"More evidence\"}",
                    "{\"action\":\"CLOSE_REJECTED\",\"expected_revision\":4,\"note\":\"Rejection checked\"}", decision(true, 1), decision(false, 1), decision(false, 0))) {
                var request = action(body); request.addHeader("Cookie", "browser-secret"); request.addHeader("X-User-Id", UUID.randomUUID().toString());
                request.addHeader("Authorization", "Bearer forged"); request.addHeader("X-Internal-Token", "forged");
                var response = controller.forwardReturns(jwt, request);
                assertThat(response.getStatusCode().value()).isEqualTo(200); assertThat(received.get()).isEqualTo(body);
                assertThat(response.getHeaders().getCacheControl()).isEqualTo("no-store"); assertThat(response.getHeaders().getFirst("Set-Cookie")).isNull();
            }
            var list = get("cases"); list.setQueryString("page=2&pageSize=10&status=REVIEWING");
            assertThat(controller.forwardReturns(jwt, list).getStatusCode().value()).isEqualTo(200);
            assertThat(controller.forwardReturns(jwt, get("cases/" + id)).getStatusCode().value()).isEqualTo(200);
            assertThat(requests.get()).isEqualTo(8);
        } finally { server.stop(0); }
    }

    @Test void redirectsAreNotFollowedAndUpstreamErrorsAreRedacted() throws Exception {
        enable(); var trap = new AtomicInteger(); var status = new AtomicInteger(302);
        var server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/trap", exchange -> { trap.incrementAndGet(); exchange.close(); });
        server.createContext("/api/v1/admin/returns/cases", exchange -> {
            byte[] body = "{\"code\":\"REVISION_CONFLICT\",\"message\":\"database-password-private\"}".getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type", "application/json"); exchange.getResponseHeaders().set("Location", "/trap");
            exchange.sendResponseHeaders(status.get(), body.length); exchange.getResponseBody().write(body); exchange.close();
        }); server.start();
        try {
            ReflectionTestUtils.setField(controller, "upstreamUrl", "http://127.0.0.1:" + server.getAddress().getPort());
            ReflectionTestUtils.setField(controller, "allowInsecureHttp", true);
            var jwt = token("RETURN_CASE_VIEW#GLOBAL");
            assertThat(controller.forwardReturns(jwt, get("cases")).getStatusCode().value()).isEqualTo(502);
            assertThat(trap.get()).isZero(); status.set(409);
            var response = controller.forwardReturns(jwt, get("cases"));
            assertThat(response.getStatusCode().value()).isEqualTo(409);
            assertThat(new String(response.getBody(), StandardCharsets.UTF_8)).contains("REVISION_CONFLICT").doesNotContain("database-password-private");
        } finally { server.stop(0); }
    }
}
