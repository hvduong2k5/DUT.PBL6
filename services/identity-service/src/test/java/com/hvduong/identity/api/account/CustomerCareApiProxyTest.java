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
import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.*;

class CustomerCareApiProxyTest {
 @Test void derivesCustomerIdentityServerSideAndNeverForwardsBrowserHeaders() throws Exception {
  var mapper=mock(IdentityPrincipalMapper.class); var controller=new CustomerCareApiProxyController(mapper);
  var id=UUID.randomUUID(); var principal=new IdentityPrincipalRow(); principal.setPrincipalId(id); principal.setPrincipalType("CUSTOMER"); principal.setProvisioningStatus("ACTIVE");
  when(mapper.findByIssuerAndSubject("https://issuer.test","customer")).thenReturn(principal);
  var jwt=Jwt.withTokenValue("server-token").header("alg","RS256").issuer("https://issuer.test").subject("customer").claim("user_id",id.toString()).claim("principal_type","CUSTOMER").build();
  var request=new MockHttpServletRequest("GET","/api/v1/care-api/tickets"); request.addHeader("X-User-ID","forged"); request.addHeader("X-Permissions","ADMIN");
  assertThat(controller.forward(jwt,request).getStatusCode().value()).isEqualTo(404);
  ReflectionTestUtils.setField(controller,"enabled",true);
  principal.setPrincipalType("EMPLOYEE"); assertThat(controller.forward(jwt,request).getStatusCode().value()).isEqualTo(403); principal.setPrincipalType("CUSTOMER");
  var server=HttpServer.create(new InetSocketAddress("127.0.0.1",0),0);
  server.createContext("/api/v1/tickets",exchange->{
   assertThat(exchange.getRequestHeaders().getFirst("X-User-ID")).isEqualTo(id.toString());
   assertThat(exchange.getRequestHeaders().getFirst("X-Internal-Token")).isEqualTo("c".repeat(32));
   assertThat(exchange.getRequestHeaders().getFirst("X-Permissions")).isNull(); assertThat(exchange.getRequestHeaders().getFirst("Authorization")).isNull();
   byte[] body="{\"data\":[],\"meta\":{\"next_cursor\":null}}".getBytes(StandardCharsets.UTF_8);exchange.getResponseHeaders().set("Content-Type","application/json");exchange.sendResponseHeaders(200,body.length);exchange.getResponseBody().write(body);exchange.close();
  });server.start();
  try {
   ReflectionTestUtils.setField(controller,"upstreamUrl","http://127.0.0.1:"+server.getAddress().getPort()); ReflectionTestUtils.setField(controller,"allowInsecureHttp",true); ReflectionTestUtils.setField(controller,"internalToken","c".repeat(32));
   assertThat(controller.forward(jwt,request).getStatusCode().value()).isEqualTo(200);
   assertThat(controller.forward(jwt,new MockHttpServletRequest("GET","/api/v1/care-api/admin/support/tickets")).getStatusCode().value()).isEqualTo(404);
  } finally {server.stop(0);}
 }
}
