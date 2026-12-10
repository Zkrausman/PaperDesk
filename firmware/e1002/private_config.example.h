#pragma once
// Copy this to private_config.h (ignored by Git) and fill in locally.
// Do not share a compiled firmware binary containing these values.
#define PAPERDESK_WIFI_SSID ""
#define PAPERDESK_WIFI_PASSWORD ""
#define PAPERDESK_SERVER_IP "" // explicit RFC1918 IPv4 address, e.g. your computer on the LAN
#define PAPERDESK_SERVER_PORT 8081
#define PAPERDESK_FEED_TOKEN "" // same private 32–128-character bearer token as device-feed
// Keep false unless you explicitly want to initialize an unmountable cache
// partition after checking you own/accept the loss of anything on it.
#define PAPERDESK_FORMAT_CACHE_IF_UNMOUNTABLE false

// Standalone is a separate compile-time mode for a verified static package;
// it has no Wi-Fi-feed fallback. USB can provision that package, but does not
// set the RTC. Keep disabled until its physical acceptance is complete.
#define PAPERDESK_STANDALONE_ENABLED false
// Only true after explicit verified UTC/century/oscillator provisioning.
#define PAPERDESK_RTC_PROVISIONED_UTC false

// Local USB provisioning is read-only for inspect and writes only after an
// authenticated approved session. Requires standalone mode and button hold.
// Keep false until its physical acceptance is complete.
#define PAPERDESK_USB_PROVISION_ENABLED false
// Unique 32-byte random secret, 64 hex characters, same as private host
// key file. Never commit or share a configured binary. Empty disables.
#define PAPERDESK_PROVISION_KEY_HEX ""
