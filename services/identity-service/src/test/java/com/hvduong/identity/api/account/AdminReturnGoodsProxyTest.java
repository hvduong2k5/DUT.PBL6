package com.hvduong.identity.api.account;

import com.hvduong.identity.api.account.impl.AdminReturnGoodsApiProxyController;
import com.hvduong.identity.domain.entity.IdentityPrincipalRow;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IdentityPrincipalMapper;
import com.sun.net.httpserver.HttpServer;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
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
import static com.hvduong.identity.api.account.ReturnGoodsFixture.*;
import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

class AdminReturnGoodsProxyTest {
    private final UUID actor = UUID.randomUUID();
    private final IdentityPrincipalMapper principals = mock(IdentityPrincipalMapper.class);
    private final AdminReturnGoodsApiProxyController controller = new AdminReturnGoodsApiProxyController(principals);
    private final AtomicInteger calls = new AtomicInteger();
    private final AtomicReference<String> response = new AtomicReference<>();
    private final AtomicReference<String> body = new AtomicReference<>();
    private final AtomicInteger responseStatus = new AtomicInteger(200);
    private HttpServer server;
    private Jwt token(String... grants) {
        return Jwt.withTokenValue("trusted-warehouse-token").header("alg", "RS256").issuer("https://issuer.test/realm").subject("employee")
                .claim("principal_type", "EMPLOYEE").claim("user_id", actor.toString()).claim("permission_grants", List.of(grants)).build();
    }
    private Jwt view() { return token("RETURN_GOODS_VIEW#WAREHOUSE#" + WAREHOUSE, "RETURN_GOODS_RECEIVE#WAREHOUSE#" + WAREHOUSE, "ORDER_VIEW#BRANCH#BR-01"); }
    private MockHttpServletRequest request(String value) {
        var request = new MockHttpServletRequest(value == null ? "GET" : "POST", PATH);
        request.addHeader("Cookie", "private=secret"); request.addHeader("X-User-Id", "forged");
        if (value != null) { request.setContentType("application/json"); request.addHeader("Idempotency-Key", "return-goods-original-key"); request.setContent(value.getBytes(StandardCharsets.UTF_8)); }
        return request;
    }
    @BeforeEach void setup() throws Exception {
        var row = new IdentityPrincipalRow(); row.setPrincipalId(actor); row.setPrincipalType("EMPLOYEE"); row.setProvisioningStatus("ACTIVE");
        when(principals.findByIssuerAndSubject("https://issuer.test/realm", "employee")).thenReturn(row);
        ReflectionTestUtils.setField(controller, "enabled", true); ReflectionTestUtils.setField(controller, "warehouseID", WAREHOUSE); ReflectionTestUtils.setField(controller, "allowHttp", true);
        response.set(envelope(context(actor.toString(), false)));
        server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext(NATIVE, exchange -> {
            calls.incrementAndGet(); body.set(new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8));
            assertThat(exchange.getRequestHeaders().getFirst("Authorization")).isEqualTo("Bearer trusted-warehouse-token");
            assertThat(exchange.getRequestHeaders().getFirst("Cookie")).isNull(); assertThat(exchange.getRequestHeaders().getFirst("X-User-Id")).isNull();
            assertThat(exchange.getRequestHeaders().getFirst("Idempotency-Key")).isEqualTo(exchange.getRequestMethod().equals("POST") ? "return-goods-original-key" : null);
            byte[] raw = response.get().getBytes(StandardCharsets.UTF_8); exchange.getResponseHeaders().set("Content-Type", "application/json"); exchange.getResponseHeaders().set("Set-Cookie", "secret"); exchange.getResponseHeaders().set("Retry-After", "3");
            exchange.sendResponseHeaders(responseStatus.get(), raw.length); exchange.getResponseBody().write(raw); exchange.close();
        }); server.start(); ReflectionTestUtils.setField(controller, "upstreamUrl", "http://127.0.0.1:" + server.getAddress().getPort());
    }
    @AfterEach void stop() { server.stop(0); }
    @Test void gatesAndRequiresDedicatedMatchingWarehouseGrantsAndActiveBoundEmployee() throws Exception {
        ReflectionTestUtils.setField(controller, "enabled", false); assertThat(controller.forward(view(), request(null)).getStatusCode().value()).isEqualTo(404); ReflectionTestUtils.setField(controller, "enabled", true);
        assertThat(controller.forward(null, request(null)).getStatusCode().value()).isEqualTo(401);
        for (String grant : List.of("ROLE_ADMIN", "RETURN_CASE_VIEW#GLOBAL", "RETURN_CASE_REVIEW#GLOBAL", "RETURN_GOODS_VIEW", "RETURN_GOODS_VIEW#WAREHOUSE#" + REQUEST, "RETURN_GOODS_VIEW#BRANCH#BR-01")) assertThat(controller.forward(token(grant), request(null)).getStatusCode().value()).isEqualTo(403);
        assertThat(controller.forward(token("RETURN_GOODS_VIEW#GLOBAL"), request(COMMAND)).getStatusCode().value()).isEqualTo(403);
        assertThat(controller.forward(view(), request(null)).getStatusCode().value()).isEqualTo(200);
        when(principals.findByIssuerAndSubject("https://issuer.test/realm", "employee")).thenReturn(null); assertThat(controller.forward(view(), request(null)).getStatusCode().value()).isEqualTo(403);
        assertThat(calls.get()).isEqualTo(1);
    }
    @Test void rejectsAmbiguousCommandsQueryBodyAndMisconfiguredOriginBeforeNetwork() throws Exception {
        for (String bad : List.of("{}", COMMAND + "{}", COMMAND.replace("\"reason\":", "\"Reason\":"), COMMAND.replace("\"reason\":", "\"scope_hash\":\"b\",\"reason\":"), COMMAND.replace("received_quantity\":1", "received_quantity\":-1"), COMMAND.replace("Original private reason", " "), COMMAND.replace("Original private reason", "é".repeat(501)))) assertThat(controller.forward(view(), request(bad)).getStatusCode().value()).isEqualTo(400);
        assertThat(controller.forward(view(), request(" ".repeat(16385))).getStatusCode().value()).isEqualTo(413);
        var get = request(null); get.setContent(new byte[]{1}); assertThat(controller.forward(view(), get).getStatusCode().value()).isEqualTo(400);
        get = request(null); get.setQueryString(""); assertThat(controller.forward(view(), get).getStatusCode().value()).isEqualTo(400);
        var post = request(COMMAND); post.addHeader("Idempotency-Key", "second-original-key"); assertThat(controller.forward(view(), post).getStatusCode().value()).isEqualTo(400);
        for (String base : List.of("http://127.0.0.1/api", "https://user@host", "https://host?x=y", "https://host#fragment")) { ReflectionTestUtils.setField(controller, "upstreamUrl", base); assertThat(controller.forward(view(), request(null)).getStatusCode().value()).isEqualTo(503); }
        assertThat(calls.get()).isZero();
    }
    @Test void preservesBytesAndOriginalReplayOnlyWhileValidatingAllReceiptBindings() throws Exception {
        response.set(envelope(receipt(actor.toString()))); responseStatus.set(201);
        String original = "  " + COMMAND + "\n";
        var result = controller.forward(view(), request(original)); assertThat(result.getStatusCode().value()).isEqualTo(201); assertThat(body.get()).isEqualTo(original); assertThat(result.getHeaders().getFirst("Set-Cookie")).isNull();
        responseStatus.set(200); assertThat(controller.forward(view(), request(original)).getStatusCode().value()).isEqualTo(200); assertThat(body.get()).isEqualTo(original);
        for (String field : List.of("received_by", "request_id", "warehouse_id", "scope_hash")) {
            var bad = receipt(actor.toString()); bad.put(field, field.equals("scope_hash") ? "b".repeat(64) : UUID.randomUUID().toString()); response.set(envelope(bad));
            assertThat(controller.forward(view(), request(original)).getStatusCode().value()).isEqualTo(502);
        }
    }
    @Test void rejectsForeignPrivateDuplicateLargeAndRedirectedProviderDataAndRedactsErrors() throws Exception {
        for (String bad : List.of(envelope(context(actor.toString(), false)) + "{}", envelope(context(actor.toString(), false)).replace("\"revision\":1", "\"revision\":1,\"revision\":1"), " ".repeat(32769), envelope(context(actor.toString(), true).put("private", "secret")))) {
            response.set(bad); assertThat(controller.forward(view(), request(null)).getStatusCode().value()).isEqualTo(502);
        }
        var bad = context(actor.toString(), true); bad.withObject("/receipt").put("scope_hash", "b".repeat(64)); response.set(envelope(bad)); assertThat(controller.forward(view(), request(null)).getStatusCode().value()).isEqualTo(502);
        responseStatus.set(307); assertThat(controller.forward(view(), request(null)).getStatusCode().value()).isEqualTo(502);
        responseStatus.set(429); response.set("private upstream error"); var result = controller.forward(view(), request(null)); assertThat(result.getStatusCode().value()).isEqualTo(429); assertThat(result.getHeaders().getFirst("Retry-After")).isEqualTo("3"); assertThat(new String(result.getBody(), StandardCharsets.UTF_8)).doesNotContain("private upstream error");
    }
}
