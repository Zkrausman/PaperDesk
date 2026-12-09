#include "../e1002/src/standalone.hpp"
#include <algorithm>
#include <cstdio>
#include <cstring>
#include <fstream>
#include <iostream>
#include <iterator>
#include <stdexcept>
#include <string>
#include <vector>
#include <unistd.h>

using namespace paperdesk;
namespace sa=paperdesk::standalone;
using Bytes=std::vector<std::uint8_t>;
#define CHECK(x) do {if(!(x))throw std::runtime_error(std::string(#x)+" line "+std::to_string(__LINE__));}while(false)

// Independent system SHA-256 oracle used only by this POSIX host test.
// No shell-expanded paths from the input, no network or toolchain install.
struct SystemHash final : sa::Hash {
    Bytes data;
    bool begin() override {data.clear();return true;}
    bool update(const std::uint8_t* p,std::size_t n) override {data.insert(data.end(),p,p+n);return true;}
    bool finish(sa::Digest& result) override {
        char path[]=".paperdesk/standalone-host/hash-XXXXXX";
        const int fd=mkstemp(path);if(fd<0)return false;
        auto* file=fdopen(fd,"wb");if(!file){close(fd);unlink(path);return false;}
        const bool written=fwrite(data.data(),1,data.size(),file)==data.size();
        const bool closed=fclose(file)==0;
        if(!written||!closed){unlink(path);return false;}
        const std::string cmd=std::string("sha256sum -- ")+path;
        auto* pipe=popen(cmd.c_str(),"r");if(!pipe){unlink(path);return false;}
        char out[256]{};const bool got=fgets(out,sizeof out,pipe)!=nullptr;
        const bool ok=pclose(pipe)==0;unlink(path);
        if(!got||!ok||std::strlen(out)<64)return false;
        auto digit=[](char c){return c>='0'&&c<='9'?c-'0':c>='a'&&c<='f'?c-'a'+10:-1;};
        for(unsigned i=0;i<32;++i){
            const int a=digit(out[2*i]),b=digit(out[2*i+1]);if(a<0||b<0)return false;
            result[i]=std::uint8_t(a*16+b);
        }
        return true;
    }
};
struct MemoryRecord final : sa::Reader {
    Bytes bytes;bool exists=false,uncertain=false,failRead=false;
    sa::Record size(std::size_t& n) override {n=bytes.size();return uncertain?sa::Record::indeterminate:exists?sa::Record::present:sa::Record::missing;}
    bool read(std::size_t at,std::uint8_t* out,std::size_t n) override {
        if(!exists||uncertain||failRead||at>bytes.size()||n>bytes.size()-at)return false;
        std::memcpy(out,bytes.data()+at,n);return true;
    }
    void set(Bytes b){bytes=std::move(b);exists=true;uncertain=false;failRead=false;}
};
struct MemoryBank final : sa::Bank {
    MemoryRecord parts[2][2];unsigned writes=0,retires=0;
    std::size_t free=16U<<20;int failPart=-1;bool syncFailure=false,failRetire=false,freeError=false;
    MemoryRecord& get(int slot,sa::Part part){return parts[slot][part==sa::Part::bundle?0:1];}
    sa::Reader& record(int slot,sa::Part part) override {return get(slot,part);}
    bool freeBytes(std::size_t& n) override {n=free;return !freeError;}
    bool retire(int slot) override {++retires;if(failRetire)return false;parts[slot][0]={};parts[slot][1]={};return true;}
    bool write(int slot,sa::Part part,sa::Reader& source,std::size_t n) override {
        ++writes;Bytes b(n);if(!source.read(0,b.data(),n))return false;
        if(failPart==(part==sa::Part::bundle?0:1)){
            if(!syncFailure)b.resize(n/2);
            get(slot,part).set(std::move(b));return false;
        }
        get(slot,part).set(std::move(b));return true;
    }
};
struct Fixture {
    MemoryRecord envelope,bundle,schedule;
    Fixture(const char* path){
        std::ifstream file(path,std::ios::binary);CHECK(file.good());
        envelope.set(Bytes(std::istreambuf_iterator<char>(file),{}));
        sa::Envelope sizes{};CHECK(sa::envelope(envelope,sizes)==sa::Result::verified);
        bundle.set(Bytes(envelope.bytes.begin()+16,envelope.bytes.begin()+16+sizes.bundle));
        schedule.set(Bytes(envelope.bytes.begin()+16+sizes.bundle,envelope.bytes.end()));
    }
};
struct TestClock final : sa::Clock {
    std::uint64_t now=0;bool trusted=true;
    bool utc(std::uint64_t& out) override {out=now;return trusted;}
};
struct NoCache final : Cache {
    unsigned calls=0;
    bool load(std::uint8_t*) override {++calls;return false;}
    bool store(const std::uint8_t*) override {++calls;return false;}
};
struct TestPanel final : Panel {
    Bytes frame;const std::uint8_t* source=nullptr;unsigned starts=0;bool complete=false;
    bool startFull(const std::uint8_t* p,std::size_t n) override {
        CHECK(!source&&validFrame(p,n));source=p;frame.assign(p,p+n);++starts;complete=false;return true;
    }
    State poll() override {
        CHECK(source&&std::equal(frame.begin(),frame.end(),source));
        if(!complete)return State::pending;
        source=nullptr;return State::success;
    }
};
void put16(Bytes& b,std::size_t at,unsigned n){b[at]=std::uint8_t(n>>8);b[at+1]=std::uint8_t(n);}
void rehashSchedule(MemoryRecord& s,SystemHash& h){
    sa::Digest d{};CHECK(h.begin()&&h.update(s.bytes.data(),s.bytes.size()-32)&&h.finish(d));
    std::copy(d.begin(),d.end(),s.bytes.end()-32);
}
void rebind(MemoryRecord& b,MemoryRecord& s,SystemHash& h){
    sa::Digest d{};CHECK(h.begin()&&h.update(b.bytes.data(),b.bytes.size())&&h.finish(d));
    std::copy(d.begin(),d.end(),s.bytes.begin()+16);rehashSchedule(s,h);
}
int main(int argc,char** argv){
    try{
        CHECK(argc==5);
        Fixture one(argv[1]),two(argv[2]),rollback(argv[3]),maximum(argv[4]);SystemHash hash;Bytes scratch(kFrameSize),out(kFrameSize);
        sa::Package pkg{};
        CHECK(sa::verify(one.bundle,one.schedule,hash,scratch.data(),pkg)==sa::Result::verified);
        CHECK(pkg.generation==1&&pkg.assetCount==2&&pkg.slotCount==2&&pkg.fallback==0&&pkg.slots[0].minutes==5&&pkg.slots[1].minutes==10);
        CHECK(pkg.select(pkg.anchor-1,true)==0&&pkg.select(pkg.anchor,true)==0&&pkg.select(pkg.anchor+299,true)==0);
        CHECK(pkg.select(pkg.anchor+300,true)==1&&pkg.select(pkg.anchor+899,true)==1&&pkg.select(pkg.anchor+900,true)==0);
        CHECK(pkg.select(pkg.anchor+300,false)==0&&pkg.select(sa::kMaxUTC,true)==0);
        sa::Envelope envelope{};auto malformed=one.envelope;malformed.bytes.push_back(0);
        CHECK(sa::envelope(malformed,envelope)==sa::Result::invalid);
        sa::Slice bundleSlice(one.envelope,16,one.bundle.bytes.size());
        sa::Slice scheduleSlice(one.envelope,16+one.bundle.bytes.size(),one.schedule.bytes.size());
        CHECK(sa::verify(bundleSlice,scheduleSlice,hash,scratch.data(),pkg)==sa::Result::verified);
        CHECK(!bundleSlice.read(one.bundle.bytes.size(),out.data(),1));
        CHECK(sa::verify(maximum.bundle,maximum.schedule,hash,scratch.data(),pkg)==sa::Result::verified);
        CHECK(pkg.assetCount==20&&pkg.slotCount==32&&pkg.bundleBytes==3841152&&pkg.scheduleBytes==224);
        CHECK(pkg.select(pkg.anchor+31*300,true)==11);
        std::cout<<"PASS Go-produced envelope, exact manifest, schedule, UTC boundaries and bounded reader\n";

        auto b=one.bundle,s=one.schedule;
        b.bytes.back()^=1;CHECK(sa::verify(b,s,hash,scratch.data(),pkg)==sa::Result::invalid);
        b=one.bundle;s.bytes.back()^=1;CHECK(sa::verify(b,s,hash,scratch.data(),pkg)==sa::Result::invalid);
        s=one.schedule;put16(s.bytes,64,2);rehashSchedule(s,hash);CHECK(sa::verify(b,s,hash,scratch.data(),pkg)==sa::Result::invalid);
        s=one.schedule;put16(s.bytes,66,4);rehashSchedule(s,hash);CHECK(sa::verify(b,s,hash,scratch.data(),pkg)==sa::Result::invalid);
        s=one.schedule;b.bytes[4]=1;MemoryRecord missing;
        CHECK(sa::verify(b,missing,hash,scratch.data(),pkg)==sa::Result::unsupported);
        b=one.bundle;b.bytes.resize(8);CHECK(sa::verify(b,s,hash,scratch.data(),pkg)==sa::Result::invalid);
        b=one.bundle;b.failRead=true;CHECK(sa::verify(b,s,hash,scratch.data(),pkg)==sa::Result::indeterminate);
        b=one.bundle;b.bytes.resize(sa::kBundleCap+1);CHECK(sa::verify(b,s,hash,scratch.data(),pkg)==sa::Result::budget);
        b=one.bundle;std::copy_n(b.bytes.begin()+32,32,b.bytes.begin()+68);rebind(b,s,hash);
        CHECK(sa::verify(b,s,hash,scratch.data(),pkg)==sa::Result::invalid);
        b=one.bundle;s=one.schedule;
        // Recompute SHA binding around a genuinely invalid PDK1 (CRC/palette),
        // so rejecting it exercises the existing six-ink validator.
        b.bytes[104+kHeaderSize]=0x66;
        const auto crc=crc32(b.bytes.data()+104+kHeaderSize,kPayloadSize);
        for(unsigned j=0;j<4;++j)b.bytes[104+16+j]=std::uint8_t(crc>>(24-j*8));
        sa::Digest digest{};CHECK(hash.begin()&&hash.update(b.bytes.data()+104,kFrameSize)&&hash.finish(digest));
        std::copy(digest.begin(),digest.end(),b.bytes.begin()+32);rebind(b,s,hash);
        CHECK(sa::verify(b,s,hash,scratch.data(),pkg)==sa::Result::invalid);
        std::cout<<"PASS malformed sizes, unknown versions, invalid assets, references, digests and dwell bounds\n";

        MemoryBank bank;sa::Journal journal(bank,hash,scratch.data());journal.open();
        CHECK(!journal.active()&&!journal.blocked());
        bank.free=one.bundle.bytes.size()+one.schedule.bytes.size()+sa::kFreeReserve-1;
        CHECK(journal.activate(one.bundle,one.schedule)==sa::Result::budget&&bank.writes==0&&bank.retires==0);
        bank.free++;
        CHECK(journal.activateEnvelope(one.envelope)==sa::Result::verified&&bank.writes==2&&journal.active()->generation==1);
        bank.free=16U<<20;
        CHECK(journal.activate(one.bundle,one.schedule)==sa::Result::generation);
        const auto original=bank.parts[0][0].bytes;
        bank.failPart=0;
        CHECK(journal.activate(two.bundle,two.schedule)==sa::Result::indeterminate&&journal.blocked()&&journal.active()->generation==1);
        CHECK(bank.parts[0][0].bytes==original);
        const auto writes=bank.writes;
        CHECK(journal.activate(two.bundle,two.schedule)==sa::Result::indeterminate&&bank.writes==writes);
        journal.open();CHECK(!journal.blocked()&&journal.active()->generation==1);
        bank.failPart=1;
        CHECK(journal.activate(two.bundle,two.schedule)==sa::Result::indeterminate&&journal.active()->generation==1);
        journal.open();CHECK(journal.active()->generation==1&&!journal.blocked());
        bank.syncFailure=true;
        CHECK(journal.activate(two.bundle,two.schedule)==sa::Result::indeterminate&&journal.active()->generation==1);
        journal.open();CHECK(!journal.blocked()&&journal.active()->generation==2);
        bank.failPart=-1;
        CHECK(journal.activate(rollback.bundle,rollback.schedule)==sa::Result::verified&&journal.active()->generation==3);
        CHECK(journal.frame(0,out.data())&&std::equal(out.begin(),out.end(),one.bundle.bytes.begin()+104));
        bank.parts[0][0].bytes.back()^=1;
        journal.open();CHECK(journal.active()->generation==2);
        bank.parts[0][0].uncertain=true;
        journal.open();CHECK(journal.blocked()&&journal.active()->generation==2);
        bank.parts[0][0].set(one.bundle.bytes);bank.parts[0][0].bytes[3]='9';bank.parts[0][1]={};
        journal.open();CHECK(journal.blocked()&&journal.active()->generation==2);
        bank.parts[0][0].set(two.bundle.bytes);bank.parts[0][1].set(two.schedule.bytes);
        journal.open();CHECK(journal.blocked()&&!journal.active());
        std::cout<<"PASS capacity reserve, boot ambiguity, torn bundle/config, uncertain sync, prior version fallback and explicit rollback reissue\n";

        const std::uint8_t leap[]={0,0,0x59,0x59,0x23,0x29,0x04,0x02,0x24};
        std::uint64_t utc=0;CHECK(sa::decodeRTC(leap,9,utc)&&utc==1709251199ULL);
        CHECK(!sa::decodeRTC(leap,8,utc));
        std::uint8_t badRTC[9];std::memcpy(badRTC,leap,9);badRTC[8]=0x23;CHECK(!sa::decodeRTC(badRTC,9,utc));
        std::memcpy(badRTC,leap,9);badRTC[2]|=0x80;CHECK(!sa::decodeRTC(badRTC,9,utc));
        std::memcpy(badRTC,leap,9);badRTC[7]|=0x80;CHECK(!sa::decodeRTC(badRTC,9,utc));
        std::memcpy(badRTC,leap,9);badRTC[3]=0x6a;CHECK(!sa::decodeRTC(badRTC,9,utc));
        for(auto flag:{0x20,0x80,0x08}){std::memcpy(badRTC,leap,9);badRTC[0]=flag;CHECK(!sa::decodeRTC(badRTC,9,utc));}
        std::cout<<"PASS RTC leap date, invalid BCD, low voltage and unknown century\n";

        MemoryBank offline;sa::Journal j(offline,hash,scratch.data());j.open();
        CHECK(j.activate(one.bundle,one.schedule)==sa::Result::verified);
        const auto provisionWrites=offline.writes;
        TestClock clock;clock.now=j.active()->anchor;sa::SceneTransport source(j,clock);
        TestPanel panel;NoCache cache;Bytes r(kFrameSize),p(kFrameSize),i(kFrameSize),c(kFrameSize);
        Policy policy;policy.freshSelectionOnly=true;policy.persistFrames=false;policy.pollInterval=60000;
        Engine engine(source,panel,cache,{r.data(),p.data(),i.data(),c.data()},policy);
        CHECK(engine.boot(0));
        engine.tick(0);engine.tick(1);
        // A pending stale sample must not start a refresh at the boot boundary.
        clock.now=j.active()->anchor+300;
        engine.tick(300000);CHECK(panel.starts==0);engine.tick(300001);
        CHECK(panel.starts==1&&std::equal(panel.frame.begin(),panel.frame.end(),one.bundle.bytes.begin()+104+kFrameSize));
        panel.complete=true;engine.tick(330001);
        clock.trusted=false;engine.tick(360001);engine.tick(360002);
        CHECK(panel.starts==1);
        engine.tick(630001);CHECK(panel.starts==1);engine.tick(630002);
        CHECK(panel.starts==2&&std::equal(panel.frame.begin(),panel.frame.end(),one.bundle.bytes.begin()+104));
        panel.complete=true;engine.tick(660002);
        CHECK(cache.calls==0&&offline.writes==provisionWrites&&engine.stats().cacheWrites==0);
        const auto maintenance=660002+kMaintenanceInterval;engine.tick(maintenance);engine.tick(maintenance+1);
        CHECK(panel.starts==3&&engine.stats().maintenanceStarts==1);
        panel.complete=true;engine.tick(maintenance+30001);
        CHECK(engine.stats().maintenanceCompletions==1&&offline.writes==provisionWrites);
        // Current selected asset corrupts; the approved fallback is reverified.
        offline.parts[0][0].bytes.back()^=1;clock.trusted=true;clock.now=j.active()->anchor+300;
        CHECK(source.start(out.data(),out.size())&&source.poll().state==State::success&&std::equal(out.begin(),out.end(),one.bundle.bytes.begin()+104));
        j.open();CHECK(!j.active());CHECK(!source.start(out.data(),out.size()));
        std::cout<<"PASS actual portable Engine offline selection, fresh-at-refresh, cooldown, maintenance, zero routine writes, corrupt-asset fallback and reboot\n";
        return 0;
    }catch(const std::exception& e){std::cerr<<e.what()<<"\n";return 1;}
}
