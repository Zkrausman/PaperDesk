#include "../e1002/src/standalone.hpp"
#include "../e1002/src/provision.hpp"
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

namespace pv=paperdesk::provision;
Bytes fileBytes(const std::string& path){std::ifstream in(path,std::ios::binary);CHECK(in.good());return Bytes(std::istreambuf_iterator<char>(in),{});}
struct TestLink final:pv::Link{
    Bytes input,output;std::size_t position=0;unsigned reads=0,writes=0;int failWrite=0;
    explicit TestLink(Bytes in):input(std::move(in)){}
    Millis now() override{return 100;}
    bool readExact(std::uint8_t* out,std::size_t n,Millis deadline,Millis idle) override{
        CHECK(deadline>now()&&idle>0);++reads;
        if(n>input.size()-position)return false;
        std::copy_n(input.data()+position,n,out);position+=n;return true;
    }
    bool writeExact(const std::uint8_t* bytes,std::size_t n,Millis deadline) override{
        CHECK(deadline>now());++writes;if(failWrite==static_cast<int>(writes))return false;
        output.insert(output.end(),bytes,bytes+n);return true;
    }
};
struct TestEntropy final:pv::Random{
    unsigned seed=41;
    bool fill(std::uint8_t* out,std::size_t n) override{for(std::size_t i=0;i<n;++i)out[i]=std::uint8_t(seed+i);return true;}
};
struct TestStage final:pv::Stage{
    Bytes bytes;
    std::size_t cap=pv::kMaxEnvelope;
    unsigned allocations=0,releases=0;bool fail=false;
    std::size_t maxBytes() override{return cap;}
    std::uint8_t* allocate(std::size_t n) override{++allocations;if(fail||n>cap)return nullptr;bytes.resize(n);return bytes.data();}
    void release(std::uint8_t* p,std::size_t n) override{CHECK(p==bytes.data()&&n==bytes.size());++releases;bytes.clear();}
};
void provisioningChecks(const std::string& dir,SystemHash& hash,Bytes& scratch){
    const auto load=[&](const char* name,const char* ext){return fileBytes(dir+"/"+name+ext);};
    pv::Key key{};for(unsigned i=0;i<key.size();++i)key[i]=std::uint8_t(i+1);
    pv::Key parsed{};CHECK(!pv::parseKey("",parsed));CHECK(!pv::parseKey("0000000000000000000000000000000000000000000000000000000000000000",parsed));
    CHECK(pv::parseKey("0102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f20",parsed)&&parsed==key);
    const auto golden=load("provision-one",".in"),answer=load("provision-one",".out"),nextSession=load("provision-inspect",".in");
    TestEntropy rng;
    {
        MemoryBank bank;sa::Journal j(bank,hash,scratch.data());j.open();TestStage stage;TestLink link(golden);
        // One authorized boot session consumes one host operation only; a
        // later inspect/package command needs its own physical approval.
        link.input.insert(link.input.end(),nextSession.begin(),nextSession.end());
        CHECK(pv::serve(link,rng,stage,j,bank,hash,key,false)==pv::Status::unauthorized&&link.reads==0&&link.writes==0&&bank.writes==0);
        CHECK(pv::serve(link,rng,stage,j,bank,hash,key,true)==pv::Status::ok);
        CHECK(link.output==answer&&link.position==golden.size()&&bank.writes==2&&bank.retires==1&&j.active()->generation==1&&stage.allocations==1&&stage.releases==1);
        sa::Journal reopened(bank,hash,scratch.data());reopened.open();
        CHECK(reopened.active()&&reopened.active()->generation==j.active()->generation&&
              reopened.active()->bundleDigest==j.active()->bundleDigest&&reopened.active()->scheduleDigest==j.active()->scheduleDigest);
        // Independent Python HMAC vector with the Go-produced envelope.
        TestLink inspect(load("provision-inspect",".in"));const auto before=bank.writes;
        CHECK(pv::serve(inspect,rng,stage,j,bank,hash,key,true)==pv::Status::ok&&inspect.output==load("provision-inspect",".out")&&bank.writes==before&&stage.allocations==1);
        TestLink stale(load("provision-stale",".in"));
        CHECK(pv::serve(stale,rng,stage,j,bank,hash,key,true)==pv::Status::generation&&stale.output==load("provision-stale",".out")&&bank.writes==before);
        // A complete but sync-uncertain new config may be recovered only
        // after reopen; the old active pair remains untouched.
        const auto original=bank.parts[0][0].bytes;
        const auto priorSchedule=bank.parts[0][1].bytes;
        auto partial=load("provision-two",".in");partial.pop_back();TestLink truncated(std::move(partial));
        CHECK(pv::serve(truncated,rng,stage,j,bank,hash,key,true)==pv::Status::interrupted);
        CHECK(bank.writes==before&&bank.parts[0][0].bytes==original&&bank.parts[0][1].bytes==priorSchedule&&j.active()->generation==1);
        bank.failPart=1;bank.syncFailure=true;
        TestLink ambiguous(load("provision-two",".in"));
        CHECK(pv::serve(ambiguous,rng,stage,j,bank,hash,key,true)==pv::Status::indeterminate);
        CHECK(j.blocked()&&j.active()->generation==1&&bank.parts[0][0].bytes==original);
        j.open();CHECK(j.active()->generation==2);
    }
    for(const std::string mode:{"wrong-key","replay","bad-request","truncated","modified","authorized-corrupt","wrong-generation","over-limit","allocate-fail","capacity"}){
        MemoryBank bank;sa::Journal j(bank,hash,scratch.data());j.open();TestStage stage;TestEntropy entropy;pv::Key secret=key;
        Bytes input=golden;pv::Status wanted=pv::Status::unauthorized;
        if(mode=="wrong-key")secret[0]^=1;
        if(mode=="replay")entropy.seed++;
        if(mode=="bad-request")input[36+79]^=1;
        if(mode=="truncated"){input.pop_back();wanted=pv::Status::interrupted;}
        if(mode=="modified"){input.back()^=1;wanted=pv::Status::invalid;}
        if(mode=="authorized-corrupt"){input=load("provision-corrupt",".in");wanted=pv::Status::invalid;}
        if(mode=="wrong-generation"){input=load("provision-wrong-generation",".in");wanted=pv::Status::invalid;}
        if(mode=="over-limit"){input=load("provision-too-large",".in");wanted=pv::Status::budget;}
        if(mode=="allocate-fail"){stage.fail=true;wanted=pv::Status::budget;}
        if(mode=="capacity"){bank.free=sa::kFreeReserve;wanted=pv::Status::budget;}
        TestLink link(std::move(input));
        CHECK(pv::serve(link,entropy,stage,j,bank,hash,secret,true)==wanted);
        CHECK(bank.writes==0&&bank.retires==0&&!j.active());
        if(wanted==pv::Status::unauthorized||mode=="capacity"||mode=="over-limit")CHECK(stage.allocations==0);
        if(mode=="authorized-corrupt")CHECK(link.output==load("provision-corrupt",".out"));
        if(mode=="wrong-generation")CHECK(link.output==load("provision-wrong-generation",".out"));
        if(mode=="over-limit")CHECK(link.output==load("provision-too-large",".out"));
    }
    {
        MemoryBank bank;sa::Journal j(bank,hash,scratch.data());j.open();TestStage stage;TestLink link(golden);link.failWrite=3;
        CHECK(pv::serve(link,rng,stage,j,bank,hash,key,true)==pv::Status::indeterminate&&j.active()->generation==1&&bank.writes==2);
        j.open();CHECK(j.active()->generation==1);
    }
    // Full verified prior-gen recovery uses the same real journal; no
    // external device or serial port is opened by these fixtures.
    std::cout<<"PASS mutually authenticated Python/Go/C++ transcript, physical approval, replay and integrity rejection, bounds, no partial writes, inspect and uncertain commit recovery\n";
}

// Test-only duplex pipe adapter: no serial hardware or sockets. The invoking
// Go test has an absolute process deadline; protocol logic remains identical.
struct StdioProvisionLink final:pv::Link{
    Millis now() override{return 100;}
    bool readExact(std::uint8_t* p,std::size_t n,Millis,Millis) override{
        std::cin.read(reinterpret_cast<char*>(p),static_cast<std::streamsize>(n));
        return std::cin.gcount()==static_cast<std::streamsize>(n);
    }
    bool writeExact(const std::uint8_t* p,std::size_t n,Millis) override{
        std::cout.write(reinterpret_cast<const char*>(p),static_cast<std::streamsize>(n));std::cout.flush();return bool(std::cout);
    }
};
int stdioProvision(){
    SystemHash hash;MemoryBank bank;Bytes scratch(kFrameSize);sa::Journal j(bank,hash,scratch.data());j.open();
    TestEntropy entropy;TestStage stage;StdioProvisionLink link;pv::Key key{};
    for(unsigned i=0;i<key.size();++i)key[i]=std::uint8_t(i+1);
    return pv::serve(link,entropy,stage,j,bank,hash,key,true)==pv::Status::ok?0:1;
}
int main(int argc,char** argv){
    if(argc==2&&std::string(argv[1])=="--stdio-provision")return stdioProvision();
    try{
        CHECK(argc==6);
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

        MemoryBank offline;sa::Journal provisioned(offline,hash,scratch.data());provisioned.open();
        CHECK(provisioned.activate(one.bundle,one.schedule)==sa::Result::verified);
        const auto provisionWrites=offline.writes;
        // A fresh Journal instance models device restart; it must recover the
        // configured schedule from durable records without host/RTC setup.
        sa::Journal rebooted(offline,hash,scratch.data());rebooted.open();
        CHECK(rebooted.active()&&rebooted.active()->generation==1&&rebooted.active()->slotCount==2);
        TestClock clock;clock.now=rebooted.active()->anchor;clock.trusted=false;sa::SceneTransport source(rebooted,clock);
        TestPanel panel;NoCache cache;Bytes r(kFrameSize),p(kFrameSize),i(kFrameSize),c(kFrameSize);
        Policy policy;policy.freshSelectionOnly=true;policy.persistFrames=false;policy.pollInterval=60000;
        Engine engine(source,panel,cache,{r.data(),p.data(),i.data(),c.data()},policy);
        CHECK(engine.boot(0));
        engine.tick(0);engine.tick(1);
        // A pending stale sample must not start a refresh at the boot boundary.
        clock.now=rebooted.active()->anchor+300;
        engine.tick(300000);CHECK(panel.starts==0);engine.tick(300001);
        CHECK(panel.starts==1&&std::equal(panel.frame.begin(),panel.frame.end(),one.bundle.bytes.begin()+104));
        panel.complete=true;engine.tick(330001);
        clock.trusted=true;clock.now=rebooted.active()->anchor+300;engine.tick(360001);engine.tick(360002);
        CHECK(panel.starts==1);
        engine.tick(630001);CHECK(panel.starts==1);engine.tick(630002);
        CHECK(panel.starts==2&&std::equal(panel.frame.begin(),panel.frame.end(),one.bundle.bytes.begin()+104+kFrameSize));
        panel.complete=true;engine.tick(660002);
        CHECK(cache.calls==0&&offline.writes==provisionWrites&&engine.stats().cacheWrites==0);
        const auto maintenance=660002+kMaintenanceInterval;engine.tick(maintenance);engine.tick(maintenance+1);
        CHECK(panel.starts==3&&engine.stats().maintenanceStarts==1);
        panel.complete=true;engine.tick(maintenance+30001);
        CHECK(engine.stats().maintenanceCompletions==1&&offline.writes==provisionWrites);
        // Current selected asset corrupts; the approved fallback is reverified.
        offline.parts[0][0].bytes.back()^=1;clock.trusted=true;clock.now=rebooted.active()->anchor+300;
        CHECK(source.start(out.data(),out.size())&&source.poll().state==State::success&&std::equal(out.begin(),out.end(),one.bundle.bytes.begin()+104));
        rebooted.open();CHECK(!rebooted.active());CHECK(!source.start(out.data(),out.size()));
        std::cout<<"PASS one-session provisioning, durable schedule after journal reopen, untrusted-clock fallback, offline cycle, zero routine writes, corrupt-asset fallback and reboot\n";
        provisioningChecks(argv[5],hash,scratch);
        return 0;
    }catch(const std::exception& e){std::cerr<<e.what()<<"\n";return 1;}
}
