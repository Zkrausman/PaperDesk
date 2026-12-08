import test from "node:test";import assert from "node:assert/strict";import {normalizeCuration,toggleFavorite,albumNameOK,collectionIDs} from "./photo-curation.mjs";
const a="a".repeat(64),b="b".repeat(64),c="c".repeat(64);
test("favorite toggles and album order preserve local IDs without mutating draft",()=>{
 const old=normalizeCuration({favorites:[a,b,a],albums:[{id:"album-1",name:"Office",photoIds:[b,a,c]}]});
 assert.deepEqual(old.favorites,[a,b]);assert.deepEqual(toggleFavorite(old,a).favorites,[b]);assert.deepEqual(old.favorites,[a,b]);
 assert.deepEqual(collectionIDs(old,"album:album-1",[a,b]),[b,a]);
 assert.deepEqual(collectionIDs(old,"favorites",[b,c]),[b]);
 assert.equal(albumNameOK(old,"office"),false);assert.equal(albumNameOK(old," OFFICE ","album-1"),true);
});
test("invalid IDs and malformed names rejected",()=>{
 assert.throws(()=>toggleFavorite(normalizeCuration(null),"../photo"));
 assert.equal(albumNameOK(normalizeCuration(null),"bad\u0000"),false);
 assert.equal(albumNameOK(normalizeCuration(null)," ".repeat(20)),false);
 assert.deepEqual(collectionIDs(normalizeCuration(null),"album:absent",[a]),[]);
});
