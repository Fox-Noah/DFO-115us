# -*- coding: utf-8 -*-
"""dstr.dat read / patch / write.

Wrap chain (from dstr.dat-解密与读取-核心思路.md, verified):
  raw --AES-CBC(D_K1)--> mid --AES-CBC(D_K2)--> blob = SC01|u32len|payload + raw[pre:]
  payload --chain-xor--> plain = text + zero pad
The caller owns the exact text guards and deployment readback.
"""
import struct
from Crypto.Cipher import AES

IV = b"\x00" * 16
XOR_INIT = 0x5819AF17
K1 = bytes.fromhex("9D6C4A333560167E8D276B81E32B537867E862341A1D3E6E9955E48819F4C899")
K2 = bytes.fromhex("C50796A39913B6D5156B6C651CE1F1F82542953F338D7BE87121E82CB45A810E")


def xor_decode(data: bytes) -> bytes:
    """Decode: input is ciphertext; key chain follows the INPUT word (== ciphertext)."""
    out = bytearray()
    key = XOR_INIT
    n = len(data) // 4
    for i in range(n):
        c = struct.unpack_from("<I", data, 4 * i)[0]
        out += struct.pack("<I", c ^ key)
        key = c
    for b in data[n * 4:]:
        out.append(b ^ (key & 0xFF))
        key = b
    return bytes(out)


def xor_encode(data: bytes) -> bytes:
    """Encode: input is plaintext; key chain follows the OUTPUT word (== ciphertext)."""
    out = bytearray()
    key = XOR_INIT
    n = len(data) // 4
    for i in range(n):
        p = struct.unpack_from("<I", data, 4 * i)[0]
        c = p ^ key
        out += struct.pack("<I", c)
        key = c
    for b in data[n * 4:]:
        c = b ^ (key & 0xFF)
        out.append(c)
        key = c
    return bytes(out)


def unwrap(raw: bytes):
    pre = len(raw) & ~0xFF
    mid = AES.new(K1, AES.MODE_CBC, IV).decrypt(raw[:pre])
    blob = AES.new(K2, AES.MODE_CBC, IV).decrypt(mid) + raw[pre:]
    assert blob[:4] == b"SC01", "not SC01: %r" % blob[:8]
    tlen = struct.unpack_from("<I", blob, 4)[0]
    plain = xor_decode(blob[8:])
    return plain[:tlen].decode("utf-8"), len(raw)


def wrap(text: str, blob_len: int) -> bytes:
    tb = text.encode("utf-8")
    pad = blob_len - 8 - len(tb)
    assert pad >= 0, "text too long: pad=%d" % pad
    plain = tb + b"\x00" * pad
    payload = xor_encode(plain)
    blob = b"SC01" + struct.pack("<I", len(tb)) + payload
    assert len(blob) == blob_len, (len(blob), blob_len)
    pre = blob_len & ~0xFF
    enc = AES.new(K2, AES.MODE_CBC, IV).encrypt(blob[:pre])
    enc = AES.new(K1, AES.MODE_CBC, IV).encrypt(enc)
    return enc + blob[pre:]


