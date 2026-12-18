package com.hvduong.identity.api.account;

import com.hvduong.identity.api.account.impl.AdminCareApiProxyController;
import com.hvduong.identity.domain.entity.IdentityPrincipalRow;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IdentityPrincipalMapper;
import com.sun.net.httpserver.HttpServer;
import org.junit.jupiter.api.Test;
import org.springframework.dao.DataAccessResourceFailureException;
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

class AdminCareExaminationProxyTest {
    private final String caseID="11111111-1111-4111-8111-111111111111";
    private final String path="/api/v1/admin/care-returns-api/cases/"+caseID+"/examination";
    private final UUID actor=UUID.randomUUID();
    private final IdentityPrincipalMapper principals=mock(IdentityPrincipalMapper.class);
    private final AdminCareApiProxyController controller=new AdminCareApiProxyController(principals);
    private IdentityPrincipalRow row;
    private Jwt jwt(String grant){return Jwt.withTokenValue("trusted-examination-token").header("alg","RS256").issuer("https://issuer.test/realm").subject("staff").claim("user_id",actor.toString()).claim("principal_type","EMPLOYEE").claim("permission_grants",List.of(grant)).build();}
    private MockHttpServletRequest request(){return new MockHttpServletRequest("GET",path);}
    private void enable(){
        for(String flag:List.of("enabled","staffReturnsEnabled","staffExaminationReadEnabled"))ReflectionTestUtils.setField(controller,flag,true);
        row=new IdentityPrincipalRow();row.setPrincipalId(actor);row.setPrincipalType("EMPLOYEE");row.setProvisioningStatus("ACTIVE");
        when(principals.findByIssuerAndSubject("https://issuer.test/realm","staff")).thenReturn(row);
    }
    @Test void identityDatabaseFailureDoesNotExposeDetails() throws Exception {
        enable();when(principals.findByIssuerAndSubject("https://issuer.test/realm","staff")).thenThrow(new DataAccessResourceFailureException("private database detail"));
        var failure=controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),request());
        assertThat(failure.getStatusCode().value()).isEqualTo(503);assertThat(new String(failure.getBody(),StandardCharsets.UTF_8)).doesNotContain("private");
    }
    @Test void defaultOffStrictRoutesAndPermissions() throws Exception {
        assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),request()).getStatusCode().value()).isEqualTo(404);
        enable();
        for(String flag:List.of("enabled","staffReturnsEnabled","staffExaminationReadEnabled")){
            ReflectionTestUtils.setField(controller,flag,false);
            assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),request()).getStatusCode().value()).isEqualTo(404);
            ReflectionTestUtils.setField(controller,flag,true);
        }
        assertThat(controller.forwardReturns(null,request()).getStatusCode().value()).isEqualTo(401);
        for(String grant:List.of("ROLE_ADMIN","RETURN_CASE_VIEW","RETURN_CASE_VIEW#BRANCH#BR-01","RETURN_CASE_VIEW#WAREHOUSE#WH-1","RETURN_CASE_REVIEW#GLOBAL"))
            assertThat(controller.forwardReturns(jwt(grant),request()).getStatusCode().value()).isEqualTo(403);
        for(String query:List.of("","warehouse_id=spoof","page=1")){
            var r=request();r.setQueryString(query);assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),r).getStatusCode().value()).isEqualTo(400);
        }
        var body=request();body.setContent("{}".getBytes(StandardCharsets.UTF_8));assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),body).getStatusCode().value()).isEqualTo(400);
        var key=request();key.addHeader("Idempotency-Key","forbidden-key");assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),key).getStatusCode().value()).isEqualTo(400);
        for(String suffix:List.of("/retry","/","%2fretry")){
            var r=request();r.setRequestURI(path+suffix);assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),r).getStatusCode().value()).isEqualTo(404);
        }
        var post=request();post.setMethod("POST");post.setContent("{}".getBytes(StandardCharsets.UTF_8));assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),post).getStatusCode().value()).isEqualTo(404);
        row.setPrincipalId(UUID.randomUUID());assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),request()).getStatusCode().value()).isEqualTo(403);
    }
    @Test void closedBoundedReadOnlyRelayAndLiveIdentityRecheck() throws Exception {
        enable();var payload=new AtomicReference<>(ExaminationFixture.payload(caseID,true));var status=new AtomicInteger(200);var calls=new AtomicInteger();
        var server=HttpServer.create(new InetSocketAddress("127.0.0.1",0),0);
        server.createContext("/api/v1/admin/returns/cases/"+caseID+"/examination",e->{
            calls.incrementAndGet();assertThat(e.getRequestMethod()).isEqualTo("GET");
            assertThat(e.getRequestHeaders().getFirst("Authorization")).isEqualTo("Bearer trusted-examination-token");
            for(String h:List.of("Cookie","Idempotency-Key","X-User-Id","X-Internal-Token","Traceparent"))assertThat(e.getRequestHeaders().getFirst(h)).isNull();
            byte[] bytes=payload.get().getBytes(StandardCharsets.UTF_8);e.getResponseHeaders().set("Content-Type","application/json");
            e.getResponseHeaders().set("Set-Cookie","private");e.getResponseHeaders().set("Location","https://trap.test");e.getResponseHeaders().set("Retry-After","30");
            e.sendResponseHeaders(status.get(),bytes.length);e.getResponseBody().write(bytes);e.close();
        });server.start();
        try{
            ReflectionTestUtils.setField(controller,"upstreamUrl","http://127.0.0.1:"+server.getAddress().getPort());ReflectionTestUtils.setField(controller,"allowInsecureHttp",true);
            var r=request();r.addHeader("Cookie","private");r.addHeader("X-User-Id","spoof");r.addHeader("Traceparent","spoof");
            var valid=controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),r);assertThat(valid.getStatusCode().value()).isEqualTo(200);
            assertThat(valid.getHeaders().getFirst("Cache-Control")).isEqualTo("no-store");assertThat(valid.getHeaders().getFirst("Set-Cookie")).isNull();assertThat(valid.getHeaders().getFirst("Location")).isNull();
            payload.set(ExaminationFixture.payload(caseID,false));assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),request()).getStatusCode().value()).isEqualTo(200);
            String original=ExaminationFixture.payload(caseID,true);
            for(String bad:List.of(original.replace(caseID,actor.toString()),original.replace("\"intact_quantity\":1","\"intact_quantity\":3"),original.replace("\"intact_quantity\":1","\"intact_quantity\":null"),original.replace("\"intact_quantity\":1","\"intact_quantity\":2147483648"),original.replace("QUARANTINE","SELLABLE"),original.replace("\"warehouse_id\":","\"inspected_by\":\"private\",\"warehouse_id\":"),original.replace("\"data\":","\"data\":null,\"data\":"),original+"{}"," ".repeat(131073))){
                payload.set(bad);var failure=controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),request());assertThat(failure.getStatusCode().value()).isEqualTo(502);assertThat(new String(failure.getBody(),StandardCharsets.UTF_8)).doesNotContain("private");
            }
            payload.set(original);for(int s:List.of(201,202,307,500)){status.set(s);assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),request()).getStatusCode().value()).isEqualTo(502);}
            payload.set("{\"code\":\"DEPENDENCY_UNAVAILABLE\",\"message\":\"private\"}");status.set(429);
            var failure=controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),request());assertThat(failure.getStatusCode().value()).isEqualTo(429);assertThat(failure.getHeaders().getFirst("Retry-After")).isEqualTo("30");assertThat(new String(failure.getBody(),StandardCharsets.UTF_8)).doesNotContain("private");
            payload.set("{\"code\":\"PRIVATE_PROCESSOR_DETAIL\",\"message\":\"private\"}");
            assertThat(new String(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),request()).getBody(),StandardCharsets.UTF_8)).doesNotContain("PRIVATE_PROCESSOR_DETAIL");
            status.set(200);payload.set(original);
            when(principals.findByIssuerAndSubject("https://issuer.test/realm","staff")).thenReturn(row).thenReturn(null);
            assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),request()).getStatusCode().value()).isEqualTo(403);
            when(principals.findByIssuerAndSubject("https://issuer.test/realm","staff")).thenReturn(row).thenThrow(new DataAccessResourceFailureException("private database detail"));
            assertThat(controller.forwardReturns(jwt("RETURN_CASE_VIEW#GLOBAL"),request()).getStatusCode().value()).isEqualTo(503);
            assertThat(calls.get()).isGreaterThan(2);
        }finally{server.stop(0);}
    }
}
