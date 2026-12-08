#include "../e1002/src/core.hpp"
#include <algorithm>
#include <array>
#include <cstring>
#include <fstream>
#include <iostream>
#include <stdexcept>
#include <string>
#include <vector>

using namespace paperdesk;
using Bytes=std::vector<std::uint8_t>;
#define CHECK(condition) do { if (!(condition)) throw std::runtime_error(std::string("check failed: ") + #condition + " at line " + std::to_string(__LINE__)); } while(false)

Bytes readFrame(const char* path) {
    std::ifstream file(path,std::ios::binary); CHECK(file.good());
    Bytes frame(kFrameSize); file.read(reinterpret_cast<char*>(frame.data()),frame.size());
    CHECK(file.gcount()==static_cast<std::streamsize>(frame.size())); CHECK(file.peek()==EOF); CHECK(validFrame(frame.data(),frame.size())); return frame;
}
void put32(std::uint8_t* p,std::uint32_t value){for(int i=3;i>=0;--i){p[i]=std::uint8_t(value);value>>=8;}}
struct MemorySlots : SlotStorage {
    std::array<Bytes,2> records;
    unsigned writes=0; bool tearNext=false;
    bool read(int slot,std::uint8_t* hdr,std::uint8_t* frame) override {
        const auto& r=records.at(slot); if(r.size()!=kCacheHeaderSize+kFrameSize)return false;
        std::memcpy(hdr,r.data(),kCacheHeaderSize);std::memcpy(frame,r.data()+kCacheHeaderSize,kFrameSize);return true;
    }
    bool write(int slot,const std::uint8_t* hdr,const std::uint8_t* frame) override {
        ++writes; auto& r=records.at(slot);r.assign(hdr,hdr+kCacheHeaderSize);
        if(tearNext){tearNext=false;r.insert(r.end(),frame,frame+kFrameSize/2);return false;}
        r.insert(r.end(),frame,frame+kFrameSize);return true;
    }
};
struct SimTransport : Transport {
    const Bytes* remote=nullptr; const Bytes* snapshot=nullptr; Millis now=0,due=0,latency=1000;
    bool active=false,online=false,cancelled=false,ignoreCancel=false; unsigned starts=0,cancels=0;
    std::uint8_t* target=nullptr;std::size_t cap=0;
    bool start(std::uint8_t* output,std::size_t capacity) override {CHECK(!active);++starts;active=true;cancelled=false;target=output;cap=capacity;snapshot=online?remote:nullptr;due=now+latency;return true;}
    ReceiveResult poll() override {CHECK(active);if(now<due&&(!cancelled||ignoreCancel))return {State::pending,0};active=false;if((cancelled&&!ignoreCancel)||!snapshot)return {State::failure,0};std::memcpy(target,snapshot->data(),std::min(cap,snapshot->size()));return {State::success,snapshot->size()};}
    void cancel() override {CHECK(active);++cancels;cancelled=true;}
};
struct SimPanel : Panel {
    Millis now=0,finish=0,duration=30000;bool active=false,fail=false,stalled=false; const std::uint8_t* source=nullptr;
    std::vector<Bytes> requests;
    bool startFull(const std::uint8_t* frame,std::size_t size) override {CHECK(!active);CHECK(validFrame(frame,size));active=true;source=frame;finish=now+duration;requests.emplace_back(frame,frame+size);return true;}
    State poll() override {CHECK(active);CHECK(!std::memcmp(source,requests.back().data(),kFrameSize));if(stalled||now<finish)return State::pending;active=false;return fail?State::failure:State::success;}
};
struct Rig {
    SimTransport transport;SimPanel panel;MemorySlots& slots;Bytes scratch,receive,pending,inflight,confirmed;
    CacheJournal journal;Engine engine;
    Rig(MemorySlots& s,Policy policy={}):slots(s),scratch(kFrameSize),receive(kFrameSize),pending(kFrameSize),inflight(kFrameSize),confirmed(kFrameSize),journal(slots,scratch.data()),engine(transport,panel,journal,{receive.data(),pending.data(),inflight.data(),confirmed.data()},policy){}
    void tick(Millis t){transport.now=panel.now=t;engine.tick(t);}
    void run(Millis from,Millis to,Millis step=1000){for(Millis t=from;t<=to;t+=step)tick(t);}
};
void seed(MemorySlots& slots,const Bytes& frame){Bytes temp(kFrameSize),out(kFrameSize);CacheJournal journal(slots,temp.data());CHECK(!journal.load(out.data()));CHECK(journal.store(frame.data()));}
void assertCache(MemorySlots& slots,const Bytes& expected){Bytes scratch(kFrameSize),output(kFrameSize);CacheJournal cache(slots,scratch.data());CHECK(cache.load(output.data()));CHECK(output==expected);}
void wireChecks(const Bytes& a){const char check[]="123456789";CHECK(crc32(reinterpret_cast<const std::uint8_t*>(check),9)==0xcbf43926U);CHECK(validFrame(a.data(),a.size()));CHECK(!validFrame(a.data(),a.size()-1));CHECK(!validFrame(a.data(),a.size()+1));Bytes bad=a;bad[6]^=1;CHECK(!validFrame(bad.data(),bad.size()));bad=a;bad.back()^=1;CHECK(!validFrame(bad.data(),bad.size()));bad=a;bad[kHeaderSize]=0x60;put32(bad.data()+16,crc32(bad.data()+kHeaderSize,kPayloadSize));CHECK(!validFrame(bad.data(),bad.size()));for(std::size_t pos=0;pos<kWidth*kHeight;pos++)CHECK(pixelIndex(a.data(),pos)<=5);std::cout<<"PASS Go-produced PDK1 wire format, CRC, length, header and palette validation\n";}
void journalChecks(const Bytes& a,const Bytes& b,const Bytes& c){MemorySlots s;seed(s,a);Bytes scratch(kFrameSize),out(kFrameSize);CacheJournal j(s,scratch.data());CHECK(j.load(out.data())&&out==a);CHECK(j.store(a.data())&&s.writes==1);CHECK(j.store(b.data()));s.tearNext=true;CHECK(!j.store(c.data()));assertCache(s,b);CHECK(s.writes==3);std::cout<<"PASS dual-slot cache survives interrupted inactive-slot write and skips identical flash writes\n";}
void corruptedSlotRecovery(const Bytes&a,const Bytes&b,const Bytes&c){MemorySlots s;seed(s,a);Bytes scratch(kFrameSize),out(kFrameSize);CacheJournal j(s,scratch.data());CHECK(j.load(out.data()));CHECK(j.store(b.data()));s.records[1].back()^=1;s.tearNext=true;CHECK(!j.store(c.data()));assertCache(s,a);std::cout<<"PASS a newly corrupted latest slot cannot cause the remaining valid fallback to be overwritten\n";}
void offlineReconnect(const Bytes& a,const Bytes& b){MemorySlots s;seed(s,a);Rig r(s);CHECK(r.engine.boot(0));CHECK(r.engine.stats().recoveredCache);r.tick(0);CHECK(r.engine.idleSleep(0)==0);r.tick(1000);CHECK(r.engine.idleSleep(1000)==60000);r.run(2000,299000);CHECK(r.panel.requests.empty());r.tick(300000);CHECK(r.panel.requests.size()==1&&r.panel.requests[0]==a);CHECK(r.engine.idleSleep(300000)==0);r.run(301000,330000);CHECK(r.engine.stats().fullCompletions==1);CHECK(s.writes==1);assertCache(s,a);r.transport.online=true;r.transport.remote=&b;r.run(331000,629000);CHECK(r.panel.requests.size()==1);r.tick(630000);CHECK(r.panel.requests.size()==2&&r.panel.requests[1]==b);r.run(631000,660000);assertCache(s,b);r.run(661000,1200000);CHECK(r.panel.requests.size()==2);CHECK(r.engine.stats().fetchErrors>=3);CHECK(r.engine.stats().fullCompletions==2);std::cout<<"PASS offline boot hold, cached frame, exponential retries, reconnect, full spacing, unchanged-frame suppression\n";}
void coalescing(const Bytes&a,const Bytes&b,const Bytes&c){MemorySlots s;Policy p;p.pollInterval=10000;Rig r(s,p);r.transport.online=true;r.transport.remote=&a;CHECK(r.engine.boot(0));r.run(0,300000);CHECK(r.panel.requests.size()==1&&r.panel.requests[0]==a);r.transport.remote=&b;r.run(301000,315000);CHECK(r.engine.hasPending());r.transport.remote=&c;r.run(316000,629000);CHECK(r.panel.requests.size()==1);r.tick(630000);CHECK(r.panel.requests.size()==2&&r.panel.requests[1]==c);r.run(631000,660000);assertCache(s,c);r.run(661000,1200000);CHECK(r.panel.requests.size()==2);std::cout<<"PASS refresh coalescing preserves immutable in-flight frame and displays only latest pending frame\n";}
void invalidAndTimeout(const Bytes&a,const Bytes&b){MemorySlots s;seed(s,a);Rig r(s);Bytes invalid=b;invalid.back()^=1;r.transport.online=true;r.transport.remote=&invalid;CHECK(r.engine.boot(0));r.run(0,299000);CHECK(r.engine.stats().invalidFrames>=2);CHECK(r.panel.requests.empty());r.run(300000,330000);assertCache(s,a);CHECK(r.panel.requests.size()==1&&r.panel.requests[0]==a);
    r.transport.remote=&b;r.transport.latency=45000;r.transport.ignoreCancel=true;r.run(331000,500000);CHECK(r.transport.cancels>=1);CHECK(!r.engine.hasPending());CHECK(r.panel.requests.size()==1);std::cout<<"PASS invalid payloads cannot replace cache; timed-out transfer cancels and late result is discarded\n";}
void stuckPanel(const Bytes&a,const Bytes&b){MemorySlots s;seed(s,a);Rig r(s);r.transport.online=true;r.transport.remote=&b;r.panel.stalled=true;CHECK(r.engine.boot(0));r.run(0,300000);CHECK(r.panel.requests.size()==1&&r.panel.requests[0]==b);r.run(301000,480000);CHECK(r.engine.stats().panelFault&&r.engine.stats().fullCompletions==0);CHECK(r.engine.idleSleep(480000)==0);r.panel.stalled=false;auto attempts=r.engine.stats().fetchAttempts;r.run(481000,1200000);CHECK(r.engine.stats().panelFault&&r.engine.stats().fullCompletions==0);CHECK(r.panel.requests.size()==1&&r.engine.stats().fetchAttempts==attempts);assertCache(s,a);Rig reboot(s);CHECK(reboot.engine.boot(0));reboot.run(0,330000);CHECK(reboot.panel.requests.size()==1&&reboot.panel.requests[0]==a);assertCache(s,a);std::cout<<"PASS panel busy timeout latches fault, no forced refresh or sleep, no late cache commit; interrupted refresh restores previous good frame after reboot\n";}
void cacheRetry(const Bytes&a,const Bytes&b){MemorySlots s;seed(s,a);Rig r(s);r.transport.online=true;r.transport.remote=&b;CHECK(r.engine.boot(0));r.run(0,300000);CHECK(r.panel.requests.size()==1&&r.panel.requests[0]==b);s.tearNext=true;r.run(301000,330000);CHECK(r.engine.stats().cacheErrors==1&&r.engine.stats().fullCompletions==1);assertCache(s,a);r.run(331000,650000);CHECK(r.engine.stats().cacheWrites==1&&r.panel.requests.size()==1);assertCache(s,b);std::cout<<"PASS transient cache failure retries on identical fetched frame without another panel refresh\n";}
void emptyOffline(){MemorySlots s;Rig r(s);CHECK(r.engine.boot(0));r.run(0,3600000);CHECK(r.panel.requests.empty()&&r.engine.stats().cacheWrites==0);CHECK(r.engine.stats().fetchAttempts<10);std::cout<<"PASS no cache + no network leaves screen untouched; idle power policy backs off\n";}
int main(int argc,char**argv){try{if(argc!=4){std::cerr<<"usage: paperdesk-host FRAME_A FRAME_B FRAME_C\n";return 2;}const auto a=readFrame(argv[1]),b=readFrame(argv[2]),c=readFrame(argv[3]);CHECK(a!=b&&a!=c&&b!=c);wireChecks(a);journalChecks(a,b,c);corruptedSlotRecovery(a,b,c);offlineReconnect(a,b);coalescing(a,b,c);invalidAndTimeout(a,b);stuckPanel(a,b);cacheRetry(a,b);emptyOffline();std::cout<<"ALL HOST SIMULATIONS PASSED\n";return 0;}catch(const std::exception&e){std::cerr<<e.what()<<'\n';return 1;}}
