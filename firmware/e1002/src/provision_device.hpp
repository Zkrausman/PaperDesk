#pragma once
#include "provision.hpp"
namespace paperdesk::provision {
// Deliberate physical boot-time approval; keys and payload are never logged.
bool ownerHeldMiddle();
// Opens/scans the journal before authentication even on a setup failure.
Status runUSB(standalone::Journal&,standalone::Bank&,standalone::Hash&,const char* keyHex);
} // namespace paperdesk::provision
