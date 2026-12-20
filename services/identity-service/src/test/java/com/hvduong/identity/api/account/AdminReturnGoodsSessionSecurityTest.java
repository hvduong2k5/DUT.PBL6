package com.hvduong.identity.api.account;

import com.hvduong.identity.api.account.impl.AdminReturnGoodsApiProxyController;
import com.hvduong.identity.application.account.AuthenticationService;
import com.hvduong.identity.domain.entity.IdentityPrincipalRow;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IdentityPrincipalMapper;
import com.hvduong.identity.infrastructure.session.BffSession;
import com.hvduong.identity.infrastructure.session.BffSessionStore;
import com.hvduong.identity.security.BffSessionAuthFilter;
import com.hvduong.identity.security.PrincipalAccess;
import com.hvduong.identity.security.SecurityConfig;
import com.sun.net.httpserver.HttpServer;
import jakarta.servlet.http.Cookie;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.autoconfigure.web.servlet.WebMvcTest;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.security.oauth2.jwt.JwtDecoder;
import org.springframework.test.context.ContextConfiguration;
import org.springframework.test.util.ReflectionTestUtils;
import org.springframework.test.web.servlet.MockMvc;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicInteger;
import static com.hvduong.identity.api.account.ReturnGoodsFixture.*;
import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.when;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.header;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

@WebMvcTest(properties = {"app.return-goods-api.enabled=true", "app.return-goods-api.examinations-enabled=true", "app.return-goods-api.warehouse-id=" + WAREHOUSE,
        "app.return-goods-api.allow-insecure-http=true", "app.frontend-url=https://web.test"})
@ContextConfiguration(classes = {AdminReturnGoodsApiProxyController.class, SecurityConfig.class, PrincipalAccess.class, BffSessionAuthFilter.class})
class AdminReturnGoodsSessionSecurityTest {
    @Autowired private MockMvc mvc;
    @Autowired private AdminReturnGoodsApiProxyController controller;
    @MockBean private IdentityPrincipalMapper principals;
    @MockBean private BffSessionStore sessions;
    @MockBean private AuthenticationService authentication;
    @MockBean private JwtDecoder decoder;
    private final UUID actor = UUID.randomUUID(), sessionID = UUID.randomUUID();
    private final AtomicInteger calls = new AtomicInteger(); private HttpServer server;
    private Jwt jwt(String... grants) {
        return Jwt.withTokenValue("trusted-session-token").header("alg", "RS256").issuer("https://issuer.test/realm").subject("employee")
                .claim("principal_type", "EMPLOYEE").claim("user_id", actor.toString()).claim("permission_grants", List.of(grants)).build();
    }
    private BffSession session(Instant expiry) {
        return BffSession.builder().sessionId(sessionID).accessToken("trusted-session-token").accessTokenExpiresAt(expiry).refreshTokenExpiresAt(Instant.now().plusSeconds(3600)).build();
    }
    @BeforeEach void setup() throws Exception {
        var row = new IdentityPrincipalRow(); row.setPrincipalId(actor); row.setPrincipalType("EMPLOYEE"); row.setProvisioningStatus("ACTIVE");
        when(principals.findByIssuerAndSubject("https://issuer.test/realm", "employee")).thenReturn(row);
        when(sessions.getSession(sessionID)).thenReturn(Optional.of(session(Instant.now().plusSeconds(900))));
        when(decoder.decode("trusted-session-token")).thenReturn(jwt("RETURN_GOODS_VIEW#WAREHOUSE#" + WAREHOUSE, "RETURN_GOODS_RECEIVE#WAREHOUSE#" + WAREHOUSE));
        server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext(NATIVE, exchange -> {
            calls.incrementAndGet(); assertThat(exchange.getRequestHeaders().getFirst("Authorization")).isEqualTo("Bearer trusted-session-token"); assertThat(exchange.getRequestHeaders().getFirst("Cookie")).isNull();
            boolean post = exchange.getRequestMethod().equals("POST"); String body = new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8);
            if (post) { assertThat(body).isEqualTo(COMMAND); assertThat(exchange.getRequestHeaders().getFirst("Idempotency-Key")).isEqualTo("original-return-goods-key"); }
            byte[] raw = envelope(post ? receipt(actor.toString()) : context(actor.toString(), false)).getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type", "application/json"); exchange.sendResponseHeaders(post ? 201 : 200, raw.length); exchange.getResponseBody().write(raw); exchange.close();
        });
        server.createContext(ReturnExaminationFixture.NATIVE, exchange -> {
            calls.incrementAndGet(); assertThat(exchange.getRequestHeaders().getFirst("Authorization")).isEqualTo("Bearer trusted-session-token"); assertThat(exchange.getRequestHeaders().getFirst("Cookie")).isNull();
            boolean post = exchange.getRequestMethod().equals("POST");
            if (post) { assertThat(new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8)).isEqualTo(ReturnExaminationFixture.COMMAND); assertThat(exchange.getRequestHeaders().getFirst("Idempotency-Key")).isEqualTo("original-examination-key"); }
            byte[] raw = envelope(post ? ReturnExaminationFixture.examination(actor.toString()) : ReturnExaminationFixture.context(actor.toString(), false)).getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type", "application/json"); exchange.sendResponseHeaders(post ? 201 : 200, raw.length); exchange.getResponseBody().write(raw); exchange.close();
        }); server.start(); ReflectionTestUtils.setField(controller, "upstreamUrl", "http://127.0.0.1:" + server.getAddress().getPort());
    }
    @AfterEach void stop() { server.stop(0); }
    @Test void existingSessionSupportsReadAndSameOriginReceiveWithNoNewLogin() throws Exception {
        mvc.perform(get(PATH).cookie(new Cookie("OMAMA_SESSION", sessionID.toString()))).andExpect(status().isOk()).andExpect(header().string("Cache-Control", "no-store"));
        mvc.perform(post(PATH).cookie(new Cookie("OMAMA_SESSION", sessionID.toString())).header("Origin", "https://web.test").header("Idempotency-Key", "original-return-goods-key").contentType("application/json").content(COMMAND)).andExpect(status().isCreated());
        assertThat(calls.get()).isEqualTo(2);
    }
    @Test void missingSessionCarePermissionsWrongWarehouseAndForeignOriginCannotReachInventory() throws Exception {
        mvc.perform(get(PATH)).andExpect(status().isUnauthorized()).andExpect(jsonPath("$.code").value("UNAUTHENTICATED"));
        mvc.perform(post(PATH).cookie(new Cookie("OMAMA_SESSION", sessionID.toString())).header("Origin", "https://evil.test").contentType("application/json").content(COMMAND)).andExpect(status().isForbidden());
        for (String grant : List.of("RETURN_CASE_REVIEW#GLOBAL", "RETURN_GOODS_VIEW#WAREHOUSE#" + REQUEST, "ROLE_ADMIN")) {
            when(decoder.decode("trusted-session-token")).thenReturn(jwt(grant));
            mvc.perform(get(PATH).cookie(new Cookie("OMAMA_SESSION", sessionID.toString()))).andExpect(status().isForbidden());
        }
        assertThat(calls.get()).isZero();
    }
    @Test void refreshIsReusedButRevokedExpiredAndInactiveSessionsAreDenied() throws Exception {
        when(sessions.getSession(sessionID)).thenReturn(Optional.of(session(Instant.now().minusSeconds(60))));
        when(authentication.refreshSession(sessionID)).thenReturn(session(Instant.now().plusSeconds(900)));
        mvc.perform(get(PATH).cookie(new Cookie("OMAMA_SESSION", sessionID.toString()))).andExpect(status().isOk());
        when(authentication.refreshSession(sessionID)).thenThrow(new IllegalArgumentException("revoked"));
        mvc.perform(get(PATH).cookie(new Cookie("OMAMA_SESSION", sessionID.toString()))).andExpect(status().isUnauthorized());
        when(sessions.getSession(sessionID)).thenReturn(Optional.of(session(Instant.now().plusSeconds(900)))); when(principals.findByIssuerAndSubject("https://issuer.test/realm", "employee")).thenReturn(null);
        mvc.perform(get(PATH).cookie(new Cookie("OMAMA_SESSION", sessionID.toString()))).andExpect(status().isForbidden()).andExpect(jsonPath("$.code").value("FORBIDDEN")); assertThat(calls.get()).isEqualTo(1);
    }
    @Test void examinationUsesExistingSessionButNeverReceivingAuthorityOrGate() throws Exception {
        String path = ReturnExaminationFixture.PATH;
        mvc.perform(get(path)).andExpect(status().isUnauthorized()).andExpect(jsonPath("$.code").value("UNAUTHENTICATED"));
        mvc.perform(get(path).cookie(new Cookie("OMAMA_SESSION", sessionID.toString()))).andExpect(status().isForbidden());
        when(decoder.decode("trusted-session-token")).thenReturn(jwt("RETURN_GOODS_INSPECTION_VIEW#WAREHOUSE#" + WAREHOUSE, "RETURN_GOODS_INSPECT#GLOBAL"));
        ReflectionTestUtils.setField(controller, "enabled", false);
        try {
            mvc.perform(get(path).cookie(new Cookie("OMAMA_SESSION", sessionID.toString()))).andExpect(status().isOk()).andExpect(header().string("Cache-Control", "no-store"));
            mvc.perform(post(path).cookie(new Cookie("OMAMA_SESSION", sessionID.toString())).header("Origin", "https://evil.test").header("Idempotency-Key", "original-examination-key").contentType("application/json").content(ReturnExaminationFixture.COMMAND)).andExpect(status().isForbidden());
            mvc.perform(post(path).cookie(new Cookie("OMAMA_SESSION", sessionID.toString())).header("Origin", "https://web.test").header("Idempotency-Key", "original-examination-key").contentType("application/json").content(ReturnExaminationFixture.COMMAND)).andExpect(status().isCreated());
            when(sessions.getSession(sessionID)).thenReturn(Optional.of(session(Instant.now().minusSeconds(60))));
            when(authentication.refreshSession(sessionID)).thenReturn(session(Instant.now().plusSeconds(900)));
            mvc.perform(get(path).cookie(new Cookie("OMAMA_SESSION", sessionID.toString()))).andExpect(status().isOk());
            when(authentication.refreshSession(sessionID)).thenThrow(new IllegalArgumentException("revoked"));
            mvc.perform(get(path).cookie(new Cookie("OMAMA_SESSION", sessionID.toString()))).andExpect(status().isUnauthorized());
            assertThat(calls.get()).isEqualTo(3);
        } finally { ReflectionTestUtils.setField(controller, "enabled", true); }
    }
}
