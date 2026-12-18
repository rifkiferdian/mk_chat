window.appSettings={name:'',logo_url:'',sound_enabled:true};
window.applyAppSettings=function(v){window.appSettings=v;document.querySelectorAll('[data-app-name]').forEach(el=>el.textContent=v.name);document.querySelectorAll('[data-app-logo]').forEach(el=>{if(v.logo_url){el.src=v.logo_url;el.hidden=false;el.nextElementSibling.hidden=true}else{el.hidden=true;el.nextElementSibling.hidden=false}});};
if(document.querySelector('meta[name="chat-user-id"]'))fetch('/api/v1/settings/public',{cache:'no-store'}).then(r=>r.ok?r.json():null).then(r=>{if(r?.data)window.applyAppSettings(r.data)}).catch(()=>{});
document.addEventListener("alpine:init", () => {
  Alpine.data("shell", () => ({
    dark: localStorage.getItem("theme") === "dark",
    unreadTotal: 0,
    unreadListener: null,
    init() {
      this.applyTheme();
      this.unreadListener = event => this.setUnread(event.detail);
      window.addEventListener('chat:unread', this.unreadListener);
      window.chatNotifications?.start();
      this.setUnread(window.chatNotifications?.getUnreadCounts?.() || {});
    },
    destroy() { if (this.unreadListener) window.removeEventListener('chat:unread', this.unreadListener); },
    setUnread(counts) { this.unreadTotal = Object.values(counts || {}).reduce((total, count) => total + Math.max(0, Number(count) || 0), 0); },
    toggleTheme() { this.dark = !this.dark; localStorage.setItem("theme", this.dark ? "dark" : "light"); this.applyTheme(); },
    applyTheme() { document.documentElement.classList.toggle("dark", this.dark); }
  }));
});


// Notifications survive same-tab navigation and recover missed socket events.
window.chatNotifications = (() => {
 let started=false,uid=0,baseTitle='',audio=null,audioData=null,audioBuffer=null,decoding=null;
 let socket=null,retryTimer=null,pollTimer=null,stopped=false,retry=0,active=null,reading=true;
 let cursor=null,syncPromise=null,audioEnabled=false,pendingSound=false;
 let unreadVersion=0,unreadSync=null;
 const unread=new Map(),seen=new Set(),lastIncoming=new Map(),readThrough=new Map(),readPending=new Map(),readJobs=new Map(),readAcknowledged=new Map();
 const storageKey=()=> 'chat-notifications:'+uid;
 function persist(){try{window.sessionStorage?.setItem(storageKey(),JSON.stringify({cursor,unread:[...unread],seen:[...seen],lastIncoming:[...lastIncoming],readPending:[...readPending],audioEnabled}));}catch(_){}}
 function restore(){try{const state=JSON.parse(window.sessionStorage?.getItem(storageKey())||'null');if(!state)return;cursor=Number.isSafeInteger(state.cursor)&&state.cursor>=0?state.cursor:null;audioEnabled=state.audioEnabled===true;for(const item of state.unread||[])if(Array.isArray(item)&&Number.isSafeInteger(item[0])&&item[0]>0&&Number.isSafeInteger(item[1])&&item[1]>0)unread.set(item[0],item[1]);for(const [cid,id] of state.lastIncoming||[])if(Number.isSafeInteger(cid)&&Number.isSafeInteger(id))lastIncoming.set(cid,id);for(const [cid,id] of state.readPending||[])if(Number.isSafeInteger(cid)&&Number.isSafeInteger(id))readPending.set(cid,id);for(const id of (state.seen||[]).slice(-1000))if(Number.isSafeInteger(id))seen.add(id);}catch(_){}}
 function updateTitle(){const count=[...unread.values()].reduce((sum,n)=>sum+n,0);document.title=count?'('+count+' pesan baru) '+baseTitle:baseTitle;persist();if(window.dispatchEvent)window.dispatchEvent(new CustomEvent('chat:unread',{detail:Object.fromEntries(unread)}));}
 const viewed=cid=>location.pathname==='/chat'&&active===cid&&reading&&!document.hidden&&document.hasFocus();
 function clearViewed(){const through=readThrough.get(active);if(viewed(active)&&through)markRead(active,through);}
 async function flushRead(cid){
  if(readJobs.has(cid)||!readPending.has(cid)||stopped)return;
  const job=(async()=>{while(readPending.has(cid)&&!stopped){const through=readPending.get(cid);const controller=new AbortController(),timer=setTimeout(()=>controller.abort(),12000);
   try{const cookie=(document.cookie||'').split('; ').find(value=>value.startsWith('company_chat_csrf='));const token=cookie?decodeURIComponent(cookie.split('=').slice(1).join('=')):'';
    const response=await fetch('/api/v1/chat/conversations/'+cid+'/read',{method:'POST',headers:{'Content-Type':'application/json','X-CSRF-Token':token},body:JSON.stringify({last_message_id:through}),signal:controller.signal});if(!response.ok)return;
    readAcknowledged.set(cid,Math.max(readAcknowledged.get(cid)||0,through));if(readPending.get(cid)===through)readPending.delete(cid);persist();
   }catch(_){return;}finally{clearTimeout(timer);}
  }})().finally(()=>{readJobs.delete(cid);syncUnread();});readJobs.set(cid,job);return job;
 }
 function markRead(cid,through){
  if(!through)return;
  if(through>=(lastIncoming.get(cid)||0)&&unread.has(cid)){unread.delete(cid);unreadVersion++;updateTitle();}
  if(through<=(readAcknowledged.get(cid)||0))return;
  readPending.set(cid,Math.max(readPending.get(cid)||0,through));persist();flushRead(cid);
 }
 function syncUnread(){
  if(stopped||!started)return Promise.resolve();if(unreadSync)return unreadSync;
  const version=unreadVersion;let retry=false;
  unreadSync=(async()=>{const controller=new AbortController(),timer=setTimeout(()=>controller.abort(),12000);
   try{const response=await fetch('/api/v1/chat/unread',{headers:{Accept:'application/json'},signal:controller.signal,cache:'no-store'});if(!response.ok)return;const result=await response.json();if(!Array.isArray(result.data)||stopped)return;if(version!==unreadVersion){retry=true;return;}
    unread.clear();for(const item of result.data){if(item.count>0){unread.set(item.conversation_id,item.count);lastIncoming.set(item.conversation_id,item.last_message_id);}}updateTitle();
   }catch(_){}finally{clearTimeout(timer);}
  })().finally(()=>{unreadSync=null;if(retry&&!stopped)setTimeout(syncUnread,0);});return unreadSync;
 }
 function prepareAudio(){
  if(audioBuffer)return Promise.resolve(audioBuffer);if(decoding)return decoding;
  if(!audio||!audioData)return Promise.resolve(null);
  const context=audio;decoding=audioData.then(data=>data?context.decodeAudioData(data.slice(0)):null).then(buffer=>{if(audio===context)audioBuffer=buffer;return buffer;}).catch(()=>null);return decoding;
 }
 async function playPendingSound(){
  if(!window.appSettings.sound_enabled){pendingSound=false;return;}if(!pendingSound||!audio||audio.state!=='running')return;const context=audio;
  try{const buffer=audioBuffer||await prepareAudio();if(!pendingSound||!buffer||audio!==context||context.state!=='running'||stopped)return;pendingSound=false;const source=context.createBufferSource();source.buffer=buffer;source.connect(context.destination);source.start();}catch(_){}
 }
 function unlockAudio(userGesture=true){
  if(userGesture!==false){audioEnabled=true;persist();}
  try{const Audio=window.AudioContext||window.webkitAudioContext;if(!Audio)return;audio ||= new Audio();prepareAudio().then(playPendingSound);if(audio.state==='suspended')audio.resume().then(playPendingSound).catch(()=>{});else playPendingSound();}catch(_){}
 }
 function receive(message){
  if(stopped||!message||message.sender_id===uid||seen.has(message.id))return;
  unreadVersion++;lastIncoming.set(message.conversation_id,Math.max(lastIncoming.get(message.conversation_id)||0,message.id));
  seen.add(message.id);if(seen.size>1000)seen.delete(seen.values().next().value);
  if(!viewed(message.conversation_id))unread.set(message.conversation_id,(unread.get(message.conversation_id)||0)+1);
  updateTitle();pendingSound=true;if(audioEnabled)unlockAudio(false);
 }
 function sync(){
  if(stopped||!started)return Promise.resolve();if(syncPromise)return syncPromise;
  for(const cid of readPending.keys())flushRead(cid);syncUnread();
  syncPromise=(async()=>{
   let more=true;
   while(more&&!stopped){
    const controller=new AbortController(),timer=setTimeout(()=>controller.abort(),12000);
    try{
     const response=await fetch('/api/v1/chat/notifications'+(cursor===null?'':'?after_id='+cursor),{signal:controller.signal,headers:{Accept:'application/json'},cache:'no-store'});
     if(!response.ok)return;
     const result=await response.json(),batch=result.data;if(!batch||!Array.isArray(batch.messages)||!Number.isSafeInteger(batch.cursor))return;
     if(stopped)return;
     for(const message of batch.messages)receive(message);
     cursor=Math.max(cursor??0,batch.cursor);persist();more=batch.more===true;
    }catch(_){return;}finally{clearTimeout(timer);}
   }
  })().finally(()=>{syncPromise=null;});return syncPromise;
 }
 function connect(){
  if(stopped||socket)return;
  const connection=new WebSocket((location.protocol==='https:'?'wss://':'ws://')+location.host+'/api/v1/chat/ws');socket=connection;
  connection.onopen=()=>{retry=0;sync();if(window.dispatchEvent)window.dispatchEvent(new CustomEvent('chat:bookmarks',{detail:{type:'connected'}}));};
  connection.onmessage=event=>{try{const data=JSON.parse(event.data);if(['message.flags','message.updated','conversation.changed'].includes(data.type)&&window.dispatchEvent)window.dispatchEvent(new CustomEvent('chat:bookmarks',{detail:data}));if(data.type==='message.created')receive(data.message);else if(data.type==='conversation.read'||data.type==='conversation.changed')syncUnread();}catch(_){}};
  connection.onerror=()=>connection.close();
  connection.onclose=()=>{if(socket!==connection)return;socket=null;if(!stopped)retryTimer=setTimeout(connect,Math.min(30000,1000*2**retry++)+Math.random()*500);};
 }
 function resume(){clearViewed();if(!document.hidden){sync();if(audioEnabled)unlockAudio(false);}}
 function start(){
  const meta=document.querySelector('meta[name="chat-user-id"]');if(started||!meta||!Number(meta.content))return;
  started=true;uid=Number(meta.content);baseTitle=document.title;restore();updateTitle();
  audioData=fetch('/static/audio/chat-notification.mp3').then(response=>{if(!response.ok)throw new Error('Audio unavailable');return response.arrayBuffer();}).catch(()=>null);
  document.addEventListener('pointerdown',unlockAudio);document.addEventListener('keydown',unlockAudio);
  document.addEventListener('visibilitychange',resume);window.addEventListener('focus',resume);
  window.addEventListener('pagehide',()=>{stopped=true;persist();clearTimeout(retryTimer);clearInterval(pollTimer);const previous=socket;socket=null;previous?.close();const previousAudio=audio;audio=null;audioBuffer=null;decoding=null;previousAudio?.close().catch(()=>{});});
  window.addEventListener('pageshow',event=>{if(event.persisted){stopped=false;if(location.pathname!=='/chat')connect();sync();pollTimer=setInterval(sync,15000);if(audioEnabled)unlockAudio(false);}});
  if(audioEnabled)unlockAudio(false);if(location.pathname!=='/chat')connect();sync();pollTimer=setInterval(sync,15000);
 }
 return {start,receive,sync,syncUnread,getUnreadCounts(){return Object.fromEntries(unread);},setReadThrough(cid,id){if(!Number.isSafeInteger(id)||id<1)return;readThrough.set(cid,Math.max(readThrough.get(cid)||0,id));clearViewed();},setReading(value){reading=!!value;if(reading)clearViewed();},setActive(cid){active=cid;reading=true;}};
})();
if(document.readyState==='loading')document.addEventListener('DOMContentLoaded',()=>window.chatNotifications.start(),{once:true});
else window.chatNotifications.start();
