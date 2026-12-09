#pragma once
#include "core.hpp"
#include <array>

namespace paperdesk::standalone {
constexpr std::size_t kMaxAssets=20, kMaxSlots=32, kBundleCap=4U<<20, kScheduleCap=16U<<10,
    kFreeReserve=4U<<20, kManifestMax=32+kMaxAssets*36, kScheduleMax=64+kMaxSlots*4+32;
constexpr std::uint64_t kMaxUTC=4133980800ULL; // 2101-01-01 UTC, exclusive
using Digest=std::array<std::uint8_t,32>;

// Storage streams bounded immutable records. A false read on an established
// record is I/O uncertainty, not proof of malformed contents.
enum class Record { present, missing, invalid, indeterminate };
enum class Result { verified, missing, invalid, unsupported, indeterminate, budget, generation };
struct Reader {
    virtual ~Reader()=default;
    virtual Record size(std::size_t& length)=0;
    virtual bool read(std::size_t offset,std::uint8_t* output,std::size_t length)=0;
};
enum class Part { bundle, schedule };
struct Bank {
    virtual ~Bank()=default;
    virtual Reader& record(int slot,Part part)=0;
    virtual bool freeBytes(std::size_t& bytes)=0;
    virtual bool retire(int slot)=0;
    // Return true only after checked sync and close. Source and target must
    // not alias; the caller owns and serializes all storage operations.
    virtual bool write(int slot,Part part,Reader& source,std::size_t length)=0;
};

// SHA-256 is a corruption check, not authentication. The platform supplies
// an incremental implementation; two independent contexts are not required.
struct Hash {
    virtual ~Hash()=default;
    virtual bool begin()=0;
    virtual bool update(const std::uint8_t* data,std::size_t length)=0;
    virtual bool finish(Digest& digest)=0;
};
struct Slot { std::uint16_t asset=0, minutes=0; };
struct Package {
    std::uint64_t generation=0, anchor=0;
    std::size_t bundleBytes=0, scheduleBytes=0, manifestBytes=0;
    std::uint16_t assetCount=0, slotCount=0, fallback=0;
    std::array<Digest,kMaxAssets> assets{};
    std::array<Slot,kMaxSlots> slots{};
    Digest bundleDigest{}, scheduleDigest{};
    std::uint16_t select(std::uint64_t utc,bool trusted) const;
};
Result verify(Reader& bundle,Reader& schedule,Hash& hash,std::uint8_t* frameScratch,Package& output);
struct Envelope {
    std::size_t bundle=0,schedule=0;
};
Result envelope(Reader& source,Envelope& out);
struct Slice final : Reader {
    Slice(Reader& source,std::size_t offset,std::size_t length):source_(source),offset_(offset),length_(length){}
    Record size(std::size_t& length) override {length=length_;return Record::present;}
    bool read(std::size_t offset,std::uint8_t* output,std::size_t length) override;
private:
    Reader& source_;std::size_t offset_,length_;
};

class Journal {
public:
    Journal(Bank& bank,Hash& hash,std::uint8_t* scratch):bank_(bank),hash_(hash),scratch_(scratch){}
    void open();
    const Package* active() const {return activeSlot_<0?nullptr:&active_;}
    bool blocked() const {return blocked_;}
    // Explicit owner-approved provisioning caller only. No transport or
    // authentication is supplied by this storage layer. Rollback reissues
    // a previously approved package at a new monotonically higher generation.
    Result activate(Reader& bundle,Reader& schedule);
    Result activateEnvelope(Reader& immutableSource);
    bool frame(std::uint16_t index,std::uint8_t* output);
private:
    struct Scan {Package packages[2];Result states[2];int active=-1;bool blocked=false;};
    Scan scan();
    Bank& bank_;Hash& hash_;std::uint8_t* scratch_;
    bool blocked_=true;int activeSlot_=-1;Package active_{};
};
struct Clock {
    virtual ~Clock()=default;
    virtual bool utc(std::uint64_t& seconds)=0;
};
// Decodes PCF8563 register bytes 0x00..0x08. The provisioning policy must
// separately establish UTC and century convention; VL/invalid BCD rejected.
bool decodeRTC(const std::uint8_t* registers,std::size_t count,std::uint64_t& utc);
class SceneTransport final : public Transport {
public:
    SceneTransport(Journal& journal,Clock& clock):journal_(journal),clock_(clock){}
    bool start(std::uint8_t* output,std::size_t capacity) override;
    ReceiveResult poll() override;
    void cancel() override {result_={State::failure,0};}
private:
    Journal& journal_;Clock& clock_;ReceiveResult result_{State::failure,0};
};
} // namespace paperdesk::standalone
