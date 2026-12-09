#pragma once
#include "standalone.hpp"
#include <mbedtls/sha256.h>

namespace paperdesk::standalone {
// These fixed-path VFS records are private to standalone mode. No user path
// or network access is accepted; only the local approved session may activate.
class VfsRecord final : public Reader {
public:
    VfsRecord(const char* path):path_(path){}
    Record size(std::size_t& length) override;
    bool read(std::size_t offset,std::uint8_t* output,std::size_t length) override;
    const char* path() const {return path_;}
private:
    const char* path_;
};
class LittleFSBank final : public Bank {
public:
    Reader& record(int slot,Part part) override;
    bool freeBytes(std::size_t& bytes) override;
    bool retire(int slot) override;
    bool write(int slot,Part part,Reader& source,std::size_t length) override;
private:
    VfsRecord& file(int slot,Part part);
    VfsRecord records_[2][2]={{VfsRecord("/littlefs/pd-a.pdb"),VfsRecord("/littlefs/pd-a.pds")},
                             {VfsRecord("/littlefs/pd-b.pdb"),VfsRecord("/littlefs/pd-b.pds")}};
};
class MbedHash final : public Hash {
public:
    MbedHash(){mbedtls_sha256_init(&context_);}
    ~MbedHash() override {mbedtls_sha256_free(&context_);}
    bool begin() override {return mbedtls_sha256_starts(&context_,0)==0;}
    bool update(const std::uint8_t* data,std::size_t length) override {return mbedtls_sha256_update(&context_,data,length)==0;}
    bool finish(Digest& digest) override {return mbedtls_sha256_finish(&context_,digest.data())==0;}
private:
    mbedtls_sha256_context context_{};
};
// Trust must be established by an explicit future provisioning procedure.
// Until then the standalone source always chooses the timeless fallback.
class RTCClock final : public Clock {
public:
    explicit RTCClock(bool provisionedUTC):provisionedUTC_(provisionedUTC){}
    bool begin();
    bool utc(std::uint64_t& seconds) override;
private:
    bool provisionedUTC_,ready_=false;
};
} // namespace paperdesk::standalone
