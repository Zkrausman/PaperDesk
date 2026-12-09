#include "standalone_device.hpp"
#include <Arduino.h>
#include <esp_littlefs.h>
#include <Wire.h>
#include <algorithm>
#include <cerrno>
#include <fcntl.h>
#include <sys/stat.h>
#include <unistd.h>

namespace paperdesk::standalone {
namespace {
bool readAll(int fd,std::uint8_t* output,std::size_t length){
    while(length){
        const auto n=::read(fd,output,std::min<std::size_t>(length,16384));
        if(n<0&&errno==EINTR)continue;
        if(n<=0)return false;
        output+=n;length-=static_cast<std::size_t>(n);
        if(length)delay(1);
    }
    return true;
}
bool writeAll(int fd,const std::uint8_t* input,std::size_t length){
    while(length){
        const auto n=::write(fd,input,length);
        if(n<0&&errno==EINTR)continue;
        if(n<=0)return false;
        input+=n;length-=static_cast<std::size_t>(n);
    }
    return true;
}
bool removeRecord(const char* path){return ::unlink(path)==0||errno==ENOENT;}
} // namespace
Record VfsRecord::size(std::size_t& length){
    const int fd=::open(path_,O_RDONLY);
    if(fd<0)return errno==ENOENT?Record::missing:Record::indeterminate;
    struct stat st{};auto result=Record::indeterminate;
    if(::fstat(fd,&st)==0){
        if(!S_ISREG(st.st_mode)||st.st_size<0)result=Record::invalid;
        else {length=static_cast<std::size_t>(st.st_size);result=Record::present;}
    }
    return ::close(fd)==0?result:Record::indeterminate;
}
bool VfsRecord::read(std::size_t offset,std::uint8_t* output,std::size_t length){
    if(offset>kBundleCap||length>kBundleCap-offset)return false;
    const int fd=::open(path_,O_RDONLY);
    if(fd<0)return false;
    struct stat st{};
    const bool ok=::fstat(fd,&st)==0&&S_ISREG(st.st_mode)&&st.st_size>=0&&
        offset+length<=static_cast<std::size_t>(st.st_size)&&
        ::lseek(fd,static_cast<off_t>(offset),SEEK_SET)==static_cast<off_t>(offset)&&readAll(fd,output,length);
    const bool closed=::close(fd)==0;
    return ok&&closed;
}
VfsRecord& LittleFSBank::file(int slot,Part part){return records_[slot][part==Part::bundle?0:1];}
Reader& LittleFSBank::record(int slot,Part part){return file(slot,part);}
bool LittleFSBank::freeBytes(std::size_t& bytes){
    std::size_t total=0,used=0;
    if(esp_littlefs_info("spiffs",&total,&used)!=ESP_OK||!total||used>total)return false;
    bytes=total-used;return true;
}
bool LittleFSBank::retire(int slot){
    // Retire commit record first; interrupted retirement cannot select
    // a partially retired pair. The active slot is never passed here.
    return removeRecord(file(slot,Part::schedule).path())&&removeRecord(file(slot,Part::bundle).path());
}
bool LittleFSBank::write(int slot,Part part,Reader& source,std::size_t length){
    const auto cap=part==Part::bundle?kBundleCap:kScheduleCap;
    if(!length||length>cap)return false;
    const int fd=::open(file(slot,part).path(),O_WRONLY|O_CREAT|O_TRUNC,0600);
    if(fd<0)return false;
    std::uint8_t buffer[2048];bool ok=true;
    for(std::size_t offset=0;offset<length;){
        const auto count=std::min(sizeof buffer,length-offset);
        if(!source.read(offset,buffer,count)||!writeAll(fd,buffer,count)){ok=false;break;}
        offset+=count;
        // Bounded cooperative progress during a future explicit transfer.
        delay(1);
    }
    ok=ok&&::fsync(fd)==0;
    const bool closed=::close(fd)==0;
    return ok&&closed;
}
bool RTCClock::begin(){
    if(!provisionedUTC_)return false;
    // Seeed E1002 RTC wiring in the documented E-Series cookbook. Read
    // only; never reset, write time, or clear voltage-low automatically.
    ready_=Wire.begin(19,20,100000);
    if(ready_)Wire.setTimeOut(50);
    return ready_;
}
bool RTCClock::utc(std::uint64_t& seconds){
    if(!ready_)return false;
    constexpr std::uint8_t address=0x51;
    Wire.beginTransmission(address);
    const bool wrote=Wire.write(std::uint8_t(0))==1;
    if(Wire.endTransmission(!wrote)!=0||!wrote)return false;
    // Burst read control and calendar registers together; STOP means invalid.
    if(Wire.requestFrom(address,std::size_t(9),true)!=9)return false;
    std::uint8_t registers[9]{};
    for(auto& r:registers){const int value=Wire.read();if(value<0)return false;r=static_cast<std::uint8_t>(value);}
    return decodeRTC(registers,sizeof registers,seconds);
}
} // namespace paperdesk::standalone
