"""Independent stdlib golden PDPV1 transcripts; synthetic fixture key ONLY."""
import hashlib
import hmac
import pathlib
import struct
import sys

root = pathlib.Path(sys.argv[1])
key = bytes(range(1, 33))  # never use on a physical device
host_nonce = bytes(range(101, 133))
device_nonce = bytes(range(41, 73))
hello = b"PDH1" + host_nonce
limit = 16 + (4 << 20) + (16 << 10)
free = 16 << 20

def mac(domain, *parts):
    return hmac.new(key, ("PaperDesk/PDPV1/" + domain).encode() + b"".join(parts), hashlib.sha256).digest()

def transcript(name, payload, current, desired, status=0, inspect=False, body=True, size=None):
    challenge = b"PDA1" + device_nonce + struct.pack(">QIII", current, free, limit, 1)
    if current:
        prior = (root / f"g{current}.pdp").read_bytes()
        bundle_bytes = struct.unpack_from(">I", prior, 4)[0]
        challenge += hashlib.sha256(prior[16:16+bundle_bytes]).digest()
        challenge += hashlib.sha256(prior[16+bundle_bytes:]).digest()
    else:
        challenge += bytes(64)
    if inspect:
        request = b"PDI1" + bytes(44)
    else:
        request = b"PDR1" + struct.pack(">IQ", len(payload) if size is None else size, desired) + hashlib.sha256(payload).digest()
    ready = b"PDY1" + struct.pack(">I", status if not body and not inspect else 0)
    incoming = hello + request + mac("request", hello, challenge, request)
    output = challenge + mac("challenge", hello, challenge)
    output += ready + mac("ready", hello, challenge, request, ready)
    if not inspect and body:
        incoming += payload
        result = b"PDF1" + struct.pack(">IQ", status, desired if status == 0 else current) + hashlib.sha256(payload).digest()
        output += result + mac("result", hello, challenge, request, result)
    (root / (name + ".in")).write_bytes(incoming)
    (root / (name + ".out")).write_bytes(output)

one = (root / "g1.pdp").read_bytes()
two = (root / "g2.pdp").read_bytes()
transcript("provision-one", one, 0, 1)
transcript("provision-two", two, 1, 2)
transcript("provision-inspect", b"", 1, 0, inspect=True, body=False)
transcript("provision-stale", one, 1, 1, status=3, body=False)
transcript("provision-too-large", one, 0, 1, status=2, body=False, size=limit+1)
corrupt = one[:-1] + bytes([one[-1] ^ 1])
transcript("provision-corrupt", corrupt, 0, 1, status=1)
transcript("provision-wrong-generation", one, 0, 2, status=1)
