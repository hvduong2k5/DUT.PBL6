package com.hvduong.identity.api.account;

import com.hvduong.identity.api.account.impl.CustomerCareApiProxyController;
import com.hvduong.identity.domain.entity.IdentityPrincipalRow;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IdentityPrincipalMapper;
import com.sun.net.httpserver.HttpServer;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.Timeout;
import org.springframework.mock.web.MockHttpServletRequest;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.test.util.ReflectionTestUtils;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.util.UUID;
import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.Mockito.*;

class CareMediaCompletionTimeoutTest {
    @Test @Timeout(40)
    void bothTicketAndReturnCompletionSurviveTheFormerTenSecondCutoff() throws Exception {
        var mapper=mock(IdentityPrincipalMapper.class);
        var controller=new CustomerCareApiProxyController(mapper);
        var owner=UUID.randomUUID();var file=UUID.randomUUID();
        var principal=new IdentityPrincipalRow();principal.setPrincipalId(owner);principal.setPrincipalType("CUSTOMER");principal.setProvisioningStatus("ACTIVE");
        when(mapper.findByIssuerAndSubject("https://issuer.test","customer")).thenReturn(principal);
        var jwt=Jwt.withTokenValue("test").header("alg","RS256").issuer("https://issuer.test").subject("customer").claim("user_id",owner.toString()).claim("principal_type","CUSTOMER").build();
        var server=HttpServer.create(new InetSocketAddress("127.0.0.1",0),0);
        server.createContext("/api/v1/media/upload-sessions/"+file+"/complete",exchange->{
            exchange.getRequestBody().readAllBytes();
            try {Thread.sleep(11000);} catch(InterruptedException ex){Thread.currentThread().interrupt();exchange.close();return;}
            byte[] body=("{\"data\":{\"file_id\":\""+file+"\",\"status\":\"READY\",\"scan_status\":\"CLEAN\"}}").getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type","application/json");exchange.sendResponseHeaders(200,body.length);exchange.getResponseBody().write(body);exchange.close();
        });server.start();
        try {
            ReflectionTestUtils.setField(controller,"enabled",true);ReflectionTestUtils.setField(controller,"returnsEnabled",true);
            ReflectionTestUtils.setField(controller,"upstreamUrl","http://127.0.0.1:"+server.getAddress().getPort());ReflectionTestUtils.setField(controller,"allowInsecureHttp",true);ReflectionTestUtils.setField(controller,"internalToken","c".repeat(32));
            for(String prefix:new String[]{"/api/v1/care-api","/api/v1/care-returns-api"}){
                var request=new MockHttpServletRequest("POST",prefix+"/media/upload-sessions/"+file+"/complete");request.setContentType("application/json");request.addHeader("Idempotency-Key","original-media-complete-key-001");request.setContent("{}".getBytes(StandardCharsets.UTF_8));
                var result=prefix.endsWith("care-api")?controller.forward(jwt,request):controller.forwardReturns(jwt,request);
                assertThat(result.getStatusCode().value()).isEqualTo(200);assertThat(new String(result.getBody(),StandardCharsets.UTF_8)).contains(file.toString(),"READY","CLEAN");
            }
        }finally {server.stop(0);}
    }
    @Test void rejectsConfigurationThatCannotFitBetweenCareAndWebBudgets(){
        var controller=new CustomerCareApiProxyController(mock(IdentityPrincipalMapper.class));controller.validateMediaCompletionTimeout();
        for(int value:new int[]{0,10,134,156,1000}){
            ReflectionTestUtils.setField(controller,"mediaCompleteTimeoutSeconds",value);
            assertThatThrownBy(controller::validateMediaCompletionTimeout).isInstanceOf(IllegalArgumentException.class);
        }
    }
}
