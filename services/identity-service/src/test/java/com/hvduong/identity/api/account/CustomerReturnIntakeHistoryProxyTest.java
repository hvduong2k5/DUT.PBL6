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

class CustomerReturnIntakeHistoryProxyTest {
    private final UUID owner = UUID.randomUUID();
    private final String order = "11111111-1111-4111-8111-111111111111";
    private final String intake = "00000000-0000-4000-8000-000000000001";
    private final IdentityPrincipalMapper mapper = mock(IdentityPrincipalMapper.class);
    private final CustomerCareApiProxyController controller = new CustomerCareApiProxyController(mapper);
    private final IdentityPrincipalRow principal = new IdentityPrincipalRow();
    private final Jwt jwt = Jwt.withTokenValue("private-token").header("alg", "RS256").issuer("https://issuer.test").subject("customer")
            .claim("principal_type", "CUSTOMER").claim("user_id", owner.toString()).build();
    private void enable() {
        principal.setPrincipalId(owner); principal.setPrincipalType("CUSTOMER"); principal.setProvisioningStatus("ACTIVE");
        when(mapper.findByIssuerAndSubject("https://issuer.test", "customer")).thenReturn(principal);
        ReflectionTestUtils.setField(controller, "enabled", true); ReflectionTestUtils.setField(controller, "returnsEnabled", true);
        ReflectionTestUtils.setField(controller, "returnIntakeHistoryEnabled", true);
    }
    private MockHttpServletRequest request() { return new MockHttpServletRequest("GET", "/api/v1/care-returns-api/returns/orders/" + order + "/intakes"); }
    private String fixture(String items) {
        return "{\"data\":{\"contract_version\":\"care-customer-intakes.v1\",\"order_id\":\"" + order + "\",\"observed_at\":\"2026-12-03T00:00:00Z\",\"order_admission_state\":\"NOT_QUERIED\",\"items\":[" + items + "],\"has_more\":false}}";
    }
    private String pending() { return "{\"intake_id\":\"" + intake + "\",\"created_at\":\"2026-12-03T00:00:00Z\",\"local_state\":\"PENDING_LOCAL\"}"; }
    @Test void requiresIndependentGateActiveCustomerAndExactReadShape() throws Exception {
        enable(); ReflectionTestUtils.setField(controller, "returnIntakeHistoryEnabled", false);
        assertThat(controller.forwardReturns(jwt, request()).getStatusCode().value()).isEqualTo(404);
        ReflectionTestUtils.setField(controller, "returnIntakeHistoryEnabled", true);
        assertThat(controller.forwardReturns(null, request()).getStatusCode().value()).isEqualTo(401);
        principal.setProvisioningStatus("SUSPENDED"); assertThat(controller.forwardReturns(jwt, request()).getStatusCode().value()).isEqualTo(403);
        principal.setProvisioningStatus("ACTIVE"); principal.setPrincipalType("EMPLOYEE"); assertThat(controller.forwardReturns(jwt, request()).getStatusCode().value()).isEqualTo(403);
        principal.setPrincipalType("CUSTOMER"); principal.setPrincipalId(UUID.randomUUID()); assertThat(controller.forwardReturns(jwt, request()).getStatusCode().value()).isEqualTo(403); principal.setPrincipalId(owner);
        for (String raw : new String[]{"customer_id=forged", "limit=1", "after_intake_id=bad", "after_intake_id=" + intake + "&after_intake_id=" + intake, "after_intake_id=%ZZ", "after_intake_id=" + UUID.fromString(intake).toString().toUpperCase() + "X"}) {
            var query = request(); query.setQueryString(raw); assertThat(controller.forwardReturns(jwt, query).getStatusCode().value()).isEqualTo(400);
        }
        var body = request(); body.setContent("x".getBytes(StandardCharsets.UTF_8)); assertThat(controller.forwardReturns(jwt, body).getStatusCode().value()).isEqualTo(400);
        var post = request(); post.setMethod("POST"); assertThat(controller.forwardReturns(jwt, post).getStatusCode().value()).isEqualTo(404);
        var create = new MockHttpServletRequest("POST", "/api/v1/care-returns-api/returns"); assertThat(controller.forwardReturns(jwt, create).getStatusCode().value()).isEqualTo(404);
    }
    @Test void validatesLocalOnlyProjectionAndCursorWithoutLeakingPrivatePayloads() throws Exception {
        enable(); var bytes = new AtomicReference<>(fixture(pending())); var status = new AtomicInteger(200); var calls = new AtomicInteger();
        var server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/api/v1/returns/orders/" + order + "/intakes", exchange -> {
            calls.incrementAndGet(); assertThat(exchange.getRequestMethod()).isEqualTo("GET");
            assertThat(exchange.getRequestHeaders().getFirst("X-User-ID")).isEqualTo(owner.toString());
            assertThat(exchange.getRequestHeaders().getFirst("X-Internal-Token")).isEqualTo("t".repeat(32));
            for (String name : new String[]{"Authorization", "Cookie", "Idempotency-Key", "X-Permissions"}) assertThat(exchange.getRequestHeaders().getFirst(name)).isNull();
            byte[] body = bytes.get().getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type", "application/json"); exchange.getResponseHeaders().set("Retry-After", "5");
            if (status.get() == 307) exchange.getResponseHeaders().set("Location", "/target");
            exchange.sendResponseHeaders(status.get(), body.length); exchange.getResponseBody().write(body); exchange.close();
        }); server.start();
        try {
            ReflectionTestUtils.setField(controller, "upstreamUrl", "http://127.0.0.1:" + server.getAddress().getPort());
            ReflectionTestUtils.setField(controller, "allowInsecureHttp", true); ReflectionTestUtils.setField(controller, "internalToken", "t".repeat(32));
            var forged = request(); forged.addHeader("X-User-ID", UUID.randomUUID()); forged.addHeader("Cookie", "private-cookie"); forged.addHeader("Authorization", "Bearer private");
            var response = controller.forwardReturns(jwt, forged); assertThat(response.getStatusCode().value()).isEqualTo(200); assertThat(response.getHeaders().getFirst("Cache-Control")).isEqualTo("no-store");
            bytes.set(fixture("")); assertThat(controller.forwardReturns(jwt, request()).getStatusCode().value()).isEqualTo(200);
            var next = request(); next.setQueryString("after_intake_id=" + intake); assertThat(controller.forwardReturns(jwt, next).getStatusCode().value()).isEqualTo(200);
            bytes.set(fixture(pending())); assertThat(controller.forwardReturns(jwt, next).getStatusCode().value()).isEqualTo(502);
            String committed = pending().replace("PENDING_LOCAL", "CASE_COMMITTED").replace("}", ",\"case_id\":\"" + intake + "\"}");
            bytes.set(fixture(committed)); assertThat(controller.forwardReturns(jwt, request()).getStatusCode().value()).isEqualTo(200);
            bytes.set(fixture(pending().replace("PENDING_LOCAL", "CANCELLED_LOCAL"))); assertThat(controller.forwardReturns(jwt, request()).getStatusCode().value()).isEqualTo(200);
            for (String invalid : new String[]{fixture(pending()).replace(order, UUID.randomUUID().toString()), fixture(pending()).replace("NOT_QUERIED", "RELEASED"), fixture(pending()).replace("\"items\":", "\"payload\":\"private\",\"items\":"), fixture(pending() + "," + pending()), fixture(pending()).replace("\"intake_id\":", "\"intake_id\":\"duplicate\",\"intake_id\":"), fixture(pending()).replace("\"has_more\":false", "\"has_more\":true"), fixture(committed).replace("\"case_id\":\"" + intake, "\"case_id\":\"" + order), fixture("") + "{}", "{\"padding\":\"" + "x".repeat(65537) + "\"}"}) {
                bytes.set(invalid); assertThat(controller.forwardReturns(jwt, request()).getStatusCode().value()).isEqualTo(502);
            }
            for (int code : new int[]{400, 401, 403, 404, 429, 503}) {
                status.set(code); bytes.set("{\"error\":{\"code\":\"PRIVATE_STATE\",\"message\":\"private reason\"}}");
                var failure = controller.forwardReturns(jwt, request()); assertThat(failure.getStatusCode().value()).isEqualTo(code);
                assertThat(new String(failure.getBody(), StandardCharsets.UTF_8)).doesNotContain("PRIVATE_STATE", "private reason");
            }
            for (int code : new int[]{201, 307, 409}) { status.set(code); bytes.set(fixture("")); assertThat(controller.forwardReturns(jwt, request()).getStatusCode().value()).isEqualTo(502); }
            assertThat(calls.get()).isGreaterThan(15);
        } finally { server.stop(0); }
    }
}
