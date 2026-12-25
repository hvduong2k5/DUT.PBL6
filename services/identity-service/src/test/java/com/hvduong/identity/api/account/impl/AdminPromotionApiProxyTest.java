package com.hvduong.identity.api.account.impl;

import com.hvduong.identity.domain.entity.IdentityPrincipalRow;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IdentityPrincipalMapper;
import com.sun.net.httpserver.Headers;
import com.sun.net.httpserver.HttpServer;
import org.junit.jupiter.api.BeforeEach;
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

class AdminPromotionApiProxyTest {
    private static final String PREFIX = "/api/v1/admin/promotion-api/";
    private final UUID id = UUID.randomUUID();
    private final IdentityPrincipalMapper principals = mock(IdentityPrincipalMapper.class);
    private final AdminPromotionApiProxyController controller = new AdminPromotionApiProxyController(principals);
    private final IdentityPrincipalRow principal = new IdentityPrincipalRow();

    private Jwt token(String... grants) {
        return Jwt.withTokenValue("server-token").header("alg", "RS256").issuer("https://identity.test/realm")
                .subject("staff").claim("user_id", id.toString()).claim("principal_type", "EMPLOYEE")
                .claim("permission_grants", List.of(grants)).build();
    }
    private MockHttpServletRequest request(String method, String path) { return new MockHttpServletRequest(method, PREFIX + path); }
    @BeforeEach void setup() {
        principal.setPrincipalId(id); principal.setPrincipalType("EMPLOYEE"); principal.setProvisioningStatus("ACTIVE");
        when(principals.findByIssuerAndSubject("https://identity.test/realm", "staff")).thenReturn(principal);
        ReflectionTestUtils.setField(controller, "enabled", true);
    }

    @Test void failsClosedAndRequiresExactGlobalGrantPerOperation() throws Exception {
        ReflectionTestUtils.setField(controller, "enabled", false);
        assertThat(controller.forward(token("PROMOTION_VIEW#GLOBAL"), request("GET", "coupons")).getStatusCode().value()).isEqualTo(404);
        ReflectionTestUtils.setField(controller, "enabled", true);
        assertThat(controller.forward(null, request("GET", "coupons")).getStatusCode().value()).isEqualTo(401);
        for (String grant : new String[]{"PROMOTION_VIEW", "PROMOTION_MANAGE#GLOBAL", "PROMOTION_VIEW#WAREHOUSE#WH-1", "PROMOTION_VIEW#GLOBAL#extra", "ADMIN#GLOBAL"})
            assertThat(controller.forward(token(grant), request("GET", "coupons")).getStatusCode().value()).isEqualTo(403);
        // VIEW never mutates; MANAGE alone never reads.
        assertThat(controller.forward(token("PROMOTION_VIEW#GLOBAL"), request("POST", "coupons")).getStatusCode().value()).isEqualTo(403);
        assertThat(controller.forward(token("PROMOTION_VIEW#GLOBAL"), request("POST", "coupons/" + id + "/publish")).getStatusCode().value()).isEqualTo(403);
        principal.setProvisioningStatus("SUSPENDED");
        assertThat(controller.forward(token("PROMOTION_VIEW#GLOBAL"), request("GET", "coupons")).getStatusCode().value()).isEqualTo(403);
        principal.setProvisioningStatus("ACTIVE"); principal.setPrincipalId(UUID.randomUUID());
        assertThat(controller.forward(token("PROMOTION_VIEW#GLOBAL"), request("GET", "coupons")).getStatusCode().value()).isEqualTo(403);
    }

    @Test void allowlistIsExactlyTheCouponOperations() {
        String id = this.id.toString();
        String[][] allowed = {{"GET", "coupons"}, {"POST", "coupons"}, {"PUT", "coupons/" + id},
                {"POST", "coupons/" + id + "/publish"}, {"POST", "coupons/" + id + "/pause"}};
        for (String[] route : allowed) assertThat(AdminPromotionApiProxyController.allowedRoute(route[0], route[1])).as(String.join(" ", route)).isTrue();
        for (String path : new String[]{"coupons/" + id + "/delete", "coupons/%2e%2e", "../internal",
                "coupons/00000000-0000-0000-0000-000000000000/publish", "coupons/" + id + "/publish/extra", "vouchers"})
            for (String method : new String[]{"GET", "POST", "PUT", "PATCH", "DELETE"})
                assertThat(AdminPromotionApiProxyController.allowedRoute(method, path)).as(method + " " + path).isFalse();
        // Detail path is update-only: PUT coupons/{id} is allowed above, reads are not.
        for (String method : new String[]{"GET", "POST", "PATCH", "DELETE"})
            assertThat(AdminPromotionApiProxyController.allowedRoute(method, "coupons/" + id)).as(method + " coupons/" + id).isFalse();
        assertThat(AdminPromotionApiProxyController.allowedRoute("GET", "coupons/" + id + "/publish")).isFalse();
        assertThat(AdminPromotionApiProxyController.allowedRoute("PUT", "coupons")).isFalse();
    }

    @Test void queryIsPaginationOnlyOnList() throws Exception {
        for (String query : new String[]{"target=http://evil", "limit=1&limit=2", "limit=101", "limit=0", "offset=-1", "status=ACTIVE", "%ZZ=1"}) {
            var request = request("GET", "coupons"); request.setQueryString(query);
            assertThat(controller.forward(token("PROMOTION_VIEW#GLOBAL"), request).getStatusCode().value()).as(query).isEqualTo(400);
        }
        var mutation = request("POST", "coupons/" + id + "/publish"); mutation.setQueryString("limit=1");
        assertThat(controller.forward(token("PROMOTION_MANAGE#GLOBAL"), mutation).getStatusCode().value()).isEqualTo(400);
        var ok = request("GET", "coupons"); ok.setQueryString("limit=50&offset=0");
        assertThat(controller.forward(token("PROMOTION_VIEW#GLOBAL"), ok).getStatusCode().value()).isEqualTo(503);
    }

    @Test void forwardsOnlyVerifiedJwtAndAllowsBodylessPublish() throws Exception {
        var headers = new AtomicReference<Headers>(); var receivedBody = new AtomicReference<String>();
        var receivedPath = new AtomicReference<String>();
        var server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/api/v1/admin/coupons", exchange -> {
            headers.set(exchange.getRequestHeaders()); receivedPath.set(exchange.getRequestURI().toString());
            receivedBody.set(new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8));
            exchange.getResponseHeaders().add("Content-Type", "application/json"); exchange.getResponseHeaders().add("Set-Cookie", "secret=forbidden");
            byte[] bytes = ("{\"id\":\"" + id + "\"}").getBytes(StandardCharsets.UTF_8); exchange.sendResponseHeaders(200, bytes.length); exchange.getResponseBody().write(bytes); exchange.close();
        }); server.start();
        try {
            ReflectionTestUtils.setField(controller, "upstreamUrl", "http://127.0.0.1:" + server.getAddress().getPort());
            var publish = request("POST", "coupons/" + id + "/publish");
            publish.addHeader("Cookie", "OMAMA_SESSION=opaque"); publish.addHeader("Authorization", "Bearer forged"); publish.addHeader("X-User-Role", "ADMIN");
            assertThat(controller.forward(token("PROMOTION_MANAGE#GLOBAL"), publish).getStatusCode().value()).isEqualTo(503);
            ReflectionTestUtils.setField(controller, "allowInsecureHttp", true);
            var response = controller.forward(token("PROMOTION_MANAGE#GLOBAL"), publish);
            assertThat(response.getStatusCode().value()).isEqualTo(200);
            assertThat(receivedPath.get()).isEqualTo("/api/v1/admin/coupons/" + id + "/publish");
            assertThat(receivedBody.get()).isEmpty();
            assertThat(headers.get().getFirst("Authorization")).isEqualTo("Bearer server-token");
            for (String name : new String[]{"Cookie", "X-User-Role"}) assertThat(headers.get().getFirst(name)).isNull();
            assertThat(response.getHeaders().getFirst("Set-Cookie")).isNull();
            assertThat(response.getHeaders().getFirst("Cache-Control")).isEqualTo("no-store");

            var pause = request("POST", "coupons/" + id + "/pause"); pause.setContentType("application/json");
            pause.setContent("{\"reason\":\"hold\"}".getBytes(StandardCharsets.UTF_8));
            pause.addHeader("Idempotency-Key", "promotion-command-0001");
            assertThat(controller.forward(token("PROMOTION_MANAGE#GLOBAL"), pause).getStatusCode().value()).isEqualTo(200);
            assertThat(receivedBody.get()).isEqualTo("{\"reason\":\"hold\"}");
            assertThat(headers.get().getFirst("Idempotency-Key")).isEqualTo("promotion-command-0001");

            var badKey = request("POST", "coupons/" + id + "/publish"); badKey.addHeader("Idempotency-Key", "short");
            assertThat(controller.forward(token("PROMOTION_MANAGE#GLOBAL"), badKey).getStatusCode().value()).isEqualTo(400);
            var noBody = request("POST", "coupons"); noBody.setContentType("application/json");
            assertThat(controller.forward(token("PROMOTION_MANAGE#GLOBAL"), noBody).getStatusCode().value()).isEqualTo(400);
        } finally { server.stop(0); }
    }

    @Test void cancelsOversizedResponsesAndRejectsRedirects() throws Exception {
        var status = new AtomicReference<>(200);
        var server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/api/v1/admin/coupons", exchange -> {
            exchange.getResponseHeaders().add("Content-Type", "application/json"); exchange.getResponseHeaders().add("Location", "https://evil.test");
            byte[] bytes = status.get() == 200 ? new byte[(1 << 20) + 1] : "{}".getBytes(StandardCharsets.UTF_8);
            exchange.sendResponseHeaders(status.get(), bytes.length);
            try { exchange.getResponseBody().write(bytes); } finally { exchange.close(); }
        }); server.start();
        try {
            ReflectionTestUtils.setField(controller, "upstreamUrl", "http://127.0.0.1:" + server.getAddress().getPort());
            ReflectionTestUtils.setField(controller, "allowInsecureHttp", true);
            assertThat(controller.forward(token("PROMOTION_VIEW#GLOBAL"), request("GET", "coupons")).getStatusCode().value()).isEqualTo(502);
            status.set(302);
            assertThat(controller.forward(token("PROMOTION_VIEW#GLOBAL"), request("GET", "coupons")).getStatusCode().value()).isEqualTo(502);
        } finally { server.stop(0); }
    }
}
