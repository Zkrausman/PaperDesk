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

// Experimental standalone source; leave disabled until local package
// provisioning and target verification are complete. Firmware does not
// accept a transfer or set the RTC in this slice.
#define PAPERDESK_STANDALONE_ENABLED false
// Only true after explicit verified UTC/century/oscillator provisioning.
#define PAPERDESK_RTC_PROVISIONED_UTC false
