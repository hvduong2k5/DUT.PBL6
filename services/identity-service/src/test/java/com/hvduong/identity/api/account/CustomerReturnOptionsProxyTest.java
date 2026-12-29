package com.hvduong.identity.api.account;

import com.hvduong.identity.api.account.impl.CustomerCareApiProxyController;
import com.hvduong.identity.domain.entity.IdentityPrincipalRow;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IdentityPrincipalMapper;
import com.sun.net.httpserver.HttpServer;
import org.junit.jupiter.api.Test;
import org.springframework.mock.web.MockHttpServletRequest;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.test.util.ReflectionTestUtils;

import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicReference;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

class CustomerReturnOptionsProxyTest {
    private final UUID owner = UUID.randomUUID();
    private final UUID order = UUID.randomUUID();
    private final IdentityPrincipalMapper mapper = mock(IdentityPrincipalMapper.class);
    private final CustomerCareApiProxyController controller = new CustomerCareApiProxyController(mapper);
    private final IdentityPrincipalRow principal = new IdentityPrincipalRow();
    private final Jwt jwt = Jwt.withTokenValue("private-token").header("alg", "RS256").issuer("https://issuer.test").subject("customer")
            .claim("principal_type", "CUSTOMER").claim("user_id", owner.toString()).build();

    private void enable() {
        principal.setPrincipalId(owner); principal.setPrincipalType("CUSTOMER"); principal.setProvisioningStatus("ACTIVE");
        when(mapper.findByIssuerAndSubject("https://issuer.test", "customer")).thenReturn(principal);
        ReflectionTestUtils.setField(controller, "enabled", true);
        ReflectionTestUtils.setField(controller, "returnsEnabled", true);
        ReflectionTestUtils.setField(controller, "returnOptionsEnabled", true);
    }
    private MockHttpServletRequest request() {
        return new MockHttpServletRequest("GET", "/api/v1/care-returns-api/returns/orders/" + order + "/intake-options");
    }
    private String fixture() {
        return "{\"data\":{\"contract_version\":\"care-return-options.v1\",\"order_id\":\"" + order + "\",\"captured_at\":\"2026-12-03T00:00:00Z\",\"eligibility_expires_at\":\"2026-12-04T00:00:00Z\",\"resolution\":\"RETURN_AND_REFUND\",\"max_requested_lines\":50,\"max_evidence_files\":6,\"lines\":[{\"order_line_id\":\"line-1\",\"sku\":\"SKU-1\",\"product_name\":\"Product\",\"purchased_quantity\":3,\"order_reported_available_quantity\":2}]}}";
    }
    @Test void requiresIndependentGateActiveCustomerAndExactReadShape() throws Exception {
        enable(); ReflectionTestUtils.setField(controller, "returnOptionsEnabled", false);
        assertThat(controller.forwardReturns(jwt, request()).getStatusCode().value()).isEqualTo(404);
        ReflectionTestUtils.setField(controller, "returnOptionsEnabled", true);
        assertThat(controller.forwardReturns(null, request()).getStatusCode().value()).isEqualTo(401);
        principal.setProvisioningStatus("SUSPENDED");
        assertThat(controller.forwardReturns(jwt, request()).getStatusCode().value()).isEqualTo(403);
        principal.setProvisioningStatus("ACTIVE"); principal.setPrincipalType("EMPLOYEE");
        assertThat(controller.forwardReturns(jwt, request()).getStatusCode().value()).isEqualTo(403);
        principal.setPrincipalType("CUSTOMER");
        var query = request(); query.setQueryString("customer_id=forged");
        assertThat(controller.forwardReturns(jwt, query).getStatusCode().value()).isEqualTo(400);
        var body = request(); body.setContent("x".getBytes(StandardCharsets.UTF_8));
        assertThat(controller.forwardReturns(jwt, body).getStatusCode().value()).isEqualTo(400);
        var post = request(); post.setMethod("POST");
        assertThat(controller.forwardReturns(jwt, post).getStatusCode().value()).isEqualTo(404);
        var create = new MockHttpServletRequest("POST", "/api/v1/care-returns-api/returns");
        assertThat(controller.forwardReturns(jwt, create).getStatusCode().value()).isEqualTo(404);
    }
    @Test void boundsAndValidatesPrivateProviderBeforeCustomerProjection() throws Exception {
        enable(); var responseBody = new AtomicReference<>(fixture()); var status = new AtomicInteger(200); var calls = new AtomicInteger();
        var server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/api/v1/returns/orders/" + order + "/intake-options", exchange -> {
            calls.incrementAndGet();
            assertThat(exchange.getRequestMethod()).isEqualTo("GET");
            assertThat(exchange.getRequestHeaders().getFirst("X-User-ID")).isEqualTo(owner.toString());
            assertThat(exchange.getRequestHeaders().getFirst("X-Internal-Token")).isEqualTo("t".repeat(32));
            for (String header : new String[]{"Authorization", "Cookie", "Idempotency-Key", "X-Permissions"}) assertThat(exchange.getRequestHeaders().getFirst(header)).isNull();
            byte[] bytes = responseBody.get().getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type", "application/json"); exchange.getResponseHeaders().set("Retry-After", "5");
            exchange.sendResponseHeaders(status.get(), bytes.length); exchange.getResponseBody().write(bytes); exchange.close();
        }); server.start();
        try {
            ReflectionTestUtils.setField(controller, "upstreamUrl", "http://127.0.0.1:" + server.getAddress().getPort());
            ReflectionTestUtils.setField(controller, "allowInsecureHttp", true); ReflectionTestUtils.setField(controller, "internalToken", "t".repeat(32));
            var forged = request(); forged.addHeader("X-User-ID", UUID.randomUUID()); forged.addHeader("Cookie", "private-cookie"); forged.addHeader("Authorization", "Bearer private"); forged.addHeader("Idempotency-Key", "not-forwarded");
            var result = controller.forwardReturns(jwt, forged);
            assertThat(result.getStatusCode().value()).isEqualTo(200); assertThat(result.getHeaders().getFirst("Cache-Control")).isEqualTo("no-store");
            assertThat(new String(result.getBody(), StandardCharsets.UTF_8)).isEqualTo(fixture());
            for (String invalid : new String[]{fixture().replace(order.toString(), UUID.randomUUID().toString()), fixture().replace("\"lines\":", "\"address\":\"private\",\"lines\":"), fixture().replace("\"sku\":\"SKU-1\"", "\"sku\":\"a\",\"sku\":\"b\""), fixture().replace("quantity\":2", "quantity\":4"), fixture() + "{}", "{\"large\":\"" + "x".repeat(1048577) + "\"}"}) {
                responseBody.set(invalid); assertThat(controller.forwardReturns(jwt, request()).getStatusCode().value()).isEqualTo(502);
            }
            for (int code : new int[]{400, 404, 409, 429, 503}) {
                status.set(code); responseBody.set("{\"error\":{\"code\":\"PRIVATE_ORDER_STATE\",\"message\":\"private address\"}}");
                var failure = controller.forwardReturns(jwt, request()); assertThat(failure.getStatusCode().value()).isEqualTo(code);
                assertThat(new String(failure.getBody(), StandardCharsets.UTF_8)).doesNotContain("PRIVATE_ORDER_STATE", "private address");
            }
            status.set(201); responseBody.set(fixture()); assertThat(controller.forwardReturns(jwt, request()).getStatusCode().value()).isEqualTo(502);
            assertThat(calls.get()).isGreaterThan(10);
        } finally { server.stop(0); }
    }
}
