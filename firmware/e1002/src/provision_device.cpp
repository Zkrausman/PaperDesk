#include "provision_device.hpp"
#include <Arduino.h>
#include <bootloader_random.h>
#include <esp_random.h>
#include <esp_heap_caps.h>
#include <esp_timer.h>
#include <algorithm>

namespace paperdesk::provision {
namespace {
constexpr int kMiddle=4,kBridgeRX=44,kBridgeTX=43;
constexpr std::size_t kRadioOffReserve=256U<<10; // extra measured PSRAM margin
Millis clockMs(){return static_cast<Millis>(esp_timer_get_time()/1000);}
class USBLink final:public Link{
public:
    Millis now() override{return clockMs();}
    bool readExact(std::uint8_t* output,std::size_t length,Millis deadline,Millis idle) override{
        auto progress=now();
        while(length){
            const auto current=now();
            if(current>=deadline||current-progress>=idle)return false;
            const int available=Serial1.available();
            if(available<=0){delay(1);continue;}
            const auto count=std::min(length,std::min<std::size_t>(static_cast<std::size_t>(available),1024));
            const auto got=Serial1.read(output,count);
            if(!got){delay(1);continue;}
            if(got>count)return false;
            output+=got;length-=got;progress=now();
        }
        return true;
    }
    bool writeExact(const std::uint8_t* input,std::size_t length,Millis deadline) override{
        while(length){
            if(now()>=deadline)return false;
            const int available=Serial1.availableForWrite();
            if(available<=0){delay(1);continue;}
            const auto count=std::min(length,static_cast<std::size_t>(available));
            const auto got=Serial1.write(input,count);
            if(got>count)return false;
            if(!got){delay(1);continue;}
            input+=got;length-=got;
        }
        return true;
    }
};
class Entropy final:public Random{
public:
    bool fill(std::uint8_t* data,std::size_t length) override{
        // Pinned ESP-IDF provides an internal entropy source for RF-off
        // early app code. No ADC, I2S, sensor or radio use in this mode.
        bootloader_random_enable();
        esp_fill_random(data,length);
        bootloader_random_disable();
        return true;
    }
};
class PSRAMStage final:public Stage{
public:
    std::size_t maxBytes() override{
        const auto caps=MALLOC_CAP_SPIRAM|MALLOC_CAP_8BIT;
        const auto free=heap_caps_get_free_size(caps),largest=heap_caps_get_largest_free_block(caps);
        return free>kRadioOffReserve?std::min(free-kRadioOffReserve,largest):0;
    }
    std::uint8_t* allocate(std::size_t n) override{
        return n<=maxBytes()?static_cast<std::uint8_t*>(heap_caps_malloc(n,MALLOC_CAP_SPIRAM|MALLOC_CAP_8BIT)):nullptr;
    }
    void release(std::uint8_t* p,std::size_t n) override{
        // Remove the private image bytes from the staging allocation before
        // releasing it; no persistent third package is ever created.
        volatile std::uint8_t* v=p;
        for(std::size_t i=0;i<n;++i){v[i]=0;if((i&0x3fff)==0)delay(1);}
        heap_caps_free(p);
    }
};
}
bool ownerHeldMiddle(){
    // Seeed E1002 KEY1 is active-low GPIO4, already pulled up on the board.
    pinMode(kMiddle,INPUT);
    if(digitalRead(kMiddle)!=LOW)return false;
    const auto start=clockMs();
    while(clockMs()-start<750){if(digitalRead(kMiddle)!=LOW)return false;delay(10);}
    return true;
}
Status runUSB(standalone::Journal& journal,standalone::Bank& bank,standalone::Hash& hash,const char* keyHex){
    Key key{};
    if(!parseKey(keyHex,key)){journal.open();return Status::unauthorized;}
    // Carrier CH340K USB-to-UART bridge, not the separate USB-CDC Serial.
    // No debug output is mixed with this binary session.
    if(Serial1.setRxBufferSize(4096)<4096){journal.open();volatile std::uint8_t* v=key.data();for(std::size_t i=0;i<key.size();++i)v[i]=0;return Status::indeterminate;}
    Serial1.begin(115200,SERIAL_8N1,kBridgeRX,kBridgeTX);
    // Buffer the small host hello while the complete existing slots are
    // verified. No storage mutation or advertisement precedes that scan.
    journal.open();
    USBLink link;Entropy entropy;PSRAMStage stage;
    const auto status=serve(link,entropy,stage,journal,bank,hash,key,true);
    // Bounded drain for small terminal message; lack of receipt is ambiguous
    // to the host and must never cause automatic re-provisioning.
    delay(100);
    Serial1.end();
    volatile std::uint8_t* v=key.data();for(std::size_t i=0;i<key.size();++i)v[i]=0;
    return status;
}
} // namespace paperdesk::provision
