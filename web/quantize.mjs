export const WIDTH = 800;
export const HEIGHT = 480;

export const PALETTE = Object.freeze([
  { name: "Black", hex: "#20201E", rgb: [32, 32, 30] },
  { name: "White", hex: "#F7F5EF", rgb: [247, 245, 239] },
  { name: "Red", hex: "#D85045", rgb: [216, 80, 69] },
  { name: "Yellow", hex: "#F0C84B", rgb: [240, 200, 75] },
  { name: "Green", hex: "#588469", rgb: [88, 132, 105] },
  { name: "Blue", hex: "#39769B", rgb: [57, 118, 155] },
].map(ink => Object.freeze({ ...ink, rgb: Object.freeze(ink.rgb) })));

// Map a browser-rendered SVG frame to the six palette inks. Ties resolve to
// the earliest palette entry, making output stable across repeated exports.
export function quantizeRGBA(source, width = WIDTH, height = HEIGHT, palette = PALETTE) {
  if (width !== WIDTH || height !== HEIGHT) {
    throw new RangeError(`output must be exactly ${WIDTH}×${HEIGHT}`);
  }
  if (!(source instanceof Uint8ClampedArray) || source.length !== width * height * 4) {
    throw new TypeError("source must be an 800×480 RGBA pixel buffer");
  }
  // Canonical iteration visits every required index, including holes in a
  // caller-supplied sparse or malformed array.
  const validPalette = Array.isArray(palette) && palette.length === PALETTE.length &&
    PALETTE.every((canonical, index) => {
      const rgb = palette[index]?.rgb;
      return Array.isArray(rgb) && rgb.length === 3 &&
        canonical.rgb.every((channel, c) => channel === rgb[c]);
    });
  if (!validPalette) {
    throw new TypeError("palette must contain exactly six device RGB inks in canonical order");
  }
  const output = new Uint8ClampedArray(source.length);
  for (let i = 0; i < source.length; i += 4) {
    let best = palette[0].rgb;
    let bestDistance = Infinity;
    for (const ink of palette) {
      const dr = source[i] - ink.rgb[0];
      const dg = source[i + 1] - ink.rgb[1];
      const db = source[i + 2] - ink.rgb[2];
      const distance = 3 * dr * dr + 4 * dg * dg + 2 * db * db;
      if (distance < bestDistance) {
        bestDistance = distance;
        best = ink.rgb;
      }
    }
    output[i] = best[0];
    output[i + 1] = best[1];
    output[i + 2] = best[2];
    output[i + 3] = 255;
  }
  return output;
}
