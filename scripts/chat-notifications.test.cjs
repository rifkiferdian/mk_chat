const {test}=require('node:test');
const assert=require('node:assert/strict');
const vm=require('node:vm');
const fs=require('node:fs');
const flush=()=>new Promise(resolve=>setImmediate(resolve));
function setup(path='/chat',options={}){
 const listeners={},sockets=[],storage=options.storage||new Map();let notes=0;
 const document={readyState:'loading',title:options.title||'Chat - Company Chat',hidden:false,hasFocus:()=>true,
  querySelector:()=>({content:'1'}),addEventListener:(name,callback)=>{listeners[name]=callback;}};
 class Audio {
  constructor(){this.state='running';this.currentTime=0;}
  decodeAudioData(){return Promise.resolve({decoded:true});}
  createBufferSource(){return {connect(){},start(){notes++;}};}
  resume(){this.state='running';return Promise.resolve();}
  close(){this.state='closed';return Promise.resolve();}
 }
 const window={sessionStorage:{getItem:key=>storage.get(key)||null,setItem:(key,value)=>storage.set(key,value)},AudioContext:Audio,addEventListener:(name,callback)=>{listeners[name]=callback;}};
 const context={fetch:async url=>{
  if(url==='/api/v1/chat/unread')return options.unread?{ok:true,json:async()=>({data:await options.unread()})}:{ok:false};
  if(url.endsWith('/read'))return {ok:true};
  if(url==='/static/audio/premium-message.wav')return {ok:true,arrayBuffer:async()=>new ArrayBuffer(8)};
  assert.match(url,/^\/api\/v1\/chat\/notifications/);
  return {ok:true,json:async()=>({data:options.notifications?await options.notifications(url):{messages:[],cursor:0,more:false}})};
 },AbortController,document,window,location:{pathname:path,protocol:'http:',host:'localhost'},WebSocket:class {constructor(){sockets.push(this)}close(){this.onclose?.();}},setTimeout,clearTimeout,setInterval:()=>1,clearInterval:()=>{}};
 vm.runInNewContext(fs.readFileSync('web/assets/js/app.js','utf8'),context);
 if(!options.deferStart){window.chatNotifications.start();window.chatNotifications.start();}
 return {manager:window.chatNotifications,document,listeners,sockets,storage,notes:()=>notes};
}
test('incoming messages update title and sound once, ignoring own and duplicate messages',async()=>{
 const p=setup();p.listeners.pointerdown();await flush();
 p.manager.receive({id:1,sender_id:1,conversation_id:9});assert.equal(p.document.title,'Chat - Company Chat');assert.equal(p.notes(),0);
 const incoming={id:2,sender_id:2,conversation_id:9};p.manager.receive(incoming);p.manager.receive(incoming);await flush();
 assert.equal(p.document.title,'(1 pesan baru) Chat - Company Chat');assert.equal(p.notes(),1);
 p.manager.setActive(9);p.manager.setReadThrough(9,2);assert.equal(p.document.title,'Chat - Company Chat');
 p.manager.receive({id:3,sender_id:2,conversation_id:9});assert.equal(p.document.title,'Chat - Company Chat');assert.equal(p.sockets.length,0);
});
test('background messages stay unread until conversation is visible',()=>{
 const p=setup();p.manager.setActive(9);p.document.hidden=true;p.manager.receive({id:1,sender_id:2,conversation_id:9});assert.match(p.document.title,/1 pesan baru/);
 p.manager.setReadThrough(9,1);p.document.hidden=false;p.listeners.visibilitychange();assert.equal(p.document.title,'Chat - Company Chat');
});
test('other app pages have one notification socket and play supplied audio',async()=>{
 const p=setup('/admin/staff');p.listeners.pointerdown();await flush();assert.equal(p.sockets.length,1);
 p.sockets[0].onmessage({data:JSON.stringify({type:'message.created',message:{id:1,sender_id:2,conversation_id:9}})});await flush();
 assert.match(p.document.title,/1 pesan baru/);assert.equal(p.notes(),1);
});
test('notification service starts without depending on Alpine initialization',()=>{
 const p=setup('/profile',{deferStart:true});assert.equal(p.sockets.length,0);p.listeners.DOMContentLoaded();assert.equal(p.sockets.length,1);
});
test('title, deduplication and audio activation survive same-tab navigation',async()=>{
 const first=setup();first.listeners.pointerdown();await flush();first.manager.receive({id:5,sender_id:2,conversation_id:9});await flush();first.listeners.pagehide();
 const next=setup('/admin/departments',{storage:first.storage,title:'Departemen - Company Chat',notifications:()=>({messages:[{id:5,sender_id:2,conversation_id:9},{id:6,sender_id:2,conversation_id:9}],cursor:6,more:false})});await flush();
 assert.equal(next.document.title,'(2 pesan baru) Departemen - Company Chat');assert.equal(next.notes(),1);assert.equal(next.sockets.length,1);
});
test('catchup retrieves messages missed between pages and polls after reconnect',async()=>{
 let count=0;const p=setup('/profile',{notifications:url=>{count++;if(count===1){assert.equal(url,'/api/v1/chat/notifications');return {messages:[],cursor:10,more:false};}assert.match(url,/after_id=10/);return {messages:[{id:11,sender_id:2,conversation_id:9}],cursor:11,more:false};}});
 await flush();await p.manager.sync();assert.match(p.document.title,/1 pesan baru/);
});
test('messages before user interaction update title and wait to play until audio is permitted',async()=>{
 const p=setup();p.manager.receive({id:1,sender_id:2,conversation_id:9});assert.equal(p.notes(),0);assert.match(p.document.title,/1 pesan baru/);p.listeners.pointerdown();await flush();assert.equal(p.notes(),1);
});

test('unread counts are exposed per conversation and disappear only after loaded messages are read',async()=>{
 const p=setup();await flush();p.manager.receive({id:10,sender_id:2,conversation_id:9});p.manager.receive({id:11,sender_id:2,conversation_id:9});p.manager.receive({id:12,sender_id:3,conversation_id:10});
 assert.equal(p.manager.getUnreadCounts()[9],2);assert.equal(p.manager.getUnreadCounts()[10],1);
 p.manager.setActive(9);assert.equal(p.manager.getUnreadCounts()[9],2);p.manager.setReadThrough(9,11);assert.equal(p.manager.getUnreadCounts()[9],undefined);assert.equal(p.manager.getUnreadCounts()[10],1);
});
test('unread totals are restored from server even in a new tab',async()=>{
 const p=setup('/profile',{unread:()=>[{conversation_id:9,count:5,last_message_id:22}]});await flush();assert.equal(p.manager.getUnreadCounts()[9],5);assert.match(p.document.title,/5 pesan baru/);
});
test('reading an old loaded page does not clear newer unread messages',async()=>{
 const p=setup();await flush();p.manager.receive({id:20,sender_id:2,conversation_id:9});p.manager.setActive(9);p.manager.setReadThrough(9,10);assert.equal(p.manager.getUnreadCounts()[9],1);
});

test('hidden conversation timeline does not mark loaded messages read until it is visible',async()=>{const p=setup();await flush();p.manager.setActive(9);p.manager.setReading(false);p.manager.receive({id:7,sender_id:2,conversation_id:9});p.manager.setReadThrough(9,7);assert.equal(p.manager.getUnreadCounts()[9],1);p.manager.setReading(true);assert.equal(p.manager.getUnreadCounts()[9],undefined);});
