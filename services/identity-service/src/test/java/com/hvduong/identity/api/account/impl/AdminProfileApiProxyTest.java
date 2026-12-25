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

class AdminProfileApiProxyTest {
    private static final String PREFIX = "/api/v1/admin/profile-api/";
    private final UUID id = UUID.randomUUID();
    private final IdentityPrincipalMapper principals = mock(IdentityPrincipalMapper.class);
    private final AdminProfileApiProxyController controller = new AdminProfileApiProxyController(principals);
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

    @Test void failsClosedAndRequiresExactGlobalGrant() throws Exception {
        ReflectionTestUtils.setField(controller, "enabled", false);
        assertThat(controller.forward(token("CUSTOMER_PROFILE_VIEW#GLOBAL"), request("GET", "customers")).getStatusCode().value()).isEqualTo(404);
        ReflectionTestUtils.setField(controller, "enabled", true);
        assertThat(controller.forward(null, request("GET", "customers")).getStatusCode().value()).isEqualTo(401);
        for (String grant : new String[]{"CUSTOMER_PROFILE_VIEW", "CUSTOMER_PROFILE_VIEW#WAREHOUSE#WH-1", "CUSTOMER_PROFILE_VIEW#GLOBAL#extra", "ADMIN#GLOBAL", "PROMOTION_VIEW#GLOBAL"})
            assertThat(controller.forward(token(grant), request("GET", "customers")).getStatusCode().value()).isEqualTo(403);
        principal.setProvisioningStatus("SUSPENDED");
        assertThat(controller.forward(token("CUSTOMER_PROFILE_VIEW#GLOBAL"), request("GET", "customers")).getStatusCode().value()).isEqualTo(403);
        principal.setProvisioningStatus("ACTIVE"); principal.setPrincipalId(UUID.randomUUID());
        assertThat(controller.forward(token("CUSTOMER_PROFILE_VIEW#GLOBAL"), request("GET", "customers")).getStatusCode().value()).isEqualTo(403);
    }

    @Test void allowlistIsReadOnlyListAndDetail() {
        String id = this.id.toString();
        assertThat(AdminProfileApiProxyController.allowedRoute("GET", "customers")).isTrue();
        assertThat(AdminProfileApiProxyController.allowedRoute("GET", "customers/" + id)).isTrue();
        for (String path : new String[]{"customers/" + id + "/orders", "customers/%2e%2e", "../internal",
                "customers/00000000-0000-0000-0000-000000000000", "profiles"})
            assertThat(AdminProfileApiProxyController.allowedRoute("GET", path)).as(path).isFalse();
        for (String method : new String[]{"POST", "PUT", "PATCH", "DELETE"})
            assertThat(AdminProfileApiProxyController.allowedRoute(method, "customers")).isFalse();
    }

    @Test void queryIsSearchAllowlistOnListOnly() throws Exception {
        for (String query : new String[]{"target=http://evil", "limit=1&limit=2", "limit=101", "offset=-1",
                "status=UNKNOWN", "status=", "q=", "q=" + "a".repeat(101), "%ZZ=1"}) {
            var request = request("GET", "customers"); request.setQueryString(query);
            assertThat(controller.forward(token("CUSTOMER_PROFILE_VIEW#GLOBAL"), request).getStatusCode().value()).as(query).isEqualTo(400);
        }
        var detail = request("GET", "customers/" + id); detail.setQueryString("limit=1");
        assertThat(controller.forward(token("CUSTOMER_PROFILE_VIEW#GLOBAL"), detail).getStatusCode().value()).isEqualTo(400);
        var ok = request("GET", "customers"); ok.setQueryString("limit=50&offset=0&q=nguyen+van&status=ACTIVE");
        assertThat(controller.forward(token("CUSTOMER_PROFILE_VIEW#GLOBAL"), ok).getStatusCode().value()).isEqualTo(503);
    }

    @Test void forwardsOnlyVerifiedJwtWithoutSecretsOrRedirects() throws Exception {
        var headers = new AtomicReference<Headers>(); var receivedPath = new AtomicReference<String>();
        var status = new AtomicReference<>(200);
        var server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/api/v1/admin/customers", exchange -> {
            headers.set(exchange.getRequestHeaders()); receivedPath.set(exchange.getRequestURI().toString());
            exchange.getResponseHeaders().add("Content-Type", "application/json"); exchange.getResponseHeaders().add("Set-Cookie", "secret=forbidden");
            if (status.get() == 302) exchange.getResponseHeaders().add("Location", "https://evil.test");
            byte[] bytes = status.get() == 200 ? "{\"items\":[],\"total\":0}".getBytes(StandardCharsets.UTF_8) : "{}".getBytes(StandardCharsets.UTF_8);
            exchange.sendResponseHeaders(status.get(), bytes.length); exchange.getResponseBody().write(bytes); exchange.close();
        }); server.start();
        try {
            ReflectionTestUtils.setField(controller, "upstreamUrl", "http://127.0.0.1:" + server.getAddress().getPort());
            var request = request("GET", "customers"); request.setQueryString("limit=50&offset=0&status=ACTIVE");
            request.addHeader("Cookie", "OMAMA_SESSION=opaque"); request.addHeader("Authorization", "Bearer forged"); request.addHeader("X-User-Role", "ADMIN");
            assertThat(controller.forward(token("CUSTOMER_PROFILE_VIEW#GLOBAL"), request).getStatusCode().value()).isEqualTo(503);
            ReflectionTestUtils.setField(controller, "allowInsecureHttp", true);
            var response = controller.forward(token("CUSTOMER_PROFILE_VIEW#GLOBAL"), request);
            assertThat(response.getStatusCode().value()).isEqualTo(200);
            assertThat(receivedPath.get()).isEqualTo("/api/v1/admin/customers?limit=50&offset=0&status=ACTIVE");
            assertThat(headers.get().getFirst("Authorization")).isEqualTo("Bearer server-token");
            for (String name : new String[]{"Cookie", "X-User-Role"}) assertThat(headers.get().getFirst(name)).isNull();
            assertThat(response.getHeaders().getFirst("Set-Cookie")).isNull();
            assertThat(response.getHeaders().getFirst("Cache-Control")).isEqualTo("no-store");
            status.set(302);
            assertThat(controller.forward(token("CUSTOMER_PROFILE_VIEW#GLOBAL"), request("GET", "customers/" + id)).getStatusCode().value()).isEqualTo(502);
        } finally { server.stop(0); }
    }
}
