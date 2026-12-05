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
import static com.hvduong.identity.api.account.ReturnExaminationFixture.*;
import static com.hvduong.identity.api.account.ReturnGoodsFixture.REQUEST;
import static com.hvduong.identity.api.account.ReturnGoodsFixture.WAREHOUSE;
import static com.hvduong.identity.api.account.ReturnGoodsFixture.envelope;
import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

class AdminReturnExaminationProxyTest {
    private final UUID actor = UUID.randomUUID();
    private final IdentityPrincipalMapper principals = mock(IdentityPrincipalMapper.class);
    private final AdminReturnGoodsApiProxyController controller = new AdminReturnGoodsApiProxyController(principals);
    private final AtomicInteger calls = new AtomicInteger(), responseStatus = new AtomicInteger(200);
    private final AtomicReference<String> response = new AtomicReference<>(), body = new AtomicReference<>();
    private HttpServer server;
    private Jwt token(String... grants) {
        return Jwt.withTokenValue("trusted-inspection-token").header("alg", "RS256").issuer("https://issuer.test/realm").subject("employee")
                .claim("principal_type", "EMPLOYEE").claim("user_id", actor.toString()).claim("permission_grants", List.of(grants)).build();
    }
    private Jwt view() { return token("RETURN_GOODS_INSPECTION_VIEW#WAREHOUSE#" + WAREHOUSE, "RETURN_GOODS_INSPECT#GLOBAL", "ORDER_VIEW#BRANCH#BR-01"); }
    private MockHttpServletRequest request(String value) {
        var r = new MockHttpServletRequest(value == null ? "GET" : "POST", PATH);
        r.addHeader("Cookie", "private=secret"); r.addHeader("X-User-Id", "forged");
        if (value != null) { r.setContentType("application/json"); r.addHeader("Idempotency-Key", "original-examination-key"); r.addHeader("traceparent", TRACE); r.setContent(value.getBytes(StandardCharsets.UTF_8)); }
        return r;
    }
    @BeforeEach void setup() throws Exception {
        var row = new IdentityPrincipalRow(); row.setPrincipalId(actor); row.setPrincipalType("EMPLOYEE"); row.setProvisioningStatus("ACTIVE");
        when(principals.findByIssuerAndSubject("https://issuer.test/realm", "employee")).thenReturn(row);
        ReflectionTestUtils.setField(controller, "examinationsEnabled", true); ReflectionTestUtils.setField(controller, "warehouseID", WAREHOUSE); ReflectionTestUtils.setField(controller, "allowHttp", true);
        response.set(envelope(context(actor.toString(), false)));
        server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext(NATIVE, exchange -> {
            calls.incrementAndGet(); body.set(new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8));
            assertThat(exchange.getRequestHeaders().getFirst("Authorization")).isEqualTo("Bearer trusted-inspection-token");
            assertThat(exchange.getRequestHeaders().getFirst("Cookie")).isNull(); assertThat(exchange.getRequestHeaders().getFirst("X-User-Id")).isNull();
            boolean post = exchange.getRequestMethod().equals("POST");
            assertThat(exchange.getRequestHeaders().getFirst("Idempotency-Key")).isEqualTo(post ? "original-examination-key" : null);
            assertThat(exchange.getRequestHeaders().getFirst("traceparent")).isEqualTo(post ? TRACE : null);
            byte[] raw = response.get().getBytes(StandardCharsets.UTF_8); exchange.getResponseHeaders().set("Content-Type", "application/json"); exchange.getResponseHeaders().set("Set-Cookie", "secret");
            exchange.sendResponseHeaders(responseStatus.get(), raw.length); exchange.getResponseBody().write(raw); exchange.close();
        }); server.start(); ReflectionTestUtils.setField(controller, "upstreamUrl", "http://127.0.0.1:" + server.getAddress().getPort());
    }
    @AfterEach void stop() { server.stop(0); }
    @Test void dedicatedGateAndGrantsAreIndependentOfReceivingAndCarePermissions() throws Exception {
        ReflectionTestUtils.setField(controller, "examinationsEnabled", false); assertThat(controller.forwardExamination(view(), request(null)).getStatusCode().value()).isEqualTo(404);
        ReflectionTestUtils.setField(controller, "examinationsEnabled", true);
        assertThat(controller.forwardExamination(null, request(null)).getStatusCode().value()).isEqualTo(401);
        for (String grant : List.of("RETURN_GOODS_VIEW#GLOBAL", "RETURN_GOODS_RECEIVE#GLOBAL", "RETURN_CASE_REVIEW#GLOBAL", "ROLE_ADMIN", "RETURN_GOODS_INSPECTION_VIEW", "RETURN_GOODS_INSPECTION_VIEW#WAREHOUSE#" + REQUEST))
            assertThat(controller.forwardExamination(token(grant), request(null)).getStatusCode().value()).isEqualTo(403);
        assertThat(controller.forwardExamination(token("RETURN_GOODS_INSPECTION_VIEW#GLOBAL"), request(COMMAND)).getStatusCode().value()).isEqualTo(403);
        assertThat(controller.forwardExamination(view(), request(null)).getStatusCode().value()).isEqualTo(200);
        when(principals.findByIssuerAndSubject("https://issuer.test/realm", "employee")).thenReturn(null);
        assertThat(controller.forwardExamination(view(), request(null)).getStatusCode().value()).isEqualTo(403); assertThat(calls.get()).isEqualTo(1);
    }
    @Test void preservesOriginalBytesKeyTraceAndAcceptsOnlyBoundImmutableQuarantineResult() throws Exception {
        response.set(envelope(examination(actor.toString()))); responseStatus.set(201);
        String original = "  " + COMMAND + "\n";
        var result = controller.forwardExamination(view(), request(original)); assertThat(result.getStatusCode().value()).isEqualTo(201); assertThat(body.get()).isEqualTo(original); assertThat(result.getHeaders().getFirst("Set-Cookie")).isNull();
        System.out.println("EXAMINATION_RELAY_RESULT=" + new String(result.getBody(), StandardCharsets.UTF_8));
        System.out.println("EXAMINATION_RELAY_COMMAND=" + body.get().strip());
        responseStatus.set(200); assertThat(controller.forwardExamination(view(), request(original)).getStatusCode().value()).isEqualTo(200);
        for (String field : List.of("inspected_by", "request_id", "warehouse_id", "goods_receipt_id", "scope_hash", "status", "disposition")) {
            var bad = examination(actor.toString()); bad.put(field, field.equals("scope_hash") ? "b".repeat(64) : UUID.randomUUID().toString()); response.set(envelope(bad));
            assertThat(controller.forwardExamination(view(), request(original)).getStatusCode().value()).isEqualTo(502);
        }
        var bad = examination(actor.toString());
        bad.withArray("lines").removeAll().addObject().put("case_line_id", ReturnGoodsFixture.LINE).put("intact_quantity", 0).put("damaged_quantity", 1).put("undetermined_quantity", 0);
        response.set(envelope(bad)); assertThat(controller.forwardExamination(view(), request(original)).getStatusCode().value()).isEqualTo(502);
    }
    @Test void rejectsAmbiguousIngressAndOversizedOrMismatchedContext() throws Exception {
        for (String bad : List.of("{}", COMMAND + "{}", COMMAND.replace("\"reason\":", "\"Reason\":"), COMMAND.replace("\"reason\":", "\"scope_hash\":\"a\",\"reason\":"), COMMAND.replace("intact_quantity\":1", "intact_quantity\":-1"), COMMAND.replace("intact_quantity\":1", "intact_quantity\":2147483648"), COMMAND.replace("intact_quantity\":1", "intact_quantity\":2147483647").replace("damaged_quantity\":0", "damaged_quantity\":1"), COMMAND.replace("intact_quantity\":1", "intact_quantity\":0"), COMMAND.replace("Original private reason", "é".repeat(501))))
            assertThat(controller.forwardExamination(view(), request(bad)).getStatusCode().value()).isEqualTo(400);
        var r = request(COMMAND); r.addHeader("traceparent", TRACE); assertThat(controller.forwardExamination(view(), r).getStatusCode().value()).isEqualTo(400);
        r = request(COMMAND); r.removeHeader("traceparent"); r.addHeader("traceparent", TRACE.replace("1234567890abcdef1234567890abcdef", "0".repeat(32))); assertThat(controller.forwardExamination(view(), r).getStatusCode().value()).isEqualTo(400);
        r = request(null); r.setQueryString(""); assertThat(controller.forwardExamination(view(), r).getStatusCode().value()).isEqualTo(400);
        r = request(null); r.setContent(new byte[]{1}); assertThat(controller.forwardExamination(view(), r).getStatusCode().value()).isEqualTo(400);
        r = request(COMMAND); r.setContent(new byte[]{(byte) 0xc3, 0x28}); assertThat(controller.forwardExamination(view(), r).getStatusCode().value()).isEqualTo(400);
        assertThat(controller.forwardExamination(view(), request(" ".repeat(16385))).getStatusCode().value()).isEqualTo(413); assertThat(calls.get()).isZero();
        for (boolean inspected : List.of(false, true)) {
            response.set(envelope(context(actor.toString(), inspected))); var result = controller.forwardExamination(view(), request(null));
            assertThat(result.getStatusCode().value()).isEqualTo(200); System.out.println("EXAMINATION_RELAY_CONTEXT=" + new String(result.getBody(), StandardCharsets.UTF_8));
        }
        var bad = context(actor.toString(), true); bad.withObject("/goods_receipt").put("receipt_id", REQUEST); response.set(envelope(bad)); assertThat(controller.forwardExamination(view(), request(null)).getStatusCode().value()).isEqualTo(502);
        bad = context(actor.toString(), true); bad.withObject("/goods_receipt").withArray("lines").removeAll().addObject().put("case_line_id", ReturnGoodsFixture.LINE).put("received_quantity", 2); response.set(envelope(bad)); assertThat(controller.forwardExamination(view(), request(null)).getStatusCode().value()).isEqualTo(502);
        for (String raw : List.of(" ".repeat(32769), envelope(context(actor.toString(), true).put("private_reason", "secret")), envelope(context(actor.toString(), false)) + "{}")) { response.set(raw); assertThat(controller.forwardExamination(view(), request(null)).getStatusCode().value()).isEqualTo(502); }
        responseStatus.set(307); assertThat(controller.forwardExamination(view(), request(null)).getStatusCode().value()).isEqualTo(502);
        responseStatus.set(409); response.set("private database error"); var result = controller.forwardExamination(view(), request(COMMAND)); assertThat(result.getStatusCode().value()).isEqualTo(409); assertThat(new String(result.getBody(), StandardCharsets.UTF_8)).doesNotContain("private database error");
        System.out.println("EXAMINATION_RELAY_ERROR=" + new String(result.getBody(), StandardCharsets.UTF_8));
    }
    @Test void rejectsInactiveForeignEmployeeAndMismatchedIdentityBeforeNetwork() throws Exception {
        var row = new IdentityPrincipalRow(); row.setPrincipalId(actor); row.setPrincipalType("EMPLOYEE"); row.setProvisioningStatus("SUSPENDED");
        when(principals.findByIssuerAndSubject("https://issuer.test/realm", "employee")).thenReturn(row);
        assertThat(controller.forwardExamination(view(), request(null)).getStatusCode().value()).isEqualTo(403);
        row.setProvisioningStatus("ACTIVE"); row.setPrincipalType("CUSTOMER"); assertThat(controller.forwardExamination(view(), request(null)).getStatusCode().value()).isEqualTo(403);
        row.setPrincipalType("EMPLOYEE"); row.setPrincipalId(UUID.randomUUID()); assertThat(controller.forwardExamination(view(), request(null)).getStatusCode().value()).isEqualTo(403); assertThat(calls.get()).isZero();
    }
}
