"use strict";
function resetAIImage(){aiBaselines.delete("image");$("ai-image-form").replaceChildren();$("ai-image-form").hidden=true;}
function renderAIImage(value){
 const form=$("ai-image-form");form.replaceChildren();form.hidden=false;
 const fields=document.createElement("fieldset"),heading=document.createElement("h2"),note=document.createElement("p");
 heading.textContent="AI画图 · 独立配置";note.className="field-help";note.textContent="本页仅设置“AI画图”，所有使用该命令的会话共用配置。地址须为完整图片生成端点。使用“本地画图”无需修改地址或清除密钥。保存前自动备份，插件开关保持不变。";fields.append(heading,note);
 const label=document.createElement("label"),mode=document.createElement("select");mode.id="ai-image-mode";label.htmlFor=mode.id;label.textContent="接口类型";
 for(const [v,t] of [["openai","OpenAI / 本地兼容接口"],["siliconflow","硅基流动兼容接口"]]){const option=document.createElement("option");option.value=v;option.textContent=t;mode.append(option);}mode.value=value.mode;fields.append(label,mode);
 const url=aiInput(fields,"image-url","图片生成接口地址","url",value.url);url.required=true;url.maxLength=2048;url.placeholder="https://api.openai.com/v1/images/generations";
 const model=aiInput(fields,"image-model","画图模型名","text",value.model);model.required=true;model.placeholder="填写服务提供的模型ID";
 const selectField=(id,title,options,current)=>{const l=document.createElement("label"),select=document.createElement("select");select.id=id;l.htmlFor=id;l.textContent=title;for(const [v,t] of options){const o=document.createElement("option");o.value=v;o.textContent=t;select.append(o);}select.value=current;fields.append(l,select);return select;};
 const quality=selectField("ai-image-quality","画图质量（OpenAI模式）",[["low","低"],["medium","中等"],["high","高"],["xhigh","超高 · 2.5/2.6"],["max","最高 · 2.5/2.6"],["auto","自动 · 按最高档预留"]],value.quality||"medium");
 const complexity=selectField("ai-image-complexity","规划复杂度（2.6，与画质独立）",[["","沿用模型默认（2.6 为 high）"],["low","低：局部改动"],["medium","中：均衡"],["high","高：复杂排版/关系"]],value.options?.complexity||"");
 const sizeChoices=[["1024x1024","1024×1024 · 正方形"],["1536x1024","1536×1024 · 横图"],["1024x1536","1024×1536 · 竖图"],["2048x2048","2K · 2048×2048"],["2048x1152","2K横图 · 2048×1152"],["1152x2048","2K竖图 · 1152×2048"],["2560x1440","2560×1440 · 横图"],["3840x2160","4K横图 · 3840×2160（实验性）"],["2160x3840","4K竖图 · 2160×3840（实验性）"],["2880x2880","最大方图 · 2880×2880（实验性）"],["auto","自动 · 按最大像素预留"],["custom","自定义尺寸"]];
 const savedSize=value.size||"1024x1024";const size=selectField("ai-image-size","默认分辨率",sizeChoices,sizeChoices.some(([v])=>v===savedSize)?savedSize:"custom");
 const customSize=aiInput(fields,"image-size-custom","自定义尺寸（宽x高，如1920x1088）","text",savedSize);customSize.maxLength=11;
 const defaults={referenceReserveUSD:"0.25",background:"auto",format:"png",compression:100,count:1,moderation:"auto",stream:false,partialImages:0,safetyIdentifier:"",proxyURL:"",timeoutSeconds:300};const optionValue={...defaults,...value.options};
 const background=selectField("ai-image-background","背景",[["auto","自动"],["opaque","不透明"],["transparent","透明（PNG/WebP）"]],optionValue.background);
 const format=selectField("ai-image-format","输出格式",[["png","PNG"],["jpeg","JPEG"],["webp","WebP"],["gif","GIF动图 · 2.6"]],optionValue.format);
 const frames=aiInput(fields,"image-frame-count","GIF 帧数（2–16，默认 9）","number",optionValue.frameCount||9,2,16);
 const duration=aiInput(fields,"image-frame-duration","GIF 每帧毫秒（20–2000，按 10 毫秒取整）","number",optionValue.frameDurationMS||200,20,2000);
 const compression=aiInput(fields,"image-compression","压缩质量（0–100，仅JPEG/WebP）","number",optionValue.compression,0,100);
 const referenceReserve=aiInput(fields,"image-reference-reserve","每张参考图额外预算预留（美元，非固定收费）","number",optionValue.referenceReserveUSD,0.01,100);referenceReserve.step="0.01";
 const referenceHelp=document.createElement("p");referenceHelp.className="field-help";referenceHelp.textContent="静态画图支持在同一条 QQ 消息中附图并发送 AI画图 指令，使用图片编辑接口。官方图片输入另收费，默认每张参考图额外预留$0.25×输出张数；这是可调整预算额度，不是官方每张报价。没附图不增加此项。";fields.append(referenceHelp);
 const count=aiInput(fields,"image-count","每次生成份数（1–10，按份预留预算）","number",optionValue.count,1,10);
 const moderation=selectField("ai-image-moderation","内容审核级别",[["auto","标准自动审核"],["low","较宽松（仍有内容限制）"]],optionValue.moderation);
 const stream=aiInput(fields,"image-stream","流式生成","checkbox",optionValue.stream);
 const partial=aiInput(fields,"image-partial","流式预览图数量（0–3，会额外占用预算）","number",optionValue.partialImages,0,3);
 const identifier=aiInput(fields,"image-safety-id","安全标识（可选匿名标识，勿填密钥或个人信息）","text",optionValue.safetyIdentifier);identifier.maxLength=128;
 const proxy=aiInput(fields,"image-proxy","画图专用代理（留空沿用服务进程环境）","text",optionValue.proxyURL);proxy.maxLength=2048;proxy.placeholder="http://127.0.0.1:7897";
 const timeout=aiInput(fields,"image-timeout","等待上限（秒，30–1200）","number",optionValue.timeoutSeconds,30,1200);
 const optionsHelp=document.createElement("p");optionsHelp.className="field-help";optionsHelp.textContent="静态图新模型尺寸：两边为16的倍数、最大边3840、总像素655360–8294400、长宽比不超过3:1。超过2560×1440总像素为实验性；4K不是4096×4096。旧模型仅支持标准尺寸。auto预留最高质量/最大像素，实际等待和画面由模型决定。PNG忽略压缩率；透明背景仅支持 PNG 和 WebP。";fields.append(optionsHelp);
 const budget=aiInput(fields,"image-budget","每月画图预算（美元，0表示停止生成）","number",value.monthlyBudgetUSD??"100",0,100000);budget.step="0.000001";
 const custom=aiInput(fields,"image-custom-cost","兼容/本地服务每张最高总价（美元；未知留空，免费填0）","number",value.customCostUSD??"",0,10000);custom.step="0.000001";custom.required=false;
 const usage=document.createElement("p");usage.id="ai-image-budget-status";usage.className="field-help";
 fields.append(usage);showImageBudget(fields,value.budget);
 const priceNote=document.createElement("p");priceNote.id="ai-image-pricing-status";priceNote.className="field-help";priceNote.textContent=value.pricingNote||"OpenAI官方价格自动估算；其他接口需明确单次总价。";fields.append(priceNote);
 const help=document.createElement("p");help.className="field-help";
 help.textContent="先预留再请求。自然月模式在北京时间每月 1 日使用新预算，实际额度模式到期后需重新确认。成功且用量可核实时按本地费率计算。2.6 的 low、medium、auto 暂时保留预留，失败、超时、用量缺失或不一致也保留预留。未知价格停止调用。兼容接口请核实每张最高总价。";
 fields.append(help);
 const prices=document.createElement("details"),summary=document.createElement("summary"),table=document.createElement("table");summary.textContent="本地输出估价（1024×1024，每张美元）";
 for(const row of [["模型","低","中","高"],["gpt-image-1-mini（历史估价）","0.005","0.011","0.036"],["gpt-image-1.5（历史估价）","0.009","0.034","0.133"],["gpt-image-2","0.00588","0.05268","0.21072"],["2.5 Flare（估价）","0.00588","0.01317","0.05268"],["2.5 Sunburst（估价）","0.00588","0.01317","0.05268"],["2.6 Flare / Sunburst（估价）","0.02472","0.04347","0.05268"]]){const tr=document.createElement("tr");for(const text of row){const td=document.createElement(table.children.length?"td":"th");td.textContent=text;tr.append(td);}table.append(tr);}
 const priceHelp=document.createElement("p");priceHelp.className="field-help";priceHelp.textContent="仅作预算参考。2.5 中等方图按 439 个输出 Token 估算，2.6 的低、中档分别使用 4.2、3.3 倍系数。按用量结算时，每百万 Token 的文字输入、图片输入、图片输出分别按 5、8、30 美元计算。最终费用以服务商账单为准。";
 const priceLink=document.createElement("a");priceLink.href="https://developers.openai.com/api/docs/guides/image-generation#calculating-costs";priceLink.textContent="OpenAI官方价格与计算说明";priceLink.target="_blank";priceLink.rel="noopener noreferrer";const priceScroll=document.createElement("div");priceScroll.className="table-scroll";priceScroll.style.overflowX="auto";priceScroll.append(table);prices.append(summary,priceScroll,priceHelp,priceLink);fields.append(prices);
 const gifOption=format.querySelector('option[value="gif"]');
 const transparent=background.querySelector('option[value="transparent"]');
 const stillHelp=optionsHelp.textContent;
 const updateCustom=()=>{
  const image26=mode.value==="openai"&&/^gpt-image-2[.]6-(sunburst|flare)$/.test(model.value.trim());
  complexity.disabled=!image26;
  if(!image26)complexity.value="";
  customSize.disabled=size.value!=="custom";
  const gif=format.value==="gif";
  gifOption.disabled=!image26;
  format.setCustomValidity(gif&&!image26?"GIF 需要 OpenAI 类型的 GPT Image 2.6 模型，请切换模型或改用静态格式。":"");
  for(const input of [frames,duration]){
   input.hidden=input.disabled=!gif;
   input.previousElementSibling.hidden=!gif;
  }
  transparent.disabled=gif;
  stream.disabled=gif;
  if(gif){
   if(background.value==="transparent")background.value="auto";
   stream.checked=false;
   compression.value="100";
  }
  compression.disabled=format.value==="png"||gif;
  partial.disabled=!stream.checked;
  if(!stream.checked)partial.value="0";
  custom.disabled=url.value.trim()==="https://api.openai.com/v1/images/generations"&&mode.value==="openai";
  quality.disabled=mode.value!=="openai";
  optionsHelp.textContent=gif
   ?"GIF 仅支持 2.6 纯文字生成，官方模型需开通 GIF 权限。建议用 auto。指定单帧宽高须为 16 的倍数，宽 × 高 × 帧数 × 份数最多 8,294,400 像素。官方接口按帧估算，兼容接口请核实整份动图最高总价。无法使用附图、引用、透明背景、流式预览或自定义压缩。"
   :stillHelp;
 };
 model.addEventListener("input",updateCustom);
 url.addEventListener("input",updateCustom);
 for(const select of [mode,size,stream])select.addEventListener("change",updateCustom);
 format.addEventListener("change",()=>{
  if(format.value==="gif"){
   size.value="auto";
  }else if(!frames.disabled&&size.value==="custom"){
   // Small GIF canvases may be below the still-image minimum.
   const [width,height]=customSize.value.trim().split(/[xX×]/).map(Number);
   if(width*height<655360)size.value="auto";
  }
  updateCustom();
 });
 updateCustom();
 const keyLabel=document.createElement("label"),action=document.createElement("select"),key=document.createElement("input"),clear=document.createElement("label"),confirm=document.createElement("input"),status=document.createElement("p");
 action.id="ai-image-key-action";keyLabel.htmlFor=action.id;keyLabel.textContent="画图密钥";
 for(const [v,t] of [["keep","保留当前密钥"],["replace","替换为新密钥"],["clear","清除密钥"]]){const option=document.createElement("option");option.value=v;option.textContent=t;action.append(option);}
 key.id="ai-image-key";key.type="password";key.autocomplete="new-password";key.maxLength=4096;key.disabled=true;key.setAttribute("aria-label","画图新密钥");
 confirm.id="ai-image-key-clear";confirm.type="checkbox";clear.className="check-label";clear.hidden=true;clear.append(confirm,document.createTextNode("确认清除画图密钥"));
 status.className="field-help";status.textContent=value.keyConfigured?"画图密钥已设置，当前值不显示。":"画图密钥未设置，不借用聊天密钥。";
 action.addEventListener("change",()=>{key.disabled=action.value!=="replace";key.required=action.value==="replace";if(action.value!=="replace")key.value="";clear.hidden=action.value!=="clear";confirm.checked=false;});
 fields.append(keyLabel,action,status,key,clear);
 const save=document.createElement("button"),discard=document.createElement("button");save.type="submit";save.className="primary";save.textContent="备份并保存画图配置";discard.type="button";discard.className="secondary";discard.dataset.aiDiscard="image";discard.textContent="放弃此表单更改";discard.onclick=()=>discardAIForm("image");fields.append(save,discard);form.append(fields);
 rememberAIForm("image",form);aiBaselines.get("image").image=structuredClone(value);
 form.onsubmit=async event=>{
  event.preventDefault();if(!authenticated||aiBusy)return;
  const animation=format.value==="gif"?{frameCount:Number(frames.value),frameDurationMS:Number(duration.value)}:{};
  const body={revision:value.revision,mode:mode.value,url:url.value.trim(),model:model.value.trim(),quality:quality.value,size:size.value==="custom"?customSize.value.trim():size.value,options:{...animation,...(complexity.value?{complexity:complexity.value}:{}),referenceReserveUSD:referenceReserve.value,background:background.value,format:format.value,compression:Number(compression.value),count:Number(count.value),moderation:moderation.value,stream:stream.checked,partialImages:stream.checked?Number(partial.value):0,safetyIdentifier:identifier.value,proxyURL:proxy.value.trim(),timeoutSeconds:Number(timeout.value)},...(budget.disabled?{}:{monthlyBudgetUSD:budget.value}),customCostUSD:custom.disabled?"":custom.value,key:{action:action.value}};
  if(action.value==="replace")body.key.value=key.value;
  if(action.value==="clear"){if(!confirm.checked){showError("ai-error",new Error("请确认清除画图密钥。"));return;}body.key.confirm=true;}
  const generation=aiGeneration;aiBusyState(true);$("ai-error").hidden=true;
  try{const saved=await api("/api/ai-image",body);if(generation!==aiGeneration||!authenticated)return;renderAIImage(saved);$("ai-status").textContent="画图配置已备份并保存，下一次画图生效；本次未调用模型。";}
  catch(error){if(generation===aiGeneration&&authenticated)showError("ai-error",error);}
  finally{if(generation===aiGeneration)aiBusyState(false);}
 };
}
async function loadAIImage(){
 if(!authenticated||aiBusy)return;
 if(aiDrafts().includes("image")&&!window.confirm("重新读取将放弃画图表单未保存的更改，是否继续？"))return;
 const generation=aiGeneration;aiBusyState(true);$("ai-error").hidden=true;
 try{const value=await api("/api/ai-image");if(generation!==aiGeneration||!authenticated)return;renderAIImage(value);}
 catch(error){if(generation===aiGeneration&&authenticated)showError("ai-error",error);}
 finally{if(generation===aiGeneration)aiBusyState(false);}
}
$("ai-image-load").addEventListener("click",loadAIImage);

function resetImageCosts(){aiBaselines.delete("costs");const form=$("ai-cost-form");if(form){form.replaceChildren();form.hidden=true;}}
function renderImageCosts(value){
 const form=$("ai-cost-form");form.replaceChildren();form.hidden=false;
 const fields=document.createElement("fieldset"),h=document.createElement("h2"),note=document.createElement("p");h.textContent="OpenAI费用查询 · 独立凭据";note.textContent="按UTC日期查询GPT Image费用，结束日期不包含在内，最多31天。结果是服务商汇总，不是单张图片账单，不重复扣减本地预算。Admin Key不会用于生成图片，也不会发送到自定义接口。";fields.append(h,note);
 const project=aiInput(fields,"cost-project","项目ID（必填，proj_…）","text",value.projectID||"");project.required=true;project.maxLength=200;
 const apiKey=aiInput(fields,"cost-api-id","绘图API Key ID（可选，不是密钥值）","text",value.apiKeyID||"");apiKey.maxLength=200;
 const proxy=aiInput(fields,"cost-proxy","费用查询代理（可选）","text",value.proxyURL||"");proxy.placeholder="http://127.0.0.1:7897";
 const key=aiInput(fields,"cost-key","Admin API Key（留空保留，当前值不显示）","password","");key.autocomplete="new-password";key.maxLength=4096;
 const clear=aiInput(fields,"cost-clear","确认清除已保存Admin Key","checkbox",false);
 const status=document.createElement("p");status.textContent=value.keyConfigured?"费用查询密钥已配置。":"尚未配置费用查询密钥。";fields.append(status);
 const save=document.createElement("button");save.type="submit";save.textContent="备份并保存费用配置";fields.append(save);
 const report=value.report;const today=new Date().toISOString().slice(0,10);
 const start=aiInput(fields,"cost-start","开始日期（UTC）","date",report?.start||today.slice(0,8)+"01");
 const end=aiInput(fields,"cost-end","结束日期（UTC，不包含）","date",report?.end||new Date(Date.now()+86400000).toISOString().slice(0,10));
 const query=document.createElement("button");query.type="button";query.className="secondary";query.textContent="查询服务商费用";fields.append(query);
 const result=document.createElement("p");result.id="ai-cost-result";result.textContent=report?`${report.start} 至 ${report.end}（UTC，结束不含）· GPT Image服务商费用 $${report.totalUSD} · 查询时间 ${report.queriedAt}。项目 ${report.projectID}；API Key ID：${report.apiKeyID||"该项目全部"}。该金额未加入本地预算。`:"尚未查询账单；无结果不代表消费为零。";fields.append(result);
 if(report){const table=document.createElement("table");for(const row of [["UTC日期","费用项目","数量","单位","美元"],...report.rows.map(r=>[r.date||"—",r.item,r.quantity??"未知",r.unit||"未知",r.amountUSD])]){const tr=document.createElement("tr");for(const cell of row){const td=document.createElement(table.children.length?"td":"th");td.textContent=String(cell);tr.append(td);}table.append(tr);}const scroll=document.createElement("div");scroll.style.overflowX="auto";scroll.append(table);fields.append(scroll);}
 form.append(fields);rememberAIForm("costs",form);aiBaselines.get("costs").costs=value;form.oninput=renderAIDrafts;form.onchange=renderAIDrafts;
 const run=async(path,body)=>{if(!authenticated||aiBusy)return;const gen=aiGeneration;aiBusyState(true);$("ai-error").hidden=true;try{const saved=await api(path,body);if(gen===aiGeneration&&authenticated){renderImageCosts(saved);$("ai-status").textContent=path.endsWith("query")?"费用查询完成，未调用绘图模型。":"费用查询配置已保存。";}}catch(e){if(gen===aiGeneration&&authenticated)showError("ai-error",e);}finally{if(gen===aiGeneration)aiBusyState(false);}};
 form.onsubmit=e=>{e.preventDefault();if(clear.checked&&key.value){showError("ai-error",new Error("清除密钥时请留空新密钥"));return;}run("/api/ai-image-costs",{revision:value.revision,projectID:project.value.trim(),apiKeyID:apiKey.value.trim(),proxyURL:proxy.value.trim(),key:clear.checked?{action:"clear",confirm:true}:key.value?{action:"replace",value:key.value}:{action:"keep"}});};
 query.onclick=()=>{if(project.value.trim()!==value.projectID||apiKey.value.trim()!==value.apiKeyID||proxy.value.trim()!==value.proxyURL||key.value||clear.checked){showError("ai-error",new Error("请先保存费用查询配置"));return;}run("/api/ai-image-costs/query",{revision:value.revision,start:start.value,end:end.value});};
}
$("ai-cost-load")?.addEventListener("click",async()=>{if(!authenticated||aiBusy)return;if(aiDrafts().includes("costs")&&!window.confirm("重新读取将放弃未保存的费用查询配置，继续？"))return;const gen=aiGeneration;aiBusyState(true);try{const value=await api("/api/ai-image-costs");if(gen===aiGeneration&&authenticated)renderImageCosts(value);}catch(e){if(gen===aiGeneration&&authenticated)showError("ai-error",e);}finally{if(gen===aiGeneration)aiBusyState(false);}});

function showImageBudget(form, ledger) {
 const budget=form.querySelector("#ai-field-image-budget");
 const usage=form.querySelector("#ai-image-budget-status");
 const credit=ledger?.credit;
 budget.disabled=!!credit?.enabled;
 if(credit?.enabled){
  form.querySelector('label[for="ai-field-image-budget"]').textContent="原自然月预算（已停用）";
  usage.textContent=`按确认额度控制 · 最近确认 $${credit.confirmedUSD} · 可用 $${credit.remainingUSD} · 已计入 $${credit.occupiedUSD}（含处理中或未确认 $${credit.pendingUSD||"0.000000"}） · 到期 ${credit.expiresAt}。`+
   (credit.expired?"已到期，等待确认新额度。":credit.remainingUSD==="0.000000"?"额度已用完，已停止生成。":"不按自然月恢复。");
  return;
 }
 if(!ledger){usage.textContent="读取后显示本月预算。";return;}
 const measured=ledger.usageRequests?`按用量计价 $${ledger.usageCostUSD}（${ledger.usageRequests} 次）`:"暂无按用量结算的请求";
 usage.textContent=`${ledger.month}（北京时间）· 预算占用 $${ledger.chargedUSD} · 剩余 $${ledger.remainingUSD} · ${measured} · 已登记 ${ledger.requests} 次 · 未确认或处理中 $${ledger.uncertainUSD}。${ledger.stopped?"已停止生成。":"余额不足单次预留时也会停止。"}`;
}

function resetImageCredit(){
 aiBaselines.delete("credit");
 const form=$("ai-credit-form");
 if(form){form.replaceChildren();form.hidden=true;}
}

function renderImageCredit(value){
 const form=$("ai-credit-form");
 form.replaceChildren();form.hidden=false;
 const fields=document.createElement("fieldset"),heading=document.createElement("h2"),note=document.createElement("p");
 heading.textContent="实际账户额度 · 确认平台余额";
 note.className="field-help";
 note.textContent=value.enabled?
  `当前可用 $${value.remainingUSD} · 最近确认 $${value.confirmedUSD} · 到期 ${value.expiresAt} · 组织累计费用基准 $${value.providerBaselineUSD} · 已采纳累计费用 $${value.providerTotalUSD}。${value.expired?"已到期，请先确认新额度到账。":""}`:
  "当前使用北京时间自然月预算。确认后改用实际账户额度，所有画图会话共用，跨月不自动恢复。";
 fields.append(heading,note);
 // Reflect confirmations immediately, without replacing unrelated drafts or secret inputs.
 const image=aiBaselines.get("image");
 if(image && value.enabled){
  image.image.budget={...image.image.budget,credit:value};
  showImageBudget(image.form,image.image.budget);
 }
 const help=document.createElement("p");
 help.className="field-help";
 help.textContent="每次确认都会建立新的额度基准。请核对平台当前剩余余额及同一组织从起始日算起的全部费用。项目绘图费用只包含部分消费，不能作为组织基准。";
 fields.append(help);
 const balance=aiInput(fields,"credit-balance","平台当前剩余余额（美元）","number","",0,100000);
 balance.step="0.000001";
 const expiry=aiInput(fields,"credit-expiry","未来一年内的到期时间（含时区）","text",value.expiresAt||"");
 expiry.placeholder="YYYY-MM-DDT00:00:00+08:00";expiry.required=true;
 const start=aiInput(fields,"credit-start","组织累计费用起始日期（UTC）","date",value.providerStartUTC||"");
 start.required=true;
 const total=aiInput(fields,"credit-baseline","本次确认时的组织累计费用（美元）","number","",0,100000);
 total.step="0.000001";
 const confirm=aiInput(fields,"credit-confirm","已核对平台剩余余额、到期时间及同一组织的费用基准，确认替换当前额度基准","checkbox",false);
 confirm.required=true;
 const save=document.createElement("button"),discard=document.createElement("button");
 save.type="submit";save.className="primary";save.textContent="确认并使用实际额度";
 discard.type="button";discard.className="secondary";discard.dataset.aiDiscard="credit";discard.textContent="放弃此表单更改";
 discard.onclick=()=>discardAIForm("credit");
 fields.append(save,discard);form.append(fields);
 rememberAIForm("credit",form);aiBaselines.get("credit").credit=value;
 form.oninput=renderAIDrafts;form.onchange=renderAIDrafts;
 form.onsubmit=async event=>{
  event.preventDefault();
  if(!authenticated||aiBusy||!confirm.checked)return;
  const generation=aiGeneration;
  aiBusyState(true);$("ai-error").hidden=true;
  try{
   const result=await api("/api/ai-image-credit",{
    revision:value.revision,balanceUSD:balance.value,expiresAt:expiry.value.trim(),
    providerStartUTC:start.value,providerBaselineUSD:total.value,confirm:true
   });
   if(generation!==aiGeneration||!authenticated)return;
   renderImageCredit(result);
   $("ai-status").textContent="已确认实际额度，下一次画图按新额度检查。";
  }catch(error){
   if(generation===aiGeneration&&authenticated)showError("ai-error",error);
  }finally{if(generation===aiGeneration)aiBusyState(false);}
 };
}
$("ai-credit-load")?.addEventListener("click",async()=>{
 if(!authenticated||aiBusy)return;
 if(aiDrafts().includes("credit")&&!window.confirm("重新读取将放弃额度表单未保存的更改，继续？"))return;
 const generation=aiGeneration;
 aiBusyState(true);$("ai-error").hidden=true;
 try{
  const value=await api("/api/ai-image-credit");
  if(generation===aiGeneration&&authenticated)renderImageCredit(value);
 }catch(error){
  if(generation===aiGeneration&&authenticated)showError("ai-error",error);
 }finally{if(generation===aiGeneration)aiBusyState(false);}
});
