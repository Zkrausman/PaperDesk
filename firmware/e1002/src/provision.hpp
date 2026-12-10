#pragma once
#include "standalone.hpp"

namespace paperdesk::provision {
using standalone::Digest;
using Key=std::array<std::uint8_t,32>;
constexpr std::size_t kMaxEnvelope=16+standalone::kBundleCap+standalone::kScheduleCap;
constexpr std::size_t kMinEnvelope=16+32+36+kFrameSize+100;
constexpr Millis kHelloWait=45000,kMessageWait=15000,kTransferWait=480000,kTransferIdle=10000;
enum class Status : std::uint32_t {ok=0,invalid=1,budget=2,generation=3,indeterminate=4,interrupted=5,unauthorized=6};
struct Link {
    virtual ~Link()=default;
    virtual Millis now()=0;
    virtual bool readExact(std::uint8_t*,std::size_t,Millis deadline,Millis idle)=0;
    virtual bool writeExact(const std::uint8_t*,std::size_t,Millis deadline)=0;
};
struct Random {
    virtual ~Random()=default;
    virtual bool fill(std::uint8_t*,std::size_t)=0;
};
struct Stage {
    virtual ~Stage()=default;
    virtual std::size_t maxBytes()=0;
    virtual std::uint8_t* allocate(std::size_t)=0;
    virtual void release(std::uint8_t*,std::size_t)=0;
};
// One mutually authenticated session, only with owner-approved local access.
// No flash writes before all bytes, signed metadata and digest authenticate.
// An interrupted final receipt is indeterminate to the host, not a retry.
Status serve(Link&,Random&,Stage&,standalone::Journal&,standalone::Bank&,standalone::Hash&,const Key&,bool authorized);
bool parseKey(const char* hex,Key& key);
} // namespace paperdesk::provision
