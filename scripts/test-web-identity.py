"""Real Web OIDC/BFF -> Kong -> Identity/Profile/Order integration.

Docker, Python 3, Node/npm, Go, Java 21 and the Identity Gradle wrapper are
required. All data/credentials belong to disposable fixtures. Real Catalog and
Shipping quotes; payment statements and packing TEST, external carrier FAKE.
Use --keep-running to inspect the same stack in a browser after acceptance.
"""

import argparse
import base64
import hashlib
import html
import http.cookiejar
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import signal
import socket
import subprocess
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid
import sys
import ssl
from traceability_workflow_checks import TraceabilityChecks

sys.dont_write_bytecode = True
from mvp_native_checks import native_identity
from mvp_customer_checks import profile_addresses
from mvp_customer_checks import checkout_shipping
import mvp_fulfillment_checks as fulfillment_checks
import profile_order_authorization_checks

ROOT = Path(__file__).resolve().parents[1]


def build_gradle(run, gradle, service, folder, **kwargs):
    """Retry only dependency throttling, retaining each attempt for CI evidence."""
    launcher = ["sh", gradle] if os.name != "nt" and gradle.endswith("gradlew") else [gradle]
    with (folder / f"{service}-build.log").open("w+b") as log:
        for delay in (15, 45, None):
            offset = log.tell()
            try:
                return run(
                    launcher + ["--no-daemon", "test", "bootJar"],
                    ROOT / "services" / f"{service}-service",
                    stdout=log, stderr=log, **kwargs,
                )
            except subprocess.CalledProcessError:
                log.seek(offset)
                attempt = log.read()
                if delay is None or not re.search(
                    rb"Received status code 429 from server|HTTP 429 Too Many Requests", attempt
                ):
                    raise
                print(f"Maven throttled {service} dependencies. Retrying in {delay}s.", flush=True)
                time.sleep(delay)


def port():
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        return listener.getsockname()[1]


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--go", default="go")
    parser.add_argument("--java", default="java")
    parser.add_argument("--gradle")
    parser.add_argument("--flutter", help="Run the native Dart repositories against the same live stack")
    parser.add_argument("--keep-running", action="store_true")
    parser.add_argument("--fulfillment", action="store_true", help="Use actual Fulfillment/media providers instead of TEST packing")
    parser.add_argument("--guest-checkout", action="store_true", help="Exercise F-53 guest COD, VietQR and Customer cart merge through the actual Web BFF")
    parser.add_argument(
        "--output-dir", default=str(ROOT / ".system_generated/web-identity")
    )
    parser.add_argument("--traceability", action="store_true", help="Exercise the real receipt-to-QR and sealed-order providers")
    parser.add_argument("--reuse-built-jars", action="store_true", help="Local-only reuse when JARs are newer than all Java/build/proto sources; CI rebuilds by default")
    parser.add_argument("--traceability-focused", action="store_true", help="Run only the real Traceability purchase/packing workflow after shared setup")
    args = parser.parse_args()
    if args.traceability_focused: args.traceability = True
    if args.traceability: args.fulfillment = True
    folder = Path(args.output_dir).resolve()
    folder.mkdir(parents=True, exist_ok=True)
    for transient in ["stop", "ready.json", "result.json", "failure.json"]:
        (folder / transient).unlink(missing_ok=True)
    for log_file in folder.glob("*.log"):
        log_file.unlink(missing_ok=True)
    suffix = uuid.uuid4().hex[:10]
    names, processes, logs = [], [], []
    env = os.environ.copy()
    env["MVP_GO"] = args.go
    fulfillment_network = None
    # The disposable fixture must never inherit a developer's external payment
    # or carrier configuration. Keep executable/toolchain environment intact.
    for key in list(env):
        if key.startswith(("SEPAY_", "SHIPPING_", "ORDER_SHIPPING_", "TRACEABILITY_", "ORDER_TRACEABILITY_", "IDENTITY_TRACEABILITY_", "PEER_ADMIN_", "PEER_TRACEABILITY_")):
            env.pop(key)
    password = secrets.token_urlsafe(24)
    admin_password = secrets.token_urlsafe(32)
    env.update(POSTGRES_PASSWORD=password, KEYCLOAK_ADMIN_PASSWORD=admin_password)
    ports = {
        key: port()
        for key in [
            "db",
            "redis",
            "keycloak",
            "catalog",
            "catalog_grpc",
            "identity",
            "identity_grpc",
            "profile",
            "profile_grpc",
            "order",
            "gateway",
            "web",
            "kafka",
            "shipping",
            "shipping_grpc",
            "control",
            "order_grpc", "fulfillment", "fulfillment_grpc", "storage", "scanner", "kafka_docker",
            "trace_public", "trace_http", "trace_grpc", "trace_staff", "trace_media", "trace_media_grpc", "trace_inventory",
        ]
    }
    base = f"http://127.0.0.1:{ports['keycloak']}"
    realm = "order-auth-test-" + suffix
    issuer = (f"https://127.0.0.1:{ports['trace_public']}" if args.traceability else base) + "/realms/" + realm
    tls_context = None
    trace = None
    web = f"http://127.0.0.1:{ports['web']}"
    gateway = f"http://127.0.0.1:{ports['gateway']}"
    account_password = "Synthetic-Web-Test-2026-" + suffix
    if args.guest_checkout:
        env.update(
            WEB_TEST_GUEST_CHECKOUT="true",
            GUEST_SESSION_SECRET=secrets.token_urlsafe(48),
            NEXT_PUBLIC_MVP_GUEST_ORDER_ENABLED="true",
            NEXT_PUBLIC_MVP_COD_ENABLED="true",
            GUEST_ORDER_UPSTREAM_URL=gateway+"/api/v1",
            GUEST_SESSION_ISSUANCE_ENABLED="true",
            GUEST_CART_MUTATION_ENABLED="true",
            GUEST_COD_CHECKOUT_ENABLED="true",
            GUEST_VIETQR_CHECKOUT_ENABLED="true",
            GUEST_CART_MERGE_ENABLED="true",
        )
    accounts = {
        key: {
            "principal": str(uuid.uuid4()),
            "customer": str(uuid.uuid4()),
            "email": f"web-{key.lower()}-{suffix}@example.test",
        }
        for key in ["A", "B", "E"]
    }

    def run(command, cwd=ROOT, **kwargs):
        kwargs.setdefault("env", env)
        if args.reuse_built_jars and list(command[-2:]) == ['test','bootJar']:
            service = Path(cwd)
            jars = [p for p in (service/'build/libs').glob('*.jar') if 'plain' not in p.name]
            sources = [p for folder in [service/'src', ROOT/'packages/proto'] for p in folder.rglob('*') if p.is_file()]
            sources += [p for p in [service/'build.gradle',service/'settings.gradle',service/'gradle.properties'] if p.exists()]
            if len(jars)==1 and jars[0].stat().st_mtime >= max(p.stat().st_mtime for p in sources):
                print('REUSE: verified current source timestamps for '+service.name+' JAR; Java unit tests are not rerun in this local iteration',flush=True)
                return subprocess.CompletedProcess(command,0)
        return subprocess.run(
            [str(x) for x in command], cwd=cwd, check=True, **kwargs
        )

    def start(command, name, cwd=ROOT):
        log = (folder / (name + ".log")).open("a", encoding="utf-8")
        log.write(f"\n=== Process '{name}' started: {command} ===\n")
        log.flush()
        logs.append(log)
        process = subprocess.Popen(
            [str(x) for x in command],
            cwd=cwd,
            env=env,
            stdout=log,
            stderr=log,
            creationflags=(
                (subprocess.CREATE_NO_WINDOW | subprocess.CREATE_NEW_PROCESS_GROUP)
                if os.name == "nt"
                else 0
            ),
            start_new_session=os.name != "nt",
        )
        processes.append(process)
        return process

    def container(name, image, extra, command=()):
        names.append(name)
        run(
            ["docker", "run", "-d", "--name", name, *extra, image, *command],
            stdout=subprocess.DEVNULL,
        )

    last_gateway_request = 0.0

    def request(
        url, data=None, token=None, method=None, opener=None, headers=None, form=False
    ):
        nonlocal last_gateway_request
        # This is a functional acceptance test, not a load test. One BFF call
        # fans out to several Gateway requests, all sharing the fixture IP and
        # its real 300/minute budget. Leave headroom for async work and polling.
        if url.startswith((web + "/", gateway + "/")):
            time.sleep(max(0, 2.0 - (time.monotonic() - last_gateway_request)))
            last_gateway_request = time.monotonic()
        actual = dict(headers or {})
        if token:
            actual["Authorization"] = "Bearer " + token
        if data is not None:
            actual["Content-Type"] = (
                "application/x-www-form-urlencoded" if form else "application/json"
            )
            data = (urllib.parse.urlencode(data) if form else json.dumps(data)).encode()
        req = urllib.request.Request(url, data=data, headers=actual, method=method)
        try:
            response = (opener.open if opener else urllib.request.urlopen)(
                req, timeout=10, **({"context": tls_context} if not opener and tls_context else {})
            )
        except urllib.error.HTTPError as error:
            response = error
        with response:
            raw = response.read()
            body = (
                json.loads(raw)
                if raw
                and "application/json" in response.headers.get("Content-Type", "")
                else raw.decode(errors="replace")
            )
            return response.status, body, response.headers

    def wait_port_free(host, port, timeout=30):
        """Wait until a TCP port is no longer accepting connections."""
        import socket
        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
            s.settimeout(0.5)
            try:
                s.connect((host, port))
                s.close()
                time.sleep(0.25)
            except (OSError, ValueError):
                s.close()
                return True
        return False

    def kill_process_on_port(port, timeout=30):
        """Find and kill any process listening on the given TCP port (Linux /proc).

        Checks both /proc/net/tcp (IPv4) and /proc/net/tcp6 (IPv6/dual-stack),
        mapping port -> socket inode, then matching inode against /proc/*/fd/*
        symlinks to find the owning PID and sending SIGKILL.
        """
        import glob
        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            killed = False
            for proc_net_file in ["/proc/net/tcp", "/proc/net/tcp6"]:
                try:
                    with open(proc_net_file, "r") as f:
                        for line in f:
                            parts = line.split()
                            if len(parts) < 10:
                                continue
                            local_addr = parts[1]
                            state = parts[3]
                            inode = parts[9]
                            if ":" in local_addr:
                                try:
                                    hex_port = local_addr.rsplit(":", 1)[1]
                                    if int(hex_port, 16) == port and state == "0A":  # 0A = LISTEN
                                        target = f"socket:[{inode}]"
                                        for pid_dir in glob.glob("/proc/[0-9]*/fd/*"):
                                            try:
                                                if os.readlink(pid_dir) == target:
                                                    pid = int(pid_dir.split("/")[2])
                                                    try:
                                                        os.kill(pid, signal.SIGKILL)
                                                        killed = True
                                                    except Exception:
                                                        pass
                                            except Exception:
                                                pass
                                except ValueError:
                                    pass
                except Exception:
                    pass
            if not killed:
                return True
            time.sleep(0.5)
        return False

    def wait(url, expected=200, seconds=90, process=None):
        deadline = time.monotonic() + seconds
        last_status = None
        last_body = None
        last_print = time.monotonic()
        while time.monotonic() < deadline:
            if process is not None and process.poll() is not None:
                raise RuntimeError(
                    f"Process died with exit code {process.returncode} while waiting for {url}"
                )
            try:
                res = request(url)
                last_status = res[0]
                last_body = res[1]
                if last_status == expected:
                    return
            except (OSError, ValueError) as err:
                last_status = str(err)
            if time.monotonic() - last_print >= 10:
                print(f"[WAIT] {url}: current status={last_status}, body={str(last_body)[:100]}", flush=True)
                last_print = time.monotonic()
            time.sleep(0.5)
        raise RuntimeError(
            f"Fixture not ready: {urllib.parse.urlparse(url).path} (last status: {last_status}, body: {str(last_body)[:200]})"
        )

    def wait_process_exit(process, timeout=15):
        """Wait for a subprocess to exit; force kill it if it does not exit in time."""
        # Give process up to 5s to shut down gracefully after SIGTERM.
        grace_deadline = time.monotonic() + min(5, timeout)
        while time.monotonic() < grace_deadline:
            if process.poll() is not None:
                return True
            time.sleep(0.25)
        # Force kill the process group (Java may have non-daemon threads).
        try:
            pgid = os.getpgid(process.pid)
            os.killpg(pgid, signal.SIGKILL)
        except Exception:
            try:
                process.kill()
            except Exception:
                pass
        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            if process.poll() is not None:
                return True
            time.sleep(0.25)
        return process.poll() is not None

    db_name = "web_identity"
    db_container = "codex-web-db-" + suffix

    def sql(query, tuples=False):
        return run(
            [
                "docker",
                "exec",
                "-i",
                db_container,
                "psql",
                "-U",
                "peer",
                "-d",
                db_name,
                "-v",
                "ON_ERROR_STOP=1",
                *(["-t", "-A"] if tuples else []),
            ],
            input=query,
            text=True,
            encoding="utf-8",
            capture_output=True,
        ).stdout

    def native_login(*values, **options):
        return native_identity(*values, tls_context=tls_context, **options)

    try:
        if args.traceability:
            trace = TraceabilityChecks(ROOT,folder,ports,env,run,start,container,sql,request,wait,suffix)
            tls_context = trace.context
        container(
            db_container,
            "postgres:16-alpine",
            [
                "-e",
                "POSTGRES_PASSWORD",
                "-e",
                "POSTGRES_USER=peer",
                "-e",
                f"POSTGRES_DB={db_name}",
                "-p",
                f"{'0.0.0.0' if args.fulfillment else '127.0.0.1'}:{ports['db']}:5432",
            ],
        )
        for _ in range(120):
            check = subprocess.run(
                [
                    "docker",
                    "exec",
                    db_container,
                    "pg_isready",
                    "-h",
                    "127.0.0.1",
                    "-U",
                    "peer",
                    "-d",
                    db_name,
                ],
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
            )
            if check.returncode == 0:
                break
            time.sleep(0.25)
        else:
            raise RuntimeError("PostgreSQL TCP listener did not become ready")
        sql(
            "CREATE SCHEMA identity; CREATE SCHEMA identity_test; CREATE SCHEMA profile; CREATE SCHEMA shipping; CREATE SCHEMA orders; CREATE SCHEMA catalog_test; CREATE SCHEMA catalog_live;"
        )
        container(
            "codex-web-redis-" + suffix,
            "redis:7-alpine",
            ["-p", f"127.0.0.1:{ports['redis']}:6379"],
        )
        kafka_name = "codex-web-kafka-" + suffix
        tls_dir = Path(env["RUNNER_TEMP"]) / "guest-mtls"
        broker_config = tls_dir / "broker/server.properties"
        broker_config.write_text(broker_config.read_text().replace("PLAINPORT",str(ports["kafka"])).replace("TLS_PORT",str(ports["kafka_docker"])))
        mutual = f"127.0.0.1:{ports['kafka_docker']}"
        for service in ("ORDER","SHIPPING"):
            env.update({service+"_KAFKA_TLS_ENABLED":"true",service+"_KAFKA_CA_FILE":str(tls_dir/"ca.pem"),
                        service+"_KAFKA_CERT_FILE":str(tls_dir/(service.lower()+".pem")),
                        service+"_KAFKA_KEY_FILE":str(tls_dir/(service.lower()+".key"))})
        container(
            kafka_name,
            "apache/kafka@sha256:77e3df9054047a88b520d0cc46e16696d3b22022e1d580aeccd2632df6532837",
            ["-p",f"127.0.0.1:{ports['kafka']}:9094","-p",mutual+":9095",
             "--user",f"{os.getuid()}:{os.getgid()}","--entrypoint","/bin/bash",
             "-e","LOG_DIR=/tmp/kafka-logs","-e","KAFKA_HEAP_OPTS=-Xms256m -Xmx512m",
             "-v",str(tls_dir/"broker")+":/fixture:ro"],
            ["-ec","cd /opt/kafka/bin && ./kafka-storage.sh format -t $(./kafka-storage.sh random-uuid) -c /fixture/server.properties && exec ./kafka-server-start.sh /fixture/server.properties"],
        )
        for _ in range(60):
            ready = subprocess.run(
                [
                    "docker",
                    "exec",
                    kafka_name,
                    "/opt/kafka/bin/kafka-topics.sh",
                    "--bootstrap-server",
                    "localhost:9092",
                    "--list",
                ],
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
            )
            if ready.returncode == 0:
                break
            time.sleep(1)
        else:
            raise RuntimeError("Kafka not ready")
        # CLI needs a listener reachable both from native services and docker exec.
        for topic in [
            "identity.events.v1",
            "profile.events.v1",
            "shipping.events.v2",
            "shipping.events.v1",
            "order.events.v3",
            "order.sources.v1",
            "inventory.events.v1",
            "inventory.stock-changed.v1",
            "inventory.stock-changed.v1.DLT",
            "fulfillment.task.events.v1", "fulfillment.events.v2", "traceability.events.v1",
        ]:
            run(
                [
                    "docker",
                    "exec",
                    kafka_name,
                    "/opt/kafka/bin/kafka-topics.sh",
                    "--bootstrap-server",
                    "localhost:9092",
                    "--create",
                    "--if-not-exists",
                    "--topic",
                    topic,
                    "--partitions",
                    "1",
                    "--replication-factor",
                    "1",
                ],
                stdout=subprocess.DEVNULL,
            )
        template = json.loads(
            (
                ROOT
                / "services/keycloak-service/realm-export.template.json"
            ).read_text(encoding="utf-8")
        )
        if trace: template.setdefault("attributes", {})["frontendUrl"] = trace.origin
        template.update(
            id=realm, realm=realm, users=[], sslRequired="none", verifyEmail=False,
            accessTokenLifespan=1200,
        )
        service_secret = secrets.token_urlsafe(32)
        for client in template["clients"]:
            if client["clientId"] == "identity-service-admin":
                client["secret"] = service_secret
            if client["clientId"] == "frontend-web":
                client.update(
                    redirectUris=[gateway + "/api/v1/public/auth/callback"],
                    webOrigins=[web],
                    standardFlowEnabled=True,
                    directAccessGrantsEnabled=False,
                )
                client.setdefault("attributes", {})["post.logout.redirect.uris"] = (
                    web + "/api/auth/oidc/logged-out"
                )
        realm_file = folder / "realm.json"
        realm_file.write_text(json.dumps(template), encoding="utf-8")
        kc_name = "codex-web-keycloak-" + suffix
        names.append(kc_name)
        run(
            [
                "docker",
                "run",
                "-d",
                "--name",
                kc_name,
                "-p",
                f"127.0.0.1:{ports['keycloak']}:8080",
                "-e",
                "KEYCLOAK_ADMIN=admin",
                "-e",
                "KEYCLOAK_ADMIN_PASSWORD",
                "-v",
                str(realm_file) + ":/opt/keycloak/data/import/realm.json:ro",
                "-v",
                str(ROOT / "services/keycloak-service/themes/omama")
                + ":/opt/keycloak/themes/omama:ro",
                "quay.io/keycloak/keycloak:24.0.5",
                "start-dev",
                "--import-realm",
            ],
            stdout=subprocess.DEVNULL,
        )
        wait(issuer + "/.well-known/openid-configuration", seconds=150)
        status, admin, _ = request(
            base + "/realms/master/protocol/openid-connect/token",
            {
                "grant_type": "password",
                "client_id": "admin-cli",
                "username": "admin",
                "password": admin_password,
            },
            form=True,
        )
        assert status == 200, "Fixture administrator unavailable"
        admin_token = admin["access_token"]
        admin_api = base + "/admin/realms/" + realm
        clients = request(
            admin_api + "/clients?clientId=identity-service-admin", token=admin_token
        )[1]
        service_account = request(
            admin_api + "/clients/" + clients[0]["id"] + "/service-account-user",
            token=admin_token,
        )[1]
        management = request(
            admin_api + "/clients?clientId=realm-management", token=admin_token
        )[1][0]
        admin_role = request(
            admin_api + "/clients/" + management["id"] + "/roles/realm-admin",
            token=admin_token,
        )[1]
        assert (
            request(
                admin_api
                + "/users/"
                + service_account["id"]
                + "/role-mappings/clients/"
                + management["id"],
                [admin_role],
                admin_token,
                "POST",
            )[0]
            == 204
        )
        status, profile, _ = request(
            base + "/admin/realms/" + realm + "/users/profile", token=admin_token
        )
        assert status == 200
        app_user_id_declaration = json.loads(
            (
                ROOT
                / "services/keycloak-service/order-user-profile-attribute.json"
            ).read_text()
        )
        # The realm template may already declare app_user_id; appending a
        # second attribute with the same name would invalidate the update.
        if all(
            attribute.get("name") != app_user_id_declaration["name"]
            for attribute in profile["attributes"]
        ):
            profile["attributes"].append(app_user_id_declaration)
        assert (
            request(
                base + "/admin/realms/" + realm + "/users/profile",
                profile,
                admin_token,
                "PUT",
            )[0]
            == 200
        )
        for account in accounts.values():
            status, _, headers = request(
                base + "/admin/realms/" + realm + "/users",
                {
                    "username": account["email"],
                    "email": account["email"],
                    "firstName": "Synthetic",
                    "lastName": "Customer",
                    "enabled": True,
                    "emailVerified": True,
                    "attributes": {
                        "app_user_id": [account["principal"]],
                        "principal_type": [
                            "EMPLOYEE" if account is accounts["E"] else "CUSTOMER"
                        ],
                    },
                    "credentials": [
                        {
                            "type": "password",
                            "value": account_password,
                            "temporary": False,
                        }
                    ],
                },
                admin_token,
                "POST",
            )
            assert status == 201
            account["subject"] = headers["Location"].rsplit("/", 1)[1]

        env.update(
            DB_HOST="127.0.0.1",
            DB_PORT=str(ports["db"]),
            DB_NAME=db_name,
            DB_USERNAME="peer",
            DB_PASSWORD=password,
            SPRING_DATASOURCE_URL=f"jdbc:postgresql://127.0.0.1:{ports['db']}/{db_name}?currentSchema=identity_test",
            GRPC_SERVER_PORT=str(ports["identity_grpc"]),
            SPRING_SECURITY_OAUTH2_RESOURCESERVER_JWT_ISSUER_URI=issuer,
            SPRING_SECURITY_OAUTH2_RESOURCESERVER_JWT_JWK_SET_URI=base + "/realms/" + realm
            + "/protocol/openid-connect/certs",
        )
        gradle = (
            args.gradle
            or shutil.which("gradle")
            or str(
                ROOT
                / "services/identity-service"
                / ("gradlew.bat" if os.name == "nt" else "gradlew")
            )
        )
        build_gradle(
            run, gradle, "identity", folder,
            env={
                **env,
                "IDENTITY_TEST_JDBC_URL": f"jdbc:postgresql://127.0.0.1:{ports['db']}/{db_name}",
                "IDENTITY_TEST_DB_USER": "peer",
                "IDENTITY_TEST_DB_PASSWORD": password,
            },
        )
        # Boot the real Catalog and verify its migration/HTTP wiring before Order.
        catalog_url = f"http://127.0.0.1:{ports['catalog']}"
        env.update(SPRING_DATASOURCE_URL=f"jdbc:postgresql://127.0.0.1:{ports['db']}/{db_name}?currentSchema=catalog_live",
                   SERVER_PORT=str(ports['catalog']), GRPC_SERVER_PORT=str(ports['catalog_grpc']),
                   SPRING_KAFKA_LISTENER_AUTO_STARTUP="true", CATALOG_OUTBOX_ENABLED="false",
                   KAFKA_BOOTSTRAP_SERVERS=f"127.0.0.1:{ports['kafka']}",
                   CATALOG_INTERNAL_TOKEN=env.get("WEB_TEST_INTERNAL_TOKEN", ""))
        catalog_token = secrets.token_urlsafe(32)
        env["CATALOG_INTERNAL_TOKEN"] = catalog_token
        build_gradle(run, gradle, "catalog", folder)
        catalog_jar = next(p for p in (ROOT / "services/catalog-service/build/libs").glob("*.jar") if "plain" not in p.name)
        catalog_environment=env.copy()
        immutable_catalog_jar=folder/"catalog-runtime.jar"
        shutil.copy2(catalog_jar,immutable_catalog_jar)
        catalog_jar=immutable_catalog_jar
        catalog_process=start([args.java, "-Djava.net.preferIPv4Stack=true", "-jar", str(catalog_jar)], "catalog")
        wait(catalog_url + "/api/v1/products", process=catalog_process)
        sql("""SET search_path TO catalog_live,public;
            INSERT INTO categories(id,name,slug,description,image_url) VALUES('10000000-0000-0000-0000-000000000001','Synthetic TEST category','test-category','','');
            INSERT INTO products(id,category_id,name,slug,description,story,approval_status,created_by) VALUES('20000000-0000-0000-0000-000000000001','10000000-0000-0000-0000-000000000001','Synthetic TEST SKU','test-product','Synthetic fixture','Synthetic fixture','APPROVED','synthetic-fixture');
            INSERT INTO product_variants(id,product_id,sku_code,variant_name,weight_value) VALUES('30000000-0000-0000-0000-000000000001','20000000-0000-0000-0000-000000000001','PEER','Synthetic TEST SKU',500);
            INSERT INTO channel_prices(variant_id,channel,amount_units,created_by) VALUES('30000000-0000-0000-0000-000000000001','D2C_WEB',1000,'synthetic-fixture');
            """)
        env.update(SPRING_KAFKA_LISTENER_AUTO_STARTUP="true", CATALOG_OUTBOX_ENABLED="true")
        env.update(
            SPRING_DATASOURCE_URL=f"jdbc:postgresql://127.0.0.1:{ports['db']}/{db_name}?currentSchema=identity",
            GRPC_SERVER_PORT=str(ports["identity_grpc"]),
            SERVER_PORT=str(ports["identity"]),
            KEYCLOAK_SERVER_URL=base,
            KEYCLOAK_PUBLIC_URL=base,
            KEYCLOAK_SCOPE="openid",
            KEYCLOAK_MOBILE_REDIRECT_URI="omama://auth/callback",
            AUTH_REDIRECT_URI=gateway + "/api/v1/public/auth/callback",
            FRONTEND_BASE_URL=web,
            COOKIE_SECURE="false",
            COOKIE_DOMAIN="",
            CUSTOMER_API_GATEWAY_URL=gateway,
            KEYCLOAK_REALM=realm,
            KEYCLOAK_CLIENT_SECRET=service_secret,
            SPRING_KAFKA_BOOTSTRAP_SERVERS=f"127.0.0.1:{ports['kafka']}",
            IDENTITY_REGISTRATION_FINGERPRINT_KEY=secrets.token_urlsafe(48),
        )
        jar = next(
            p
            for p in (ROOT / "services/identity-service/build/libs").glob("*.jar")
            if "plain" not in p.name
        )
        immutable_identity_jar=folder/"identity-runtime.jar"
        shutil.copy2(jar,immutable_identity_jar)
        if trace: env.update(trace.staff_env)
        start([args.java, "-jar", immutable_identity_jar], "identity")
        identity_url = f"http://127.0.0.1:{ports['identity']}"
        env["IDENTITY_URL"]=identity_url
        wait(identity_url + "/v3/api-docs")
        for account in accounts.values():
            principal_type = "EMPLOYEE" if account is accounts["E"] else "CUSTOMER"
            sql(
                f"INSERT INTO identity.identity_principals(principal_id,idp_issuer,idp_subject,principal_type,provisioning_status) VALUES('{account['principal']}','{issuer}','{account['subject']}','{principal_type}','ACTIVE');"
            )

        sql(
            "SET search_path TO profile,public;"
            + (
                ROOT / "services/profile-service/migrations/000001_init_schema.up.sql"
            ).read_text(encoding="utf-8")
        )
        sql(
            "SET search_path TO profile,public;"
            + (
                ROOT
                / "services/profile-service/migrations/000002_street_mappings_and_national_seed.up.sql"
            ).read_text(encoding="utf-8")
        )
        sql(
            "SET search_path TO profile,public;"
            + (
                ROOT
                / "services/profile-service/migrations/000003_profile_integrity.up.sql"
            ).read_text(encoding="utf-8")
        )
        sql(
            "SET search_path TO profile,public;"
            + (
                ROOT
                / "services/profile-service/migrations/000004_normalize_shipping_ward_names.up.sql"
            ).read_text(encoding="utf-8")
        )
        sql(
            "SET search_path TO profile,public;"
            + (
                ROOT
                / "services/profile-service/migrations/000005_full_administrative_catalogue.up.sql"
            ).read_text(encoding="utf-8")
        )
        for index, account in enumerate(accounts.values()):
            sql(
                f"INSERT INTO profile.customer_profiles(id,user_id,full_name,phone_number,email,status) VALUES('{account['customer']}','{account['principal']}','Synthetic Customer {index}','090000000{index}','{account['email']}','ACTIVE');"
            )
        internal_token = catalog_token
        env.update(
            DATABASE_URL=f"postgres://peer:{password}@127.0.0.1:{ports['db']}/{db_name}?sslmode=disable&search_path=profile",
            REDIS_ADDR=f"127.0.0.1:{ports['redis']}",
            HTTP_PORT=str(ports["profile"]),
            GRPC_PORT=str(ports["profile_grpc"]),
            PROFILE_INTERNAL_TOKEN=internal_token,
            PROFILE_AUTH_MODE="keycloak",
            PROFILE_OIDC_ISSUER=issuer,
            PROFILE_OIDC_JWKS_URL=base+"/realms/"+realm+"/protocol/openid-connect/certs",
            PROFILE_OIDC_AUDIENCE="omama-api",
            PROFILE_OIDC_ALLOW_LOCAL_HTTP="true",
            USE_VAULT_MOCK_DEV="true",
            KAFKA_BROKERS=f"127.0.0.1:{ports['kafka']}",
        )
        extension = ".exe" if os.name == "nt" else ""
        profile_binary = folder / ("profile" + extension)
        run(
            [args.go, "build", "-o", profile_binary, "./cmd/server"],
            ROOT / "services/profile-service",
        )
        start([profile_binary], "profile")
        profile_url = f"http://127.0.0.1:{ports['profile']}"
        peer_ready = folder / "inventory-ready.json"
        peer_ready.unlink(missing_ok=True)
        env.update(
            INVENTORY_TEST_DATABASE_URL=f"postgres://peer:{password}@127.0.0.1:{ports['db']}/{db_name}?sslmode=disable",
            PEER_TOKEN=secrets.token_urlsafe(32),
            PEER_CATALOG_TOKEN=secrets.token_urlsafe(32),
            PEER_KAFKA_BROKERS=f"127.0.0.1:{ports['kafka']}",
            PEER_CA_FILE=str(folder / "inventory-ca.pem"),
            PEER_READY_FILE=str(peer_ready),
            PEER_STOP_FILE=str(folder / "inventory-stop"),
            PEER_RESULT_FILE=str(folder / "inventory-result.json"),
        )
        (folder / "inventory-stop").unlink(missing_ok=True)
        if args.fulfillment:
            env.update(PEER_ALLOW_DOCKER="true", PEER_PACKING_TOKEN=secrets.token_urlsafe(40))
            (folder / "inventory-reads").write_text(env["PEER_PACKING_TOKEN"])
        inventory_binary = folder / ("inventory" + extension)
        run(
            [args.go, "build", "-o", inventory_binary, "./tests/peerfixture"],
            ROOT / "services/inventory-service",
        )
        start([inventory_binary], "inventory", ROOT / "services/inventory-service")
        for _ in range(100):
            if peer_ready.exists():
                break
            time.sleep(0.1)
        else:
            raise RuntimeError("Inventory TLS provider not ready")
        peer_address = json.loads(peer_ready.read_text())["address"]
        if args.fulfillment:
            peer_address = "127.0.0.1:" + peer_address.rsplit(":",1)[1]
            # The fixture exports only a public CA certificate (no private key).
            # Its native owner writes mode 0600; the unprivileged Fulfillment
            # container must be able to read this public trust anchor on Linux.
            (folder / "inventory-ca.pem").chmod(0o644)
        (folder / "inventory-token").write_text(env["PEER_TOKEN"])
        (folder / "inventory-catalog-token").write_text(env["PEER_CATALOG_TOKEN"])
        inventory_schema = (
            sql("SELECT nspname FROM pg_namespace WHERE nspname LIKE 'peer_%';", tuples=True).strip()
        )
        assert re.fullmatch(r"peer_[a-f0-9-]{36}", inventory_schema), "Unexpected Inventory fixture schema"

        def inventory_projection(expected):
            observation = None
            deadline = time.monotonic() + 90
            while time.monotonic() < deadline:
                observation = json.loads(sql(
                    f"""SELECT json_build_object('quantity',p.sellable_quantity,'version',p.inventory_version,
                    'source_version',i.inventory_version)
                    FROM "{inventory_schema}".inventory_items i
                    LEFT JOIN catalog_live.sku_stock_projection p ON p.sku_code=i.sku
                    WHERE i.sku='PEER';""", tuples=True,
                ))
                if observation["quantity"] == expected and observation["version"] == observation["source_version"]:
                    return observation
                time.sleep(0.25)
            raise AssertionError(("Inventory Kafka projection did not converge", expected, observation))

        inventory_projection(100)
        status, detail, _ = request(catalog_url + "/api/v1/products/test-product")
        assert status == 200 and detail["variants"][0]["stock_available"] == 100, ("Catalog Kafka display", status, detail)
        print("PASS: real Inventory outbox -> Kafka -> Java Catalog consumer -> public stock display", flush=True)
        # Catalog checkout pricing validation over gRPC must reject missing credentials, changed prices, future prices, and unapproved parent products.
        import grpc
        import grpc_tools
        from grpc_tools import protoc as grpc_protoc
        grpc_out = folder / "catalog_grpc_py"
        grpc_out.mkdir(parents=True, exist_ok=True)
        proto_root = Path(__file__).resolve().parents[1] / "packages" / "proto"
        builtin_proto = Path(grpc_tools.__file__).resolve().parent / "_proto"
        assert grpc_protoc.main([
            "grpc_tools.protoc",
            f"-I{proto_root}",
            f"-I{builtin_proto}",
            f"--python_out={grpc_out}",
            f"--grpc_python_out={grpc_out}",
            str(proto_root / "common" / "v1" / "types.proto"),
            str(proto_root / "common" / "v1" / "errors.proto"),
            str(proto_root / "catalog" / "v1" / "catalog.proto"),
        ]) == 0
        for pkg_dir in [grpc_out, *grpc_out.rglob("*")]:
            if pkg_dir.is_dir():
                (pkg_dir / "__init__.py").touch()
        sys.path.insert(0, str(grpc_out))
        from catalog.v1 import catalog_pb2, catalog_pb2_grpc
        from common.v1 import types_pb2
        with grpc.insecure_channel(f"127.0.0.1:{ports['catalog_grpc']}") as ch:
            stub = catalog_pb2_grpc.CatalogServiceStub(ch)
            req = catalog_pb2.ValidateCheckoutPricingRequest(
                channel=catalog_pb2.SALES_CHANNEL_D2C_WEB,
                items=[
                    catalog_pb2.CheckoutItemInput(
                        sku_code="PEER",
                        quantity=1,
                        client_unit_price=types_pb2.Money(currency_code="VND", units=1000),
                    )
                ],
            )
            try:
                stub.ValidateCheckoutPricing(req, timeout=5)
                raise AssertionError("Expected UNAUTHENTICATED without x-internal-token")
            except grpc.RpcError as err:
                assert err.code() == grpc.StatusCode.UNAUTHENTICATED, err.code()
            meta = [("x-internal-token", catalog_token)]
            resp = stub.ValidateCheckoutPricing(req, metadata=meta, timeout=5)
            assert resp.is_valid and resp.canonical_subtotal.units == 1000, resp
            sql("UPDATE catalog_live.channel_prices SET amount_units=1001,version=version+1;")
            resp_changed = stub.ValidateCheckoutPricing(req, metadata=meta, timeout=5)
            assert not resp_changed.is_valid, resp_changed
            sql("UPDATE catalog_live.channel_prices SET amount_units=1000,version=version+1,effective_from=NOW()+interval '1 day';")
            resp_future = stub.ValidateCheckoutPricing(req, metadata=meta, timeout=5)
            assert not resp_future.is_valid, resp_future
            sql("UPDATE catalog_live.channel_prices SET effective_from=NOW()-interval '1 day'; UPDATE catalog_live.products SET approval_status='DRAFT';")
            resp_draft = stub.ValidateCheckoutPricing(req, metadata=meta, timeout=5)
            assert not resp_draft.is_valid, resp_draft
            sql("UPDATE catalog_live.products SET approval_status='APPROVED',version=version+1;")
        print("PASS: real Catalog gRPC rejects missing credentials, changed prices, future prices and unapproved products", flush=True)
        # Catalog reads live display availability from the authenticated TLS Inventory API.
        # Restart catalog with inventory peer target for live availability lookup.
        catalog_process.terminate()
        if not wait_process_exit(catalog_process, timeout=15):
            print("WARNING: catalog process did not exit gracefully; force killed", flush=True)
        # Wait for both HTTP and gRPC TCP ports to be released before restarting.
        for p in [ports["catalog"], ports["catalog_grpc"]]:
            if not wait_port_free("127.0.0.1", p, timeout=15):
                print(f"WARNING: port {p} still in use; killing socket holder", flush=True)
                kill_process_on_port(p, timeout=10)
        caller_environment = env.copy()
        catalog_restart_env = catalog_environment.copy()
        inventory_ca = folder / "inventory-ca.pem"
        inventory_token = folder / "inventory-catalog-token"
        ca_ok = inventory_ca.exists() and inventory_ca.stat().st_size > 0
        token_ok = inventory_token.exists() and inventory_token.stat().st_size >= 32
        if ca_ok and token_ok and peer_address:
            catalog_restart_env.update(
                IDENTITY_URL=caller_environment["IDENTITY_URL"],
                CATALOG_INVENTORY_TARGET=peer_address,
                CATALOG_INVENTORY_TOKEN_FILE=str(inventory_token),
                CATALOG_INVENTORY_CA_FILE=str(inventory_ca),
                CATALOG_INVENTORY_SERVER_NAME="localhost",
            )
        else:
            print(f"WARNING: skipping Inventory TLS env (ca_ok={ca_ok}, token_ok={token_ok}, peer_address={peer_address}); catalog will start without live Inventory lookup", flush=True)
        env.clear(); env.update(catalog_restart_env)
        catalog_cmd = [args.java, "-Djava.net.preferIPv4Stack=true", "-jar", str(catalog_jar)]
        catalog_process = start(catalog_cmd, "catalog")
        env.clear(); env.update(caller_environment)
        try:
            wait(catalog_url + "/api/v1/products", seconds=60, process=catalog_process)
        except RuntimeError as restart_err:
            # One retry: force kill, wait port, restart with catalog_restart_env, wait again.
            print(f"WARNING: catalog not ready on first restart ({restart_err}); retrying once", flush=True)
            catalog_process.terminate()
            if not wait_process_exit(catalog_process, timeout=15):
                print("WARNING: catalog process still alive after retry kill", flush=True)
            time.sleep(2)
            for p in [ports["catalog"], ports["catalog_grpc"]]:
                if not wait_port_free("127.0.0.1", p, timeout=15):
                    kill_process_on_port(p, timeout=10)
            env.clear(); env.update(catalog_restart_env)
            catalog_process = start(catalog_cmd, "catalog")
            env.clear(); env.update(caller_environment)
            wait(catalog_url + "/api/v1/products", seconds=90, process=catalog_process)
        # Compare the live gRPC display against the separately persisted Kafka projection.
        for mutation, expected in (
            ("UPDATE batches SET status='QUARANTINE' WHERE sku='PEER'", 0),
            ("UPDATE batches SET status='ACTIVE' WHERE sku='PEER'", 100),
            ("UPDATE batches SET exp_date=CURRENT_DATE WHERE sku='PEER'", 0),
            ("UPDATE batches SET exp_date=CURRENT_DATE+30 WHERE sku='PEER'", 100),
            ("UPDATE inventory_items SET status='SUSPENDED' WHERE sku='PEER'", 0),
            ("UPDATE inventory_items SET status='ACTIVE' WHERE sku='PEER'", 100),
            ("UPDATE inventory_items SET reserved_qty=2 WHERE sku='PEER'; UPDATE batches SET reserved_qty=2 WHERE sku='PEER'", 98),
            ("UPDATE inventory_items SET reserved_qty=0 WHERE sku='PEER'; UPDATE batches SET reserved_qty=0 WHERE sku='PEER'", 100),
        ):
            sql(f'SET search_path TO "{inventory_schema}",public; BEGIN; {mutation}; COMMIT;')
            inventory_projection(expected)
            status, detail, _ = request(catalog_url + "/api/v1/products/test-product")
            assert status == 200 and detail["variants"][0]["stock_available"] == expected, ("Live/projection mismatch", mutation, detail)
        print("PASS: live Inventory TLS and Kafka stock agree for quarantine, expiry, inactive SKU and reservations", flush=True)
        shipping_token = secrets.token_urlsafe(32)
        shipping_webhook = secrets.token_urlsafe(32)
        env.update(
            SHIPPING_ENV="local",
            SHIPPING_OIDC_ISSUER=issuer,
            SHIPPING_OIDC_AUDIENCE="omama-api",
            # Match the other native fixtures: verify the HTTPS issuer and fetch its keys from local Keycloak.
            SHIPPING_OIDC_JWKS_URL=base + "/realms/" + realm + "/protocol/openid-connect/certs",
            SHIPPING_DATABASE_URL=f"postgres://peer:{password}@127.0.0.1:{ports['db']}/{db_name}?sslmode=disable&search_path=shipping",
            SHIPPING_HTTP_ADDRESS=f"127.0.0.1:{ports['shipping']}",
            SHIPPING_GRPC_ADDRESS=f"127.0.0.1:{ports['shipping_grpc']}",
            SHIPPING_INTERNAL_TOKEN=shipping_token,
            SHIPPING_FAKE_WEBHOOK_SECRET=shipping_webhook,
            SHIPPING_KAFKA_BROKERS=mutual,
            SHIPPING_V2_ENABLED="true",
        )
        shipping_binary = folder / ("shipping" + extension)
        run(
            [args.go, "build", "-o", shipping_binary, "./cmd/server"],
            ROOT / "services/shipping-service",
        )
        shipping_process = start([shipping_binary], "shipping")
        shipping_url = f"http://127.0.0.1:{ports['shipping']}"
        wait(shipping_url + "/health/ready")
        (folder / "shipping-token").write_text(shipping_token)
        if args.fulfillment:
            fulfillment_network = "codex-web-fulfillment-"+suffix
            fulfillment_network, fulfillment_scanner = fulfillment_checks.prepare(ROOT,folder,ports,env,accounts,sql,run,container,request,issuer,None,db_name,password,suffix,peer_address)
            try:
                wait(f"http://127.0.0.1:{ports['fulfillment']}/health/ready")
            except RuntimeError:
                diagnostic=run(["docker","logs","codex-web-fulfillment-"+suffix],capture_output=True,text=True)
                (folder/"fulfillment-container.log").write_text(diagnostic.stdout+diagnostic.stderr,encoding="utf-8")
                raise
        if trace: trace.launch(db_name,password,issuer,catalog_token,peer_address,env["KAFKA_BROKERS"])
        env.update(
            WEB_TEST_CHECKOUT="true",
            WEB_TEST_REAL_CATALOG_GRPC=f"127.0.0.1:{ports['catalog_grpc']}",
            WEB_TEST_REAL_CATALOG_TOKEN=catalog_token,
            WEB_TEST_FIXTURE_DIR=str(folder),
            WEB_TEST_CONTROL_PORT=str(ports["control"]),
            WEB_TEST_ORDER_DATABASE=f"postgres://peer:{password}@127.0.0.1:{ports['db']}/{db_name}?sslmode=disable&search_path=orders",
            WEB_TEST_CATALOG_DATABASE=f"postgres://peer:{password}@127.0.0.1:{ports['db']}/{db_name}?sslmode=disable&search_path=catalog_test",
            SEPAY_INVENTORY_GRPC=peer_address,
            SEPAY_INVENTORY_PROFILE="terminal",
            SEPAY_INVENTORY_TOKEN_FILE=str(folder / "inventory-token"),
            SEPAY_INVENTORY_CA_FILE=env["PEER_CA_FILE"],
            SEPAY_INVENTORY_SERVER_NAME="localhost",
            ORDER_SHIPPING_GRPC=f"127.0.0.1:{ports['shipping_grpc']}",
            ORDER_SHIPPING_TOKEN_FILE=str(folder / "shipping-token"),
            ORDER_SHIPPING_ALLOW_LOCAL_INSECURE="true",
        )
        wait(profile_url + "/livez")
        env.update(
            WEB_TEST_ISSUER=issuer,
            WEB_TEST_JWKS_URL=base+"/realms/"+realm+"/protocol/openid-connect/certs",
            WEB_TEST_PROFILE_URL=profile_url,
            WEB_TEST_INTERNAL_TOKEN=internal_token,
            WEB_TEST_REDIS=env["REDIS_ADDR"],
            WEB_TEST_ORDER_PORT=str(ports["order"]),
        )
        for key, account in accounts.items():
            env["WEB_TEST_PRINCIPAL_" + key] = account["principal"]
            env["WEB_TEST_CUSTOMER_" + key] = account["customer"]
        order_binary = folder / ("order" + extension)
        run(
            [args.go, "build", "-o", order_binary, "./tests/webidentityfixture"],
            ROOT / "services/order-service",
        )
        env["KAFKA_BROKERS"]=mutual
        start([order_binary], "order")
        wait(f"http://127.0.0.1:{ports['order']}/api/v1/cart", 401)

        # Change only upstream host/port in a test copy, preserving real routes/plugins.
        kong = (ROOT / "services/api-gateway/config/kong.yml").read_text(
            encoding="utf-8"
        )
        for old, key in [
            ("http://identity-svc:8016", "identity"),
            ("http://profile-svc:8080", "profile"),
            ("http://catalog-svc:8012", "catalog"),
            ("http://order-svc:8014", "order"),
            ("http://shipping-svc:8015", "shipping"),
        ]:
            kong = kong.replace(old, f"http://host.docker.internal:{ports[key]}")
        # Live routes are host-restricted to the public API host; the fixture
        # gateway is reached via 127.0.0.1, so drop host matching in the copy.
        import yaml
        config=yaml.safe_load(kong)
        for service in config['services']:
            for route in service.get('routes',[]):
                route.pop('hosts',None)
            if args.fulfillment and service['name']=='fulfillment-service':
                service['url']=f"http://codex-web-fulfillment-{suffix}:8002"
        kong=yaml.safe_dump(config,sort_keys=False)
        if trace:
            kong = kong.replace("http://traceability-svc:8020", f"http://host.docker.internal:{ports['trace_http']}")
            kong = kong.replace("http://inventory-svc:8021", f"http://host.docker.internal:{ports['trace_inventory']}")
        kong_file = folder / "kong.yml"
        kong_file.write_text(kong, encoding="utf-8")
        gateway_container = "codex-web-gateway-" + suffix
        container(
            gateway_container,
            "kong:3.9.3",
            [
                *(["--network",fulfillment_network] if args.fulfillment else []),
                "--add-host",
                "host.docker.internal:host-gateway",
                "-p",
                f"127.0.0.1:{ports['gateway']}:8000",
                # Docker owns the admin port allocation when Kong starts.
                "-p",
                "127.0.0.1::8001",
                "-e",
                "KONG_DATABASE=off",
                "-e",
                "KONG_DECLARATIVE_CONFIG=/etc/kong/kong.yml",
                "-e",
                "KONG_ADMIN_LISTEN=0.0.0.0:8001",
                "-e",
                "KONG_LOG_LEVEL=warn",
                "-v",
                str(kong_file) + ":/etc/kong/kong.yml:ro",
            ],
        )
        try:
            gateway_admin = run(
                ["docker", "port", gateway_container, "8001/tcp"],
                capture_output=True, text=True,
            ).stdout.strip()
            wait(f"http://{gateway_admin}/status")
        except (RuntimeError, subprocess.CalledProcessError):
            # Capture Kong's actual startup/parser failure before cleanup removes it.
            gateway_logs = subprocess.run(
                ["docker", "logs", gateway_container],
                capture_output=True, text=True, check=False,
            )
            log = gateway_logs.stdout + gateway_logs.stderr
            (folder / "gateway.log").write_text(log, encoding="utf-8")
            print("=== GATEWAY STARTUP LOG ===\n" + log[-16000:], flush=True)
            raise
        if args.fulfillment:
            # Container-to-container traffic uses the private Docker network;
            # Linux cannot reach another container's host-loopback mapping.
            wait(gateway+"/api/v1/admin/fulfillment/tasks",401,seconds=30)
        env.update(
            WEB_AUTH_MODE="identity-bff",
            WEB_PUBLIC_URL=web,
            WEB_OIDC_ISSUER=issuer,
            WEB_OIDC_CLIENT_ID="frontend-web",
            WEB_OIDC_API_AUDIENCE="omama-api",
            WEB_OIDC_COOKIE_SECRET=secrets.token_urlsafe(48),
            WEB_OIDC_ALLOW_LOCAL_HTTP="true",
            IDENTITY_UPSTREAM_URL=gateway + "/api/v1",
            CUSTOMER_CORE_UPSTREAM_URL=gateway + "/api/v1/customer-api",
            CUSTOMER_EXTENSIONS_UPSTREAM_URL=gateway + "/api/v1/customer-api",
        )
        start(
            [
                shutil.which("node"),
                ROOT / "apps/web-user/node_modules/next/dist/bin/next",
                "dev",
                # Keep the disposable integration runner independent of the
                # developer's persistent Turbopack cache across fixture runs.
                "--webpack",
                "--hostname",
                "0.0.0.0",
                "--port",
                str(ports["web"]),
            ],
            "web",
            ROOT / "apps/web-user",
        )
        wait(web + "/login")
        status,listing,_=request(web+"/api/catalog/products")
        assert status==200 and listing["items"][0]["product_id"]=="20000000-0000-0000-0000-000000000001", ("Catalog Web list",status,listing)
        status,detail,_=request(web+"/api/catalog/products/test-product")
        assert status==200 and detail["variants"][0]["sku_code"]=="PEER" and detail["variants"][0]["stock_available"]==100, ("Catalog Web detail",status,detail)
        print("PASS: Web reads product, price, SKU and live Inventory availability from real Catalog",flush=True)
        for key in ["A","E"]:
            native_login(request,gateway,issuer,profile_url,f"http://127.0.0.1:{ports['order']}",accounts[key],account_password,key=="E")
        print("PASS: native PKCE/JSON callback, app-bound state, refresh/logout and direct bearer Customer/Employee gates",flush=True)
        real_packing = None
        if args.fulfillment:
            # The ADMIN assignment for this Employee was inserted directly
            # into the DB (mvp_fulfillment_checks.prepare), bypassing
            # Identity's assignment API, so the Keycloak attribute sync
            # never ran. Project the DB truth onto the Keycloak user
            # exactly as PermissionSyncService formats it, so the staff
            # tokens minted below carry permission_grants — Fulfillment
            # authorizes staff from that claim alone since the grants
            # migration. The projection is removed again before the
            # authorization checks at the end of the run, which expect
            # this account's real-login token to be a grant-less legacy
            # snapshot.
            status, fixture_admin, _ = request(base + "/realms/master/protocol/openid-connect/token",
                {"grant_type": "password", "client_id": "admin-cli", "username": "admin", "password": admin_password}, form=True)
            assert status == 200, "Fixture administrator unavailable"
            grant_rows = sql("SELECT DISTINCT rp.permission_code || '#' || ra.scope_type || CASE WHEN ra.scope_id IS NOT NULL AND ra.scope_id <> '' THEN '#' || ra.scope_id ELSE '' END FROM identity.iam_role_assignments ra JOIN identity.iam_roles r ON r.role_id = ra.role_id AND r.is_enabled = TRUE JOIN identity.iam_role_permissions rp ON rp.role_id = ra.role_id WHERE ra.principal_id = '" + accounts["E"]["principal"] + "' AND ra.assignment_status = 'ACTIVE' AND ra.valid_from <= now() AND (ra.valid_until IS NULL OR ra.valid_until > now()) ORDER BY 1;", tuples=True)
            assert "SHIPMENT_VIEW#GLOBAL" in grant_rows.splitlines(), "Fixture employee is missing the Identity Shipping seed/global assignment"
            # Keycloak silently drops user attributes that are not
            # declared in the realm user profile (verified on 24.0.5):
            # declare the grant attribute before writing it,
            # the same way app_user_id is declared at realm setup.
            status, realm_profile, _ = request(admin_api + "/users/profile", token=fixture_admin["access_token"])
            assert status == 200, "Fixture realm profile lookup failed"
            declared = {attribute["name"] for attribute in realm_profile["attributes"]}
            for attribute_name in ("permission_grants",):
                if attribute_name not in declared:
                    realm_profile["attributes"].append({
                        "name": attribute_name, "displayName": attribute_name, "multivalued": True,
                        "permissions": {"view": ["admin"], "edit": ["admin"]},
                    })
            if "permission_grants" not in declared:
                assert request(admin_api + "/users/profile", realm_profile, fixture_admin["access_token"], "PUT")[0] == 200, "Fixture realm profile declaration failed"
            status, kc_user, _ = request(admin_api + "/users/" + accounts["E"]["subject"], token=fixture_admin["access_token"])
            assert status == 200, "Fixture employee lookup failed"
            kc_user.setdefault("attributes", {}).update({
                "permission_grants": [row for row in grant_rows.splitlines() if row],
            })
            assert request(admin_api + "/users/" + accounts["E"]["subject"], kc_user, fixture_admin["access_token"], "PUT")[0] == 204, "Fixture grant projection failed"
            staff_session=native_login(request,gateway,issuer,profile_url,f"http://127.0.0.1:{ports['order']}",accounts['E'],account_password,True,retain=True)
            customer_session=native_login(request,gateway,issuer,profile_url,f"http://127.0.0.1:{ports['order']}",accounts['A'],account_password,False,retain=True)
            fulfillment_checks.pack.storage_port=ports['storage']
            def shipping_control(online):
                nonlocal shipping_process
                if online:
                    shipping_process=start([shipping_binary],"shipping")
                    wait(shipping_url+"/health/ready")
                else:
                    shipping_process.terminate()
                    shipping_process.wait(timeout=20)
            def handoff(order_id):
                return json.loads(sql(f"SELECT json_build_object('hash',h.request_hash,'attempts',h.attempts,'shipment_id',h.shipment_id,'shipments',(SELECT count(*) FROM shipping.shipments s WHERE s.order_id=h.order_id::text)) FROM orders.fulfillment_shipping_handoffs h WHERE h.order_id='{uuid.UUID(order_id)}';",tuples=True) or "null")
            def real_packing(order_id, order_until):
                return fulfillment_checks.pack(request,gateway,staff_session['accessToken'],customer_session['accessToken'],folder,order_id,order_until,shipping_url,shipping_token,f"http://127.0.0.1:{ports['control']}",run,fulfillment_scanner,shipping_control,handoff,web,staff_session['sessionId'],customer_session['sessionId'])
        def run_trace_scenario(placed):
            def trace_purchase(session):
                browser=urllib.request.build_opener(urllib.request.HTTPSHandler(context=tls_context))
                browser.addheaders=[('Cookie','OMAMA_SESSION='+session['sessionId'])]
                return checkout_shipping(request,web,browser,f"http://127.0.0.1:{ports['control']}",shipping_url,shipping_token,shipping_webhook,packing=real_packing)
            trace.verify_order(placed,staff_session,customer_session,accounts,account_password,native_login,gateway,web,issuer,profile_url,identity_url,admin_api,base,admin_password,inventory_schema,trace_purchase)
        if args.traceability_focused:
            customer_browser=urllib.request.build_opener(urllib.request.HTTPSHandler(context=tls_context))
            customer_browser.addheaders=[('Cookie','OMAMA_SESSION='+customer_session['sessionId'])]
            customer_profile=request(web+'/api/customer/profile',opener=customer_browser)[1]
            profile_addresses(request,web,customer_browser,customer_profile,None)
            placed=checkout_shipping(request,web,customer_browser,f"http://127.0.0.1:{ports['control']}",shipping_url,shipping_token,shipping_webhook,packing=real_packing)
            run_trace_scenario(placed)
            result={'status':'PASS','head':subprocess.check_output(['git','rev-parse','HEAD'],cwd=ROOT,text=True).strip(),
                'scope':'Real HTTPS Keycloak, Identity, Catalog, Inventory TLS, Media, Traceability, Order, Fulfillment, versioned S3, ClamAV, Kafka and Web; SePay statements TEST, carrier FAKE; no external money',
                'traceability':trace.result,'java_artifacts_reused':args.reuse_built_jars}
            (folder/'result.json').write_text(json.dumps(result,indent=2),encoding='utf-8')
            if args.keep_running:
                print('READY: real Traceability workflow passed; browser fixtures retained in ignored private files',flush=True)
                while not (folder/'stop').exists(): time.sleep(.5)
            return
        foreign_address = None
        registration = {
            "email": f"registered-{suffix}@example.test",
            "firstName": "New",
            "lastName": "Customer",
            "password": account_password,
        }
        registration_key = uuid.uuid4().hex
        registration_headers = {"Origin": web, "Idempotency-Key": registration_key}
        assert (
            request(
                web + "/api/auth/register",
                registration,
                headers={**registration_headers, "Origin": "https://attacker.invalid"},
            )[0]
            == 403
        )
        assert (
            request(
                web + "/api/auth/register",
                dict(registration, password="short"),
                headers={**registration_headers, "Idempotency-Key": uuid.uuid4().hex},
            )[0]
            == 422
        )
        sql(
            "CREATE SEQUENCE profile.registration_test_attempt; CREATE FUNCTION profile.registration_test_outage() RETURNS trigger AS $$ BEGIN PERFORM nextval('profile.registration_test_attempt'); RAISE EXCEPTION 'injected provisioning outage'; END; $$ LANGUAGE plpgsql; CREATE TRIGGER registration_test_outage BEFORE INSERT ON profile.customer_profiles FOR EACH ROW EXECUTE FUNCTION profile.registration_test_outage();"
        )
        status, registered, _ = request(
            web + "/api/auth/register", registration, headers=registration_headers
        )
        assert status == 202 and registered["status"] == "REGISTERED", (
            "registration",
            status,
            registered,
        )
        assert (
            request(
                web + "/api/auth/register", registration, headers=registration_headers
            )[1]["status"]
            == "REGISTERED"
        )
        assert (
            request(
                web + "/api/auth/register",
                dict(registration, password=account_password + "changed"),
                headers=registration_headers,
            )[0]
            == 409
        )
        principal = (
            sql(
                f"SELECT principal_id FROM identity.registration_operations WHERE idempotency_key='{registration_key}';"
            )
            .splitlines()[2]
            .strip()
        )
        event = (
            sql(
                f"SELECT payload::text FROM identity.outbox_events WHERE aggregate_id='{principal}';"
            )
            .splitlines()[2]
            .strip()
        )
        run(
            [
                "docker",
                "exec",
                "-i",
                kafka_name,
                "/opt/kafka/bin/kafka-console-producer.sh",
                "--bootstrap-server",
                "localhost:9092",
                "--topic",
                "identity.events.v1",
            ],
            input=event + "\n",
            text=True,
            encoding="utf-8",
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )
        for _ in range(120):
            attempts = int(
                sql(
                    "SELECT CASE WHEN is_called THEN last_value ELSE 0 END FROM profile.registration_test_attempt;"
                )
                .splitlines()[2]
                .strip()
            )
            if attempts >= 2:
                break
            time.sleep(0.25)
        assert attempts >= 2, "Provisioning outage was not exercised"
        assert "(0 rows)" in sql(
            f"SELECT id FROM profile.customer_profiles WHERE user_id='{principal}';"
        )
        sql("DROP TRIGGER registration_test_outage ON profile.customer_profiles;")
        for _ in range(160):
            rows = sql(
                f"SELECT id FROM profile.customer_profiles WHERE user_id='{principal}';"
            ).splitlines()
            if len(rows) > 2 and re.fullmatch(r"[0-9a-f-]{36}", rows[2].strip()):
                customer = rows[2].strip()
                break
            time.sleep(0.25)
        else:
            raise AssertionError("Identity outbox/Kafka did not provision Customer")
        assert customer != principal
        # Re-deliver exactly the persisted registration payload through Kafka.
        event = (
            sql(
                f"SELECT payload::text FROM identity.outbox_events WHERE aggregate_id='{principal}';"
            )
            .splitlines()[2]
            .strip()
        )
        run(
            [
                "docker",
                "exec",
                "-i",
                kafka_name,
                "/opt/kafka/bin/kafka-console-producer.sh",
                "--bootstrap-server",
                "localhost:9092",
                "--topic",
                "identity.events.v1",
            ],
            input=event + "\n",
            text=True,
            encoding="utf-8",
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )
        time.sleep(2)
        assert "(1 row)" in sql(
            f"SELECT id FROM profile.customer_profiles WHERE user_id='{principal}';"
        )
        assert "(1 row)" in sql(
            f"SELECT event_id FROM identity.outbox_events WHERE aggregate_id='{principal}' AND delivery_status='PUBLISHED';"
        )
        accounts["C"] = {
            "principal": principal,
            "customer": customer,
            "email": registration["email"],
        }
        print(
            "PASS: registration -> real Keycloak -> atomic Identity outbox -> real Kafka -> Customer; transient DB failure recovers without skipping offsets, retries/replay do not duplicate",
            flush=True,
        )
        ready = {
            "web": web,
            "gateway": gateway,
            "identity": identity_url,
            "profile": profile_url,
            "control": f"http://127.0.0.1:{ports['control']}",
            "shipping": shipping_url,
            "issuer": issuer,
            "accounts": accounts,
            "password": account_password,
        }
        (folder / "ready.json").write_text(
            json.dumps(ready, indent=2), encoding="utf-8"
        )

        for key, account in accounts.items():
            jar = http.cookiejar.CookieJar()
            opener = urllib.request.build_opener(
                urllib.request.HTTPCookieProcessor(jar), NoRedirect(), urllib.request.HTTPSHandler(context=tls_context)
            )
            guest_source = None
            if args.guest_checkout and key == "A":
                from mvp_guest_checks import guest_purchases, prepare_merge_source
                guest_purchases(request,web,f"http://127.0.0.1:{ports['control']}")
                guest_source=prepare_merge_source(request,web,jar,opener)
            status, _, headers = request(
                web + "/api/auth/oidc/login?returnUrl=%2Fcart", opener=opener
            )
            assert status in [302, 307], "Web did not start OIDC"
            status, _, headers = request(headers["Location"], opener=opener)
            assert status == 302, "Identity BFF did not initiate PKCE"
            authorize = headers["Location"]
            query = urllib.parse.parse_qs(urllib.parse.urlparse(authorize).query)
            assert query["code_challenge_method"] == ["S256"]
            status, page, authorize_headers = request(authorize, opener=opener)
            for _ in range(4):
                if status not in [302, 303, 307]:
                    break
                target = urllib.parse.urljoin(authorize, authorize_headers["Location"])
                assert (
                    urllib.parse.urlparse(target).netloc
                    == urllib.parse.urlparse(base).netloc
                ), "Unexpected login redirect origin; OAuth error=" + str(
                    urllib.parse.parse_qs(urllib.parse.urlparse(target).query).get(
                        "error"
                    )
                )
                status, page, authorize_headers = request(target, opener=opener)
            if status != 200:
                (folder / "authorization-error.html").write_text(
                    str(page), encoding="utf-8"
                )
                raise AssertionError(
                    f"Keycloak authorization page HTTP {status}; see private authorization-error.html"
                )
            form = re.search(r'<form\b[^>]*id="kc-form-login"[^>]*>', page)
            assert form, "No real Keycloak login form"
            action = html.unescape(re.search(r'action="([^"]+)"', form[0])[1])
            status, _, headers = request(
                action,
                {"username": account["email"], "password": account_password},
                form=True,
                opener=opener,
            )
            assert status in [302, 303], "Keycloak did not issue authorization code"
            status, _, headers = request(headers["Location"], opener=opener)
            assert (
                status in [302, 307] and headers["Location"] == web + "/cart"
            ), "OIDC callback failed"
            assert all(
                cookie.has_nonstandard_attr("HttpOnly")
                for cookie in jar
                if cookie.name in ["OMAMA_SESSION", "OMAMA_AUTH_STATE"]
            ), "Token cookie is script readable"
            assert any(c.name == "OMAMA_SESSION" for c in jar)
            cookie_credential = next(c.value for c in jar if c.name == "OMAMA_SESSION")
            status, public_session, _ = request(
                gateway + "/api/v1/public/auth/session", opener=opener
            )
            assert status == 200 and public_session["data"]["authenticated"]
            assert (
                public_session["data"]["sessionId"] != cookie_credential
            ), "Public JSON exposed the HttpOnly session credential"
            assert (
                request(
                    gateway + "/api/v1/public/auth/logout",
                    {},
                    opener=opener,
                    headers={"Origin": "https://attacker.invalid"},
                )[0]
                == 403
            )
            assert not any(
                c.name in ["oma_access_token", "oma_refresh_token", "oma_id_token"]
                for c in jar
            ), "Token cookie leaked from Identity BFF"
            status, session, _ = request(web + "/api/auth/me", opener=opener)
            if key == "E":
                assert status==200 and session["principal"]["principalType"]=="EMPLOYEE" and not session["customerAccess"] and session["customer"] is None
                for path in ["/api/cart", "/api/checkout/quote", "/api/orders", "/api/customer/addresses"]:
                    assert request(web+path, {} if path=="/api/checkout/quote" else None, opener=opener,headers={"Origin":web})[0]==403, ("Employee Web purchase gate",path)
                assert request(gateway+"/api/v1/customer-api/cart",opener=opener)[0]==403
                print("PASS: Employee with legacy CUSTOMER role and active Customer mapping is denied all Web purchase paths",flush=True)
                continue
            assert (
                status == 200
                and session["customer"]["id"] == account["customer"]
                and session["principal"]["principalId"] == account["principal"]
            ), "Session did not bind Identity to Profile"
            assert not any(
                field in json.dumps(session)
                for field in ["access_token", "refresh_token", "id_token"]
            ), "Session exposes tokens"
            if key == "C":
                assert session["customer"]["status"] == "PENDING_VERIFICATION"
                status, caps, _ = request(web + "/api/capabilities", opener=opener)
                assert status == 200 and caps["capabilities"] == ["PROFILE_MANAGE"]
                assert request(web + "/api/cart", opener=opener)[0] == 403
                assert request(web + "/api/customer/addresses", opener=opener)[0] == 403
                assert (
                    request(gateway + "/api/v1/customer-api/cart", opener=opener)[0]
                    == 403
                ), "Direct Order API bypassed Customer verification"
                status, profile, _ = request(
                    web + "/api/customer/profile", opener=opener
                )
                assert status == 200 and profile["id"] == customer
                update = {
                    "full_name": "New Customer Updated",
                    "phone_number": "0905123456",
                    "email": registration["email"],
                    "version": profile["version"],
                }
                status, profile, _ = request(
                    web + "/api/customer/profile",
                    update,
                    method="PUT",
                    opener=opener,
                    headers={"Origin": web, "If-Match": f'"{profile["version"]}"'},
                )
                assert status == 200 and profile["status"] == "ACTIVE", (
                    "onboarding activation",
                    status,
                    profile,
                )
                status, caps, _ = request(web + "/api/capabilities", opener=opener)
                assert status == 200 and "CART_MANAGE" in caps["capabilities"]
                assert request(web + "/api/cart", opener=opener)[0] == 200
                assert request(web + "/api/customer/addresses", opener=opener)[0] == 200
                print(
                    "PASS: newly registered Customer is gated until Profile completion; saving a phone activates the account and unlocks purchase/address access",
                    flush=True,
                )
                continue
            status, caps, _ = request(web + "/api/capabilities", opener=opener)
            assert status == 200 and "CART_MANAGE" in caps["capabilities"]
            status, cart, _ = request(
                web + "/api/cart",
                opener=opener,
                headers={
                    "X-User-ID": accounts["B" if key == "A" else "A"]["principal"],
                    "X-User-Role": "ADMIN",
                },
            )
            assert (
                status == 200 and cart["items"][0]["sku_code"] == "PRIVATE-" + key
            ), "Cross-owner Cart/header spoofing"
            if args.guest_checkout:
                from mvp_guest_checks import merge_after_login
                merge_after_login(request,web,gateway,jar,opener,guest_source,cart)
            status, native_refresh, refresh_headers = request(
                gateway + "/api/v1/public/auth/tokens/refresh",
                {},
                opener=opener,
                headers={"Origin": web},
            )
            assert status == 200, (
                "Identity refresh",
                status,
                native_refresh,
                refresh_headers.get("WWW-Authenticate"),
            )
            status, native_session, session_headers = request(
                gateway + "/api/v1/public/auth/session", opener=opener
            )
            assert status == 200 and native_session["data"]["authenticated"], (
                "Identity session after refresh",
                status,
                native_session,
                session_headers.get("WWW-Authenticate"),
            )
            status, refresh, _ = request(
                web + "/api/auth/refresh", {}, opener=opener, headers={"Origin": web}
            )
            assert status == 200 and refresh["authenticated"] is True, (
                "Web refresh",
                status,
                refresh,
            )
            status, profile, headers = request(
                web + "/api/customer/profile", opener=opener
            )
            assert (
                status == 200 and profile["id"] == account["customer"]
            ), "Profile route failed"
            address = profile_addresses(request, web, opener, profile, foreign_address)
            if key == "A":
                foreign_address = address
            if key == "A":
                placed_order = checkout_shipping(
                    request,
                    web,
                    opener,
                    f"http://127.0.0.1:{ports['control']}",
                    shipping_url,
                    shipping_token,
                    shipping_webhook,
                    packing=real_packing,
                )
                if args.guest_checkout:
                    guest_purchases(request, web, f"http://127.0.0.1:{ports['control']}", customer_opener=opener)
            elif key == "B":
                for path in [
                    "/api/orders/" + placed_order,
                    "/api/orders/" + placed_order + "/tracking",
                ]:
                    assert (
                        request(web + path, opener=opener)[0] == 404
                    ), "Cross-owner order access"
            status, owner_profile, _ = request(
                gateway + "/api/v1/customer-api/profile",
                opener=opener,
                headers={
                    "X-User-ID": accounts["B" if key == "A" else "A"]["principal"],
                    "X-Internal-Token": internal_token,
                    "X-User-Role": "ADMIN",
                },
            )
            assert (
                status == 200 and owner_profile["id"] == account["customer"]
            ), "Gateway/Profile accepted a forged owner header"
            sql(
                f"UPDATE profile.customer_profiles SET status='SUSPENDED' WHERE id='{account['customer']}';"
            )
            assert (
                request(web + "/api/cart", opener=opener)[0] == 403
            ), "Inactive Customer retained Cart capability"
            sql(
                f"UPDATE profile.customer_profiles SET status='ACTIVE' WHERE id='{account['customer']}';"
            )
            sql(
                f"UPDATE identity.identity_principals SET provisioning_status='SUSPENDED' WHERE principal_id='{account['principal']}';"
            )
            assert (
                request(web + "/api/auth/me", opener=opener)[0] == 403
            ), "Suspended Identity principal retained Web session"
            sql(
                f"UPDATE identity.identity_principals SET provisioning_status='ACTIVE' WHERE principal_id='{account['principal']}';"
            )
            assert request(web + "/api/cart", opener=opener)[0] == 200
            if key == "A":
                sql(
                    f"UPDATE profile.customer_profiles SET user_id='{uuid.uuid4()}' WHERE id='{account['customer']}';"
                )
                status, unmapped, _ = request(web + "/api/auth/me", opener=opener)
                assert status == 200 and unmapped["customerAccess"] is False
                assert (
                    request(web + "/api/cart", opener=opener)[0] == 403
                ), "Missing Customer mapping granted Cart access"
                sql(
                    f"UPDATE profile.customer_profiles SET user_id='{account['principal']}' WHERE id='{account['customer']}';"
                )
            status, _, _ = request(
                web + "/api/auth/refresh",
                {},
                opener=opener,
                headers={"Origin": "https://attacker.invalid"},
            )
            assert status == 403, "Cross-origin mutation accepted"
            print(
                "PASS: real OIDC login/session, verified Customer, capabilities, Profile, isolated Cart and refresh for account "
                + key,
                flush=True,
            )

            status, logout, _ = request(
                web + "/api/auth/logout", {}, opener=opener, headers={"Origin": web}
            )
            assert status == 200 and logout["success"] is True, "Identity logout failed"
            assert (
                request(web + "/api/auth/me", opener=opener)[0] == 401
            ), "Logout retained local session"

        assert request(web + "/api/cart")[0] == (200 if args.guest_checkout else 401)
        for action, expected in [("LOGIN_SUCCESS", 3), ("LOGOUT_SUCCESS", 2)]:
            count = int(
                sql(
                    "SELECT count(*) FROM identity.identity_audit_log WHERE action_code='"
                    + action
                    + "' AND actor_kind='CUSTOMER';"
                )
                .splitlines()[2]
                .strip()
            )
            assert count >= expected, ("Identity audit missing", action, count)
        assert (
            request(
                gateway + "/api/v1/profile",
                headers={
                    "X-User-ID": accounts["A"]["principal"],
                    "X-User-Role": "ADMIN",
                    "X-Internal-Token": internal_token,
                },
            )[0]
            == 401
        ), "Public Gateway forwarded internal identity credential"
        assert (
            request(gateway + "/api/v1/public/auth/callback?state=wrong&code=wrong")[0]
            == 400
        )
        inventory_schema = (
            sql("SELECT nspname FROM pg_namespace WHERE nspname LIKE 'peer_%';")
            .splitlines()[2]
            .strip()
        )
        assert re.fullmatch(
            r"peer_[a-f0-9-]{36}", inventory_schema
        ), "Unexpected Inventory fixture schema"
        stock = json.loads(
            sql(
                f"""SELECT json_build_object('physical',i.physical_qty,'reserved',i.reserved_qty,'batch_physical',b.physical_qty,'batch_reserved',b.reserved_qty,'events',(SELECT count(*) FROM "{inventory_schema}".outbox_events WHERE event_type='vn.omama.inventory.stock.committed.v1')) FROM "{inventory_schema}".inventory_items i JOIN "{inventory_schema}".batches b ON b.sku=i.sku WHERE i.sku='PEER';"""
            )
            .splitlines()[2]
            .strip()
        )
        expected_physical = 95 if args.guest_checkout else 98
        assert stock == {
            "physical": expected_physical,
            "reserved": 0,
            "batch_physical": expected_physical,
            "batch_reserved": 0,
            "events": 4 if args.guest_checkout else 1,
        }, ("Inventory did not reserve/release/commit exactly once", stock)
        inventory_projection(expected_physical)
        assert ("(5 rows)" if args.guest_checkout else "(2 rows)") in sql("SELECT id FROM orders.orders;")
        mobile_client_runtime="NOT_RUN"
        if args.flutter:
            session=native_login(request,gateway,issuer,profile_url,f"http://127.0.0.1:{ports['order']}",accounts["B"],account_password,False,retain=True)
            mobile_config=folder/"mobile-live.json"
            mobile_config.write_text(json.dumps({"gateway":gateway,"issuer":issuer,"session":session}),encoding="utf-8")
            env["MVP_LIVE_CONFIG"]=str(mobile_config)
            with (folder/"mobile-live.log").open("w",encoding="utf-8") as log:
                run([args.flutter,"test","--no-pub","--dart-define=IDENTITY_ALLOW_HTTP=true","test/live_mvp_contract_test.dart"],ROOT/"apps/mobile-app",stdout=log,stderr=log)
            after=json.loads(sql(f"SELECT json_build_object('physical',physical_qty,'reserved',reserved_qty) FROM \"{inventory_schema}\".inventory_items WHERE sku='PEER';",tuples=True))
            assert after == {"physical":expected_physical,"reserved":0}, ("Native cancellation did not release Inventory",after)
            mobile_client_runtime="PASS"
            print("PASS: native Dart runtime -> real Catalog/Profile/cart/quote/checkout/replay/order/payment instructions/cancel -> Inventory released",flush=True)
        if trace: run_trace_scenario(placed_order)
        # Drop the grants projected onto the fixture Employee for the
        # Fulfillment section above: the authorization checks below
        # expect this account's real-login token to be a grant-less
        # legacy snapshot.
        status, fixture_admin, _ = request(base + "/realms/master/protocol/openid-connect/token",
            {"grant_type": "password", "client_id": "admin-cli", "username": "admin", "password": admin_password}, form=True)
        assert status == 200, "Fixture administrator unavailable"
        status, kc_user, _ = request(admin_api + "/users/" + accounts["E"]["subject"], token=fixture_admin["access_token"])
        assert status == 200, "Fixture employee lookup failed"
        for attribute in ("permission_grants",):
            kc_user.get("attributes", {}).pop(attribute, None)
        assert request(admin_api + "/users/" + accounts["E"]["subject"], kc_user, fixture_admin["access_token"], "PUT")[0] == 204, "Fixture grant removal failed"
        auth_staff = native_login(request,gateway,issuer,profile_url,f"http://127.0.0.1:{ports['order']}",accounts['E'],account_password,True,retain=True)
        auth_customer = native_login(request,gateway,issuer,profile_url,f"http://127.0.0.1:{ports['order']}",accounts['A'],account_password,False,retain=True)
        # Dedicated TEST clients stand in for the not-yet-implemented staff issuer.
        status, fixture_admin, _ = request(base + "/realms/master/protocol/openid-connect/token",
            {"grant_type": "password", "client_id": "admin-cli", "username": "admin", "password": admin_password}, form=True)
        assert status == 200, "Disposable issuer administrator unavailable"
        admin_token = fixture_admin["access_token"]
        snapshot_issuer = profile_order_authorization_checks.fixture_issuer(request, admin_api, admin_token, issuer, accounts['E'], account_password)
        profile_order_authorization_checks.verify(request,sql,identity_url,profile_url,f"http://127.0.0.1:{ports['order']}",auth_staff['accessToken'],auth_customer['accessToken'],accounts['E']['principal'],snapshot_issuer)
        result = {
            "status": "PASS",
            "head": subprocess.check_output(
                ["git", "rev-parse", "HEAD"], cwd=ROOT, text=True
            ).strip(),
            "scope": "real Web/Keycloak/Kong/Identity/Profile/Catalog/Order/Inventory-TLS/Shipping-v2/PostgreSQL/Redis/Kafka; " + ("real Fulfillment/RustFS-versioned-video/ffprobe/ClamAV (fixture signature DB); " if args.fulfillment else "Fulfillment TEST; ") + "SePay statements TEST, carrier FAKE, no external money",
            "mobile_client_runtime": mobile_client_runtime,
            "accounts": 6 if trace else 4,
            "guest_checkout": args.guest_checkout,
            "traceability": trace.result if trace else "NOT_RUN",
            "inventory": stock,
            "flows": [
                "native-identity-pkce-state-refresh-logout-and-persona-gates",
                "real-catalog-public-snapshot-revalidation-and-inventory-display",
                "inventory-outbox-kafka-catalog-projection-and-live-sellability-parity",
                "profile-addresses-ownership-CAS",
                "profile-order-TEST-issued-JWT-snapshots-HR-global-warehouse-PII-and-old-new-tokens",
                "registration-outbox-kafka-provisioning-replay-transient-failure",
                "checkout-inventory-reserve-cancel-release-payment-commit",
                "shipping-revision-kafka-delivery-order-history",
                "native-app-bound-PKCE-refresh-logout-persona-gates",
                *( ["native-Dart-real-purchase-cancel-and-Inventory-release"] if args.flutter else [] ),
                *( ["guest-COD-and-VietQR-order-grant-TEST-settlement", "OIDC-Customer-cart-merge-replay-revocation-dropped-SKU", "registered-Customer-COD"] if args.guest_checkout else [] ),
            ],
        }
        assert args.guest_checkout and args.fulfillment and not args.traceability
        ledger = sql("""SELECT count(*) FILTER (WHERE NOT success), max(version::integer) FILTER (WHERE success),
                   count(*) FILTER (WHERE success AND version IN ('49','50','51','52','53') AND checksum IS NOT NULL)
                   FROM identity.flyway_schema_history WHERE version IS NOT NULL""",tuples=True).strip()
        catalogue = sql("""SELECT count(DISTINCT p.permission_code),count(DISTINCT rp.permission_code),count(DISTINCT r.role_id)
                       FROM identity.iam_permissions p CROSS JOIN identity.iam_roles r
                       LEFT JOIN identity.iam_role_permissions rp ON rp.role_id=r.role_id AND rp.permission_code=p.permission_code
                       WHERE r.role_code='SUPER_ADMIN' AND r.is_enabled AND r.archived_at IS NULL""",tuples=True).strip()
        print("Identity ledger failures/latest/checked and permissions/grants/roles",ledger,catalogue,flush=True)
        total,grants,roles=map(int,catalogue.split("|"))
        assert ledger=="0|53|5" and total>0 and total==grants and roles==1
        # Check the full shared stream, including the native client's cancellation.
        # Only aggregate counts are printed. Never log the envelopes or identities.
        from collections import Counter
        for _ in range(45):
            source = sql("""SELECT e.event_id, e.event_type, encode(sha256(e.payload_bytes),'hex'),e.publish_status
                          FROM orders.outbox_events e JOIN orders.event_streams s ON e.stream_id=s.id
                          WHERE s.topic='order.events.v3'""",tuples=True)
            target = run(["docker","exec",db_container,"psql","-U","peer","-d","fulfillment_test","-At","-v","ON_ERROR_STOP=1","-c",
                """SELECT event_id,encode(sha256(payload),'hex'),disposition,coalesce(reason_code,'')
                   FROM fulfillment.inbox WHERE topic='order.events.v3'"""],text=True,capture_output=True).stdout
            sent = [row.split("|") for row in source.strip().splitlines()]
            received = [row.split("|") for row in target.strip().splitlines()]
            counts = Counter(kind.split(".")[-2] for _,kind,_,_ in sent)
            expected = {}
            for event_id,kind,digest,state in sent:
                fact = kind.split(".")[-2]
                assert fact in ("placed","paid","cancelled","completed","fulfillment_ready")
                expected[event_id] = (digest,"ACCEPTED","") if fact=="fulfillment_ready" else (digest,"IGNORED","ORDER_"+fact.upper())
            actual = {event_id:(digest,disposition,reason) for event_id,digest,disposition,reason in received}
            if (counts["placed"]>=6 and min(counts[k] for k in ("paid","cancelled","fulfillment_ready"))>0
                    and all(row[-1]=="PUBLISHED" for row in sent) and len(received)==len(sent)==len(expected)
                    and expected==actual):
                break
            time.sleep(1)
        else:
            raise AssertionError(("Order/Fulfillment mismatch",dict(counts),len(received),dict(Counter(r[2] for r in received))))
        print("PASS: Kafka mTLS shared Order stream IDs, SHA-256 and dispositions match",dict(counts),flush=True)
        (folder / "result.json").write_text(json.dumps(result, indent=2))
        print(
            "PASS: no browser identity-header bypass; no Web token JSON exposure; missing session and invalid callback rejected",
            flush=True,
        )
        if args.keep_running:
            print(
                "READY: fixture retained for browser check; configuration in ignored ready.json",
                flush=True,
            )
            while not (folder / "stop").exists():
                time.sleep(0.5)
    except Exception as error:
        (folder / "failure.json").write_text(
            json.dumps({"type": type(error).__name__, "message": str(error)}),
            encoding="utf-8",
        )
        print(f"\n!!! TEST RUN FAILED: {type(error).__name__}: {error} !!!\n", flush=True)
        catalog_log = folder / "catalog.log"
        if catalog_log.exists():
            print("=== LAST 80 LINES OF CATALOG.LOG ===", flush=True)
            for line in catalog_log.read_text(encoding="utf-8", errors="replace").splitlines()[-80:]:
                print(line, flush=True)
            print("=== END CATALOG.LOG ===", flush=True)
        if args.keep_running:
            import traceback

            traceback.print_exc()
            print(
                "FAIL: "
                + type(error).__name__
                + "; fixture retained for diagnostics until stop file exists",
                flush=True,
            )
            while not (folder / "stop").exists():
                time.sleep(0.5)
        raise
    finally:
        (folder / "inventory-stop").write_text("stop")
        for process in reversed(processes):
            if process.poll() is None:
                if os.name == "nt":
                    subprocess.run(
                        ["taskkill", "/PID", str(process.pid), "/T", "/F"],
                        stdout=subprocess.DEVNULL,
                        stderr=subprocess.DEVNULL,
                    )
                else:
                    try:
                        os.killpg(process.pid, signal.SIGTERM)
                    except ProcessLookupError:
                        pass
                try:
                    process.wait(timeout=15)
                except subprocess.TimeoutExpired:
                    if os.name != "nt":
                        os.killpg(process.pid, signal.SIGKILL)
                    else:
                        process.kill()
                    process.wait(timeout=10)
        for log in logs:
            log.close()
        for name in reversed(names):
            subprocess.run(
                ["docker", "rm", "-f", name],
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
            )
        if fulfillment_network:
            subprocess.run(["docker","network","rm",fulfillment_network],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)


if __name__ == "__main__":
    main()
