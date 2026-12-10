import test from "node:test";
import assert from "node:assert/strict";
import {legacyMuseumWorkOption} from "../src/museum-legacy.ts";

const catalog=[
  {id:"blaeu-globe",artist:"Willem Jansz Blaeu",title:"Celestial globe"},
  {id:"emmoser-globe",artist:"Gerhard Emmoser",title:"Celestial globe with clockwork"},
];

test("legacy museum selections identify their replacement work",()=>{
  assert.deepEqual(legacyMuseumWorkOption("ursa-major",catalog),{value:"ursa-major",label:"Legacy saved selection · Willem Jansz Blaeu · Celestial globe"});
  assert.deepEqual(legacyMuseumWorkOption("leo-major",catalog),{value:"leo-major",label:"Legacy saved selection · Gerhard Emmoser · Celestial globe with clockwork"});
  assert.deepEqual(legacyMuseumWorkOption("ursa-major",[]),{value:"ursa-major",label:"Legacy saved selection · replacement globe"});
  assert.equal(legacyMuseumWorkOption("blaeu-globe",catalog),null);
});
