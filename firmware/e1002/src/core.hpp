#pragma once
#include <cstddef>
#include <cstdint>

namespace paperdesk {
constexpr std::size_t kWidth = 800, kHeight = 480;
constexpr std::size_t kHeaderSize = 20, kPayloadSize = kWidth * kHeight / 2;
constexpr std::size_t kFrameSize = kHeaderSize + kPayloadSize;
constexpr std::size_t kCacheHeaderSize = 20;
using Millis = std::uint64_t;
constexpr Millis kMaintenanceInterval = 24ULL * 60 * 60 * 1000;

std::uint32_t crc32(const std::uint8_t* data, std::size_t size);
bool validFrame(const std::uint8_t* data, std::size_t size);
std::uint8_t pixelIndex(const std::uint8_t* frame, std::size_t position);

enum class State { pending, success, failure };
struct ReceiveResult { State state; std::size_t size; };

// Implementations own asynchronous operations only until poll returns a
// terminal result. Cancel must not release the receive buffer prematurely.
struct Transport {
    virtual ~Transport() = default;
    virtual bool start(std::uint8_t* output, std::size_t capacity) = 0;
    virtual ReceiveResult poll() = 0;
    virtual void cancel() = 0;
};
struct Panel {
    virtual ~Panel() = default;
    virtual bool startFull(const std::uint8_t* frame, std::size_t size) = 0;
    virtual State poll() = 0;
    // No cancel: a stuck panel must not be reset, interrupted, or re-driven.
};
struct Cache {
    virtual ~Cache() = default;
    virtual bool load(std::uint8_t* output) = 0;
    virtual bool store(const std::uint8_t* frame) = 0;
};

// A slot is a fixed-length record: generation header + validated frame.
// Write must touch only the selected slot. A torn inactive slot cannot erase
// the other slot. Missing/wrong-length records are definitively invalid;
// failures to establish their contents must remain indeterminate.
enum class SlotRead { record, invalid, indeterminate };
struct SlotStorage {
    virtual ~SlotStorage() = default;
    virtual SlotRead read(int slot, std::uint8_t* header, std::uint8_t* frame) = 0;
    virtual bool write(int slot, const std::uint8_t* header, const std::uint8_t* frame) = 0;
};
class CacheJournal final : public Cache {
public:
    CacheJournal(SlotStorage& slots, std::uint8_t* scratch) : slots_(slots), scratch_(scratch) {}
    bool load(std::uint8_t* output) override;
    bool store(const std::uint8_t* frame) override;
private:
    SlotRead readValid(int slot, std::uint64_t& generation);
    bool uncertain_[2] = {false,false};
    SlotStorage& slots_;
    std::uint8_t* scratch_;
    int active_ = -1;
    std::uint64_t generation_ = 0;
    bool scanned_ = false;
};

struct Policy {
    Millis refreshGap = 300000;   // 5 minutes after completed full refresh
    Millis bootHold = 300000;     // unknown time since last physical refresh
    Millis pollInterval = 300000; // host feed is sampled, not pushed
    Millis fetchTimeout = 30000;
    Millis refreshTimeout = 180000; // host supervision; never force panel power off
    Millis retryInitial = 60000;
    Millis retryMaximum = 900000;
    Millis maxIdleSleep = 300000;
    bool freshSelectionOnly = false; // autonomous source: select at refresh, not an older pending sample
    bool persistFrames = true; // immutable standalone assets need no per-cycle cache write
};
struct Buffers {
    // Four distinct kFrameSize buffers, allocated in PSRAM on ESP32-S3.
    std::uint8_t* receive;
    std::uint8_t* pending;
    std::uint8_t* inflight;
    std::uint8_t* confirmed;
};
struct Stats {
    std::uint32_t fetchAttempts = 0, fetchErrors = 0, invalidFrames = 0;
    std::uint32_t fullStarts = 0, fullCompletions = 0, cacheWrites = 0, cacheErrors = 0;
    std::uint32_t maintenanceStarts = 0, maintenanceCompletions = 0;
    bool recoveredCache = false, panelFault = false;
};
class Engine {
public:
    Engine(Transport& transport, Panel& panel, Cache& cache, Buffers buffers, Policy policy = {});
    bool boot(Millis now);
    void tick(Millis now);
    // Zero means stay awake (I/O in progress, pending work, or latched fault).
    Millis idleSleep(Millis now) const;
    const Stats& stats() const { return stats_; }
    bool hasPending() const { return pendingValid_; }
    bool refreshing() const { return panelActive_; }
    bool fetching() const { return fetchActive_; }
    const std::uint8_t* lastConfirmed() const { return confirmedValid_ ? buffers_.confirmed : nullptr; }
private:
    void received(const std::uint8_t* frame);
    void fetchFailed(Millis now);
    void latchFault();
    void persistConfirmed(Millis now);
    Transport& transport_; Panel& panel_; Cache& cache_; Buffers buffers_; Policy policy_;
    Stats stats_{};
    bool ready_ = false, pendingValid_ = false, confirmedValid_ = false, cacheDirty_ = false;
    bool fetchActive_ = false, fetchExpired_ = false, panelActive_ = false, maintenanceActive_ = false;
    Millis lastNow_ = 0, nextFetch_ = 0, nextRefresh_ = 0, lastFullCompletion_ = 0;
    Millis fetchDeadline_ = 0, panelDeadline_ = 0, retryDelay_ = 0;
    Millis nextCacheRetry_ = 0, cacheRetryDelay_ = 0;
};
} // namespace paperdesk
