"""Print a signed campaign token to include in a Storefront landing link."""

import argparse
import hashlib
import hmac
import os
import time
from uuid import UUID


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("campaign_id", type=UUID)
    parser.add_argument("--ttl-hours", type=int, default=24)
    args = parser.parse_args()
    secret = os.environ.get("ORDER_CAMPAIGN_TOKEN_SECRET", "").encode()
    if len(secret) < 32:
        parser.error("ORDER_CAMPAIGN_TOKEN_SECRET must be at least 32 bytes")
    if args.campaign_id.int == 0 or not 1 <= args.ttl_hours <= 168:
        parser.error("Use a nonzero campaign ID and a TTL between 1 and 168 hours")
    payload = f"{args.campaign_id}.{int(time.time()) + args.ttl_hours * 3600}"
    signature = hmac.new(secret, payload.encode(), hashlib.sha256).hexdigest()
    print(f"{payload}.{signature}")


if __name__ == "__main__":
    main()
