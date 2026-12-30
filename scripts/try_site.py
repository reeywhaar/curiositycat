#!/usr/bin/env python3
"""Goes through a site's challenge as a browser does, and says how it went.

    python3 scripts/try_site.py http://localhost:8080/
"""
import hashlib
import re
import sys
import urllib.error
import urllib.request

FIREFOX = "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0"


def get(url, **headers):
    request = urllib.request.Request(url, headers={"User-Agent": FIREFOX, **headers})
    try:
        response = urllib.request.urlopen(request, timeout=10)
    except urllib.error.HTTPError as refused:
        response = refused
    return response.status, response.headers, response.read().decode("utf-8", "replace")


def solve(challenge):
    # A number whose top bits are zero is one below a limit.
    limit = 1 << (32 - int(challenge.split(".")[1]))
    prefix, nonces, nonce = hashlib.sha256(challenge.encode() + b":"), [], 0
    while len(nonces) < 16:
        attempt = prefix.copy()
        attempt.update(b"%d" % nonce)
        if int.from_bytes(attempt.digest()[:4], "big") < limit:
            nonces.append(str(nonce))
        nonce += 1
    return ",".join(nonces)


def main(url):
    status, headers, page = get(url)
    if headers["Curiositycat-Verdict"] != "challenge":
        sys.exit(f"not challenged: {status}")
    challenge = re.search(r'data-challenge="([^"]+)"', page)[1]
    print(f"challenged: {status}, difficulty {challenge.split('.')[1]}, solving…", flush=True)

    status, headers, _ = get(url, **{"X-Curiositycat-Challenge": f"{challenge}:{solve(challenge)}"})
    if headers["Curiositycat-Verdict"] != "solved" or not headers["Set-Cookie"]:
        sys.exit(f"the answer was not taken: {status}, {headers['Curiositycat-Verdict'] or 'no verdict'}")
    print("solved")

    status, headers, _ = get(url, Cookie=headers["Set-Cookie"].split(";")[0])
    if headers["Curiositycat-Verdict"]:
        sys.exit(f"the pass was not taken: {status}, {headers['Curiositycat-Verdict']}")
    print(f"let in: {status}")


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit(__doc__.strip())
    main(sys.argv[1])
