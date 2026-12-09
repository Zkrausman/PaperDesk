#include "standalone.hpp"
#include <algorithm>
#include <cstring>
#include <limits>

namespace paperdesk::standalone {
namespace {
std::uint16_t be16(const std::uint8_t* p){return (std::uint16_t(p[0])<<8)|p[1];}
std::uint32_t be32(const std::uint8_t* p){return (std::uint32_t(be16(p))<<16)|be16(p+2);}
std::uint64_t be64(const std::uint8_t* p){return (std::uint64_t(be32(p))<<32)|be32(p+4);}
bool unknown(const std::uint8_t* h,const char* magic){
    return !std::memcmp(h,magic,3)&&(std::memcmp(h,magic,4)||be16(h+4)!=1||be16(h+6)!=1);
}
bool hashBytes(Hash& hash,const std::uint8_t* data,std::size_t length,Digest& digest){
    return hash.begin()&&hash.update(data,length)&&hash.finish(digest);
}
bool same(const Package& a,const Package& b){
    return a.generation==b.generation&&a.bundleDigest==b.bundleDigest&&a.scheduleDigest==b.scheduleDigest;
}
bool uncertain(Result r){return r==Result::indeterminate||r==Result::unsupported;}
bool bcd(std::uint8_t bits,unsigned maximum,unsigned& result){
    if((bits&15)>9||(bits>>4)>9)return false;
    result=(bits>>4)*10+(bits&15);return result<=maximum;
}
bool leap(unsigned y){return y%4==0&&(y%100!=0||y%400==0);}
unsigned monthDays(unsigned y,unsigned m){
    constexpr unsigned days[]={31,28,31,30,31,30,31,31,30,31,30,31};
    return days[m-1]+(m==2&&leap(y));
}
} // namespace

std::uint16_t Package::select(std::uint64_t utc,bool trusted) const {
    if(!trusted||utc>=kMaxUTC||utc<anchor||slotCount>kMaxSlots)return fallback;
    std::uint64_t period=0;
    for(unsigned i=0;i<slotCount;++i)period+=std::uint64_t(slots[i].minutes)*60;
    if(!period)return fallback;
    auto within=(utc-anchor)%period;
    for(unsigned i=0;i<slotCount;++i){
        const auto dwell=std::uint64_t(slots[i].minutes)*60;
        if(within<dwell)return slots[i].asset;
        within-=dwell;
    }
    return fallback;
}
Result verify(Reader& bundle,Reader& schedule,Hash& hash,std::uint8_t* scratch,Package& output){
    if(!scratch)return Result::indeterminate;
    std::size_t bn=0,sn=0;
    const auto bs=bundle.size(bn),ss=schedule.size(sn);
    if(bs==Record::indeterminate||ss==Record::indeterminate)return Result::indeterminate;
    std::array<std::uint8_t,kManifestMax> manifest{};
    std::array<std::uint8_t,kScheduleMax> config{};
    // Classify recognizable unsupported headers even with missing companion
    // data, before deciding that an incomplete slot may be retired.
    if(bs==Record::present&&bn>=8&&!bundle.read(0,manifest.data(),8))return Result::indeterminate;
    if(ss==Record::present&&sn>=8&&!schedule.read(0,config.data(),8))return Result::indeterminate;
    if((bs==Record::present&&bn>=8&&unknown(manifest.data(),"PDB1"))||
       (ss==Record::present&&sn>=8&&unknown(config.data(),"PDS1")))return Result::unsupported;
    if(bs==Record::missing&&ss==Record::missing)return Result::missing;
    if(bs!=Record::present||ss!=Record::present)return Result::invalid;
    if(bn>kBundleCap||sn>kScheduleCap)return Result::budget;
    if(bn<32||sn<96||sn>kScheduleMax)return Result::invalid;
    if(!bundle.read(0,manifest.data(),32)||!schedule.read(0,config.data(),sn))return Result::indeterminate;
    const auto* b=manifest.data();const auto* s=config.data();
    if(std::memcmp(b,"PDB1",4)||be16(b+4)!=1||be16(b+6)!=1||be16(b+8)!=kWidth||
       be16(b+10)!=kHeight||b[12]!=6||b[13]!=1)return Result::invalid;
    Package p{};p.assetCount=be16(b+14);p.generation=be64(b+16);
    if(!p.assetCount||p.assetCount>kMaxAssets||!p.generation)return Result::invalid;
    p.manifestBytes=32+p.assetCount*36;p.bundleBytes=bn;p.scheduleBytes=sn;
    if(be32(b+24)!=bn||be32(b+28)!=p.manifestBytes||bn!=p.manifestBytes+p.assetCount*kFrameSize)return Result::invalid;
    if(!bundle.read(0,manifest.data(),p.manifestBytes))return Result::indeterminate;
    if(std::memcmp(s,"PDS1",4)||be16(s+4)!=1||be16(s+6)!=1||be64(s+8)!=p.generation)return Result::invalid;
    p.anchor=be64(s+48);p.slotCount=be16(s+56);p.fallback=be16(s+58);
    if(p.anchor>=kMaxUTC||!p.slotCount||p.slotCount>kMaxSlots||p.fallback>=p.assetCount||
       be32(s+60)!=sn||sn!=64U+p.slotCount*4U+32U)return Result::invalid;
    Digest schedulePrefix{};
    if(!hashBytes(hash,s,sn-32,schedulePrefix))return Result::indeterminate;
    if(std::memcmp(schedulePrefix.data(),s+sn-32,32))return Result::invalid;
    // Retain complete PDS1 wire identity, matching host receipt.
    if(!hashBytes(hash,s,sn,p.scheduleDigest))return Result::indeterminate;
    for(unsigned i=0;i<p.slotCount;++i){
        auto& slot=p.slots[i];slot={be16(s+64+i*4),be16(s+66+i*4)};
        if(slot.asset>=p.assetCount||slot.minutes<5||slot.minutes>1440)return Result::invalid;
    }
    for(unsigned i=0;i<p.assetCount;++i){
        const auto* entry=b+32+i*36;
        if(be32(entry+32)!=kFrameSize)return Result::invalid;
        std::copy_n(entry,32,p.assets[i].begin());
        for(unsigned j=0;j<i;++j)if(p.assets[i]==p.assets[j])return Result::invalid;
        if(!bundle.read(p.manifestBytes+i*kFrameSize,scratch,kFrameSize))return Result::indeterminate;
        Digest digest{};
        if(!hashBytes(hash,scratch,kFrameSize,digest))return Result::indeterminate;
        if(digest!=p.assets[i]||!validFrame(scratch,kFrameSize))return Result::invalid;
    }
    // Hash the whole wire record with bounded per-frame reads; no bundle-sized
    // PSRAM allocation. Read-back mutation is excluded by the Reader contract.
    if(!hash.begin()||!hash.update(b,p.manifestBytes))return Result::indeterminate;
    for(unsigned i=0;i<p.assetCount;++i){
        if(!bundle.read(p.manifestBytes+i*kFrameSize,scratch,kFrameSize)||!hash.update(scratch,kFrameSize))return Result::indeterminate;
    }
    if(!hash.finish(p.bundleDigest))return Result::indeterminate;
    if(std::memcmp(p.bundleDigest.data(),s+16,32))return Result::invalid;
    output=p;return Result::verified;
}
Result envelope(Reader& source,Envelope& out){
    std::size_t n=0;
    const auto r=source.size(n);
    if(r==Record::indeterminate)return Result::indeterminate;
    if(r!=Record::present||n<16)return Result::invalid;
    if(n>16+kBundleCap+kScheduleCap)return Result::budget;
    std::uint8_t h[16]{};
    if(!source.read(0,h,sizeof h))return Result::indeterminate;
    if(std::memcmp(h,"PDP1",4))return Result::invalid;
    const std::size_t b=be32(h+4),s=be32(h+8);
    if(b>kBundleCap||s>kScheduleCap)return Result::budget;
    if(b+s+16!=n||be32(h+12)!=n)return Result::invalid;
    out={b,s};return Result::verified;
}
bool Slice::read(std::size_t offset,std::uint8_t* output,std::size_t length){
    return offset<=length_&&length<=length_-offset&&offset_<=std::numeric_limits<std::size_t>::max()-offset&&source_.read(offset_+offset,output,length);
}
Journal::Scan Journal::scan(){
    Scan s{};
    for(int i=0;i<2;++i){
        s.states[i]=verify(bank_.record(i,Part::bundle),bank_.record(i,Part::schedule),hash_,scratch_,s.packages[i]);
        s.blocked|=uncertain(s.states[i]);
        if(s.states[i]==Result::verified&&(s.active<0||s.packages[i].generation>s.packages[s.active].generation))s.active=i;
    }
    if(s.states[0]==Result::verified&&s.states[1]==Result::verified&&s.packages[0].generation==s.packages[1].generation){s.blocked=true;s.active=-1;}
    return s;
}
void Journal::open(){
    const auto s=scan();blocked_=s.blocked;activeSlot_=s.active;
    active_=activeSlot_<0?Package{}:s.packages[activeSlot_];
}
Result Journal::activate(Reader& bundle,Reader& schedule){
    if(blocked_)return Result::indeterminate;
    Package candidate{};
    auto r=verify(bundle,schedule,hash_,scratch_,candidate);
    if(r!=Result::verified)return r;
    const auto current=scan();
    if(current.blocked||current.active!=activeSlot_||(activeSlot_>=0&&!same(current.packages[activeSlot_],active_))){
        blocked_=true;return Result::indeterminate;
    }
    if(activeSlot_>=0&&candidate.generation<=active_.generation)return Result::generation;
    std::size_t free=0;
    if(!bank_.freeBytes(free)){blocked_=true;return Result::indeterminate;}
    if(free<candidate.bundleBytes+candidate.scheduleBytes+kFreeReserve)return Result::budget;
    const int target=activeSlot_==0?1:0;
    // Once a write/retire begins, no further writes until explicit scan/reopen.
    // Verified active bytes are never touched. PDS1 is the commit record.
    blocked_=true;
    if(!bank_.retire(target)||!bank_.write(target,Part::bundle,bundle,candidate.bundleBytes))return Result::indeterminate;
    Package staged{};
    if(verify(bank_.record(target,Part::bundle),schedule,hash_,scratch_,staged)!=Result::verified||!same(staged,candidate))return Result::indeterminate;
    if(!bank_.write(target,Part::schedule,schedule,candidate.scheduleBytes))return Result::indeterminate;
    Package committed{};
    if(verify(bank_.record(target,Part::bundle),bank_.record(target,Part::schedule),hash_,scratch_,committed)!=Result::verified||!same(committed,candidate))return Result::indeterminate;
    active_=committed;activeSlot_=target;blocked_=false;return Result::verified;
}
Result Journal::activateEnvelope(Reader& source){
    Envelope sizes{};
    const auto r=envelope(source,sizes);
    if(r!=Result::verified)return r;
    Slice bundle(source,16,sizes.bundle),schedule(source,16+sizes.bundle,sizes.schedule);
    return activate(bundle,schedule);
}
bool Journal::frame(std::uint16_t index,std::uint8_t* output){
    if(activeSlot_<0||index>=active_.assetCount||!output)return false;
    auto& r=bank_.record(activeSlot_,Part::bundle);
    std::size_t bytes=0;Digest digest{};
    return r.size(bytes)==Record::present&&bytes==active_.bundleBytes&&r.read(active_.manifestBytes+index*kFrameSize,output,kFrameSize)&&
        hashBytes(hash_,output,kFrameSize,digest)&&digest==active_.assets[index]&&validFrame(output,kFrameSize);
}
bool decodeRTC(const std::uint8_t* registers,std::size_t count,std::uint64_t& utc){
    // No guessing century or voltage-low time. Provisioner must establish
    // century bit 0 = 2000..2099, UTC, and oscillator enabled.
    // Control_status_1: STOP, TEST1, TESTC and all reserved bits must be zero.
    if(!registers||count!=9||registers[0]!=0)return false;
    const auto* r=registers+2;
    if((r[0]&0x80)||(r[5]&0x80)||(r[4]&7)==7)return false;
    unsigned second,minute,hour,day,month,year;
    if(!bcd(r[0]&0x7f,59,second)||!bcd(r[1]&0x7f,59,minute)||!bcd(r[2]&0x3f,23,hour)||
       !bcd(r[3]&0x3f,31,day)||!day||!bcd(r[5]&0x1f,12,month)||!month||!bcd(r[6],99,year))return false;
    year+=2000;
    if(day>monthDays(year,month))return false;
    std::uint64_t days=0;
    for(unsigned y=1970;y<year;++y)days+=365+leap(y);
    for(unsigned m=1;m<month;++m)days+=monthDays(year,m);
    utc=(days+day-1)*86400+hour*3600+minute*60+second;
    return true;
}
bool SceneTransport::start(std::uint8_t* output,std::size_t capacity){
    result_={State::failure,0};
    if(!output||capacity!=kFrameSize||!journal_.active())return false;
    std::uint64_t utc=0;const bool trusted=clock_.utc(utc);
    const auto* p=journal_.active();const auto index=p->select(utc,trusted);
    if(journal_.frame(index,output)||(index!=p->fallback&&journal_.frame(p->fallback,output)))result_={State::success,kFrameSize};
    return true;
}
ReceiveResult SceneTransport::poll(){const auto r=result_;result_={State::failure,0};return r;}
} // namespace paperdesk::standalone
