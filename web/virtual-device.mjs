// Deliberately accelerated, in-memory behavioral model, not a hardware driver.
// Policy values match firmware/e1002/src/core.hpp; nominal duration is illustrative.
export const policy = Object.freeze({bootHold:300, gap:300, poll:300, retry:60, retryMax:900, full:30, timeout:180, maintenance:86400});
const same=(a,b)=>!!a&&!!b&&a.id===b.id;
const frameOK=f=>f&&typeof f.id==="string"&&f.id.length>0&&f.id.length<=100&&typeof f.label==="string"&&f.label.length<=100;

export class VirtualDevice {
  constructor() {this.now=0;this.online=true;this.charge=100;this.host=null;this.last=null;this.lastFeedPoll=null;this.confirmedSinceBoot=false;this.pending=null;this.busy=null;this.fault=false;this.stuck=false;this.sleepUntil=policy.bootHold;this.nextPoll=0;this.retry=policy.retry;this.lastComplete=null;this.starts=0;this.fulls=0;this.writes=0;this.maintenances=0;this.errors=0;this.events=[];this.log("Boot hold · panel untouched for five minutes");}
  log(message){this.events.unshift({time:this.now,message});this.events.length=Math.min(this.events.length,16);}
  offer(frame){if(!frameOK(frame))throw new TypeError("Invalid simulated frame");this.host=Object.freeze({...frame});this.log("Host offers "+frame.label);this.tick();}
  wifi(online){this.online=!!online;this.log(this.online?"Wi-Fi restored · waiting for poll/retry":"Wi-Fi unavailable · retaining last verified frame");this.tick();}
  wake(){if(!this.fault && this.charge>0){this.nextPoll=this.now;this.log("Virtual wake button · request poll, not refresh");this.tick();}}
  toggleStuck(){if(this.busy)throw new Error("Set simulated BUSY fault before a refresh starts");this.stuck=!this.stuck;this.log(this.stuck?"Next refresh will exceed BUSY deadline":"Normal nominal refresh timing");}
  recharge(){this.charge=100;this.log("Virtual battery charged (not a hardware estimate)");this.tick();}
  reboot(){if(this.busy&&!this.fault)throw new Error("Wait for the in-flight refresh");this.busy=null;this.pending=this.last;this.lastFeedPoll=null;this.confirmedSinceBoot=false;this.fault=false;this.stuck=false;this.sleepUntil=this.now+policy.bootHold;this.nextPoll=this.now;this.retry=policy.retry;this.log("Virtual reboot · recovery waits for boot hold");this.tick();}
  drain(seconds){this.charge=Math.max(0,this.charge-seconds*(this.busy?0.004:0.000035));}
  tick(){
    if(this.charge<=0){if(this.busy&&!this.fault){this.fault=true;this.log("Battery model empty during refresh · panel result unknown");}return;}
    if(this.busy&&!this.fault){
      if(this.now>=this.busy.deadline){this.fault=true;this.log("BUSY supervision timeout · no further refresh");return;}
      if(this.now>=this.busy.finish){
        const {frame,maintenance}=this.busy;this.busy=null;
        if(!same(this.last,frame))this.writes++;
        this.last=frame;this.confirmedSinceBoot=true;this.lastComplete=this.now;this.fulls++;if(maintenance)this.maintenances++;
        this.sleepUntil=this.now+policy.gap;if(same(this.pending,this.last))this.pending=null;
        this.log(maintenance?"Daily maintenance complete · no additional cache write":"Full refresh confirmed · last-good frame retained");
      }
    }
    if(this.fault)return;
    if(this.now>=this.nextPoll){
      this.charge=Math.max(0,this.charge-0.01);
      if(this.online&&this.host){this.lastFeedPoll=this.now;this.retry=policy.retry;this.nextPoll=this.now+policy.poll;
        this.pending=same(this.host,this.busy?.frame||(this.confirmedSinceBoot?this.last:null))?null:this.host;
      }else{this.errors++;this.nextPoll=this.now+this.retry;this.retry=Math.min(policy.retryMax,this.retry*2);this.log("Feed unavailable · backoff");}
    }
    if(this.charge<=0||this.busy||this.now<this.sleepUntil)return;
    const maintenance=!this.pending&&this.confirmedSinceBoot&&this.last&&this.lastComplete!==null&&this.now-this.lastComplete>=policy.maintenance;
    const candidate=this.pending||(maintenance?this.last:null);
    if(candidate){this.busy={frame:candidate,maintenance:!!maintenance,finish:this.now+(this.stuck?Infinity:policy.full),deadline:this.now+policy.timeout};this.pending=null;this.starts++;this.log(maintenance?"Daily maintenance full refresh started":"Full refresh started · immutable candidate");}
  }
  advance(seconds){
    if(!Number.isSafeInteger(seconds)||seconds<0||seconds>policy.maintenance)throw new RangeError("Advance 0–24 virtual hours");
    const target=this.now+seconds;
    this.tick();
    while(this.now<target){
      const events=[target];
      if(!this.fault&&this.charge>0){
        if(this.busy){events.push(this.busy.finish,this.busy.deadline);}
        if(this.nextPoll>this.now)events.push(this.nextPoll);
        if(!this.busy&&this.pending&&this.sleepUntil>this.now)events.push(this.sleepUntil);
        if(!this.busy&&this.confirmedSinceBoot&&this.last&&this.lastComplete!==null){const due=Math.max(this.sleepUntil,this.lastComplete+policy.maintenance);if(due>this.now)events.push(due);}
      }
      const next=Math.min(...events.filter(t=>t>this.now));
      this.drain(next-this.now);this.now=next;this.tick();
    }
    return this;
  }
  get state(){return this.fault?"Fault · deliberate virtual reboot needed":this.charge<=0?"Battery model empty":this.busy?"Full refresh in progress":this.now<this.sleepUntil?"Conservative cooldown":this.pending?"Frame queued":"Idle · waiting for feed";}
}
