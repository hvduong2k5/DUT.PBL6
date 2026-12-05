package com.hvduong.identity.api.account;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.hvduong.identity.api.account.impl.AdminCareApiProxyController;
import com.hvduong.identity.infrastructure.keycloak.KeycloakAdminClient;
import com.hvduong.identity.infrastructure.session.BffSessionStore;
import com.sun.net.httpserver.HttpServer;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.condition.EnabledIfEnvironmentVariable;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.security.oauth2.jwt.JwtDecoder;
import org.springframework.test.annotation.DirtiesContext;
import org.springframework.test.context.ActiveProfiles;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.springframework.test.util.ReflectionTestUtils;

import java.net.InetSocketAddress;
import java.nio.file.Files;
import java.nio.file.Path;
import java.sql.DriverManager;
import java.time.Instant;
import java.util.List;
import java.util.UUID;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.when;

// Actual HTTP/Tomcat/security/session/DB/profile/relay. Only IdP/JWT verification
// and external Keycloak calls are fixtures. Never included in the runtime image.
@EnabledIfEnvironmentVariable(named="CARE_EXAMINATION_CHAIN_DIR", matches=".+")
@SpringBootTest(webEnvironment=SpringBootTest.WebEnvironment.RANDOM_PORT, properties={
        "grpc.server.port=-1", "server.address=127.0.0.1", "app.care-api.enabled=true", "app.care-api.staff-returns-enabled=true",
        "app.care-api.staff-examination-read-enabled=true", "app.care-api.allow-insecure-http=true"})
@ActiveProfiles("test")
@DirtiesContext
class CareExaminationHttpChainTest {
    private static final String schema="care_chain_"+UUID.randomUUID().toString().replace("-","");
    @DynamicPropertySource static void database(DynamicPropertyRegistry properties) {
        String url=System.getenv("IDENTITY_TEST_JDBC_URL");
        properties.add("spring.datasource.url",()->url+(url.contains("?")?"&":"?")+"currentSchema="+schema);
        properties.add("spring.datasource.username",()->System.getenv("IDENTITY_TEST_DB_USER"));
        properties.add("spring.datasource.password",()->System.getenv("IDENTITY_TEST_DB_PASSWORD"));
        properties.add("spring.flyway.schemas",()->schema);
    }
    @LocalServerPort private int port;
    @Autowired private JdbcTemplate jdbc;
    @Autowired private BffSessionStore sessions;
    @Autowired private AdminCareApiProxyController relay;
    @MockBean private JwtDecoder decoder;
    @MockBean private KeycloakAdminClient keycloak;

    @AfterAll static void removeTestSchema() throws Exception {
        try(var connection=DriverManager.getConnection(System.getenv("IDENTITY_TEST_JDBC_URL"),System.getenv("IDENTITY_TEST_DB_USER"),System.getenv("IDENTITY_TEST_DB_PASSWORD"));var statement=connection.createStatement()) {
            statement.execute("DROP SCHEMA IF EXISTS "+schema+" CASCADE");
        }
    }

    @Test void actualWebIdentityCareReadsAndDenials() throws Exception {
        Path dir=Path.of(System.getenv("CARE_EXAMINATION_CHAIN_DIR"));
        JsonNode metadata=new ObjectMapper().readTree(Files.readString(dir.resolve("care-ready.json")));
        UUID actor=UUID.fromString(metadata.get("actor").asText()), role=UUID.randomUUID();
        String issuer="https://chain-issuer.example.test/realm", subject="chain-"+actor;
        jdbc.update("INSERT INTO identity_principals(principal_id,idp_issuer,idp_subject,principal_type,provisioning_status) VALUES (?,?,?,'EMPLOYEE','ACTIVE')",actor,issuer,subject);
        jdbc.update("INSERT INTO iam_roles(role_id,role_code,role_name,is_enabled) VALUES (?,?,'Synthetic read-only staff',true)",role,"CHAIN_"+actor);
        jdbc.update("INSERT INTO iam_role_permissions(role_id,permission_code) VALUES (?,'RETURN_CASE_VIEW')",role);
        jdbc.update("INSERT INTO iam_role_assignments(assignment_id,principal_id,role_id,scope_type) VALUES (?,?,?,'GLOBAL')",UUID.randomUUID(),actor,role);
        var branch=new AtomicBoolean(false);
        when(decoder.decode("view")).thenAnswer(invocation->Jwt.withTokenValue("view").header("alg","RS256")
                .issuer(issuer).subject(subject).issuedAt(Instant.now().minusSeconds(5)).expiresAt(Instant.now().plusSeconds(900))
                .claim("email","chain@example.test").claim("user_id",actor.toString()).claim("principal_type","EMPLOYEE")
                .claim("permission_grants",List.of(branch.get()?"RETURN_CASE_VIEW#BRANCH#BR-01":"RETURN_CASE_VIEW#GLOBAL")).build());
        var session=sessions.createSession(subject,actor,"chain@example.test","view","unused-fixture-refresh",900,1800);
        ReflectionTestUtils.setField(relay,"upstreamUrl",metadata.get("care").asText());
        String key=metadata.get("key").asText();
        var control=HttpServer.create(new InetSocketAddress("127.0.0.1",0),0);
        control.createContext("/control",exchange->{
            if (!exchange.getRequestMethod().equals("POST") || !key.equals(exchange.getRequestHeaders().getFirst("X-Fixture-Key"))) { exchange.sendResponseHeaders(403,-1);exchange.close();return; }
            try {
                String mode=exchange.getRequestURI().getRawQuery();
                switch(mode==null?"":mode) {
                    case "branch" -> branch.set(true);
                    case "global" -> branch.set(false);
                    case "no-view" -> jdbc.update("DELETE FROM iam_role_permissions WHERE role_id=? AND permission_code='RETURN_CASE_VIEW'",role);
                    case "view" -> jdbc.update("INSERT INTO iam_role_permissions(role_id,permission_code) VALUES (?,'RETURN_CASE_VIEW') ON CONFLICT DO NOTHING",role);
                    case "inactive" -> jdbc.update("UPDATE identity_principals SET provisioning_status='FAILED' WHERE principal_id=?",actor);
                    case "active" -> jdbc.update("UPDATE identity_principals SET provisioning_status='ACTIVE' WHERE principal_id=?",actor);
                    case "off" -> ReflectionTestUtils.setField(relay,"staffExaminationReadEnabled",false);
                    case "on" -> ReflectionTestUtils.setField(relay,"staffExaminationReadEnabled",true);
                    case "revoke" -> sessions.removeSession(session.getSessionId());
                    default -> throw new IllegalArgumentException("Unknown test mode");
                }
                exchange.sendResponseHeaders(204,-1);
            } catch(Exception failure) { exchange.sendResponseHeaders(500,-1); }
            finally {exchange.close();}
        });
        control.start();
        Process node=null;
        try {
            Path root=Path.of("../..").toAbsolutePath().normalize();
            var builder=new ProcessBuilder(System.getenv().getOrDefault("CARE_CHAIN_NODE","node"),root.resolve("apps/web-user/scripts/care-examination-http-chain.mjs").toString());
            builder.directory(root.toFile()).redirectErrorStream(true).redirectOutput(dir.resolve("web-chain.log").toFile());
            var env=builder.environment();
            env.put("CARE_CHAIN_IDENTITY","http://127.0.0.1:"+port);
            env.put("CARE_CHAIN_CONTROL","http://127.0.0.1:"+control.getAddress().getPort());
            env.put("CARE_CHAIN_SESSION",session.getSessionId().toString());
            node=builder.start();
            assertThat(node.waitFor(240,TimeUnit.SECONDS)).as("Node HTTP chain timeout; inspect private test log").isTrue();
            assertThat(node.exitValue()).as("HTTP-chain runner; inspect web-chain.log").isZero();
        } finally {
            if(node!=null && node.isAlive()) {
                node.descendants().forEach(ProcessHandle::destroyForcibly);
                node.destroyForcibly();node.waitFor(10,TimeUnit.SECONDS);
            }
            control.stop(0);sessions.removeSession(session.getSessionId());
        }
    }
}
