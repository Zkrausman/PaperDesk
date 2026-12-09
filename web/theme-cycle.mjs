// Server-provided solar phase is authoritative. Preview choices are browser
// state only: an explicit page palette always overrides the workspace cycle.
export const defaultCycle=base=>({enabled:false,dayTheme:base||"original",nightTheme:"midnight"});
export function cyclePhase(mode,state){return mode==="day"||mode==="night"?mode:state?.phase==="night"?"night":"day";}
export function cycleDefault(base,schedule,mode,state){
 if(!schedule?.enabled)return base||"original";
 return cyclePhase(mode,state)==="night"?schedule.nightTheme:schedule.dayTheme;
}
export function cycleStatus(state){
 if(!state)return "Waiting for the local solar model · day fallback";
 const components=[state.phase==="night"?"Night":"Day",state.date,state.zone,state.reason];
 if(state.sunrise)components.push("Rise "+state.sunrise.slice(11,16));
 if(state.sunset)components.push("Set "+state.sunset.slice(11,16));
 return components.filter(Boolean).join(" · ");
}
export function resetDeletedCycle(schedule,id){
 if(!schedule)return null;
 return {...schedule,dayTheme:schedule.dayTheme===id?"original":schedule.dayTheme,nightTheme:schedule.nightTheme===id?"midnight":schedule.nightTheme};
}
