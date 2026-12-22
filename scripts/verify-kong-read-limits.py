"""Run against a disposable Kong with no real upstreams or credentials."""

import argparse
import json
import time
from http.client import HTTPConnection
from pathlib import Path

import yaml


def fixture(config):
    data = yaml.safe_load(config.read_text(encoding="utf-8"))
    for service in data["services"]:
        service["url"] = "http://127.0.0.1:1"
    data["plugins"].append({
        "name": "request-termination",
        "config": {"status_code": 200, "message": "isolated-rate-test"},
    })
    print(json.dumps(data))


def check(port):
    proxy = HTTPConnection("127.0.0.1", port, timeout=5)

    def request(path, method="GET"):
        proxy.request(method, "/api/v1/" + path, headers={
            "Host": "api-pbl6.hvduong.qzz.io", "Kong-Debug": "1",
        })
        response = proxy.getresponse()
        body = response.read()
        assert response.status == 200 and b"isolated-rate-test" in body, (path, response.status)
        return (response.getheader("Kong-Route-Name"),
                int(response.getheader("X-RateLimit-Limit-Minute")),
                int(response.getheader("X-RateLimit-Remaining-Minute")))

    # Startup can reset the first connection while Kong loads the declarative file.
    deadline = time.monotonic() + 60
    while True:
        try:
            request("users/me")
            break
        except OSError:
            proxy.close()
            if time.monotonic() >= deadline:
                raise
            time.sleep(0.5)
    if time.time() % 60 > 50:
        time.sleep(61 - time.time() % 60)
    # The old shared counter throttled the combined shopper and staff workload.
    caps = "customer-api/customer/capabilities"
    assert request(caps)[1] == 300
    for _ in range(220):
        assert request("users/me")[:2] == ("identity-me-read", 300)
    # Kong accounts for requests asynchronously. Test that the shared budget
    # survives a combined burst over 300 without relying on an exact decrement.
    for _ in range(90):
        assert request(caps)[1] == 300
    assert request(caps)[2] >= 200
    assert request("users/me", "POST")[1] == 300
    assert request("auth/login", "POST")[1] == 300
    assert request("admin/payments-other")[1] == 30
    path = "admin/payments/refunds/00000000-0000-4000-8000-000000000001/start"
    route, limit, _ = request(path, "POST")
    assert route in {"order-checkout-routes", "order-admin-payments-routes"} and limit == 30
    for _ in range(35):
        assert request("admin/payments/refund-approvals")[:2] == ("order-admin-payments-read", 90)
    command_route, command_limit, remaining = request(path, "POST")
    assert (command_route, command_limit) == (route, 30)
    assert remaining >= 27  # Two commands plus the prefix-boundary probe at most.
    assert request("orders")[1] == 30
    assert request("checkout/quote", "POST")[1] == 30
    proxy.close()
    print("Kong isolated read and command quotas passed")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    options = parser.add_mutually_exclusive_group(required=True)
    options.add_argument("--fixture", type=Path)
    options.add_argument("--port", type=int)
    args = parser.parse_args()
    if args.fixture:
        fixture(args.fixture)
    else:
        check(args.port)
