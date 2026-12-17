window.chatGroupFeatures = {
 groupModal:false,groupBusy:false,groupError:'',groupQuery:'',groupForm:{name:'',description:'',member_ids:[]},groupInfo:null,groupInfoOpen:false,groupInfoLoading:false,groupEdit:{name:'',description:''},groupAddID:'',groupLeaving:false,
 get isGroup(){return this.active?.type==='GROUP';},
 get groupChats(){return this.chatPeople.filter(p=>p.conversation.type==='GROUP');},
 get groupSelectedPeople(){const selected=new Set(this.groupForm.member_ids.map(Number));return this.people.filter(person=>selected.has(person.id));},
 get groupCandidates(){const term=this.groupQuery.trim().toLocaleLowerCase('id-ID');if(!term)return [];const selected=new Set(this.groupForm.member_ids.map(Number));return this.people.filter(person=>!selected.has(person.id)&&(person.name+' '+person.employee_code).toLocaleLowerCase('id-ID').includes(term)).slice(0,20);},
 removeGroupSelection(id){this.groupForm.member_ids=this.groupForm.member_ids.filter(value=>Number(value)!==id);},
 get addGroupCandidates(){const members=new Set((this.groupInfo?.members||[]).map(p=>p.id));return this.people.filter(p=>!members.has(p.id));},
 get canManageGroup(){return ['OWNER','ADMIN'].includes(this.groupInfo?.my_role);},
 senderName(message){if(message.sender_id===this.uid)return 'Anda';return message.sender_name||this.people.find(p=>p.id===message.sender_id)?.name||this.groupInfo?.members.find(p=>p.id===message.sender_id)?.name||(this.isGroup?'Pengguna':this.active?.peer.name)||'Pengguna';},
 contactSubtitle(person){return person.conversation?.type==='GROUP'?(person.conversation.member_count+' anggota'):[person.department_name,person.job_title].filter(Boolean).join(' - ')||person.employee_code;},
 isActiveContact(person){return !!person.conversation&&this.active?.id===person.conversation.id;},
 openCreateGroup(){this.groupForm={name:'',description:'',member_ids:[]};this.groupQuery='';this.groupError='';this.groupModal=true;this.$nextTick(()=>this.$refs.groupName?.focus());},
 async createGroup(){
  if(this.groupBusy)return;
  if(this.groupForm.name.trim().length<2||!this.groupForm.member_ids.length){this.groupError='Isi nama grup dan pilih minimal satu anggota.';return;}
  this.groupBusy=true;this.groupError='';
  try{const response=await this.request('/api/v1/chat/groups',{method:'POST',body:JSON.stringify({...this.groupForm,member_ids:this.groupForm.member_ids.map(Number)})});this.groupModal=false;this.listMode='groups';this.query='';await this.refresh();const conversation=this.conversations.find(c=>c.id===response.data.id);if(conversation)await this.open(conversation);toast('success','Grup berhasil dibuat');}
  catch(e){this.groupError=e.message;this.error=e.message;}finally{this.groupBusy=false;}
 },
 async showGroupInfo(){
  if(!this.isGroup)return;const cid=this.active.id;this.groupError='';this.groupInfoOpen=true;this.groupInfoLoading=true;this.groupInfo=null;this.groupAddID='';
  try{const response=await this.request('/api/v1/chat/groups/'+cid);if(this.active?.id!==cid)return;this.groupInfo=response.data;this.groupEdit={name:response.data.name,description:response.data.description};}
  catch(e){this.groupError=e.message;}finally{this.groupInfoLoading=false;}
 },
 async groupAction(kind,target){
  if(this.groupBusy||!this.groupInfo)return;
  const cid=this.groupInfo.id;this.groupBusy=true;this.groupError='';
  try{await this.request('/api/v1/chat/groups/'+cid+(kind==='update'?'':'/'+kind),{method:kind==='update'?'PATCH':'POST',...(kind==='update'||target?{body:JSON.stringify(kind==='update'?this.groupEdit:{user_id:Number(target)})}:{})});this.groupAddID='';await this.handleGroupChange(cid);toast('success',kind==='update'?'Info grup diperbarui':kind==='add'?'Anggota ditambahkan':kind==='remove'?'Anggota dikeluarkan':'Anda keluar dari grup');}
  catch(e){this.groupError=e.message;this.error=e.message;}finally{this.groupBusy=false;this.groupLeaving=false;}
 },
 async removeGroupMember(member){const result=await Swal.fire({title:'Keluarkan anggota?',text:member.name+' akan dikeluarkan dari grup.',icon:'question',showCancelButton:true,confirmButtonText:'Keluarkan',cancelButtonText:'Batal',confirmButtonColor:'#ff7a00'});if(result.isConfirmed)await this.groupAction('remove',member.id);},
 async leaveGroup(){const result=await Swal.fire({title:'Keluar dari grup?',text:this.groupInfo?.my_role==='OWNER'?'Kepemilikan akan diteruskan ke anggota yang bergabung paling awal.':'Anda tidak akan menerima pesan baru dari grup ini.',icon:'question',showCancelButton:true,confirmButtonText:'Keluar',cancelButtonText:'Batal',confirmButtonColor:'#ff7a00'});if(result.isConfirmed){this.groupLeaving=true;await this.groupAction('leave');}},
 async handleGroupChange(cid){
  await this.refresh();window.chatNotifications?.syncUnread?.();
  if(this.active?.id!==cid)return;
  const updated=this.conversations.find(c=>c.id===cid);
  if(!updated){this.active=null;this.messages=[];this.saved=[];this.reply=null;this.groupInfoOpen=false;this.pending=this.pending.filter(p=>p.conversation_id!==cid);window.chatNotifications?.setActive(null);if(!this.groupLeaving)this.error='Anda tidak lagi menjadi anggota grup ini.';return;}
  this.active=updated;
  if(this.groupInfoOpen){const response=await this.request('/api/v1/chat/groups/'+cid);if(this.active?.id===cid){this.groupInfo=response.data;this.groupEdit={name:response.data.name,description:response.data.description};}}
 }
};
