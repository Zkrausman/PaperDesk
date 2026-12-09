#include "provision.hpp"
#include <algorithm>
#include <cstring>
#include <limits>

namespace paperdesk::provision {
namespace {
using standalone::Result;
using standalone::Hash;
constexpr std::size_t H=36,C=120,R=48,Y=8,F=48;
struct Span{const std::uint8_t* p;std::size_t n;};
std::uint32_t be32(const std::uint8_t* p){return (std::uint32_t(p[0])<<24)|(std::uint32_t(p[1])<<16)|(std::uint32_t(p[2])<<8)|p[3];}
std::uint64_t be64(const std::uint8_t* p){return (std::uint64_t(be32(p))<<32)|be32(p+4);}
void put32(std::uint8_t* p,std::uint32_t v){for(int i=3;i>=0;--i){p[i]=std::uint8_t(v);v>>=8;}}
void put64(std::uint8_t* p,std::uint64_t v){put32(p,std::uint32_t(v>>32));put32(p+4,std::uint32_t(v));}
Millis later(Millis now,Millis wait){return wait>std::numeric_limits<Millis>::max()-now?std::numeric_limits<Millis>::max():now+wait;}
bool nonzero(const std::uint8_t* p,std::size_t n){std::uint8_t x=0;for(std::size_t i=0;i<n;++i)x|=p[i];return x!=0;}
bool equal(const std::uint8_t* a,const std::uint8_t* b,std::size_t n){std::uint8_t diff=0;for(std::size_t i=0;i<n;++i)diff|=a[i]^b[i];return diff==0;}
void wipe(std::uint8_t* p,std::size_t n){volatile std::uint8_t* v=p;while(n--)*v++=0;}
// Standard HMAC-SHA256; underlying SHA implementation is supplied by the
// platform, with fixed-length transcript chunks and separate domains.
bool tag(Hash& h,const Key& key,const char* domain,std::initializer_list<Span> fragments,Digest& out){
    std::array<std::uint8_t,64> pad{};
    for(std::size_t i=0;i<pad.size();++i)pad[i]=(i<key.size()?key[i]:0)^0x36;
    Digest inner{};
    bool ok=h.begin()&&h.update(pad.data(),pad.size())&&h.update(reinterpret_cast<const std::uint8_t*>(domain),std::strlen(domain));
    for(auto f:fragments)ok=ok&&h.update(f.p,f.n);
    ok=ok&&h.finish(inner);
    for(auto& x:pad)x^=0x36^0x5c;
    ok=ok&&h.begin()&&h.update(pad.data(),pad.size())&&h.update(inner.data(),inner.size())&&h.finish(out);
    wipe(pad.data(),pad.size());wipe(inner.data(),inner.size());return ok;
}
std::uint64_t generation(const standalone::Journal& j){return j.active()?j.active()->generation:0;}
Status map(Result r){
    switch(r){
      case Result::verified:return Status::ok;
      case Result::budget:return Status::budget;
      case Result::generation:return Status::generation;
      case Result::indeterminate:return Status::indeterminate;
      default:return Status::invalid;
    }
}
class Buffer final : public standalone::Reader {
public:
    Buffer(Stage& stage,std::size_t size):stage_(stage),size_(size),data_(stage.allocate(size)){}
    ~Buffer() override {if(data_)stage_.release(data_,size_);}
    standalone::Record size(std::size_t& n) override {n=size_;return data_?standalone::Record::present:standalone::Record::indeterminate;}
    bool read(std::size_t offset,std::uint8_t* output,std::size_t n) override{
        if(!data_||offset>size_||n>size_-offset)return false;
        std::memcpy(output,data_+offset,n);return true;
    }
    std::uint8_t* data() const{return data_;}
private:
    Stage& stage_;std::size_t size_;std::uint8_t* data_;
};
} // namespace
bool parseKey(const char* hex,Key& key){
    key.fill(0);
    if(!hex||std::strlen(hex)!=64)return false;
    auto digit=[](char c){return c>='0'&&c<='9'?c-'0':c>='a'&&c<='f'?c-'a'+10:c>='A'&&c<='F'?c-'A'+10:-1;};
    for(std::size_t i=0;i<key.size();++i){
        const int a=digit(hex[2*i]),b=digit(hex[2*i+1]);
        if(a<0||b<0){wipe(key.data(),key.size());return false;}
        key[i]=std::uint8_t(a*16+b);
    }
    return nonzero(key.data(),key.size());
}
Status serve(Link& link,Random& rng,Stage& stage,standalone::Journal& journal,standalone::Bank& bank,Hash& hash,const Key& key,bool authorized){
    if(!authorized||!nonzero(key.data(),key.size()))return Status::unauthorized;
    std::array<std::uint8_t,H> hello{};
    if(!link.readExact(hello.data(),H,later(link.now(),kHelloWait),kHelloWait))return Status::interrupted;
    if(std::memcmp(hello.data(),"PDH1",4)||!nonzero(hello.data()+4,32))return Status::invalid;
    std::array<std::uint8_t,C+32> challenge{};
    std::memcpy(challenge.data(),"PDA1",4);
    if(!rng.fill(challenge.data()+4,32)||!nonzero(challenge.data()+4,32))return Status::indeterminate;
    std::size_t free=0,limit=0;
    const bool measured=bank.freeBytes(free)&&free<=std::numeric_limits<std::uint32_t>::max();
    if(measured&&!journal.blocked()&&free>=standalone::kFreeReserve){
        limit=std::min({kMaxEnvelope,stage.maxBytes(),free-standalone::kFreeReserve+16});
    }
    if(limit<kMinEnvelope)limit=0;
    put64(challenge.data()+36,generation(journal));
    put32(challenge.data()+44,measured?std::uint32_t(free):0);
    put32(challenge.data()+48,std::uint32_t(limit));
    put32(challenge.data()+52,limit?1:0);
    if(const auto* active=journal.active()){
        std::copy(active->bundleDigest.begin(),active->bundleDigest.end(),challenge.begin()+56);
        std::copy(active->scheduleDigest.begin(),active->scheduleDigest.end(),challenge.begin()+88);
    }
    Digest mac{};
    if(!tag(hash,key,"PaperDesk/PDPV1/challenge",{{hello.data(),H},{challenge.data(),C}},mac))return Status::indeterminate;
    std::copy(mac.begin(),mac.end(),challenge.begin()+C);
    if(!link.writeExact(challenge.data(),challenge.size(),later(link.now(),kMessageWait)))return Status::interrupted;
    if(!limit)return journal.blocked()||!measured?Status::indeterminate:Status::budget;

    std::array<std::uint8_t,R+32> request{};
    if(!link.readExact(request.data(),request.size(),later(link.now(),kMessageWait),kMessageWait))return Status::interrupted;
    const bool inspect=std::memcmp(request.data(),"PDI1",4)==0;
    if((!inspect&&std::memcmp(request.data(),"PDR1",4))||!tag(hash,key,"PaperDesk/PDPV1/request",{{hello.data(),H},{challenge.data(),C},{request.data(),R}},mac)||
        !equal(mac.data(),request.data()+R,32))return Status::unauthorized;
    const std::size_t n=be32(request.data()+4);
    const auto wanted=be64(request.data()+8);
    const auto ready=[&](Status status){
        std::array<std::uint8_t,Y+32> message{};std::memcpy(message.data(),"PDY1",4);put32(message.data()+4,std::uint32_t(status));
        if(!tag(hash,key,"PaperDesk/PDPV1/ready",{{hello.data(),H},{challenge.data(),C},{request.data(),R},{message.data(),Y}},mac))return false;
        std::copy(mac.begin(),mac.end(),message.begin()+Y);
        return link.writeExact(message.data(),message.size(),later(link.now(),kMessageWait));
    };
    if(inspect){if(nonzero(request.data()+4,R-4))return Status::invalid;return ready(Status::ok)?Status::ok:Status::interrupted;}
    if(n<kMinEnvelope||n>limit){return ready(Status::budget)?Status::budget:Status::interrupted;}
    if(!wanted||wanted<=generation(journal)){return ready(Status::generation)?Status::generation:Status::interrupted;}
    Buffer payload(stage,n);
    if(!payload.data()){return ready(Status::budget)?Status::budget:Status::interrupted;}
    if(!ready(Status::ok))return Status::interrupted;
    auto status=Status::interrupted;
    if(link.readExact(payload.data(),n,later(link.now(),kTransferWait),kTransferIdle)){
        status=Status::invalid;
        Digest digest{};
        if(!hash.begin()||!hash.update(payload.data(),n)||!hash.finish(digest))status=Status::indeterminate;
        else if(equal(digest.data(),request.data()+16,32)){
            standalone::Envelope geometry{};
            // Signed request generation must agree with the actual PDB1.
            if(standalone::envelope(payload,geometry)==Result::verified&&geometry.bundle>=32&&
               be64(payload.data()+16+16)==wanted){
                status=map(journal.activateEnvelope(payload));
            }
        }
    }
    std::array<std::uint8_t,F+32> result{};std::memcpy(result.data(),"PDF1",4);put32(result.data()+4,std::uint32_t(status));
    put64(result.data()+8,generation(journal));std::copy_n(request.data()+16,32,result.data()+16);
    if(!tag(hash,key,"PaperDesk/PDPV1/result",{{hello.data(),H},{challenge.data(),C},{request.data(),R},{result.data(),F}},mac))return Status::indeterminate;
    std::copy(mac.begin(),mac.end(),result.begin()+F);
    if(!link.writeExact(result.data(),result.size(),later(link.now(),kMessageWait)))return Status::indeterminate;
    return status;
}
} // namespace paperdesk::provision
