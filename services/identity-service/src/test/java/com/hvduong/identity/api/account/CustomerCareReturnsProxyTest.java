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

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

class CustomerCareReturnsProxyTest {
    private final UUID customerId = UUID.randomUUID();
    private final UUID caseId = UUID.randomUUID();
    private final IdentityPrincipalMapper mapper = mock(IdentityPrincipalMapper.class);
    private final CustomerCareApiProxyController controller = new CustomerCareApiProxyController(mapper);
    private final IdentityPrincipalRow principal = new IdentityPrincipalRow();

    private Jwt customer() {
        principal.setPrincipalId(customerId); principal.setPrincipalType("CUSTOMER"); principal.setProvisioningStatus("ACTIVE");
        when(mapper.findByIssuerAndSubject("https://issuer.test", "customer")).thenReturn(principal);
        return Jwt.withTokenValue("private-access-token").header("alg", "RS256").issuer("https://issuer.test").subject("customer")
                .claim("principal_type", "CUSTOMER").claim("user_id", customerId.toString()).build();
    }
    private void enable() {
        ReflectionTestUtils.setField(controller, "enabled", true);
        ReflectionTestUtils.setField(controller, "returnsEnabled", true);
    }
    private MockHttpServletRequest request(String method, String path) {
        var request = new MockHttpServletRequest(method, "/api/v1/care-returns-api/" + path);
        request.setContentType("application/json"); request.setContent("{\"message\":\"Proof\",\"expected_revision\":2}".getBytes(StandardCharsets.UTF_8));
        request.addHeader("Idempotency-Key", "stable-return-key-12345");
        return request;
    }
    @Test void defaultsOffAndBlocksCreationStaffRoutesAndForgedQueries() throws Exception {
        var jwt = customer();
        assertThat(controller.forwardReturns(jwt, request("GET", "returns")).getStatusCode().value()).isEqualTo(404);
        enable();
        for (String path : new String[]{"returns", "tickets", "admin/returns/cases/"+caseId+"/actions", "returns/"+caseId+"/actions", "returns/../tickets"}) {
            assertThat(controller.forwardReturns(jwt, request("POST", path)).getStatusCode().value()).isEqualTo(404);
        }
        for (String query : new String[]{"customer_id=forged", "page=1&page=2", "pageSize=101", "page=-1", "status=REFUNDED", "q=secret"}) {
            var request = request("GET", "returns"); request.setQueryString(query);
            assertThat(controller.forwardReturns(jwt, request).getStatusCode().value()).isEqualTo(400);
        }
        var upload = request("POST", "media/upload-sessions");
        upload.setContent("{\"purpose\":\"TICKET_ATTACHMENT\"}".getBytes(StandardCharsets.UTF_8));
        ReflectionTestUtils.setField(controller,"upstreamUrl","https://care.test");
        ReflectionTestUtils.setField(controller,"internalToken","t".repeat(32));
        assertThat(controller.forwardReturns(jwt,upload).getStatusCode().value()).isEqualTo(400);
        principal.setProvisioningStatus("SUSPENDED");
        assertThat(controller.forwardReturns(jwt,request("GET","returns")).getStatusCode().value()).isEqualTo(403);
        assertThat(controller.forwardReturns(null,request("GET","returns")).getStatusCode().value()).isEqualTo(401);
    }
    @Test void derivesPrincipalAndPreservesSupplementReplayWithoutCredentialLeakage() throws Exception {
        var jwt = customer(); enable();
        var calls = new AtomicInteger();
        var server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0),0);
        server.createContext("/api/v1/returns/"+caseId+"/supplements", exchange -> {
            assertThat(exchange.getRequestHeaders().getFirst("X-User-ID")).isEqualTo(customerId.toString());
            assertThat(exchange.getRequestHeaders().getFirst("X-Internal-Token")).isEqualTo("t".repeat(32));
            assertThat(exchange.getRequestHeaders().getFirst("Idempotency-Key")).isEqualTo("stable-return-key-12345");
            for(String header:new String[]{"Authorization","Cookie","X-Permissions"}) assertThat(exchange.getRequestHeaders().getFirst(header)).isNull();
            assertThat(new String(exchange.getRequestBody().readAllBytes(),StandardCharsets.UTF_8)).contains("expected_revision");
            byte[] body="{\"messageId\":\"test-supplement\",\"message\":\"Proof\"}".getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type","application/json");
            exchange.sendResponseHeaders(calls.incrementAndGet()==1 ? 201 : 200,body.length); exchange.getResponseBody().write(body); exchange.close();
        }); server.start();
        try {
            ReflectionTestUtils.setField(controller,"upstreamUrl","http://127.0.0.1:"+server.getAddress().getPort());
            ReflectionTestUtils.setField(controller,"allowInsecureHttp",true); ReflectionTestUtils.setField(controller,"internalToken","t".repeat(32));
            var request=request("POST","returns/"+caseId+"/supplements");
            request.addHeader("X-User-ID",UUID.randomUUID().toString()); request.addHeader("X-Permissions","ADMIN"); request.addHeader("Authorization","Bearer browser-token"); request.addHeader("Cookie","OMAMA_SESSION=browser-session");
            var first=controller.forwardReturns(jwt,request); assertThat(first.getStatusCode().value()).isEqualTo(201);
            assertThat(first.getHeaders().getFirst("Cache-Control")).isEqualTo("no-store");
            var second=controller.forwardReturns(jwt,request("POST","returns/"+caseId+"/supplements"));
            assertThat(second.getStatusCode().value()).isEqualTo(200); assertThat(second.getBody()).isEqualTo(first.getBody());
            var duplicate=request("POST","returns/"+caseId+"/supplements"); duplicate.addHeader("Idempotency-Key","second-key");
            assertThat(controller.forwardReturns(jwt,duplicate).getStatusCode().value()).isEqualTo(400);
            assertThat(calls.get()).isEqualTo(2);
        } finally { server.stop(0); }
    }

    @Test void rejectsRedirectsAndDoesNotLeakProviderOwnershipErrors() throws Exception {
        var jwt=customer(); enable();
        var targetCalls=new AtomicInteger();
        var server=HttpServer.create(new InetSocketAddress("127.0.0.1",0),0);
        server.createContext("/api/v1/returns", exchange -> {
            if(exchange.getRequestURI().getPath().endsWith(caseId.toString())) {
                byte[] body="{\"error\":{\"code\":\"NOT_FOUND\",\"message\":\"private customer data\"}}".getBytes(StandardCharsets.UTF_8);
                exchange.getResponseHeaders().set("Content-Type","application/json");exchange.sendResponseHeaders(404,body.length);exchange.getResponseBody().write(body);
            } else { exchange.getResponseHeaders().set("Location","http://127.0.0.1:"+server.getAddress().getPort()+"/redirect-target");exchange.sendResponseHeaders(307,-1); }
            exchange.close();
        });
        server.createContext("/redirect-target", exchange -> {targetCalls.incrementAndGet();exchange.sendResponseHeaders(200,-1);exchange.close();});
        server.start();
        try {
            ReflectionTestUtils.setField(controller,"upstreamUrl","http://127.0.0.1:"+server.getAddress().getPort());
            ReflectionTestUtils.setField(controller,"allowInsecureHttp",true);ReflectionTestUtils.setField(controller,"internalToken","t".repeat(32));
            assertThat(controller.forwardReturns(jwt,request("GET","returns")).getStatusCode().value()).isEqualTo(502);
            assertThat(targetCalls.get()).isZero();
            var denied=controller.forwardReturns(jwt,request("GET","returns/"+caseId));
            assertThat(denied.getStatusCode().value()).isEqualTo(404);
            assertThat(new String(denied.getBody(),StandardCharsets.UTF_8)).contains("NOT_FOUND").doesNotContain("private customer data");
        } finally {server.stop(0);}
    }
}
