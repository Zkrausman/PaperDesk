const {chromium}=require(process.env.PAPERDESK_PLAYWRIGHT||'playwright');
const fs=require('node:fs'), path=require('node:path'), {spawn}=require('node:child_process'), assert=require('node:assert/strict');
// Usage: PAPERDESK_PLAYWRIGHT=/path/to/local/playwright PAPERDESK_CHROME=/path/to/chrome
// node tools/verify_studio_browser.cjs /path/to/tagged-host /path/to/empty-evidence-directory
// Uses a new synthetic workspace, loopback port and isolated browser profiles.
if(process.argv.length!==4)throw Error('Specify tagged host binary and evidence directory');
const out=path.resolve(process.argv[3]);fs.mkdirSync(out,{recursive:true});
const root=fs.mkdtempSync(path.join(out,'browser-fixtures-'));
const server=spawn(path.resolve(process.argv[2]),['-addr','127.0.0.1:0','-workspace',path.join(root,'workspace.json'),'-data',path.join(root,'data')],{stdio:['ignore','pipe','pipe']});
let serverLog='',base,browser,persistent;
const launch={executablePath:process.env.PAPERDESK_CHROME||'/usr/bin/google-chrome',headless:true,args:['--disable-background-networking','--disable-sync','--disable-component-update','--no-first-run','--no-default-browser-check']};
const report={checks:[],console:[],pageErrors:[],externalRequests:[],screenshots:[],installability:null};
function pass(check, detail){report.checks.push({check,detail});console.log('PASS',check,detail??'');}
function logResponse(chunk){serverLog+=chunk.toString();fs.writeFileSync(path.join(out,'browser-host.log'),serverLog);const found=serverLog.match(/PaperDesk is ready at (http:\/\/127\.0\.0\.1:\d+)/);if(found)base=found[1];}
server.stdout.on('data',logResponse);server.stderr.on('data',logResponse);
async function screenshot(page,name){const p=path.join(out,name+'.png');await page.screenshot({path:p});report.screenshots.push(name+'.png');}
async function ready(page){await page.getByRole('status').filter({hasText:'Native frame ready'}).waitFor({timeout:15000});}
async function appearance(page){return page.evaluate(()=>{const root=getComputedStyle(document.documentElement);return {mode:root.colorScheme,surface:root.getPropertyValue('--pd-surface').trim(),accent:root.getPropertyValue('--pd-accent').trim(),canvas:root.getPropertyValue('--pd-canvas').trim(),body:getComputedStyle(document.body).backgroundColor,selected:document.querySelector('.pd-scene[aria-pressed=true]')?.textContent};});}
async function frame(page){await page.locator('.pd-preview .pd-frame img:visible').waitFor();return page.evaluate(async()=>{const img=document.querySelector('.pd-preview .pd-frame img');await img.decode();const c=document.createElement('canvas');c.width=800;c.height=480;const ctx=c.getContext('2d',{willReadFrequently:true});ctx.drawImage(img,0,0);const pixels=ctx.getImageData(0,0,800,480).data;const allowed=new Set(['32,32,30,255','247,245,239,255','216,80,69,255','240,200,75,255','88,132,105,255','57,118,155,255']);let invalid=0;const inks=new Set;for(let i=0;i<pixels.length;i+=4){const a=[pixels[i],pixels[i+1],pixels[i+2],pixels[i+3]].join(',');inks.add(a);if(!allowed.has(a))invalid++;}const hash=Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256',pixels))).map(v=>v.toString(16).padStart(2,'0')).join('');return {width:img.naturalWidth,height:img.naturalHeight,invalid,inks:inks.size,hash};});}
function assertFrame(f){assert.equal(f.width,800);assert.equal(f.height,480);assert.equal(f.invalid,0);assert.ok(f.inks>0&&f.inks<=6);}
const relayThemes=[
  {name:'Carbon',mode:'dark',surface:'#201f21',accent:'#ffd05b'},
  {name:'Phosphor',mode:'dark',surface:'#151a17',accent:'#c0f583'},
  {name:'Ember',mode:'dark',surface:'#211918',accent:'#ff997c'},
  {name:'Ultraviolet',mode:'dark',surface:'#201c2a',accent:'#cbb2ff'},
  {name:'Glacier',mode:'dark',surface:'#152027',accent:'#85d9f7'},
  {name:'Parchment',mode:'light',surface:'#fffbef',accent:'#794600'},
  {name:'Porcelain',mode:'light',surface:'#f5faff',accent:'#195794'},
];
async function checkRelayTheme(page,theme,selected,physicalHash,device){
  const a=await appearance(page);
  assert.equal(a.mode,theme.mode);assert.equal(a.surface,theme.surface);assert.equal(a.accent,theme.accent);assert.equal(a.selected,selected);
  const f=await frame(page);assertFrame(f);assert.equal(f.hash,physicalHash);
  const layout=await page.evaluate(()=>({viewport:innerWidth,scrollWidth:document.documentElement.scrollWidth}));assert.ok(layout.scrollWidth<=layout.viewport+1,`${device} ${theme.name} horizontal overflow`);
  const screenshotName=`${device}-${theme.name.toLowerCase()}-${layout.viewport}`;await screenshot(page,screenshotName);
  pass(`${device} ${theme.name} appearance and native preview`,{...layout,frameHash:f.hash});
}
async function selectPreset(page,name){await page.getByRole('button',{name:/Editor color scheme:/}).click();await page.getByRole('dialog',{name:'Color scheme'}).waitFor();await page.getByRole('dialog',{name:'Color scheme'}).getByRole('button',{name:new RegExp(name)}).click();await page.getByRole('dialog',{name:'Color scheme'}).waitFor({state:'hidden'});await page.waitForFunction(n=>document.querySelector('.pd-shell')?.dataset.preset===n,name);}
async function setupContext(options){let c=await browser.newContext({...options,serviceWorkers:'allow',locale:'en-US',timezoneId:'America/New_York'});await c.route('**/*',route=>{const u=route.request().url();if(u.startsWith(base+'/')||u.startsWith('blob:')||u.startsWith('data:'))return route.continue();report.externalRequests.push(u.split('?')[0]);return route.abort();});c.on('page',p=>{p.on('pageerror',e=>report.pageErrors.push(e.message));p.on('console',m=>{if(m.type()==='error'||m.type()==='warning')report.console.push({type:m.type(),text:m.text()});});});return c;}
async function cacheCheck(page){return page.evaluate(async()=>{let keys=await caches.keys(),entries=[];for(let k of keys){let c=await caches.open(k);entries.push(...(await c.keys()).map(r=>new URL(r.url).pathname));}return {keys,entries:entries.sort(),secure:window.isSecureContext,controller:!!navigator.serviceWorker.controller};});}
(async()=>{
 try{
  for(let i=0;i<100&&!base;i++)await new Promise(r=>setTimeout(r,100));assert.ok(base,'isolated loopback host did not start');
  browser=await chromium.launch(launch);
  const ctx=await setupContext({viewport:{width:1440,height:900},deviceScaleFactor:1});
  const page=await ctx.newPage();await page.goto(base+'/studio-next/',{waitUntil:'networkidle'});await ready(page);
  const initial=await appearance(page);assert.equal(initial.mode,'dark');assert.equal(initial.surface,'#201f21');assert.equal(initial.accent,'#ffd05b');const f=await frame(page);assertFrame(f);pass('Carbon first-use and native exact preview',f);
  const fonts=await page.evaluate(async()=>{await Promise.all([document.fonts.load('15px Inter'),document.fonts.load('650 29px "Space Grotesk"'),document.fonts.load('12px "JetBrains Mono"')]);await document.fonts.ready;return Array.from(document.fonts).map(f=>({family:f.family,status:f.status}));});assert.equal(fonts.filter(f=>f.status==='loaded').length,3);pass('all three local fonts loaded',fonts);
  for(const theme of relayThemes){
    if(theme.name!=='Carbon')await selectPreset(page,theme.name);
    await ready(page);await checkRelayTheme(page,theme,initial.selected,f.hash,'desktop');
  }
  await page.getByRole('navigation',{name:'Application'}).getByRole('button',{name:'Settings'}).click();
  await page.getByRole('heading',{name:'Settings'}).waitFor();
  await page.getByRole('button',{name:'Edit colors'}).click();
  await page.getByRole('textbox',{name:'Surface hex'}).fill('#808080');
  await page.getByRole('textbox',{name:'Accent hex'}).fill('#ffffff');
  assert.equal(await page.getByRole('button',{name:'Apply theme'}).isDisabled(),true);
  await page.getByRole('textbox',{name:'Surface hex'}).fill('#f9f9f9');
  await page.getByRole('textbox',{name:'Accent hex'}).fill('#111111');
  assert.equal(await page.getByRole('button',{name:'Apply theme'}).isEnabled(),true);
  await page.getByRole('button',{name:'Apply theme'}).click();
  await page.getByRole('switch',{name:'Compact rows'}).check();
  await page.waitForFunction(()=>document.querySelector('.pd-shell')?.classList.contains('compact'));
  const pref=await page.evaluate(()=>JSON.parse(localStorage.getItem('paperdesk.relay.preferences.v1')));assert.deepEqual(pref,{preset:'Custom',surface:'#f9f9f9',accent:'#111111',compact:true});pass('custom light validation, compact and preference storage',pref);
  await screenshot(page,'desktop-settings-custom');
  await page.reload({waitUntil:'networkidle'});await ready(page);assert.equal((await appearance(page)).surface,'#f9f9f9');await page.getByRole('navigation',{name:'Application'}).getByRole('button',{name:'Settings'}).click();
  await page.getByRole('button',{name:'Restore defaults'}).click();await page.getByRole('dialog',{name:'Restore default appearance?'}).getByRole('button',{name:'Cancel'}).click();
  assert.equal((await appearance(page)).surface,'#f9f9f9');
  await page.getByRole('button',{name:'Restore defaults'}).click();await page.getByRole('dialog',{name:'Restore default appearance?'}).getByRole('button',{name:'Restore'}).click();
  await page.waitForFunction(()=>document.querySelector('.pd-shell')?.dataset.preset==='Carbon');
  assert.equal(await page.locator('.pd-shell').evaluate(e=>e.classList.contains('compact')),false);pass('reload and confirmed Carbon reset preserve independent settings');
  await page.getByRole('navigation',{name:'Application'}).getByRole('button',{name:'Workspace'}).click();await ready(page);
  await selectPreset(page,'Carbon');await ready(page);await page.setViewportSize({width:1920,height:1080});await screenshot(page,'desktop-carbon-1920');
  await page.getByRole('button',{name:'Present',exact:true}).click();await page.getByRole('dialog',{name:'Full-screen native preview'}).waitFor();await screenshot(page,'desktop-presentation');await page.keyboard.press('Escape');await page.getByRole('dialog',{name:'Full-screen native preview'}).waitFor({state:'hidden'});pass('presentation mode and Escape');
  await ctx.close();

  const mobile=await setupContext({viewport:{width:390,height:844},deviceScaleFactor:2,isMobile:true,hasTouch:true});
  const phone=await mobile.newPage();await phone.goto(base+'/studio-next/',{waitUntil:'networkidle'});await ready(phone);
  const mobileInitial=await appearance(phone);assert.equal(mobileInitial.mode,'dark');assert.equal(mobileInitial.surface,'#201f21');assert.equal(mobileInitial.accent,'#ffd05b');
  const mobileFrame=await frame(phone);assertFrame(mobileFrame);
  const narrow=await phone.evaluate(()=>({viewport:document.documentElement.clientWidth,scrollWidth:document.documentElement.scrollWidth,columns:getComputedStyle(document.querySelector('.pd-scene-list')).gridTemplateColumns,inspector:!!document.querySelector('.pd-inspector')}));
  assert.ok(narrow.scrollWidth<=narrow.viewport+1);assert.equal(narrow.columns.split(' ').length,2);assert.ok(narrow.inspector);pass('mobile portrait layout',narrow);
  const previewTop=await phone.locator('.pd-preview').evaluate(e=>e.getBoundingClientRect().top);
  assert.ok(previewTop<844,'native preview begins below phone viewport');
  assert.equal(await phone.getByRole('button',{name:/Add scene/}).isVisible(),false);
  await phone.getByRole('button',{name:'Manage scenes'}).click();
  assert.equal(await phone.getByRole('button',{name:/Add scene/}).isVisible(),true);
  await phone.getByRole('button',{name:'Hide scene tools'}).click();
  assert.equal(await phone.getByRole('button',{name:/Add scene/}).isVisible(),false);
  pass('phone scene tools are reversible; preview starts in viewport',previewTop);
  for(const theme of relayThemes){
    if(theme.name!=='Carbon')await selectPreset(phone,theme.name);
    await ready(phone);await checkRelayTheme(phone,theme,mobileInitial.selected,mobileFrame.hash,'mobile');
  }
  await phone.locator('.pd-preview').scrollIntoViewIfNeeded();await screenshot(phone,'mobile-porcelain-preview');await phone.evaluate(()=>window.scrollTo(0,0));
  await phone.setViewportSize({width:844,height:390});await phone.waitForTimeout(150);const landscape=await phone.evaluate(()=>({viewport:document.documentElement.clientWidth,scrollWidth:document.documentElement.scrollWidth}));assert.ok(landscape.scrollWidth<=landscape.viewport+1);await screenshot(phone,'mobile-porcelain-landscape');pass('mobile landscape layout',landscape);
  await phone.setViewportSize({width:390,height:844});await phone.evaluate(()=>navigator.serviceWorker.ready);if(!await phone.evaluate(()=>!!navigator.serviceWorker.controller))await phone.reload({waitUntil:'networkidle'});
  await phone.waitForFunction(()=>!!navigator.serviceWorker.controller);
  const cached=await cacheCheck(phone);assert.ok(cached.secure&&cached.controller);assert.ok(cached.keys.every(k=>k.startsWith('paperdesk-next-static-')));assert.ok(cached.entries.length>=10);assert.ok(cached.entries.every(e=>e.startsWith('/studio-next/')&&e!=='/studio-next/'&&!e.startsWith('/api/')));pass('controlled secure PWA and static-only cache',cached);
  const cdp=await mobile.newCDPSession(phone);
  try{report.installability=await cdp.send('Page.getInstallabilityErrors');console.log('PWA CDP installability',JSON.stringify(report.installability));}catch(e){report.installability={unavailable:e.message};console.log('PWA CDP unavailable',e.message);}
  await mobile.setOffline(true);await phone.reload({waitUntil:'domcontentloaded'});await phone.getByRole('heading',{name:'The host is out of reach.'}).waitFor({timeout:10000});await screenshot(phone,'mobile-offline-shell');pass('actual service-worker offline fallback');
  await mobile.setOffline(false);await phone.getByRole('link',{name:'Try again'}).click();await ready(phone);assert.equal((await appearance(phone)).surface,'#f5faff');pass('reconnect preserves selected appearance');
  await mobile.close();

  // Actual synthetic data and configuration paths (no live providers).
  const features=await setupContext({viewport:{width:1440,height:900},deviceScaleFactor:1,acceptDownloads:true});
  const p=await features.newPage();await p.goto(base+'/studio-next/',{waitUntil:'networkidle'});await ready(p);
  const getWorkspace=async()=>await (await fetch(base+'/api/workspace')).json();
  const date=new Date(),issued=date.toISOString(),days=Array.from({length:7},(_,i)=>({date:new Date(date.getTime()+i*86400000).toISOString().slice(0,10),highC:15-i,lowC:4-i,rainPercent:i*12,theme:i%2?'rain':'clear'}));
  await p.getByLabel(/Local forecast JSON/).setInputFiles({name:'synthetic-weather.json',mimeType:'application/json',buffer:Buffer.from(JSON.stringify({version:1,place:'Fixture Coast',zone:'UTC',issuedAt:issued,synthetic:true,days}))});
  await p.getByRole('button',{name:'Import forecast'}).click();
  await p.getByText('Local forecast imported.').waitFor();await ready(p);assertFrame(await frame(p));
  await screenshot(p,'desktop-synthetic-weather');
  const [nativeDownload]=await Promise.all([p.waitForEvent('download'),p.getByRole('button',{name:'Download PNG'}).click()]);
  await nativeDownload.saveAs(path.join(out,'native-synthetic-weather.png'));pass('manual synthetic forecast import and native PNG download');
  await p.getByRole('button',{name:'Appearance',exact:true}).click();
  await p.getByRole('combobox',{name:'Page display theme'}).selectOption('midnight');await ready(p);const night=await frame(p);assertFrame(night);
  await p.getByRole('combobox',{name:'Page display theme'}).selectOption('original');await ready(p);const day=await frame(p);assertFrame(day);assert.notEqual(night.hash,day.hash);assert.equal((await appearance(p)).surface,'#201f21');pass('physical light/dark changes independently');
  await p.getByRole('button',{name:'Content',exact:true}).click();
  async function add(kind){await p.getByRole('combobox',{name:'New scene type'}).selectOption(kind);await p.getByRole('button',{name:/Add scene/}).click();await ready(p);}
  await add('custom');
  await p.getByRole('textbox',{name:'Card heading'}).fill('FIXTURE NOTE');
  await p.getByRole('textbox',{name:'Card heading'}).press('Tab');await ready(p);
  await p.getByRole('button',{name:/FIXTURE NOTE/}).waitFor();assertFrame(await frame(p));await screenshot(p,'desktop-widget-composer');pass('custom widget edits through actual native preview');
  await add('gallery');
  await p.getByLabel(/Import local JPEG\/PNG/).setInputFiles(path.join(__dirname,'..','samples','m3','landscape-crop-dither.png'));
  await p.getByRole('button',{name:'Import and select photos'}).click();
  await p.getByText(/Imported and selected 1 new photos/).waitFor();await ready(p);assertFrame(await frame(p));
  await p.getByRole('textbox',{name:'Album name'}).fill('Fixture album');await p.getByRole('button',{name:'Create from page'}).click();await p.getByText('Collection staged · save workspace.').waitFor();
  await screenshot(p,'desktop-gallery');pass('actual synthetic photo import, native render and album');
  await add('agenda');
  const start=new Date();start.setUTCHours(12,0,0,0);const stamp=t=>t.toISOString().replace(/[-:]/g,'').replace(/\.\d{3}/,'');
  const ics=['BEGIN:VCALENDAR','VERSION:2.0','BEGIN:VEVENT','UID:fixture-1','DTSTAMP:'+stamp(date),'DTSTART:'+stamp(start),'DTEND:'+stamp(new Date(start.getTime()+3600000)),'SUMMARY:Fixture meeting','END:VEVENT','END:VCALENDAR',''].join('\r\n');
  await p.getByRole('textbox',{name:'Calendar IANA timezone'}).fill('UTC');
  await p.getByLabel(/Local ICS file/).setInputFiles({name:'fixture.ics',mimeType:'text/calendar',buffer:Buffer.from(ics)});
  await p.getByRole('button',{name:'Replace calendar snapshot'}).click();
  await p.getByText('Local snapshot imported and selected for this page.').waitFor();await ready(p);assertFrame(await frame(p));pass('manual synthetic ICS import');
  await p.getByRole('button',{name:'Schedule',exact:true}).click();
  await p.getByRole('switch',{name:'Use adaptive scenes'}).check();
  await p.getByRole('button',{name:/Test now/}).click();await p.getByText(/local evaluation only/).waitFor();
  await p.getByRole('navigation',{name:'Application'}).getByRole('button',{name:'Week plan'}).click();await p.locator('.pd-week-day').first().waitFor();
  assert.equal(await p.locator('.pd-week-day').count(),7);await p.getByText(/representative current page visuals/i).waitFor();await screenshot(p,'desktop-week-plan');pass('adaptive local evaluation and week plan');
  await p.getByRole('button',{name:'Back to scenes'}).click();
  await p.getByRole('button',{name:'Save workspace'}).click();await p.getByRole('status').filter({hasText:'Saved workspace'}).waitFor();
  const saved=await getWorkspace();assert.equal(saved.scenes.length,8);assert.ok(saved.rotation.adaptive);assert.ok(saved.photoCuration.albums.length>0);assert.ok(saved.scenes.find(x=>x.kind==='agenda').useCalendar);pass('saved synthetic workspace includes all edits',saved.revision);
  async function backupView(){await p.getByRole('navigation',{name:'Application'}).getByRole('button',{name:/Device lab|Start setup/}).click();await p.getByRole('button',{name:/Configuration backup/}).click();}
  await backupView();
  const [backup]=await Promise.all([p.waitForEvent('download'),p.getByRole('button',{name:'Download saved configuration'}).click()]);
  const backupPath=path.join(root,'synthetic-backup.json');await backup.saveAs(backupPath);
  await p.getByRole('button',{name:'Back to scenes'}).click();
  await p.getByRole('textbox',{name:'Page title'}).fill('Temporary fixture title');await p.getByRole('button',{name:'Save workspace'}).click();
  await p.getByRole('status').filter({hasText:'Saved workspace'}).waitFor();assert.ok((await getWorkspace()).scenes.some(x=>x.title==='Temporary fixture title'));
  await backupView();await p.getByLabel(/Preview a backup/).setInputFiles(backupPath);
  await p.getByText(/Review the current and replacement settings/).waitFor();assert.equal(await p.getByRole('button',{name:'Confirm replacement'}).isDisabled(),true);
  await p.getByRole('checkbox',{name:/I reviewed the replacement/}).check();
  await p.getByRole('button',{name:'Confirm replacement'}).click();await p.getByRole('button',{name:'Reload saved workspace'}).waitFor();
  await p.getByRole('button',{name:'Reload saved workspace'}).click();await ready(p);
  const restored=await getWorkspace();assert.ok(!restored.scenes.some(x=>x.title==='Temporary fixture title'));assert.ok(restored.revision>saved.revision);pass('explicit backup preview, confirmation, recovery and reload',restored.revision);
  await features.close();
  await browser.close();browser=null;

  // Non-incognito, isolated Chromium profile for installability. This does
  // not install an OS app or touch the owner's browser profile.
  persistent=await chromium.launchPersistentContext(path.join(root,'isolated-pwa-profile'),{...launch,viewport:{width:390,height:844},isMobile:true,hasTouch:true,serviceWorkers:'allow'});
  await persistent.route('**/*',route=>route.request().url().startsWith(base+'/')?route.continue():route.abort());
  const installPage=persistent.pages()[0]||await persistent.newPage();
  await installPage.goto(base+'/studio-next/',{waitUntil:'networkidle'});await ready(installPage);
  await installPage.evaluate(()=>navigator.serviceWorker.ready);
  if(!await installPage.evaluate(()=>!!navigator.serviceWorker.controller))await installPage.reload({waitUntil:'networkidle'});
  await installPage.waitForFunction(()=>!!navigator.serviceWorker.controller);
  const installCDP=await persistent.newCDPSession(installPage);
  try{report.persistentInstallability=await installCDP.send('Page.getInstallabilityErrors');console.log('Persistent-profile PWA installability',JSON.stringify(report.persistentInstallability));}catch(e){report.persistentInstallability={unavailable:e.message};}
  await screenshot(installPage,'isolated-mobile-installability');
  await persistent.close();persistent=null;
  assert.deepEqual(report.pageErrors,[],'runtime errors');
  assert.equal(report.console.filter(x=>/violat|refused to apply|content security policy/i.test(x.text)).length,0,'CSP console errors');
  assert.deepEqual(report.externalRequests,[],'unexpected external requests');
  pass('no runtime/CSP errors or external page requests');
 }catch(e){report.error=String(e.stack||e);console.error(report.error);process.exitCode=1;try{const pages=browser?.contexts().flatMap(c=>c.pages())||[];if(pages.length)await screenshot(pages[pages.length-1],'browser-failure');}catch{}}
 finally{if(persistent)await persistent.close();if(browser)await browser.close();server.kill('SIGTERM');await new Promise(r=>{server.once('exit',r);setTimeout(r,3000).unref();});fs.writeFileSync(path.join(out,'browser-report.json'),JSON.stringify(report,null,2)+'\n');}
})();
