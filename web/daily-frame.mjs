export function dailyFrameKey(scene,now) {
  if(scene?.kind!=="generative")return null;
  return JSON.stringify([scene.id,scene.artStyle,scene.accent,scene.artDate||now.toISOString().slice(0,10)]);
}
