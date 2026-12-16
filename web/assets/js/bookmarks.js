document.addEventListener('alpine:init',()=>{
 Alpine.data('bookmarksPage',()=>({
  items:[],query:'',kind:'',loading:false,error:'',cursor:'',more:false,version:0,controller:null,removing:0,refreshListener:null,focusListener:null,
  async request(url,options={}){const controller=new AbortController(),timer=setTimeout(()=>controller.abort(),12000);try{return await api(url,{...options,signal:controller.signal});}catch(e){if(controller.signal.aborted)throw new Error('Koneksi terlalu lama. Silakan coba lagi.');throw e;}finally{clearTimeout(timer);}},
  async start(){this.refreshListener=event=>{if(this.removing&&event.detail?.message?.id===this.removing)return;this.load();};this.focusListener=()=>this.load();window.addEventListener('chat:bookmarks',this.refreshListener);window.addEventListener('focus',this.focusListener);await Promise.allSettled([this.load(),this.request('/api/v1/auth/csrf')]);},
  destroy(){this.version++;this.controller?.abort();window.removeEventListener('chat:bookmarks',this.refreshListener);window.removeEventListener('focus',this.focusListener);},
  async load(older=false){
   if(older&&(this.loading||!this.more))return;
   this.controller?.abort();const controller=new AbortController();this.controller=controller;const version=++this.version;this.loading=true;this.error='';
   if(!older){this.items=[];this.cursor='';this.more=false;}
   const params=new URLSearchParams({q:this.query.trim(),kind:this.kind});if(older&&this.cursor)params.set('cursor',this.cursor);
   const timer=setTimeout(()=>controller.abort(),12000);
   try{const response=await api('/api/v1/chat/bookmarks?'+params,{signal:controller.signal});if(version!==this.version)return;const page=response.data;if(!Array.isArray(page?.items))throw new Error('Data bookmark tidak valid.');const unique=new Map((older?this.items:[]).map(item=>[item.id,item]));for(const item of page.items)unique.set(item.id,item);this.items=[...unique.values()];this.cursor=page.next_cursor||'';this.more=page.has_more===true;}
   catch(e){if(version===this.version)this.error=controller.signal.aborted?'Koneksi terlalu lama. Silakan coba lagi.':e.message;}
   finally{clearTimeout(timer);if(version===this.version)this.loading=false;}
  },
  setKind(kind){this.kind=kind;return this.load();},
  conversationURL(item){return '/chat?conversation='+encodeURIComponent(item.conversation_id);},
  initials(name=''){return name.trim().split(/\s+/).slice(0,2).map(part=>Array.from(part)[0]||'').join('').toLocaleUpperCase('id-ID')||'?';},
  formatDate(value){return new Date(value).toLocaleString('id-ID',{day:'numeric',month:'short',year:'numeric',hour:'2-digit',minute:'2-digit'});},
  async copy(item){try{if(navigator.clipboard?.writeText){await navigator.clipboard.writeText(item.body);}else{const input=document.createElement('textarea');input.value=item.body;input.style.position='fixed';input.style.opacity='0';document.body.appendChild(input);input.select();let copied;try{copied=document.execCommand('copy');}finally{input.remove();}if(!copied)throw new Error('Clipboard unavailable');}toast('success','Pesan disalin');}catch(_){await Swal.fire({title:'Salin pesan',input:'textarea',inputValue:item.body,inputAttributes:{readonly:true},confirmButtonText:'Tutup'});}},
  async remove(item){if(this.removing)return;this.removing=item.id;this.error='';try{await this.request('/api/v1/chat/conversations/'+item.conversation_id+'/messages/'+item.id+'/flags/star',{method:'PUT',body:JSON.stringify({enabled:false})});this.items=this.items.filter(message=>message.id!==item.id);toast('success','Bintang dihapus');}catch(e){this.error=e.message;}finally{this.removing=0;}}
 }));
});
