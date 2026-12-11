import test from "node:test";
import assert from "node:assert/strict";
import { HEIGHT, PALETTE, WIDTH, quantizeRGBA } from "./quantize.mjs";

test("maps each of the six device inks to itself and makes pixels opaque", () => {
	const source = new Uint8ClampedArray(WIDTH * HEIGHT * 4);
	PALETTE.forEach((ink, index) => source.set([...ink.rgb, 12], index * 4));
	const result = quantizeRGBA(source);
	PALETTE.forEach((ink, index) => assert.deepEqual([...result.slice(index * 4, index * 4 + 4)], [...ink.rgb, 255]));
});

test("uses deterministic nearest-ink selection with a fixed palette", () => {
  const source = new Uint8ClampedArray(WIDTH * HEIGHT * 4);
  source.set([215, 81, 70, 0], 0);
  const result = quantizeRGBA(source);
  assert.deepEqual([...result.slice(0, 4)], [216, 80, 69, 255]);
  assert.deepEqual([...result.slice(4, 8)], [...PALETTE[0].rgb, 255]);
});

test("selects the earlier ink on a weighted Red/Yellow palette tie", () => {
  const source = new Uint8ClampedArray(WIDTH * HEIGHT * 4);
  [[228, 139, 72], [228, 140, 72], [228, 141, 72]].forEach((rgb, index) => {
    source.set([...rgb, 255], index * 4);
  });
  const result = quantizeRGBA(source);
  assert.deepEqual([...result.slice(0, 4)], [...PALETTE[2].rgb, 255]);
  assert.deepEqual([...result.slice(4, 8)], [...PALETTE[2].rgb, 255]);
  assert.deepEqual([...result.slice(8, 12)], [...PALETTE[3].rgb, 255]);
});

test("rejects output dimensions and source buffers outside the hardware frame", () => {
  assert.throws(() => quantizeRGBA(new Uint8ClampedArray(4), 1, 1), /exactly 800×480/);
  assert.throws(() => quantizeRGBA(new Uint8ClampedArray(4)), /800×480 RGBA/);
  assert.equal(WIDTH * HEIGHT, 384000);
  assert.equal(HEIGHT, 480);
});

test("rejects a palette that could produce non-device colors", () => {
  const source = new Uint8ClampedArray(WIDTH * HEIGHT * 4);
  assert.throws(() => quantizeRGBA(source, WIDTH, HEIGHT, PALETTE.slice(0, 5)), /exactly six/);
});

test("rejects altered, duplicate, nonfinite and out-of-range device RGB entries",()=>{
 const source=new Uint8ClampedArray(WIDTH*HEIGHT*4);
 for(const rgb of [[1,2,3],[NaN,32,30],[256,32,30],[32.5,32,30],PALETTE[1].rgb]){
  const palette=PALETTE.map(ink=>({...ink,rgb:[...ink.rgb]}));palette[0].rgb=[...rgb];
  assert.throws(()=>quantizeRGBA(source,WIDTH,HEIGHT,palette),/six.*ink/i);
 }
 for(const malformed of [Array(6), [null,...PALETTE.slice(1)], [{rgb:Array(3)},...PALETTE.slice(1)]]){
  assert.throws(()=>quantizeRGBA(source,WIDTH,HEIGHT,malformed),/six.*ink/i);
 }
 const swapped=PALETTE.map(ink=>({...ink,rgb:[...ink.rgb]}));[swapped[0],swapped[1]]=[swapped[1],swapped[0]];
 assert.throws(()=>quantizeRGBA(source,WIDTH,HEIGHT,swapped),/six.*ink/i);
});
