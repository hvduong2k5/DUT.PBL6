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

class AdminCareCustodyProxyTest {
    private final String caseID="11111111-1111-4111-8111-111111111111";
    private final String decisionID="22222222-2222-4222-8222-222222222222";
    private final String path="/api/v1/admin/care-returns-api/cases/"+caseID+"/custody";
    private final UUID actor=UUID.randomUUID();
    private final IdentityPrincipalMapper principals=mock(IdentityPrincipalMapper.class);
    private final AdminCareApiProxyController controller=new AdminCareApiProxyController(principals);
    private Jwt jwt(String grant){return Jwt.withTokenValue("trusted-custody-token").header("alg","RS256").issuer("https://issuer.test/realm").subject("staff").claim("user_id",actor.toString()).claim("principal_type","EMPLOYEE").claim("permission_grants",List.of(grant)).build();}
    private MockHttpServletRequest request(){return new MockHttpServletRequest("GET",path);}
    private void enable(){
        for(String flag:List.of("enabled","staffReturnsEnabled","staffCustodyReadEnabled"))ReflectionTestUtils.setField(controller,flag,true);
        var row=new IdentityPrincipalRow(); row.setPrincipalId(actor);row.setPrincipalType("EMPLOYEE");row.setProvisioningStatus("ACTIVE");
        when(principals.findByIssuerAndSubject("https://issuer.test/realm","staff")).thenReturn(row);
    }
    @Test void gatesScopesBodiesQueriesAndWriteRoutesFailClosed() throws Exception {
        assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),request()).getStatusCode().value()).isEqualTo(404);
        enable();
        for(String flag:List.of("enabled","staffReturnsEnabled","staffCustodyReadEnabled")){
            ReflectionTestUtils.setField(controller,flag,false);
            assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),request()).getStatusCode().value()).isEqualTo(404);
            ReflectionTestUtils.setField(controller,flag,true);
        }
        assertThat(controller.forwardReturns(null,request()).getStatusCode().value()).isEqualTo(401);
        for(String grant:List.of("ROLE_ADMIN","RETURN_CASE_VIEW","RETURN_CASE_VIEW#BRANCH#BR-01","RETURN_GOODS_VIEW#GLOBAL"))
            assertThat(controller.forwardReturns(jwt(grant),request()).getStatusCode().value()).isEqualTo(403);
        for(String query:List.of("","warehouse_id=spoof","page=1")){
            var r=request();r.setQueryString(query);
            assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),r).getStatusCode().value()).isEqualTo(400);
        }
        var body=request();body.setContent("{}".getBytes(StandardCharsets.UTF_8));
        assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),body).getStatusCode().value()).isEqualTo(400);
        for(String suffix:List.of("/retry","/","%2fretry")){
            var r=request();r.setRequestURI(path+suffix);
            assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),r).getStatusCode().value()).isEqualTo(404);
        }
        var post=request();post.setMethod("POST");assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),post).getStatusCode().value()).isEqualTo(404);
        when(principals.findByIssuerAndSubject("https://issuer.test/realm","staff")).thenReturn(null);
        assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),request()).getStatusCode().value()).isEqualTo(403);
    }
    @Test void boundedClosedReadOnlyRelayRedactsPrivateDataAndDoesNotFollowRedirect() throws Exception {
        enable(); var calls=new AtomicInteger(); var payload=new AtomicReference<>(CustodyFixture.payload(caseID,decisionID,true));var status=new AtomicInteger(200);
        var server=HttpServer.create(new InetSocketAddress("127.0.0.1",0),0);
        server.createContext("/api/v1/admin/returns/cases/"+caseID+"/custody",e->{
            calls.incrementAndGet();assertThat(e.getRequestMethod()).isEqualTo("GET");
            assertThat(e.getRequestHeaders().getFirst("Authorization")).isEqualTo("Bearer trusted-custody-token");
            for(String h:List.of("Cookie","Idempotency-Key","X-User-Id","X-Internal-Token"))assertThat(e.getRequestHeaders().getFirst(h)).isNull();
            byte[] bytes=payload.get().getBytes(StandardCharsets.UTF_8);e.getResponseHeaders().set("Content-Type","application/json");e.getResponseHeaders().set("Set-Cookie","private");e.getResponseHeaders().set("Location","https://trap.test");
            e.sendResponseHeaders(status.get(),bytes.length);e.getResponseBody().write(bytes);e.close();
        });server.start();
        try{
            ReflectionTestUtils.setField(controller,"upstreamUrl","http://127.0.0.1:"+server.getAddress().getPort());ReflectionTestUtils.setField(controller,"allowInsecureHttp",true);
            var r=request();r.addHeader("Cookie","private");r.addHeader("X-User-Id","spoof");r.addHeader("Idempotency-Key","ignored-original-key");
            var valid=controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),r);assertThat(valid.getStatusCode().value()).isEqualTo(200);assertThat(valid.getHeaders().getFirst("Cache-Control")).isEqualTo("no-store");assertThat(valid.getHeaders().getFirst("Set-Cookie")).isNull();assertThat(calls.get()).isEqualTo(1);
            payload.set(CustodyFixture.payload(caseID,decisionID,false));assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),request()).getStatusCode().value()).isEqualTo(200);
            String original=CustodyFixture.payload(caseID,decisionID,true);
            for(String bad:List.of(original.replace(caseID,decisionID),original.replace("\"received_quantity\":1","\"received_quantity\":-1"),original.replace("\"received_quantity\":1","\"received_quantity\":null"),original.replace("\"received_quantity\":1","\"received_quantity\":2147483648"),original.replace("RECEIVED_PENDING_INSPECTION","INSPECTED"),original.replace("\"warehouse_id\":","\"received_by\":\"private\",\"warehouse_id\":"),original.replace("\"data\":","\"data\":null,\"data\":"),original+"{}"," ".repeat(16385))){
                payload.set(bad);var failure=controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),request());assertThat(failure.getStatusCode().value()).isEqualTo(502);assertThat(new String(failure.getBody(),StandardCharsets.UTF_8)).doesNotContain("private");
            }
            payload.set(original);for(int s:List.of(201,202,307)){status.set(s);assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),request()).getStatusCode().value()).isEqualTo(502);}
            payload.set("{\"code\":\"DEPENDENCY_UNAVAILABLE\",\"message\":\"private\"}");status.set(503);
            var failure=controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),request());assertThat(failure.getStatusCode().value()).isEqualTo(503);assertThat(new String(failure.getBody(),StandardCharsets.UTF_8)).doesNotContain("private");
        }finally{server.stop(0);}
    }
}
