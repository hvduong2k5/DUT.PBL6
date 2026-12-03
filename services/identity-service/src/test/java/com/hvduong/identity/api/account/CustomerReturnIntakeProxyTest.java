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

class CustomerReturnIntakeProxyTest {
    private final UUID owner = UUID.randomUUID();
    private final String order = "11111111-1111-4111-8111-111111111111";
    private final String caseId = "22222222-2222-4222-8222-222222222222";
    private final String key = "original-intake-key-123456";
    private final IdentityPrincipalMapper mapper = mock(IdentityPrincipalMapper.class);
    private final CustomerCareApiProxyController controller = new CustomerCareApiProxyController(mapper);
    private final IdentityPrincipalRow principal = new IdentityPrincipalRow();
    private final Jwt jwt = Jwt.withTokenValue("private").header("alg", "RS256").issuer("https://issuer.test").subject("customer")
            .claim("principal_type", "CUSTOMER").claim("user_id", owner.toString()).build();
    private String command() { return "{\n \"order_id\":\"" + order + "\",\"requested_resolution\":\"RETURN_AND_REFUND\",\"reason_code\":\"DAMAGED\",\"customer_note\":\"giữ nguyên\",\"lines\":[{\"order_line_id\":\"line-1\",\"quantity\":1}],\"evidence_file_ids\":[]}\n"; }
    private String receipt() { return "{\"data\":{\"contract_version\":\"care-return-intake-receipt.v1\",\"case_id\":\"" + caseId + "\",\"order_id\":\"" + order + "\",\"created_at\":\"2026-12-04T00:00:00.123456Z\"}}"; }
    private void enable() {
        principal.setPrincipalId(owner); principal.setPrincipalType("CUSTOMER"); principal.setProvisioningStatus("ACTIVE");
        when(mapper.findByIssuerAndSubject("https://issuer.test", "customer")).thenReturn(principal);
        for (String field : new String[]{"enabled", "returnsEnabled", "returnIntakeHistoryEnabled", "returnCreateEnabled", "allowInsecureHttp"}) ReflectionTestUtils.setField(controller, field, true);
        ReflectionTestUtils.setField(controller, "internalToken", "t".repeat(32));
    }
    private MockHttpServletRequest request(String body) {
        var request = new MockHttpServletRequest("POST", "/api/v1/care-returns-api/returns/intakes");
        request.setContentType("application/json"); request.addHeader("Idempotency-Key", key);
        request.setContent(body.getBytes(StandardCharsets.UTF_8)); return request;
    }
    @Test void gatesIdentityRouteAndValidationBeforeAnyProviderCall() throws Exception {
        enable(); ReflectionTestUtils.setField(controller, "upstreamUrl", "http://127.0.0.1:1");
        for (String field : new String[]{"enabled", "returnsEnabled", "returnIntakeHistoryEnabled", "returnCreateEnabled"}) {
            ReflectionTestUtils.setField(controller, field, false); assertThat(controller.forwardReturns(jwt, request(command())).getStatusCode().value()).isEqualTo(404);
            ReflectionTestUtils.setField(controller, field, true);
        }
        assertThat(controller.forwardReturns(null, request(command())).getStatusCode().value()).isEqualTo(401);
        principal.setPrincipalType("EMPLOYEE"); assertThat(controller.forwardReturns(jwt, request(command())).getStatusCode().value()).isEqualTo(403); principal.setPrincipalType("CUSTOMER");
        principal.setProvisioningStatus("SUSPENDED"); assertThat(controller.forwardReturns(jwt, request(command())).getStatusCode().value()).isEqualTo(403); principal.setProvisioningStatus("ACTIVE");
        for (String query : new String[]{"", "customer_id=forged"}) { var req = request(command()); req.setQueryString(query); assertThat(controller.forwardReturns(jwt, req).getStatusCode().value()).isEqualTo(400); }
        var legacy = request(command()); legacy.setRequestURI("/api/v1/care-returns-api/returns"); assertThat(controller.forwardReturns(jwt, legacy).getStatusCode().value()).isEqualTo(404);
        var duplicate = request(command()); duplicate.addHeader("Idempotency-Key", key); assertThat(controller.forwardReturns(jwt, duplicate).getStatusCode().value()).isEqualTo(400);
        var media = request(command()); media.setContentType("application/json; broken"); assertThat(controller.forwardReturns(jwt, media).getStatusCode().value()).isEqualTo(415);
        for (String body : new String[]{"{}", command() + "{}", command().replace("\"quantity\":1", "\"quantity\":1,\"quantity\":1"),
                command().replace("\"quantity\":1", "\"quantity\":1.0"), command().replace("\"quantity\":1", "\"quantity\":2147483648"),
                command().replace("\"customer_note\":", "\"customer_id\":\"forged\",\"customer_note\":"), command().replace("\"evidence_file_ids\":[]", "\"evidence_file_ids\":null"),
                command().replace("DAMAGED", "ế".repeat(17)), command().replace("\"order_line_id\":", "\"Order_line_id\":"), command().replace(order, "00000000-0000-0000-0000-000000000000")}) {
            assertThat(controller.forwardReturns(jwt, request(body)).getStatusCode().value()).as(body).isEqualTo(400);
        }
        var invalidUtf8 = request(command()); invalidUtf8.setContent(new byte[]{(byte)255}); assertThat(controller.forwardReturns(jwt, invalidUtf8).getStatusCode().value()).isEqualTo(400);
        assertThat(controller.forwardReturns(jwt, request(" ".repeat(65537))).getStatusCode().value()).isEqualTo(413);
    }
    @Test void preservesRetryBytesAndRejectsUnboundPrivateOrAmbiguousReceipts() throws Exception {
        enable(); var bytes = new AtomicReference<>(receipt()); var status = new AtomicInteger(201); var calls = new AtomicInteger();
        var server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/api/v1/returns/intakes", exchange -> {
            calls.incrementAndGet(); assertThat(exchange.getRequestMethod()).isEqualTo("POST");
            assertThat(exchange.getRequestBody().readAllBytes()).isEqualTo(command().getBytes(StandardCharsets.UTF_8));
            assertThat(exchange.getRequestHeaders().getFirst("Idempotency-Key")).isEqualTo(key);
            assertThat(exchange.getRequestHeaders().getFirst("X-User-ID")).isEqualTo(owner.toString());
            assertThat(exchange.getRequestHeaders().getFirst("X-Internal-Token")).isEqualTo("t".repeat(32));
            for (String header : new String[]{"Cookie", "Authorization", "X-Permissions"}) assertThat(exchange.getRequestHeaders().getFirst(header)).isNull();
            byte[] body = bytes.get().getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type", "application/json"); exchange.getResponseHeaders().set("Retry-After", "5");
            exchange.getResponseHeaders().set("Set-Cookie", "private-cookie"); exchange.getResponseHeaders().set("Location", "/private");
            exchange.sendResponseHeaders(status.get(), body.length); exchange.getResponseBody().write(body); exchange.close();
        }); server.start();
        try {
            ReflectionTestUtils.setField(controller, "upstreamUrl", "http://127.0.0.1:" + server.getAddress().getPort());
            for (int code : new int[]{201, 200}) {
                status.set(code); var req = request(command()); req.addHeader("X-User-ID", UUID.randomUUID()); req.addHeader("Cookie", "forged"); req.addHeader("Authorization", "Bearer forged");
                int before = calls.get(); var response = controller.forwardReturns(jwt, req);
                assertThat(calls.get()).isEqualTo(before + 1); assertThat(response.getStatusCode().value()).isEqualTo(code);
                assertThat(new String(response.getBody(), StandardCharsets.UTF_8)).isEqualTo(receipt());
                assertThat(response.getHeaders().getFirst("Cache-Control")).isEqualTo("no-store"); assertThat(response.getHeaders().getFirst("Set-Cookie")).isNull(); assertThat(response.getHeaders().getFirst("Location")).isNull();
            }
            for (String invalid : new String[]{receipt().replace(order, caseId), receipt().replace("\"created_at\":", "\"customer_id\":\"private\",\"created_at\":"),
                    receipt().replace("\"case_id\":", "\"case_id\":\"duplicate\",\"case_id\":"), receipt() + "{}", receipt().replace(caseId, "00000000-0000-0000-0000-000000000000"),
                    receipt().replace("2026-12-04", "2026-02-30"), "{\"padding\":\"" + "x".repeat(65537) + "\"}"}) {
                bytes.set(invalid); assertThat(controller.forwardReturns(jwt, request(command())).getStatusCode().value()).isEqualTo(502);
            }
            for (int code : new int[]{400, 401, 403, 404, 409, 413, 415, 429, 500, 502, 503, 202, 307}) {
                status.set(code); bytes.set("{\"code\":\"PRIVATE_STATE\",\"message\":\"private reason\"}"); int before = calls.get();
                var response = controller.forwardReturns(jwt, request(command())); assertThat(calls.get()).isEqualTo(before + 1);
                assertThat(response.getStatusCode().value()).isEqualTo(code == 202 || code == 307 ? 502 : code);
                assertThat(new String(response.getBody(), StandardCharsets.UTF_8)).doesNotContain("PRIVATE_STATE", "private reason");
            }
        } finally { server.stop(0); }
    }
}
