#include "device.hpp"
#include "core.hpp"
#include "standalone_device.hpp"
#include "provision_device.hpp"
#include <Arduino.h>
#include <SPI.h>
#include <GxEPD2_7C.h>
#include <WiFi.h>
#include <HTTPClient.h>
#include <LittleFS.h>
#include <esp_heap_caps.h>
#include <esp_sleep.h>
#include <esp_timer.h>
#include <atomic>
#include <algorithm>
#include <cstring>
#include <new>
#include <cerrno>
#include <fcntl.h>
#include <sys/stat.h>
#include <unistd.h>

#if __has_include("../private_config.h")
#include "../private_config.h"
#else
#include "../private_config.example.h"
#endif

// Old private configuration headers remain compatible. Standalone is an
// explicit opt-in until a local authenticated provisioning path exists.
#ifndef PAPERDESK_STANDALONE_ENABLED
#define PAPERDESK_STANDALONE_ENABLED false
#endif
#ifndef PAPERDESK_RTC_PROVISIONED_UTC
#define PAPERDESK_RTC_PROVISIONED_UTC false
#endif
#ifndef PAPERDESK_USB_PROVISION_ENABLED
#define PAPERDESK_USB_PROVISION_ENABLED false
#endif
#ifndef PAPERDESK_PROVISION_KEY_HEX
#define PAPERDESK_PROVISION_KEY_HEX ""
#endif

namespace {
using namespace paperdesk;
constexpr int kSCK=7,kMOSI=9,kCS=10,kDC=11,kReset=12,kBusy=13;
constexpr int kPageHeight=40; // 800/2*40 = 16,000-byte vendor paged buffer
constexpr Millis kVendorBusyLimit=45000;
constexpr Millis kPanelDeadline=180000;
constexpr char kFrameMime[]="application/vnd.paperdesk.frame";
Millis nowMs(){return static_cast<Millis>(esp_timer_get_time()/1000);}

bool numericIPv4(const char* value){int dots=0;for(const char* p=value;*p;++p){if(*p=='.')++dots;else if(*p<'0'||*p>'9')return false;}return dots==3;}
bool privateIPv4(const IPAddress& ip){return ip[0]==10||(ip[0]==172&&ip[1]>=16&&ip[1]<=31)||(ip[0]==192&&ip[1]==168);}
bool validToken(const char* token){const auto n=std::strlen(token);if(n<32||n>128)return false;for(std::size_t i=0;i<n;++i){const auto c=token[i];if(!((c>='a'&&c<='z')||(c>='A'&&c<='Z')||(c>='0'&&c<='9')||c=='-'||c=='_'))return false;}return true;}

class LittleFSSlots final : public SlotStorage {
public:
    bool begin(bool format){mounted_=LittleFS.begin(format,"/littlefs",4,"spiffs");return mounted_;}
    SlotRead read(int slot,std::uint8_t* header,std::uint8_t* frame) override {
        if(!mounted_||slot<0||slot>1)return SlotRead::indeterminate;
        const int fd=::open(path(slot),O_RDONLY);
        if(fd<0)return errno==ENOENT?SlotRead::invalid:SlotRead::indeterminate;
        struct stat info{};
        SlotRead result=SlotRead::indeterminate;
        if(::fstat(fd,&info)==0){
            if(!S_ISREG(info.st_mode)||info.st_size!=static_cast<off_t>(kCacheHeaderSize+kFrameSize)){
                result=SlotRead::invalid;
            } else if(readAll(fd,header,kCacheHeaderSize)&&readAll(fd,frame,kFrameSize)){
                result=SlotRead::record;
            }
        }
        if(::close(fd)!=0)return SlotRead::indeterminate;
        return result;
    }
    bool write(int slot,const std::uint8_t* header,const std::uint8_t* frame) override {
        if(!mounted_||slot<0||slot>1)return false;
        const int fd=::open(path(slot),O_WRONLY|O_CREAT|O_TRUNC,0600);
        if(fd<0)return false;
        // Use VFS directly: Arduino File::flush()/close() discard the sync
        // and close return codes. Never report a verified durable write
        // after a short write, failed sync or failed close.
        const bool ok=writeAll(fd,header,kCacheHeaderSize)&&writeAll(fd,frame,kFrameSize)&&::fsync(fd)==0;
        const bool closed=::close(fd)==0;
        return ok&&closed;
    }
private:
    static const char* path(int slot){return slot==0?"/littlefs/paperdesk-a.pdc":"/littlefs/paperdesk-b.pdc";}
    static bool readAll(int fd,std::uint8_t* data,std::size_t size){
        while(size){
            const auto n=::read(fd,data,size);
            if(n<0&&errno==EINTR)continue;
            if(n<=0)return false;
            data+=n;size-=static_cast<std::size_t>(n);
        }
        return true;
    }
    static bool writeAll(int fd,const std::uint8_t* data,std::size_t size){
        while(size){
            const auto n=::write(fd,data,size);
            if(n<0&&errno==EINTR)continue;
            if(n<=0)return false;
            data+=n;size-=static_cast<std::size_t>(n);
        }
        return true;
    }
    bool mounted_=false;
};

// A worker owns the radio and receive buffer for the entire request. Main
// never forcibly stops it or reuses its buffer before terminal poll status.
class WifiTransport final : public Transport {
public:
    bool configured() const {
        IPAddress ip;
        const auto ssid=std::strlen(PAPERDESK_WIFI_SSID),password=std::strlen(PAPERDESK_WIFI_PASSWORD);
        return ssid>=1&&ssid<=32&&password>=8&&password<=64&&numericIPv4(PAPERDESK_SERVER_IP)&&ip.fromString(PAPERDESK_SERVER_IP)&&privateIPv4(ip)&&PAPERDESK_SERVER_PORT>0&&PAPERDESK_SERVER_PORT<=65535&&validToken(PAPERDESK_FEED_TOKEN);
    }
    bool start(std::uint8_t* output,std::size_t capacity) override {
        if(state_.load()!=Idle||!configured()||capacity!=kFrameSize||!output)return false;
        output_=output;capacity_=capacity;received_=0;cancelled_.store(false);state_.store(Running);
        if(xTaskCreate(&entry,"pd-fetch",8192,this,1,nullptr)!=pdPASS){state_.store(Idle);return false;}return true;
    }
    ReceiveResult poll() override {
        const int state=state_.load(std::memory_order_acquire);
        if(state==Running)return {State::pending,0};
        if(state==Idle)return {State::failure,0};
        const auto count=received_;state_.store(Idle);return {state==Succeeded?State::success:State::failure,count};
    }
    void cancel() override {cancelled_.store(true);}
private:
    enum {Idle,Running,Succeeded,Failed};
    static void entry(void* param){static_cast<WifiTransport*>(param)->run();vTaskDelete(nullptr);}
    bool stopped(Millis deadline) const {return cancelled_.load()||nowMs()>=deadline;}
    bool request(Millis deadline) {
        WiFi.persistent(false);WiFi.setAutoReconnect(false);WiFi.mode(WIFI_STA);
        WiFi.begin(PAPERDESK_WIFI_SSID,PAPERDESK_WIFI_PASSWORD);
        const Millis connectDeadline=nowMs()+12000;
        while(WiFi.status()!=WL_CONNECTED){if(stopped(deadline)||nowMs()>=connectDeadline)return false;delay(100);}
        if(stopped(deadline))return false;
        WiFiClient client;HTTPClient http;
        String url=String("http://")+PAPERDESK_SERVER_IP+":"+String(PAPERDESK_SERVER_PORT)+"/frame";
        if(!http.begin(client,url))return false;
        http.useHTTP10(true);http.setFollowRedirects(HTTPC_DISABLE_FOLLOW_REDIRECTS);http.setConnectTimeout(3000);http.setTimeout(5000);
        const char* headers[]={"Content-Type"};http.collectHeaders(headers,1);
        http.addHeader("Authorization",String("Bearer ")+PAPERDESK_FEED_TOKEN);
        const int status=http.GET();
        bool ok=status==HTTP_CODE_OK&&http.getSize()==static_cast<int>(capacity_)&&http.header("Content-Type")==kFrameMime&&!stopped(deadline);
        auto* stream=http.getStreamPtr();
        while(ok&&received_<capacity_) {
            if(stopped(deadline)||!stream){ok=false;break;}
            const int available=stream->available();
            if(available<=0){if(!stream->connected()){ok=false;break;}delay(10);continue;}
            const std::size_t count=std::min<std::size_t>(std::min<std::size_t>(available,2048),capacity_-received_);
            const int got=stream->read(output_+received_,count);if(got<=0){ok=false;break;}received_+=static_cast<std::size_t>(got);
        }
        http.end();return ok&&received_==capacity_&&!stopped(deadline);
    }
    void run() {
        const bool ok=request(nowMs()+26000);
        WiFi.disconnect(true,false);WiFi.mode(WIFI_OFF);
        // No credentials, URLs, tokens, or payloads are written to serial.
        state_.store(ok?Succeeded:Failed,std::memory_order_release);
    }
    std::atomic<int> state_{Idle};std::atomic<bool> cancelled_{false};
    std::uint8_t* output_=nullptr;std::size_t capacity_=0,received_=0;
};

// Seeed Arduino Cookbook: GDEP073E01 at rotation 0, HSPI pins and 2 MHz.
SPIClass panelSPI(HSPI);
GxEPD2_7C<GxEPD2_730c_GDEP073E01,kPageHeight> display(GxEPD2_730c_GDEP073E01(kCS,kDC,kReset,kBusy));
constexpr std::uint16_t panelColors[]={GxEPD_BLACK,GxEPD_WHITE,GxEPD_RED,GxEPD_YELLOW,GxEPD_GREEN,GxEPD_BLUE};
class E1002Panel final : public Panel {
public:
    bool startFull(const std::uint8_t* frame,std::size_t size) override {
        if(state_.load()!=Idle||!validFrame(frame,size))return false;
        source_=frame;state_.store(Running);
        if(xTaskCreate(&entry,"pd-panel",8192,this,1,nullptr)!=pdPASS){state_.store(Idle);return false;}return true;
    }
    State poll() override {
        const int state=state_.load(std::memory_order_acquire);
        if(state==Running)return State::pending;
        if(state==Idle)return State::failure;
        state_.store(Idle);return state==Succeeded?State::success:State::failure;
    }
private:
    enum {Idle,Running,Succeeded,Failed};
    static void entry(void* param){static_cast<E1002Panel*>(param)->run();vTaskDelete(nullptr);}
    static void busyCallback(const void* param) {
        auto* self=const_cast<E1002Panel*>(static_cast<const E1002Panel*>(param));
        const auto started=nowMs();
        // The pinned vendor driver normally breaks its active-low busy wait
        // after 45s, without returning an error. Do not allow that early exit:
        // wait for the line to release, flag the timeout, and let the engine
        // independently latch a fault. No forced reset or power-off on LOW.
        while(digitalRead(kBusy)==LOW){if(nowMs()-started>=kVendorBusyLimit)self->timedOut_=true;vTaskDelay(1);}
        const auto elapsed=nowMs()-started;self->longestBusy_=std::max(self->longestBusy_,elapsed);
        if(elapsed>=kVendorBusyLimit)self->timedOut_=true;
    }
    bool paint() {
        const auto started=nowMs();timedOut_=false;longestBusy_=0;
        pinMode(kBusy,INPUT_PULLUP);if(digitalRead(kBusy)==LOW)return false;
        if(!initialized_){panelSPI.begin(kSCK,-1,kMOSI,-1);display.epd2.selectSPI(panelSPI,SPISettings(2000000,MSBFIRST,SPI_MODE0));display.epd2.setBusyCallback(&busyCallback,this);display.init(0);initialized_=true;}
        if(timedOut_||nowMs()-started>=kPanelDeadline||digitalRead(kBusy)==LOW)return false;
        display.setRotation(0);display.setFullWindow();display.firstPage();
        int page=0;
        do {
            if(page>=static_cast<int>(kHeight)/kPageHeight||timedOut_||nowMs()-started>=kPanelDeadline)return false;
            const int first=page*kPageHeight,last=first+kPageHeight;
            for(int y=first;y<last;++y)for(int x=0;x<static_cast<int>(kWidth);++x){const auto index=pixelIndex(source_,static_cast<std::size_t>(y)*kWidth+x);display.drawPixel(x,y,panelColors[index]);}
            ++page;
        } while(display.nextPage()); // full-screen update only; never set a partial window
        // Detect an implausibly fast/unobserved waveform; idle pin and busy
        // duration are a heuristic, not proof that the physical image is good.
        if(page!=static_cast<int>(kHeight)/kPageHeight||timedOut_||longestBusy_<1000||nowMs()-started>=kPanelDeadline||digitalRead(kBusy)==LOW)return false;
        display.hibernate();
        return !timedOut_&&digitalRead(kBusy)!=LOW&&nowMs()-started<kPanelDeadline;
    }
    void run(){const bool ok=paint();state_.store(ok?Succeeded:Failed,std::memory_order_release);}
    std::atomic<int> state_{Idle};const std::uint8_t* source_=nullptr;
    bool initialized_=false,timedOut_=false;Millis longestBusy_=0;
};
LittleFSSlots slots;WifiTransport transport;E1002Panel panel;
CacheJournal* journal=nullptr;Engine* engine=nullptr;
standalone::LittleFSBank standaloneBank;
standalone::MbedHash standaloneHash;
standalone::RTCClock standaloneClock(PAPERDESK_RTC_PROVISIONED_UTC);
standalone::Journal* standaloneJournal=nullptr;
standalone::SceneTransport* standaloneSource=nullptr;
struct NoFrameCache final : Cache {
    bool load(std::uint8_t*) override {return false;}
    bool store(const std::uint8_t*) override {return false;}
} noFrameCache;
std::uint8_t* allocations[5]{};
Stats previous{};
void report(const Stats& s){
    if(s.fetchErrors!=previous.fetchErrors)Serial.println("PaperDesk: fetch unavailable or invalid; retry scheduled");
    if(s.maintenanceStarts!=previous.maintenanceStarts)Serial.println("PaperDesk: daily maintenance full refresh started");
    else if(s.fullStarts!=previous.fullStarts)Serial.println("PaperDesk: full refresh started");
    if(s.maintenanceCompletions!=previous.maintenanceCompletions)Serial.println("PaperDesk: daily maintenance full refresh completed (driver reports idle)");
    else if(s.fullCompletions!=previous.fullCompletions)Serial.println("PaperDesk: full refresh completed (driver reports idle)");
    if(s.cacheErrors!=previous.cacheErrors)Serial.println("PaperDesk: cache not persisted");
    if(s.panelFault&&!previous.panelFault)Serial.println("PaperDesk: panel fault latched; further refreshes disabled");
    previous=s;
}
} // namespace

void paperdeskDeviceSetup(){
    Serial.begin(115200);WiFi.persistent(false);WiFi.mode(WIFI_OFF);
    const bool provisionApproved=PAPERDESK_STANDALONE_ENABLED&&PAPERDESK_USB_PROVISION_ENABLED&&provision::ownerHeldMiddle();
    if(!psramFound()){Serial.println("PaperDesk: OPI PSRAM required; no refresh attempted");return;}
    for(auto& allocation:allocations){allocation=static_cast<std::uint8_t*>(heap_caps_malloc(kFrameSize,MALLOC_CAP_SPIRAM|MALLOC_CAP_8BIT));if(!allocation){for(auto* p:allocations)if(p)heap_caps_free(p);Serial.println("PaperDesk: frame memory unavailable; no refresh attempted");return;}}
    const bool mounted=slots.begin(!PAPERDESK_STANDALONE_ENABLED&&PAPERDESK_FORMAT_CACHE_IF_UNMOUNTABLE);
    if(!mounted)Serial.println("PaperDesk: cache partition not mounted (standalone never auto-formats)");
    const Buffers buffers{allocations[0],allocations[1],allocations[2],allocations[3]};
    if(PAPERDESK_STANDALONE_ENABLED){
        // Separate opt-in source. Do not fall through to the feed or its
        // cached private frame if standalone data or clock is unavailable.
        if(!mounted){Serial.println("PaperDesk: standalone storage unavailable; screen unchanged");return;}
        standaloneJournal=new(std::nothrow) standalone::Journal(standaloneBank,standaloneHash,allocations[4]);
        if(!standaloneJournal)return;
        if(provisionApproved){
            // The panel engine has not booted and no radio worker exists.
            // Only one physically approved local session per boot.
            const auto status=provision::runUSB(*standaloneJournal,standaloneBank,standaloneHash,PAPERDESK_PROVISION_KEY_HEX);
            if(status==provision::Status::ok)Serial.println("PaperDesk: approved local session complete");
            else Serial.println("PaperDesk: local session ended; inspect verified storage before retry");
        }else standaloneJournal->open();
        if(!standaloneJournal->active()){Serial.println("PaperDesk: no verified standalone package; screen unchanged");return;}
        if(standaloneJournal->blocked())Serial.println("PaperDesk: standalone storage ambiguous; provisioning blocked");
        if(!standaloneClock.begin())Serial.println("PaperDesk: UTC not provisioned; timeless fallback only");
        standaloneSource=new(std::nothrow) standalone::SceneTransport(*standaloneJournal,standaloneClock);
        if(!standaloneSource)return;
        Policy policy;policy.pollInterval=60000;policy.freshSelectionOnly=true;policy.persistFrames=false;
        engine=new(std::nothrow) Engine(*standaloneSource,panel,noFrameCache,buffers,policy);
        Serial.println("PaperDesk: standalone static mode; radio remains off");
    }else{
        if(!transport.configured())Serial.println("PaperDesk: local Wi-Fi/feed configuration missing or invalid; radio stays off");
        journal=new(std::nothrow) CacheJournal(slots,allocations[4]);if(!journal)return;
        engine=new(std::nothrow) Engine(transport,panel,*journal,buffers);
    }
    if(!engine||!engine->boot(nowMs())){Serial.println("PaperDesk: startup failed; no refresh attempted");engine=nullptr;return;}
    Serial.println(engine->stats().recoveredCache?"PaperDesk: cached frame recovered; holding before refresh":"PaperDesk: waiting for valid frame");
}
void paperdeskDeviceLoop(){
    if(!engine){delay(1000);return;}
    engine->tick(nowMs());report(engine->stats());
    const auto sleep=engine->idleSleep(nowMs());
    if(sleep>=1000){ // Wi-Fi already off and no panel worker owns a frame.
        if(esp_sleep_enable_timer_wakeup(sleep*1000ULL)==ESP_OK&&esp_light_sleep_start()==ESP_OK)return;
        delay(1000);return;
    }
    delay(engine->stats().panelFault?1000:50);
}
