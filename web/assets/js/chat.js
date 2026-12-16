document.addEventListener('alpine:init', () => {
 Alpine.data('chatPage', () => ({
  unreadCounts: {}, unreadListener: null, listMode: 'chats', conversationsLoading: true, conversationsVersion: 0, conversationsError: '', menuAbove: false, menu: null, reply: null, saved: [], savedLoading: false, savedVersion: 0, savedPanel: '', forwarding: null, forwardQuery: '', forwardBusy: false, flagBusy: false, now: Date.now(), clockTimer: null, uid: 0, conversations: [], people: [], query: '', active: null, messages: [], pending: [], draft: '', error: '', connected: false, peopleLoading: true, peopleError: '', loading: false, more: false, socket: null, retryTimer: null, ackTimer: null, stopped: false, retry: 0, searchVersion: 0,
  async request(url,options={}){
   const controller=new AbortController();let timer;
   const timeoutMessage='Koneksi terlalu lama. Silakan coba lagi.';
   try{return await Promise.race([api(url,{...options,signal:controller.signal}),new Promise((_,reject)=>{timer=setTimeout(()=>{controller.abort();reject(new Error(timeoutMessage));},12000);})]);}
   catch(e){if(controller.signal.aborted)throw new Error(timeoutMessage);throw e;}
   finally{clearTimeout(timer);}
  },
  async start(uid){
   this.uid=uid;this.unreadCounts=window.chatNotifications?.getUnreadCounts?.()||{};this.unreadListener=event=>{this.unreadCounts=event.detail;};window.addEventListener?.('chat:unread',this.unreadListener);this.clockTimer=setInterval(()=>this.now=Date.now(),1000);
   await Promise.allSettled([this.refresh(),this.search(),this.request('/api/v1/auth/csrf').then(()=>window.chatNotifications?.sync()).catch(e=>{this.error=e.message;})]);
   if(this.stopped)return;
   this.connect();this.ackTimer=setInterval(()=>this.flush(),10000);
  },
  destroy(){this.stopped=true;window.removeEventListener?.('chat:unread',this.unreadListener);clearInterval(this.clockTimer);clearTimeout(this.retryTimer);clearInterval(this.ackTimer);this.socket?.close();},
  async refresh(){const version=++this.conversationsVersion;this.conversationsError='';try{const r=await this.request('/api/v1/chat/conversations');if(!Array.isArray(r.data))throw new Error('Daftar percakapan tidak valid. Silakan coba lagi.');if(version===this.conversationsVersion)this.conversations=r.data;}catch(e){if(version===this.conversationsVersion)this.conversationsError=e.message;throw e;}finally{if(version===this.conversationsVersion)this.conversationsLoading=false;}},
  async retryList(){if(this.listMode==='chats'){this.conversationsLoading=true;try{await this.refresh();}catch(e){this.error=e.message;}}else{await this.search();}},
  unreadCount(person){return person.conversation?Number(this.unreadCounts[person.conversation.id]||0):0;},
  reportRead(){if(!this.active||!this.messages.length)return;window.chatNotifications?.setReadThrough?.(this.active.id,this.messages[this.messages.length-1].id);},
  get chatPeople(){return this.conversations.filter(c=>!!c.preview).map(c=>({...c.peer,...(this.people.find(p=>p.id===c.peer.id)||{}),conversation:c}));},
  get newContacts(){const existing=new Set(this.chatPeople.map(p=>p.id));return this.people.filter(p=>!existing.has(p.id)).slice().sort((a,b)=>a.name.localeCompare(b.name,'id-ID'));},
  get contacts(){const term=this.query.trim().toLocaleLowerCase('id-ID');const items=this.listMode==='chats'?this.chatPeople:this.newContacts;return items.filter(p=>!term||(p.name+' '+p.employee_code).toLocaleLowerCase('id-ID').includes(term));},
  get listLoading(){return this.listMode==='chats'?this.conversationsLoading:this.peopleLoading;},
  get listError(){return this.listMode==='chats'?this.conversationsError:this.peopleError;},
  switchList(mode){this.listMode=mode;this.query='';this.menu=null;},
  newChat(){this.switchList('contacts');this.active=null;window.chatNotifications?.setActive(null);this.$nextTick(()=>this.$refs.searchInput?.focus());},
  async search(){const version=++this.searchVersion;this.peopleLoading=true;this.peopleError='';try{const r=await this.request('/api/v1/chat/people');if(version===this.searchVersion)this.people=r.data;}catch(e){if(version===this.searchVersion)this.peopleError=e.message;}finally{if(version===this.searchVersion)this.peopleLoading=false;}},
  async begin(person){try{const r=await this.request('/api/v1/chat/direct',{method:'POST',body:JSON.stringify({user_id:person.id})});await this.refresh();this.query='';this.listMode='chats';await this.open({id:r.data.id,peer:person});}catch(e){this.error=e.message;}},
  async open(c){this.active=c;window.chatNotifications?.setActive(c.id);this.messages=[];this.more=false;this.reply=null;this.menu=null;this.saved=[];this.savedPanel='';await Promise.all([this.history(false),this.loadSaved()]);},
  merge(items){const map=new Map(this.messages.map(m=>[m.id,m]));for(const m of items){const previous=map.get(m.id);if(previous?.edited_at&&(!m.edited_at||new Date(previous.edited_at)>new Date(m.edited_at)))continue;map.set(m.id,m);if(m.sender_id===this.uid)this.pending=this.pending.filter(p=>p.client_message_id!==m.client_message_id);}this.messages=[...map.values()].sort((a,b)=>a.id-b.id);},
  async history(older=false){if(!this.active)return;const id=this.active.id;this.loading=true;try{const before=older&&this.messages.length?'?before_id='+this.messages[0].id:'';const r=await this.request('/api/v1/chat/conversations/'+id+'/messages'+before);if(this.active?.id!==id)return;this.merge(r.data);this.more=r.data.length===50;if(!older){this.scroll();this.reportRead();}}catch(e){this.error=e.message;}finally{this.loading=false;}},
  scroll(){this.$nextTick(()=>{if(this.$refs.timeline)this.$refs.timeline.scrollTop=this.$refs.timeline.scrollHeight;});},
  connect(){if(this.stopped)return;const ws=new WebSocket((location.protocol==='https:'?'wss://':'ws://')+location.host+'/api/v1/chat/ws');this.socket=ws;
   ws.onopen=async()=>{window.chatNotifications?.sync();this.connected=true;this.retry=0;try{await this.refresh();if(this.active){this.messages=[];await this.history();await this.loadSaved();}this.flush();}catch(e){this.error=e.message;}};
   ws.onmessage=(event)=>{const data=JSON.parse(event.data);if(data.type==='message.created'){const m=data.message;window.chatNotifications?.receive(m);this.pending=this.pending.filter(p=>!(p.client_message_id===m.client_message_id&&m.sender_id===this.uid));if(this.active?.id===m.conversation_id){this.merge([m]);this.scroll();this.reportRead();}const c=this.conversations.find(c=>c.id===m.conversation_id);if(c){c.preview=m.body;this.conversations=[c,...this.conversations.filter(x=>x.id!==c.id)];}else this.refresh().catch(e=>this.error=e.message);}else if(data.type==='message.updated'){const m=data.message;if(this.active?.id===m.conversation_id){this.merge([m]);for(const item of this.messages)if(item.reply_to_message_id===m.id)item.reply_body=m.body;this.loadSaved();}this.refresh().catch(e=>this.error=e.message);}else if(data.type==='conversation.read'){window.chatNotifications?.syncUnread?.();}else if(data.type==='message.flags'){if(this.active?.id===data.message.conversation_id)this.loadSaved();}else if(data.type==='message.error'){const p=this.pending.find(p=>p.client_message_id===data.client_message_id);if(p)p.failed=true;this.error=data.error;}};
   ws.onclose=()=>{this.connected=false;if(!this.stopped)this.retryTimer=setTimeout(()=>this.connect(),Math.min(30000,1000*2**this.retry++)+Math.random()*500);};ws.onerror=()=>ws.close();
  },
  toggleMenu(m,event){if(this.menu===m.id){this.menu=null;return;}const bounds=this.$refs.timeline?.getBoundingClientRect();this.menuAbove=!!bounds&&bounds.bottom-event.currentTarget.getBoundingClientRect().bottom<280;this.menu=m.id;},
  async reveal(id){const cid=this.active?.id;this.savedPanel='';while(!this.messages.some(m=>m.id===id)&&this.more&&!this.loading&&this.active?.id===cid){const before=this.messages[0]?.id;await this.history(true);if(this.messages[0]?.id===before)break;}if(this.active?.id===cid)this.$nextTick(()=>{const item=this.$refs.timeline?.querySelector('[data-message-id="'+Number(id)+'"]');if(item)item.scrollIntoView({behavior:'smooth',block:'center'});});},
  async loadSaved(){if(!this.active)return;const cid=this.active.id,version=++this.savedVersion;this.savedLoading=true;try{const r=await this.request('/api/v1/chat/conversations/'+cid+'/saved');if(this.active?.id===cid&&version===this.savedVersion)this.saved=r.data;}catch(e){this.error=e.message;}finally{if(version===this.savedVersion)this.savedLoading=false;}},
  isStarred(m){return this.saved.some(item=>item.id===m.id&&item.starred);},
  isPinned(m){return this.saved.some(item=>item.id===m.id&&item.pinned);},
  get pinnedMessages(){return this.saved.filter(m=>m.pinned);},
  get starredMessages(){return this.saved.filter(m=>m.starred);},
  get savedMessages(){return this.savedPanel==='star'?this.starredMessages:this.pinnedMessages;},
  replyTo(m){this.reply={id:m.id,body:m.body,conversation_id:this.active.id,sender_id:m.sender_id};this.menu=null;this.$nextTick(()=>this.$refs.composer?.focus());},
  async copyMessage(m){this.menu=null;try{if(navigator.clipboard?.writeText){await navigator.clipboard.writeText(m.body);}else{const input=document.createElement('textarea');input.value=m.body;input.style.position='fixed';input.style.opacity='0';document.body.appendChild(input);input.select();let copied=false;try{copied=document.execCommand('copy');}finally{input.remove();}if(!copied)throw new Error('Tidak bisa menyalin otomatis.');}toast('success','Pesan disalin');}catch(e){await Swal.fire({title:'Salin pesan',text:'Pilih dan salin teks berikut.',input:'textarea',inputValue:m.body,inputAttributes:{readonly:true},confirmButtonText:'Tutup'});}},
  async setFlag(m,kind){if(this.flagBusy)return;this.menu=null;this.flagBusy=true;const cid=this.active.id;try{const enabled=!(kind==='star'?this.isStarred(m):this.isPinned(m));await this.request('/api/v1/chat/conversations/'+cid+'/messages/'+m.id+'/flags/'+kind,{method:'PUT',body:JSON.stringify({enabled})});if(this.active?.id===cid)await this.loadSaved();}catch(e){this.error=e.message;}finally{this.flagBusy=false;}},
  forwardMessage(m){this.menu=null;this.forwardQuery='';this.forwarding={...m,conversation_id:m.conversation_id||this.active.id,client_message_id:crypto.randomUUID()};this.$nextTick(()=>this.$refs.forwardSearch?.focus());},
  get forwardPeople(){const term=this.forwardQuery.trim().toLocaleLowerCase('id-ID');return this.people.filter(p=>!term||(p.name+' '+p.employee_code).toLocaleLowerCase('id-ID').includes(term));},
  async forwardTo(person){if(!this.forwarding||this.forwardBusy)return;this.forwardBusy=true;const source=this.forwarding;try{const r=await this.request('/api/v1/chat/conversations/'+source.conversation_id+'/messages/'+source.id+'/forward',{method:'POST',body:JSON.stringify({user_id:person.id,client_message_id:source.client_message_id})});if(this.active?.id===r.data.conversation_id){this.merge([r.data]);this.scroll();}this.forwarding=null;await this.refresh();toast('success','Pesan diteruskan ke '+person.name);}catch(e){this.error=e.message;toast('error',e.message);}finally{this.forwardBusy=false;}},
  canEdit(m){const age=this.now-new Date(m.created_at).getTime();return m.sender_id===this.uid&&age>=0&&age<120000;},
  async editMessage(m){
   if(!this.canEdit(m))return;
   const result=await Swal.fire({title:'Edit pesan',input:'textarea',inputValue:m.body,inputAttributes:{maxlength:4000,'aria-label':'Isi pesan'},text:'Bisa diedit hingga 2 menit sejak dikirim.',showCancelButton:true,confirmButtonText:'Simpan',cancelButtonText:'Batal',confirmButtonColor:'#ff7a00',inputValidator:value=>!value?.trim()?'Pesan tidak boleh kosong':undefined});
   if(!result.isConfirmed)return;
   try{const r=await this.request('/api/v1/chat/conversations/'+m.conversation_id+'/messages/'+m.id,{method:'PATCH',body:JSON.stringify({body:result.value.trim()})});if(this.active?.id===m.conversation_id)this.merge([r.data]);await this.refresh();}catch(e){this.error=e.message;}
  },
  send(){const body=this.draft.trim();if(!body||!this.active)return;if(this.pending.length>=20){this.error='Tunggu pesan sebelumnya terkirim.';return;}this.pending.push({conversation_id:this.active.id,client_message_id:crypto.randomUUID(),body,reply_to_message_id:this.reply?.id||null,reply_body:this.reply?.body||'',failed:false,sentAt:0});this.draft='';this.reply=null;this.error='';this.flush();this.scroll();},
  flush(){if(this.socket?.readyState!==WebSocket.OPEN)return;let count=0;for(const p of this.pending){if(!p.failed&&Date.now()-p.sentAt>8000&&count++<5){this.socket.send(JSON.stringify({conversation_id:p.conversation_id,client_message_id:p.client_message_id,body:p.body,reply_to_message_id:p.reply_to_message_id}));p.sentAt=Date.now();}}},
  resend(p){p.failed=false;p.sentAt=0;this.flush();},
  initials(name=''){return name.trim().split(/\s+/).slice(0,2).map(part=>Array.from(part)[0]||'').join('').toLocaleUpperCase('id-ID')||'?';},
  avatarColor(name=''){const colors=['chat-avatar-orange','chat-avatar-blue','chat-avatar-purple','chat-avatar-green'];const hash=Array.from(name).reduce((sum,char)=>sum+char.codePointAt(0),0);return colors[hash%colors.length];},
  day(value){if(!value)return '';const date=new Date(value);const today=new Date();if(date.toDateString()===today.toDateString())return 'Hari ini';const yesterday=new Date();yesterday.setDate(yesterday.getDate()-1);if(date.toDateString()===yesterday.toDateString())return 'Kemarin';return date.toLocaleDateString('id-ID',{day:'numeric',month:'long',year:'numeric'});},
  time(value){return new Date(value).toLocaleTimeString('id-ID',{hour:'2-digit',minute:'2-digit'});}
 }));
});
