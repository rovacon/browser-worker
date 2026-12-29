// Executed in an isolated world. On preview, all outbound requests are already blocked.
(payload => {
 const trim = (s,n=120) => String(s||'').replace(/\s+/g,' ').trim().slice(0,n);
 const visible = e => e.getClientRects().length>0 && getComputedStyle(e).visibility!=='hidden' && getComputedStyle(e).display!=='none' && e.getBoundingClientRect().right>0;
 const buttons = f => [...f.querySelectorAll('button,input[type=submit]')].filter(e=>e.type==='submit'&&visible(e)&&!e.disabled);
 function parse(f) {
   const list=[...f.elements].filter(e=>e.matches('input,select,textarea') && !e.disabled && !['submit','button','image','reset','hidden'].includes(e.type) && visible(e));
   const fields=list.map(e=>{
     const label=trim(e.labels?.[0]?.innerText || e.getAttribute('aria-label') || e.closest('label')?.innerText || e.placeholder || e.name || e.id);
     return {name:trim(e.name),label,type:e.type,required:!!(e.required||e.getAttribute('aria-required')==='true'||/\*/.test(label)),
       options:e.options?[...e.options].slice(0,30).map(o=>trim(o.text,80)):[]}
   });
   let action='',reason='';
   try {
     const dest=new URL(f.action||location.href);
     if(dest.origin===location.origin && dest.protocol==='https:' && !dest.username && !dest.password && !dest.search && !dest.hash) action=dest.href;
   } catch {}
   const b=buttons(f);
   const title=trim(f.getAttribute('aria-label')||f.querySelector('legend,h1,h2,h3')?.innerText||b[0]?.innerText||b[0]?.value);
   const special=/recaptcha|hcaptcha|turnstile|captcha|do not solicit|no solicitations|payment details|credit card number|bank account|social security|unsubscribe|support ticket|career|job application|newsletter|password|sign in|sign up|agree to|by submitting|consent to/i;
   if (b.length!==1 || b[0].name || b[0].hasAttribute('formaction') || b[0].hasAttribute('formmethod') || b[0].hasAttribute('onclick')) reason='自定义提交逻辑，需人工操作';
   else if (special.test(f.innerText+' '+title+' '+action) || f.querySelector('iframe,input[type=password],input[type=file],input[type=checkbox],input[type=radio],[class*=captcha],[class*=turnstile],[data-sitekey]') || document.querySelector('iframe[src*=captcha],script[src*=recaptcha],script[src*=turnstile]')) reason='涉及验证、授权或特殊用途，请人工处理';
   else if ([...f.elements].some(e=>e.name&&!e.disabled&&!list.includes(e))) reason='含隐藏或附加参数，请人工处理';
   else if (fields.some((x,i)=>!x.name||x.name!==list[i].name||!['text','tel','email','url','textarea','select-one','number'].includes(x.type)||/card.?number|ssn|password|bank.?account|tax.?id|routing.?number/i.test(x.name+' '+x.label))||new Set(fields.map(x=>x.name)).size!==fields.length) reason='字段无法安全匹配';
   else if(!fields.some(x=>/email|e-mail|phone|telephone|mobile|^tel /i.test(x.type+' '+x.label))) reason='未确认联系方式字段';
   const dynamic=!action || f.method!=='post'||f.enctype!=='application/x-www-form-urlencoded'||f.hasAttribute('onsubmit')||!f.getAttribute('action')||f.getAttribute('action')==='#';
   const meta={title,action,method:f.method,reason,dynamic,fields:fields.slice(0,45)};
   if(fields.length>45)meta.reason='字段过多';
   const score=fields.reduce((a,x)=>a+(/email|e-mail|phone|tel|message|comment|mobile/i.test(x.type+' '+x.label)?4:0),0)+Math.min(5,list.length);
   return {meta,list,f,score};
 }
 const forms=[...document.forms].map(parse).filter(x=>x.list.length>=2).sort((a,b)=>b.score-a.score);
 const chosen=forms[0];
 const answer={url:location.origin+location.pathname,title:trim(document.title),meta:chosen?.meta||null,
    extra:forms.slice(1,5).map(x=>x.meta.fields),blocked:false,issues:[],pairs:[]};
 if(!chosen)return answer;
 const {list,f,meta}=chosen;
 if(payload?.bounds){
    if(list.some(e=>!e.checkVisibility({checkOpacity:true,checkVisibilityCSS:true})))answer.issues.push('表单不可见，请人工复核');
    const rects=[...list,...buttons(f)].map(e=>e.getBoundingClientRect());
    const left=Math.max(0,Math.floor(scrollX+Math.min(...rects.map(r=>r.left))-36));
    const top=Math.max(0,Math.floor(scrollY+Math.min(...rects.map(r=>r.top))-80));
    const w=Math.ceil(scrollX+Math.max(...rects.map(r=>r.right))+36)-left;
    const h=Math.ceil(scrollY+Math.max(...rects.map(r=>r.bottom))+65)-top;
    if(w>0&&h>0&&w<=2400&&h<=6000)answer.clip={x:left,y:top,width:w,height:h,scale:Math.min(1,1200/w,2400/h)};
    return answer;
 }
 if(payload?.simulate){
    if(!meta.reason && meta.dynamic && f.checkValidity()) f.dispatchEvent(new Event('submit',{bubbles:true,cancelable:true}));
    return answer;
 }
 window.scrollTo({top:Math.max(0,scrollY+list[0].getBoundingClientRect().top-220),behavior:'instant'});
 if(!payload)return answer;
 const canonical=x=>JSON.stringify(x,(k,v)=>v&&typeof v==='object'&&!Array.isArray(v)?Object.fromEntries(Object.entries(v).sort(([a],[b])=>a.localeCompare(b))):v);
 if(canonical(meta)!==canonical(payload.meta)) {answer.issues.push('表单结构已变化');return answer}
 list.slice(0,45).forEach((e,i)=>{
    const x=meta.fields[i],v=payload.values[i]||'';
    if(!['text','tel','email','url','textarea','select-one','number'].includes(e.type)||e.readOnly){
       if(x.required||v)answer.issues.push('需人工填写 '+x.label);
       return;
    }
    if(e.type==='select-one'){
       const matches=[...e.options].filter(o=>!o.disabled&&trim(o.text,80)===v);
       if(v && matches.length===1)e.selectedIndex=matches[0].index;
       else if(v || x.required || e.value)answer.issues.push('请明确选择 '+x.label);
    } else {
       e.value=v;
       if(e.value!==v || (e.maxLength>0 && v.length>e.maxLength))answer.issues.push('格式不符 '+x.label);
    }
    if((x.required&&!v)||!e.validity.valid)answer.issues.push('缺失或无效 '+x.label);
    if(e.name&&v)answer.pairs.push([e.name,e.value]);
    if(v && meta.dynamic && !meta.reason)for(const name of ['input','change'])e.dispatchEvent(new Event(name,{bubbles:true}));
 });
 if(!payload.values.some((v,i)=>v&&/phone|tel\b|mobile|e-?mail/i.test(meta.fields[i].type+' '+meta.fields[i].label)))answer.issues.push('请填写电话或邮箱');
 return answer;
})
