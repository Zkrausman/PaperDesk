#include "core.hpp"
#include <algorithm>
#include <cstring>
#include <limits>
#include <utility>

namespace paperdesk {
namespace {
std::uint16_t be16(const std::uint8_t* p) { return (std::uint16_t(p[0]) << 8) | p[1]; }
std::uint32_t be32(const std::uint8_t* p) { return (std::uint32_t(p[0]) << 24) | (std::uint32_t(p[1]) << 16) | (std::uint32_t(p[2]) << 8) | p[3]; }
std::uint64_t be64(const std::uint8_t* p) { return (std::uint64_t(be32(p)) << 32) | be32(p + 4); }
void put32(std::uint8_t* p, std::uint32_t v) { for (int i = 3; i >= 0; --i) { p[i] = std::uint8_t(v); v >>= 8; } }
void put64(std::uint8_t* p, std::uint64_t v) { put32(p, std::uint32_t(v >> 32)); put32(p + 4, std::uint32_t(v)); }
Millis later(Millis now, Millis delta) { return delta > std::numeric_limits<Millis>::max() - now ? std::numeric_limits<Millis>::max() : now + delta; }
} // namespace

std::uint32_t crc32(const std::uint8_t* data, std::size_t size) {
    std::uint32_t value = 0xffffffffU;
    for (std::size_t i=0; i<size; ++i) {
        value ^= data[i];
        for (int j=0; j<8; ++j) value = (value >> 1) ^ (0xedb88320U & (0U - (value & 1U)));
    }
    return value ^ 0xffffffffU;
}

bool validFrame(const std::uint8_t* data, std::size_t size) {
    if (!data || size != kFrameSize) return false;
    if (std::memcmp(data, "PDK1", 4) || data[4] != 1 || data[5] != 1 || be16(data + 6) != kWidth ||
        be16(data + 8) != kHeight || data[10] != 0 || data[11] != 0 || be32(data + 12) != kPayloadSize) return false;
    if (be32(data + 16) != crc32(data + kHeaderSize, kPayloadSize)) return false;
    for (std::size_t i = kHeaderSize; i < kFrameSize; ++i) if ((data[i] >> 4) > 5 || (data[i] & 15) > 5) return false;
    return true;
}

std::uint8_t pixelIndex(const std::uint8_t* frame, std::size_t position) {
    const auto v = frame[kHeaderSize + position / 2];
    return position % 2 == 0 ? v >> 4 : v & 15;
}

SlotRead CacheJournal::readValid(int slot, std::uint64_t& generation) {
    if (!scratch_) return SlotRead::indeterminate;
    std::uint8_t header[kCacheHeaderSize];
    const auto result=slots_.read(slot,header,scratch_);
    if(result!=SlotRead::record)return result;
    if(std::memcmp(header,"PDC1",4) || be32(header+16)!=crc32(header,16) ||
        be32(header+12)!=crc32(scratch_,kFrameSize) || !validFrame(scratch_,kFrameSize)) return SlotRead::invalid;
    generation=be64(header+4);
    return generation ? SlotRead::record : SlotRead::invalid;
}

bool CacheJournal::load(std::uint8_t* output) {
    active_=-1;generation_=0;scanned_=true;
    if(!output)return false;
    for(int slot=0;slot<2;++slot){
        std::uint64_t gen=0;
        if(readValid(slot,gen)!=SlotRead::record)continue;
        if(active_<0 || (uncertain_[active_]&&!uncertain_[slot]) ||
            (uncertain_[active_]==uncertain_[slot]&&gen>generation_)){
            active_=slot;generation_=gen;std::memcpy(output,scratch_,kFrameSize);
        }
    }
    return active_>=0;
}

bool CacheJournal::store(const std::uint8_t* frame) {
    if(!scanned_||!scratch_||!validFrame(frame,kFrameSize))return false;
    // A read error is not proof of corruption. Never write either slot
    // until both have been classified; prefer a proven durable fallback
    // over a record whose prior write or verification reported failure.
    int fallback=-1;
    std::uint64_t fallbackGeneration=0,maxGeneration=0;
    bool same=false;
    for(int slot=0;slot<2;++slot){
        std::uint64_t gen=0;
        const auto result=readValid(slot,gen);
        if(result==SlotRead::indeterminate)return false;
        if(result!=SlotRead::record)continue;
        maxGeneration=std::max(maxGeneration,gen);
        if(fallback<0||(uncertain_[fallback]&&!uncertain_[slot])||
            (uncertain_[fallback]==uncertain_[slot]&&gen>fallbackGeneration)){
            fallback=slot;fallbackGeneration=gen;same=!std::memcmp(frame,scratch_,kFrameSize);
        }
    }
    // Do not skip a rewrite if a newer readable-but-uncertain record
    // could be selected on the next boot instead of this matching frame.
    if(fallback>=0&&!uncertain_[fallback]&&same&&fallbackGeneration==maxGeneration){
        active_=fallback;generation_=fallbackGeneration;return true;
    }
    if(maxGeneration==std::numeric_limits<std::uint64_t>::max())return false;
    const int slot=fallback==0?1:0;
    std::uint8_t header[kCacheHeaderSize]{};
    std::memcpy(header,"PDC1",4);const auto next=maxGeneration+1;
    put64(header+4,next);put32(header+12,crc32(frame,kFrameSize));put32(header+16,crc32(header,16));
    uncertain_[slot]=true;
    if(!slots_.write(slot,header,frame))return false;
    std::uint64_t readGeneration=0;
    if(readValid(slot,readGeneration)!=SlotRead::record||readGeneration!=next||std::memcmp(frame,scratch_,kFrameSize))return false;
    uncertain_[slot]=false;active_=slot;generation_=next;
    return true;
}

Engine::Engine(Transport& transport, Panel& panel, Cache& cache, Buffers buffers, Policy policy)
    : transport_(transport), panel_(panel), cache_(cache), buffers_(buffers), policy_(policy) {
    policy_.refreshGap=std::max<Millis>(policy_.refreshGap,300000);
    policy_.bootHold=std::max<Millis>(policy_.bootHold,policy_.refreshGap);
    policy_.pollInterval=std::max<Millis>(1,policy_.pollInterval);
    policy_.fetchTimeout=std::max<Millis>(1,policy_.fetchTimeout);
    policy_.refreshTimeout=std::max<Millis>(1,policy_.refreshTimeout);
    policy_.retryInitial=std::max<Millis>(1,policy_.retryInitial);
    policy_.retryMaximum=std::max(policy_.retryInitial,policy_.retryMaximum);
    retryDelay_=cacheRetryDelay_=policy_.retryInitial;
}

bool Engine::boot(Millis now) {
    if (ready_) return false;
    const std::uint8_t* all[] = {buffers_.receive,buffers_.pending,buffers_.inflight,buffers_.confirmed};
    for (std::size_t i=0;i<4;++i) { if (!all[i]) return false; for (std::size_t j=0;j<i;++j) if (all[i]==all[j]) return false; }
    lastNow_=now; nextFetch_=now; nextRefresh_=later(now,policy_.bootHold);
    pendingValid_=policy_.persistFrames && cache_.load(buffers_.pending) && validFrame(buffers_.pending,kFrameSize);
    stats_.recoveredCache=pendingValid_; ready_=true;
    return true;
}

void Engine::received(const std::uint8_t* frame) {
    // Latest valid frame wins. When a refresh is in progress compare against
    // the in-flight frame instead of the old visible frame (allows reverting).
    const std::uint8_t* target=panelActive_ ? buffers_.inflight : (confirmedValid_ ? buffers_.confirmed : nullptr);
    if (target && !std::memcmp(target,frame,kFrameSize)) {
        pendingValid_=false;
        return;
    }
    std::memcpy(buffers_.pending,frame,kFrameSize); pendingValid_=true;
}
void Engine::persistConfirmed(Millis now) {
    if(cache_.store(buffers_.confirmed)){
        ++stats_.cacheWrites;cacheDirty_=false;cacheRetryDelay_=policy_.retryInitial;
    } else {
        ++stats_.cacheErrors;cacheDirty_=true;nextCacheRetry_=later(now,cacheRetryDelay_);
        cacheRetryDelay_=std::min(policy_.retryMaximum,later(cacheRetryDelay_,cacheRetryDelay_));
    }
}
void Engine::fetchFailed(Millis now) {
    if(policy_.freshSelectionOnly)pendingValid_=false;
    ++stats_.fetchErrors; nextFetch_=later(now,retryDelay_);
    retryDelay_=std::min(policy_.retryMaximum,later(retryDelay_,retryDelay_));
}
void Engine::latchFault() {
    stats_.panelFault=true;
    // Do not abort, reset, or recycle the panel's immutable in-flight buffer.
    if (fetchActive_ && !fetchExpired_) { transport_.cancel(); fetchExpired_=true; }
}

void Engine::tick(Millis now) {
    if (!ready_) return;
    now=std::max(now,lastNow_); lastNow_=now;
    bool fresh=false;
    if (panelActive_) {
        const State result=panel_.poll();
        if (!stats_.panelFault && (result==State::failure || now>=panelDeadline_)) latchFault();
        if (result!=State::pending) {
            panelActive_=false;
            if (!stats_.panelFault && result==State::success) {
                ++stats_.fullCompletions; confirmedValid_=true;
                std::swap(buffers_.inflight,buffers_.confirmed);
                lastFullCompletion_=now;
                nextRefresh_=later(now,policy_.refreshGap);
                // Daily maintenance uses the already-verified frame. No cache
                // write is scheduled here; dirty-cache retries have their own deadline.
                if(maintenanceActive_)++stats_.maintenanceCompletions;
                if(!maintenanceActive_&&policy_.persistFrames){cacheRetryDelay_=policy_.retryInitial;persistConfirmed(now);}
                if (pendingValid_ && !std::memcmp(buffers_.pending,buffers_.confirmed,kFrameSize)) pendingValid_=false;
            }
            maintenanceActive_=false;
        }
    }
    if (fetchActive_) {
        if (!fetchExpired_ && (now>=fetchDeadline_ || stats_.panelFault)) { transport_.cancel(); fetchExpired_=true; }
        const auto result=transport_.poll();
        if (result.state!=State::pending) {
            fetchActive_=false;
            if (!stats_.panelFault) {
                if (!fetchExpired_ && result.state==State::success && validFrame(buffers_.receive,result.size)) {
                    received(buffers_.receive); fresh=true; retryDelay_=policy_.retryInitial; nextFetch_=later(now,policy_.pollInterval);
                } else {
                    if (!fetchExpired_ && result.state==State::success) ++stats_.invalidFrames;
                    fetchFailed(now);
                }
            }
        }
    }
    if (stats_.panelFault) return; // terminal until a deliberate reboot
    if (!panelActive_ && cacheDirty_ && now>=nextCacheRetry_)persistConfirmed(now);
    if (!fetchActive_ && now>=nextFetch_ && (!policy_.freshSelectionOnly||!panelActive_)) {
        ++stats_.fetchAttempts;
        if (transport_.start(buffers_.receive,kFrameSize)) {
            fetchActive_=true;fetchExpired_=false;fetchDeadline_=later(now,policy_.fetchTimeout);
        } else fetchFailed(now);
    }
    if (!panelActive_ && now>=nextRefresh_) {
        const bool eligible=pendingValid_&&(!policy_.freshSelectionOnly||fresh);
        const bool maintenance=!eligible && (!policy_.freshSelectionOnly||!fetchActive_) && confirmedValid_ && now-lastFullCompletion_>=kMaintenanceInterval;
        if (!eligible && !maintenance) return;
        // A newly fetched candidate takes priority at the maintenance boundary.
        // The maintenance copy never aliases the confirmed or receive buffer.
        if (maintenance) std::memcpy(buffers_.inflight,buffers_.confirmed,kFrameSize);
        else { std::swap(buffers_.pending,buffers_.inflight); pendingValid_=false; }
        if (!panel_.startFull(buffers_.inflight,kFrameSize)) { latchFault(); return; }
        maintenanceActive_=maintenance;
        panelActive_=true; panelDeadline_=later(now,policy_.refreshTimeout); ++stats_.fullStarts;
        if (maintenance) ++stats_.maintenanceStarts;
    }
}

Millis Engine::idleSleep(Millis now) const {
    if (!ready_ || stats_.panelFault || fetchActive_ || panelActive_) return 0;
    now=std::max(now,lastNow_);
    Millis deadline=nextFetch_;
    if (cacheDirty_) deadline=std::min(deadline,nextCacheRetry_);
    if (pendingValid_ && !policy_.freshSelectionOnly) deadline=std::min(deadline,nextRefresh_);
    if (confirmedValid_) deadline=std::min(deadline,std::max(nextRefresh_,later(lastFullCompletion_,kMaintenanceInterval)));
    return deadline>now ? std::min(deadline-now,policy_.maxIdleSleep) : 0;
}
} // namespace paperdesk
