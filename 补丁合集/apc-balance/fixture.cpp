#include "gateway.h"
#include <cstdio>
#include <cstdlib>
#include <cstring>

// Compile independently in the main build. Its hex output can be compared
// with tests/gateway_fixture.py's executed production byte stream, so a compiler
// or emitter mismatch cannot be hidden by a Python-only implementation.
int main(int argc,char** argv) {
    const auto continuation=argc>1?std::strtoull(argv[1],nullptr,16):0x1122334455667788ull;
    const auto bytes=apc_balance::BuildGateway(continuation);
    if(bytes.size()!=461 || std::memcmp(bytes.data(),apc_balance::Prefix,sizeof(apc_balance::Prefix)))return 1;
    for(auto value:bytes)std::printf("%02x",value);
    std::puts("");return 0;
}
