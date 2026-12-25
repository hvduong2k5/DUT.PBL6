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

class AdminCareApiProxyTest {
    private final UUID id = UUID.randomUUID();
    private final IdentityPrincipalMapper principals = mock(IdentityPrincipalMapper.class);
    private final AdminCareApiProxyController controller = new AdminCareApiProxyController(principals);
    private Jwt token(String grant) {
        return Jwt.withTokenValue("server-token").header("alg", "RS256").issuer("https://identity.test/realm")
                .subject("staff").claim("user_id", id.toString()).claim("principal_type", "EMPLOYEE")
                .claim("permission_grants", List.of(grant)).build();
    }
    private void enable() {
        ReflectionTestUtils.setField(controller, "enabled", true);
        var row = new IdentityPrincipalRow(); row.setPrincipalId(id); row.setPrincipalType("EMPLOYEE"); row.setProvisioningStatus("ACTIVE");
        when(principals.findByIssuerAndSubject("https://identity.test/realm", "staff")).thenReturn(row);
    }
    private MockHttpServletRequest request(String method, String suffix) {
        return new MockHttpServletRequest(method, "/api/v1/admin/care-api/" + suffix);
    }
    @Test void defaultsOffAndRejectsAnonymousScopedAndWrongPermission() throws Exception {
        var get = request("GET", "tickets");
        assertThat(controller.forward(null, get).getStatusCode().value()).isEqualTo(404);
        enable(); assertThat(controller.forward(null, get).getStatusCode().value()).isEqualTo(401);
        assertThat(controller.forward(token("TICKET_QUEUE_VIEW#WAREHOUSE#WH1"), get).getStatusCode().value()).isEqualTo(403);
        assertThat(controller.forward(token("TICKET_REPLY#GLOBAL"), get).getStatusCode().value()).isEqualTo(403);
        assertThat(controller.forward(token("TICKET_QUEUE_VIEW#GLOBAL"), request("GET", "tickets%2f..%2finternal")).getStatusCode().value()).isEqualTo(404);
    }
    @Test void validatesQueryBodyAndIdempotencyBeforeContactingCare() throws Exception {
        enable(); var jwt = token("TICKET_QUEUE_VIEW#GLOBAL");
        var get = request("GET", "tickets"); get.setQueryString("limit=10&limit=20");
        assertThat(controller.forward(jwt, get).getStatusCode().value()).isEqualTo(400);
        ReflectionTestUtils.setField(controller, "upstreamUrl", "https://care.internal");
        var post = request("POST", "tickets/" + id + "/claim"); post.setContentType("application/json");
        assertThat(controller.forward(token("TICKET_CLAIM#GLOBAL"), post).getStatusCode().value()).isEqualTo(400);
    }
    @Test void releaseIsAllowedWithClaimPermissionOnly() throws Exception {
        enable(); ReflectionTestUtils.setField(controller, "upstreamUrl", "https://care.internal");
        var post = request("POST", "tickets/" + id + "/release"); post.setContentType("application/json");
        assertThat(controller.forward(token("TICKET_REPLY#GLOBAL"), post).getStatusCode().value()).isEqualTo(403);
        assertThat(controller.forward(token("TICKET_CLAIM#GLOBAL"), post).getStatusCode().value()).isEqualTo(400);
    }
    @Test void forwardsOnlyServerBearerAndRejectsPrivateHttpWithoutOptIn() throws Exception {
        enable(); var headers = new AtomicReference<String>();
        var server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/api/v1/admin/support/tickets", exchange -> {
            headers.set(exchange.getRequestHeaders().getFirst("Authorization"));
            assertThat(exchange.getRequestHeaders().getFirst("Cookie")).isNull();
            assertThat(exchange.getRequestHeaders().getFirst("X-Internal-Token")).isNull();
            byte[] body = "{\"data\":[],\"meta\":{\"next_cursor\":null}}".getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type", "application/json");
            exchange.getResponseHeaders().set("Set-Cookie", "must-not-forward");
            exchange.sendResponseHeaders(200, body.length); exchange.getResponseBody().write(body); exchange.close();
        }); server.start();
        try {
            ReflectionTestUtils.setField(controller, "upstreamUrl", "http://127.0.0.1:" + server.getAddress().getPort());
            var get = request("GET", "tickets"); get.addHeader("Cookie", "forged"); get.addHeader("Authorization", "forged");
            assertThat(controller.forward(token("TICKET_QUEUE_VIEW#GLOBAL"), get).getStatusCode().value()).isEqualTo(503);
            ReflectionTestUtils.setField(controller, "allowInsecureHttp", true);
            var response = controller.forward(token("TICKET_QUEUE_VIEW#GLOBAL"), get);
            assertThat(response.getStatusCode().value()).isEqualTo(200);
            assertThat(headers.get()).isEqualTo("Bearer server-token"); assertThat(response.getHeaders().getFirst("Set-Cookie")).isNull();
        } finally { server.stop(0); }
    }

    @Test void upstream401IsNotReportedAsExpiredSession() throws Exception {
        enable();
        var server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/api/v1/admin/support/tickets", exchange -> {
            byte[] body = "{\"code\":\"UNAUTHENTICATED\",\"message\":\"Authentication is required\"}".getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type", "application/json");
            exchange.sendResponseHeaders(401, body.length); exchange.getResponseBody().write(body); exchange.close();
        });
        server.start();
        try {
            ReflectionTestUtils.setField(controller, "upstreamUrl", "http://127.0.0.1:" + server.getAddress().getPort());
            ReflectionTestUtils.setField(controller, "allowInsecureHttp", true);
            var response = controller.forward(token("TICKET_QUEUE_VIEW#GLOBAL"), request("GET", "tickets"));
            assertThat(response.getStatusCode().value()).isEqualTo(502);
            assertThat(new String(response.getBody(), StandardCharsets.UTF_8))
                    .contains("CARE_UPSTREAM_AUTH_REJECTED").contains("CARE_OIDC_ISSUER")
                    .doesNotContain("Unable to process Care request");
        } finally { server.stop(0); }
    }

    @Test void redirectsAndOversizedBodiesNeverEscapeTheRelay() throws Exception {
        enable();
        var server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/api/v1/admin/support/tickets", exchange -> {
            exchange.getResponseHeaders().set("Location", "/trap");
            exchange.getResponseHeaders().set("Content-Type", "application/json");
            byte[] body = "{}".getBytes(StandardCharsets.UTF_8);
            exchange.sendResponseHeaders(302, body.length); exchange.getResponseBody().write(body); exchange.close();
        });
        server.start();
        try {
            ReflectionTestUtils.setField(controller, "upstreamUrl", "http://127.0.0.1:" + server.getAddress().getPort());
            ReflectionTestUtils.setField(controller, "allowInsecureHttp", true);
            assertThat(controller.forward(token("TICKET_QUEUE_VIEW#GLOBAL"), request("GET", "tickets")).getStatusCode().value()).isEqualTo(502);
            server.removeContext("/api/v1/admin/support/tickets");
            server.createContext("/api/v1/admin/support/tickets", exchange -> {
                exchange.getResponseHeaders().set("Content-Type", "application/json");
                byte[] body = new byte[(1 << 20) + 1]; exchange.sendResponseHeaders(200, body.length);
                try { exchange.getResponseBody().write(body); } finally { exchange.close(); }
            });
            assertThat(controller.forward(token("TICKET_QUEUE_VIEW#GLOBAL"), request("GET", "tickets")).getStatusCode().value()).isEqualTo(502);
        } finally { server.stop(0); }
    }
}
