const labels={"location-not-set":"Set a shared office location.","invalid-observation-time":"That local time does not exist; choose another.","ambiguous-observation-time":"That local time occurs twice; choose another.","invalid-sky-settings":"Sky settings are invalid."};
const providerProblems={"provider-unavailable":"service unavailable","provider-rate-limited":"rate limited","invalid-provider-data":"invalid response","unsupported-provider-version":"unsupported API version","cache-save-failed":"cache save failed"};
const stamp=v=>{const d=new Date(v);return v&&Number.isFinite(d.getTime())?d.toISOString().slice(0,16).replace("T"," ")+" UTC":null;};
export function skyStatusText(s){
 if(!s?.configured)return (Object.hasOwn(labels,s?.problem)?labels[s.problem]:"Set a shared office location and observation time.");
 const fields=[s.city,s.date+" · "+s.observation+" "+s.zone];
 for(const [key,name] of [["usno","USNO"],["jpl","JPL"]]){
  const msg=Object.hasOwn(providerProblems,s[key+"Problem"])?providerProblems[s[key+"Problem"]]:null;
  const verified=stamp(s[key+"Verified"]);
  fields.push(name+" "+(s[key]||"unavailable")+(msg?" ("+msg+")":"")+(verified?" · verified "+verified:""));
 }
 if(s.checking)fields.push("Checking official sources");
 return fields.join(" · ");
}
export function skyFrameKey(scene,s){
 if(scene?.kind!=="astronomy"||scene.skyView!=="tonight")return null;
 return JSON.stringify([scene.id,s?.revision||"",s?.problem||"",s?.usno||"",s?.jpl||"",s?.usnoVerified||"",s?.jplVerified||"",s?.usnoProblem||"",s?.jplProblem||""]);
}
