const {test}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('fs'),vm=require('vm');
function setup(overrides={}){
 let factory;const calls=[],notifications=[];
 const context={AbortController,setTimeout,clearTimeout,document:{addEventListener:(_,cb)=>cb()},Alpine:{data:(_,f)=>factory=f},window:{chatNotifications:{setActive(){}}},crypto:{randomUUID:()=> '68ed7536-755c-491e-95cf-e1a42adebb72'},WebSocket:{OPEN:1},navigator:{clipboard:{writeText:async text=>calls.push(['clipboard',text])}},toast:(...args)=>notifications.push(args),api:async (path,options)=>{calls.push([path,options]);return {data:[]}},...overrides};
 vm.runInNewContext(fs.readFileSync('web/assets/js/chat-groups.js','utf8'),context);
 vm.runInNewContext(fs.readFileSync('web/assets/js/chat.js','utf8'),context);
 const page=factory();page.uid=1;page.active={id:9,peer:{id:2,name:'Peer'}};page.$nextTick=cb=>cb();page.$refs={};
 return {page,calls,notifications};
}
test('reply payload includes original ID and resets reply after sending',()=>{
 const {page}=setup();page.replyTo({id:7,sender_id:2,body:'original'});page.draft='My reply';page.send();
 assert.equal(page.pending[0].reply_to_message_id,7);assert.equal(page.pending[0].reply_body,'original');assert.equal(page.reply,null);
 const sent=[];page.socket={readyState:1,send:value=>sent.push(JSON.parse(value))};page.flush();assert.equal(sent[0].reply_to_message_id,7);
});
test('copy writes only message text to clipboard',async()=>{
 const {page,calls}=setup();await page.copyMessage({body:'private message'});assert.deepEqual(calls,[['clipboard','private message']]);
});
test('stars and pins are independently toggled',async()=>{
 const {page,calls}=setup();page.saved=[{id:7,starred:true,pinned:false}];page.loadSaved=async()=>{};
 await page.setFlag({id:7},'star');await page.setFlag({id:7},'pin');
 assert.equal(calls[0][0],'/api/v1/chat/conversations/9/messages/7/flags/star');assert.equal(JSON.parse(calls[0][1].body).enabled,false);
 assert.equal(calls[1][0],'/api/v1/chat/conversations/9/messages/7/flags/pin');assert.equal(JSON.parse(calls[1][1].body).enabled,true);
});
test('saved result from an old conversation cannot replace current state',async()=>{
 let resolve;const {page}=setup({api:()=>new Promise(r=>resolve=r)});const request=page.loadSaved();page.active={id:10};page.saved=[{id:99}];resolve({data:[{id:7}]});await request;assert.equal(page.saved[0].id,99);
});
test('forward uses selected recipient and source without allowing a forged body',async()=>{
 const {page,calls}=setup({api:async(path,options)=>{calls.push([path,options]);return {data:{id:8,conversation_id:10,body:'original',is_forwarded:true}}}});
 page.refresh=async()=>{};page.forwardMessage({id:7,conversation_id:9,body:'original'});await page.forwardTo({id:3,name:'Recipient'});
 assert.equal(calls[0][0],'/api/v1/chat/conversations/9/messages/7/forward');const payload=JSON.parse(calls[0][1].body);assert.equal(payload.user_id,3);assert.equal(payload.body,undefined);assert.ok(payload.client_message_id);assert.equal(page.forwarding,null);
});

test('Chat shows existing conversations while Kontak shows users without messages',()=>{
 const {page}=setup();page.people=[{id:2,name:'Budi',employee_code:'EMP2'},{id:3,name:'Ani',employee_code:'EMP3'},{id:4,name:'Dian',employee_code:'EMP4'}];
 page.conversations=[{id:9,peer:page.people[0],preview:'Halo'},{id:10,peer:page.people[2],preview:''}];
 assert.equal(page.listMode,'chats');assert.equal(page.contacts.length,1);assert.equal(page.contacts[0].id,2);
 page.switchList('contacts');assert.deepEqual(Array.from(page.contacts,p=>p.id),[3,4]);
 page.conversations[1].preview='Pesan pertama';assert.deepEqual(Array.from(page.contacts,p=>p.id),[3]);
 page.switchList('chats');assert.equal(page.contacts.length,2);
});
test('search respects the selected list and switching tabs clears query',()=>{
 const {page}=setup();page.people=[{id:2,name:'Budi',employee_code:'EMP2'},{id:3,name:'Ani',employee_code:'EMP3'}];page.conversations=[{id:9,peer:page.people[0],preview:'Halo'}];
 page.query='Ani';assert.equal(page.contacts.length,0);page.switchList('contacts');assert.equal(page.query,'');page.query='EMP3';assert.equal(page.contacts[0].id,3);
 page.switchList('chats');assert.equal(page.contacts[0].id,2);
});
test('conversation remains available when peer is absent from active directory',()=>{
 const {page}=setup();page.people=[];page.conversations=[{id:9,peer:{id:2,name:'Budi',employee_code:'EMP2'},preview:'Halo'}];assert.equal(page.contacts[0].id,2);
 page.newChat();assert.equal(page.listMode,'contacts');assert.equal(page.active,null);
});


test('failed CSRF request cannot leave either list stuck loading',async()=>{
 const {page}=setup({setInterval:()=>1,api:async path=>{if(path.endsWith('/csrf'))throw new Error('CSRF unavailable');return {data:[]};}});
 let connected=false;page.connect=()=>{connected=true;};await page.start(1);
 assert.equal(page.conversationsLoading,false);assert.equal(page.peopleLoading,false);assert.equal(connected,true);assert.equal(page.error,'CSRF unavailable');
});
test('stalled list request times out and clears the loading state',async()=>{
 let timeout;const {page}=setup({api:()=>new Promise(()=>{}),setTimeout:callback=>{timeout=callback;return 1;},clearTimeout:()=>{}});
 const refresh=page.refresh();timeout();await assert.rejects(refresh,/Koneksi terlalu lama/);
 assert.equal(page.conversationsLoading,false);assert.match(page.conversationsError,/Silakan coba lagi/);
});
test('failed conversation list can be retried successfully',async()=>{
 let attempt=0;const {page}=setup({api:async()=>{if(attempt++===0)throw new Error('Server unavailable');return {data:[{id:9,peer:{id:2,name:'Peer'},preview:'Halo'}]};}});
 await assert.rejects(page.refresh());assert.equal(page.listLoading,false);assert.equal(page.listError,'Server unavailable');
 await page.retryList();assert.equal(page.listLoading,false);assert.equal(page.listError,'');assert.equal(page.contacts.length,1);
});
test('late conversation response cannot replace a newer list',async()=>{
 const resolvers=[];const {page}=setup({api:()=>new Promise(resolve=>resolvers.push(resolve))});
 const first=page.refresh(),second=page.refresh();resolvers[1]({data:[{id:2,preview:'new'}]});await second;resolvers[0]({data:[{id:1,preview:'old'}]});await first;
 assert.equal(page.conversations[0].id,2);assert.equal(page.listLoading,false);
});

test('contact badge maps unread messages to conversation without affecting new contacts',()=>{const {page}=setup();page.unreadCounts={9:3,10:1};assert.equal(page.unreadCount({conversation:{id:9}}),3);assert.equal(page.unreadCount({conversation:{id:10}}),1);assert.equal(page.unreadCount({id:4}),0);});

test('groups appear without messages and never hide individual contacts',()=>{const {page}=setup();page.people=[{id:2,name:'Budi',employee_code:'EMP2'}];page.conversations=[{id:9,type:'GROUP',name:'Tim',peer:{id:0,name:'Tim'},preview:'',member_count:3}];assert.equal(page.contacts[0].id,-9);assert.equal(page.newContacts.length,1);page.switchList('groups');assert.equal(page.contacts.length,1);});
test('active contact comparison uses conversation ID for groups',()=>{const {page}=setup();page.active={id:9,type:'GROUP',peer:{id:0,name:'A'}};assert.equal(page.isActiveContact({conversation:{id:9}}),true);assert.equal(page.isActiveContact({conversation:{id:10}}),false);});
test('group creation includes only selected user IDs and opens created group',async()=>{const {page,calls}=setup({api:async(path,options)=>{calls.push([path,options]);return {data:{id:9}}}});page.groupForm={name:'Team',description:'Hello',member_ids:[2,3]};page.conversations=[{id:9,type:'GROUP',name:'Team',peer:{id:0,name:'Team'}}];page.refresh=async()=>{};let opened;page.open=async c=>{opened=c};await page.createGroup();assert.equal(calls[0][0],'/api/v1/chat/groups');assert.deepEqual(JSON.parse(calls[0][1].body).member_ids,[2,3]);assert.equal(opened.id,9);assert.equal(page.listMode,'groups');});
test('group sender labels use message sender name',()=>{const {page}=setup();page.active={type:'GROUP'};assert.equal(page.senderName({sender_id:2,sender_name:'Budi'}),'Budi');assert.equal(page.senderName({sender_id:1,sender_name:'Owner'}),'Anda');});
test('removing active group membership clears cached conversation and pending messages',async()=>{const {page}=setup();page.active={id:9,type:'GROUP'};page.messages=[{id:1}];page.pending=[{conversation_id:9},{conversation_id:10}];page.refresh=async()=>{page.conversations=[]};await page.handleGroupChange(9);assert.equal(page.active,null);assert.equal(page.messages.length,0);assert.equal(page.pending.length,1);assert.equal(page.pending[0].conversation_id,10);});

test('direct sent messages become read only after recipient watermark reaches the message',()=>{const {page}=setup();page.active={id:9,type:'DIRECT',peer:{id:2}};const message={id:7,conversation_id:9,sender_id:1};assert.equal(page.isRead(message),false);page.applyReadReceipt({conversation_id:9,user_id:2,last_read_message_id:7});assert.equal(page.isRead(message),true);assert.equal(page.isRead({...message,id:8}),false);assert.equal(page.isRead({...message,sender_id:2}),false);});
test('own read event and older receipts cannot falsely change recipient read status',()=>{const {page}=setup();page.active={id:9,type:'DIRECT',peer:{id:2}};page.applyReadReceipt({conversation_id:9,user_id:1,last_read_message_id:99});assert.equal(page.peerReadCursors[9],undefined);page.applyReadReceipt({conversation_id:9,user_id:2,last_read_message_id:10});page.applyReadReceipt({conversation_id:9,user_id:2,last_read_message_id:5});assert.equal(page.peerReadCursors[9],10);});
test('read receipt restores persisted state when reopening direct chat and is skipped for groups',async()=>{const {page,calls}=setup({api:async(path,options)=>{calls.push([path,options]);return {data:{conversation_id:9,user_id:2,last_read_message_id:12}}}});await page.loadReadReceipt();assert.equal(page.peerReadCursors[9],12);page.active={id:9,type:'GROUP',peer:{id:0}};assert.equal(page.isRead({id:1,conversation_id:9,sender_id:1}),false);await page.loadReadReceipt();assert.equal(calls.length,1);});

test('emoji is inserted at the cursor and keeps the following text',()=>{const {page}=setup();page.draft='Halo tim';page.draftSelectionStart=5;page.draftSelectionEnd=5;const emoji=page.emojiItems[0].value;let selected;page.$refs.composer={focus(){},setSelectionRange(a,b){selected=[a,b]}};page.insertEmoji(emoji);assert.equal(page.draft,'Halo '+emoji+'tim');assert.deepEqual(selected,[5+emoji.length,5+emoji.length]);});
test('emoji replaces selected text and respects maximum length',()=>{const {page}=setup();page.draft='Halo semua';page.draftSelectionStart=5;page.draftSelectionEnd=10;const emoji=page.emojiItems[0].value;page.insertEmoji(emoji);assert.equal(page.draft,'Halo '+emoji);page.draft='a'.repeat(3999);page.draftSelectionStart=3999;page.draftSelectionEnd=3999;page.insertEmoji(emoji);assert.equal(page.draft.length,3999);assert.match(page.error,/4000/);});
test('emoji palette categories work and sending closes the picker',()=>{const {page}=setup();page.emojiCategory='kerja';assert.equal(page.emojiItems[0].label,'Laptop');page.emojiOpen=true;page.draft='Pesan';page.send();assert.equal(page.emojiOpen,false);assert.equal(page.draftSelectionStart,0);});

test('only complete emoji sequences are enlarged, while mixed text and numbers stay normal',()=>{const {page}=setup();const smile=String.fromCodePoint(0x1f600),thumb=String.fromCodePoint(0x1f44d,0x1f3fd),flag=String.fromCodePoint(0x1f1ee,0x1f1e9),family=String.fromCodePoint(0x1f468,0x200d,0x1f469,0x200d,0x1f467),keycap='1'+String.fromCodePoint(0xfe0f,0x20e3);for(const value of [smile,smile+' '+thumb,flag,family,keycap,' '+smile+'\n'+smile])assert.equal(page.isEmojiOnly(value),true,JSON.stringify(value));for(const value of ['', '  ','Halo '+smile,smile+' oke','123','1','#','!',String.fromCodePoint(0x1f3fd)])assert.equal(page.isEmojiOnly(value),false,JSON.stringify(value));});
