<template>
  <AppLayout>
    <main class="book">
      <header class="toolbar">
        <div>
          <h1>定价管理</h1>
          <p>每百万 tokens · 北京时间 · {{ data ? '生效版本 V' + data.current.id + ' · ' + when(data.current.at) : '正在读取…' }}</p>
        </div>
        <div class="actions">
          <button class="btn btn-secondary" :disabled="busy" @click="refresh">刷新</button>
          <button class="btn btn-primary" :disabled="busy || !data" @click="newCard()">新增价卡</button>
        </div>
      </header>
      <p v-if="error" class="warn">{{ error }}</p>
      <div v-if="!data && busy" class="space-y-4 motion-safe:animate-pulse" aria-hidden="true">
        <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
          <div v-for="i in 4" :key="i" class="h-24 rounded-2xl bg-white/70 dark:bg-dark-800"></div>
        </div>
        <div class="rounded-2xl bg-white/60 p-5 dark:bg-dark-800">
          <div v-for="i in 6" :key="i" class="flex gap-6 py-4">
            <div class="h-3 w-1/4 rounded bg-slate-200/80 dark:bg-dark-700"></div>
            <div class="h-3 w-1/2 rounded bg-slate-200/70 dark:bg-dark-700"></div>
          </div>
        </div>
      </div>
      <template v-if="data">
        <div class="metrics">
          <button v-for="m in metrics" :key="m.name" @click="tab = m.tab">
            <span>{{ m.name }}</span><b>{{ m.value }}</b>
          </button>
        </div>
        <details v-if="data.risks.length" class="risk" open>
          <summary>有 {{ data.risks.length }} 项需要核查</summary>
          <p v-for="r in data.risks" :key="r">{{ r }}</p>
        </details>
        <nav>
          <button v-for="name in tabs" :key="name" :class="{ active: tab === name }" @click="tab = name">{{ name }}</button>
        </nav>
        <section class="panel">
          <div class="toolbar">
            <input v-if="tab !== '版本记录'" v-model.trim="query" type="search" class="input search" placeholder="搜索模型、别名、分组或账号" aria-label="查找价格" />
            <div v-if="tab === '基础价卡'" class="actions">
              <button class="btn btn-secondary" @click="open('保护范围')">币种保护</button>
              <button class="btn btn-secondary" :disabled="!selected.length" @click="open('批量调价')">批量调价 ({{ selected.length }})</button>
            </div>
            <button v-if="tab === '采购成本'" class="btn btn-primary" @click="editPurchase()">添加采购价</button>
            <button v-if="tab === '官网核价'" class="btn btn-secondary" :disabled="busy" @click="synchronize">{{ busy ? '同步中…' : '同步官网参考价' }}</button>
          </div>
          <template v-if="tab === '基础价卡'">
            <p>勾选多行可按比例调价。独立型号优先于系列继承，分组和渠道自定义价格仍优先。</p>
            <div class="scroll"><table>
              <thead><tr><th><input type="checkbox" aria-label="选中搜索结果" :checked="allSelected" @change="selectAll" /></th><th>基础型号与别名</th><th>币种</th><th v-for="k in fields" :key="k">{{ labels[k] }}</th><th>工作日高峰</th><th>操作</th></tr></thead>
              <tbody><tr v-for="c in cards" :key="c.model">
                <td><input v-model="selected" type="checkbox" :value="c.model" :aria-label="c.model" /></td>
                <td><strong>{{ c.model }}</strong> <span v-if="c.dates" class="pill">日期继承</span><small>{{ c.aliases?.join(' · ') }}</small></td>
                <td>{{ c.currency }}</td>
                <td v-for="k in fields" :key="k">{{ price(c.rates[k], c.currency) }}</td>
                <td>{{ c.peak ? c.factor + '×' : '—' }}<small>{{ c.peak }}</small></td>
                <td><button @click="editCard(c)">编辑</button></td>
              </tr></tbody>
            </table></div>
          </template>
          <template v-if="tab === '在售检查'">
            <p>按已配置的账号映射和分组预览当前基础档。媒体定价、通配映射及个人专属倍率以实际请求为准。</p>
            <div class="scroll"><table>
              <thead><tr><th>模型 / 上游</th><th>账号 / 分组</th><th>匹配来源</th><th>输入</th><th>输出</th><th>缓存命中</th><th>分组倍率</th><th>折后输入</th><th>状态</th></tr></thead>
              <tbody><tr v-for="(l,i) in data.lines.filter(matches)" :key="i">
                <td>{{ l.model }}<small v-if="l.upstream !== l.model">{{ l.upstream }}</small></td>
                <td>#{{ l.account }} {{ l.account_name }}<small>{{ l.group_name }}</small></td>
                <td>{{ sources[l.source] }}<small>{{ l.card }}</small></td>
                <td v-for="k in primary" :key="k">{{ price(l.rates?.[k], l.currency) }}</td>
                <td>{{ l.rate }}×</td><td>{{ price(l.rates ? l.rates.input * l.rate : undefined, l.currency) }}</td>
                <td><button v-if="l.issue" class="warn" @click="newCard(l.upstream || l.model)">{{ l.issue }} · 核价</button>
                  <span v-else>{{ l.rates ? '已匹配' : '单独核查' }}</span></td>
              </tr></tbody>
            </table></div>
          </template>
          <template v-if="tab === '官网核价'">
            <p>每日自动同步 DeepSeek、Kimi 和智谱人民币公开价。核准后才更新售价。同步失败保留上次结果，不改变结算。</p>
            <p v-if="!data.references.length">尚无参考价，请执行同步。</p>
            <div v-for="refItem in data.references" :key="refItem.provider" class="mt-4">
              <a :href="refItem.url" target="_blank" rel="noopener noreferrer">{{ refItem.provider }} ↗</a>
              · {{ when(refItem.fetched) }} <span v-if="refItem.failed" class="warn">最近同步失败</span>
              <div class="scroll"><table>
                <thead><tr><th>型号</th><th v-for="k in fields" :key="k">{{ labels[k] }}</th><th>本站输入 / 输出</th><th>审核</th></tr></thead>
                <tbody><tr v-for="[name,r] in Object.entries(refItem.rates).filter(matches)" :key="name">
                  <td>{{ name }}</td><td v-for="k in fields" :key="k">{{ price(r[k], 'CNY') }}</td>
                  <td>{{ price(byName(name)?.rates.input, byName(name)?.currency || '') }} / {{ price(byName(name)?.rates.output, byName(name)?.currency || '') }}</td>
                  <td><button v-if="changed(name,r)" :disabled="!!refItem.failed" @click="adopt(name,r)">审核变动</button><span v-else>一致</span></td>
                </tr></tbody>
              </table></div>
            </div>
          </template>
          <template v-if="tab === '采购成本'">
            <p>同币种下优先匹配上游型号，其次使用账号倍率。留空代表成本未知。采购价只影响新流水统计，不调整客户扣费或调度。</p>
            <div class="scroll"><table>
              <thead><tr><th>账号</th><th>上游型号</th><th>币种</th><th>采购基价</th><th>倍率</th><th>操作</th></tr></thead>
              <tbody><tr v-for="c in (data.current.config.costs || []).filter(matches)" :key="c.account + c.model">
                <td>{{ accountName(c.account) }}</td><td>{{ c.model || '账号默认' }}</td><td>{{ c.currency }}</td>
                <td>{{ c.rates ? fields.map(k => c.rates?.[k]).join(' / ') : '折前基价' }}</td><td>{{ c.factor }}×</td>
                <td><button @click="editPurchase(c)">修改</button> · <button @click="removeCost(c)">移除</button></td>
              </tr></tbody>
            </table></div>
            <p v-if="!data.current.config.costs?.length">尚未设置采购价，暂不估算毛利。</p>
          </template>
          <template v-if="tab === '今日毛利'">
            <p>按模型与账号汇总新版本开始记录的流水。仅对已知成本的余额请求计算毛利，订阅单列用量。不同币种不相加。</p>
            <div class="scroll"><table>
              <thead><tr><th>模型</th><th>账号</th><th>结算</th><th>请求 / 已知成本</th><th>计费额</th><th>已知采购成本</th><th>预计毛利</th><th>异常笔数</th></tr></thead>
              <tbody><tr v-for="(row,i) in rankings.filter(matches)" :key="i">
                <td>{{ row.model }}</td><td>{{ accountName(row.account) }}</td><td>{{ row.type ? '订阅' : '余额' }}</td>
                <td>{{ row.count }} / {{ row.known }}</td><td>{{ price(row.amount, row.currency) }}</td>
                <td>{{ row.known ? price(row.purchase,row.currency) : '未知' }}</td>
                <td :class="{warn: !row.type && row.covered < row.purchase}">{{ row.known && !row.type ? price(row.covered-row.purchase,row.currency) : '—' }}</td>
                <td>{{ row.issues }}</td>
              </tr></tbody>
            </table></div>
          </template>
          <template v-if="tab === '扣费明细'">
            <p>最近 24 小时内的最新 100 笔新流水。显示请求对应的生效版本与实际倍率。</p>
            <div class="scroll"><table>
              <thead><tr><th>时间</th><th>用户 / 分组</th><th>账号</th><th>计费模型 / 价卡</th><th>版本 / 来源</th><th>峰时 × 实际倍率</th><th>计费额</th><th>采购成本</th><th>异常</th></tr></thead>
              <tbody><tr v-for="r in data.recent.filter(matches)" :key="r.id">
                <td>{{ when(r.at) }}</td><td>#{{ r.user }} / #{{ r.group }}</td><td>#{{ r.account }}</td>
                <td>{{ r.quote.model }}<small>{{ r.quote.card }}</small></td>
                <td>V{{ r.quote.version }} · {{ sources[r.quote.source] }}</td><td>{{ r.quote.peak }} × {{ r.quote.rate }}</td>
                <td>{{ price(r.amount,r.quote.currency) }}</td><td>{{ price(r.quote.purchase,r.quote.currency) }}</td><td class="warn">{{ r.quote.issue }}</td>
              </tr></tbody>
            </table></div>
          </template>
          <template v-if="tab === '版本记录'">
            <p>回滚会创建新版本，恢复该版的全部价卡、保护范围和采购规则，不改历史扣款。</p>
            <div class="scroll"><table>
              <thead><tr><th>版本</th><th>发布时间</th><th>管理员</th><th>原因</th><th>操作</th></tr></thead>
              <tbody><tr v-for="v in data.history" :key="v.id">
                <td>V{{ v.id }}</td><td>{{ when(v.at) }}</td><td>{{ v.actor ? '#' + v.actor : '系统' }}</td><td>{{ v.reason }}</td>
                <td><button v-if="v.id !== data.current.id" :disabled="busy" @click="rollback(v.id)">回滚至此版</button><span v-else class="pill">当前生效</span></td>
              </tr></tbody>
            </table></div>
          </template>
        </section>
      </template>
      <dialog ref="modal" aria-labelledby="price-title" @close="mode = ''">
        <form v-if="mode && data" @submit.prevent="save">
          <h2 id="price-title">{{ mode }}</h2>
          <template v-if="isCard">
            <label>基础型号<input v-model.trim="draft.model" :disabled="!!original" class="input" required /></label>
            <label>别名，英文逗号或换行分隔<textarea v-model="aliases" class="input" rows="2"></textarea></label>
            <label class="check"><input v-model="draft.dates" type="checkbox" /> 同系列自动继承有效的 MMDD 和 YYYYMMDD 版本</label>
            <div class="pair"><label>币种<select v-model="draft.currency" class="input"><option>CNY</option><option>USD</option></select></label>
              <label class="check"><input v-model="draft.free" type="checkbox" /> 明确免费</label></div>
            <div class="pair"><label>工作日高峰<input v-model.trim="draft.peak" placeholder="09:00-12:00,14:00-18:00" class="input" /></label>
              <label>高峰倍率<input v-model.number="draft.factor" class="input" type="number" min="1" max="100" step="any" required /></label></div>
            <p v-if="original">原价 · {{ fields.map(k => original?.rates[k]).join(' / ') }}</p>
          </template>
          <template v-else-if="mode === '采购规则'">
            <label>账号<select v-model.number="buy.account" class="input" required><option v-for="[id,n] in accounts" :key="id" :value="id">#{{ id }} {{ n }}</option></select></label>
            <label>指定上游型号，留空表示该账号全部同币种型号<input v-model.trim="buy.model" class="input" /></label>
            <div class="pair">
              <label>采购币种<select v-model="buy.currency" class="input"><option>CNY</option><option>USD</option></select></label>
              <label>采购倍率<input v-model.number="buy.factor" class="input" type="number" min="0.000001" max="100" step="any" required /></label>
            </div>
            <label class="check"><input v-model="customCost" type="checkbox" /> 使用固定采购单价（需填写具体型号）</label>
          </template>
          <template v-else-if="mode === '批量调价'">
            <p>调整 {{ selected.length }} 张价卡的全部五项单价，继承的型号同时生效。</p>
            <p class="break-words">{{ selected.join('、') }}</p>
            <label>调价系数，例 1.1 表示上调 10%<input v-model.number="adjust" class="input" type="number" min="0.00001" max="100" step="any" required /></label>
          </template>
          <template v-else-if="mode === '保护范围'">
            <p>按前缀禁止未知型号回退美元价。新型号须有有效价卡才允许转发。</p>
            <label>人民币系列前缀，英文逗号分隔<textarea v-model="guard" class="input"></textarea></label>
          </template>
          <div v-if="(isCard && !draft.free) || (mode === '采购规则' && customCost)" class="pair">
            <label v-for="k in fields" :key="k">{{ labels[k] }} / 百万<input v-model.number="draft.rates[k]" type="number" step="any" class="input" :min="['input','output'].includes(k) ? 0.00000001 : 0" required /></label>
          </div>
          <label>变更原因<input v-model.trim="reason" maxlength="240" class="input" placeholder="例如 核准官网 12 月报价" required /></label>
          <label class="check"><input v-model="confirmed" type="checkbox" /> 已复核大幅降价、峰谷变更及币种风险</label>
          <p v-if="error" class="warn">{{ error }}</p>
          <div class="actions justify-end">
            <button type="button" class="btn btn-secondary" @click="modal?.close()">取消</button>
            <button type="submit" class="btn btn-primary" :disabled="busy">发布新版本</button>
          </div>
        </form>
      </dialog>
    </main>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { priceBook, type Card, type Overview, type Rates, type Purchase, price, sources } from '@/api/admin/priceBook'
import AppLayout from '@/components/layout/AppLayout.vue'
import { useAppStore } from '@/stores/app'

const store = useAppStore()
const tabs = ['基础价卡', '在售检查', '官网核价', '采购成本', '今日毛利', '扣费明细', '版本记录']
const tab = ref('基础价卡')
const labels = {input:'输入', output:'输出', read:'缓存命中', write:'写入 5m', hour:'写入 1h'}
const fields = Object.keys(labels) as (keyof Rates)[]
const primary = fields.slice(0,3)
const data = ref<Overview>()
const busy = ref(false)
const error = ref('')
const modal = ref<HTMLDialogElement>()
const mode = ref('')
const isCard = computed(() => ['编辑价卡','新增价卡','审核参考价'].includes(mode.value))
const query = ref('')
const selected = ref<string[]>([])
const confirmed = ref(false)
const reason = ref('')
const guard = ref('')
const aliases = ref('')
const adjust = ref(1)
const customCost = ref(false)
const buy = ref<Purchase>({account:0,currency:'CNY',model:'',factor:1})
const buyIndex = ref(-1)
const original = ref<Card>()
const zero = (): Rates => ({ input:0,output:0,read:0,write:0,hour:0 })
const empty = (model=''):Card => ({ model, aliases:[], dates:false,currency:'CNY',rates:zero(),peak:'',factor:1,free:false })
const draft = ref<Card>(empty())
const clone = <T,>(obj:T):T => JSON.parse(JSON.stringify(obj))
const matches = (row:unknown) => JSON.stringify(row).toLowerCase().includes(query.value.toLowerCase())
const cards = computed(() => data.value?.current.config.cards?.filter(matches) || [])
const byName = (name:string) => data.value?.current.config.cards?.find(c => c.model===name || c.aliases?.includes(name))
const changed = (name:string,r:Rates) => {
  const card = byName(name)
  return !card || card.currency !== 'CNY' || fields.some(k => Math.abs(r[k] - card.rates[k]) > 1e-8)
}
const allSelected = computed(() => !!cards.value.length && cards.value.every(c => selected.value.includes(c.model)))
function selectAll() {selected.value = allSelected.value ? [] : cards.value.map(c=>c.model)}
const accounts = computed(() => new Map((data.value?.lines || []).map(l=>[l.account,l.account_name])))
const accountName = (id:number) => '#' + id + ' ' + (accounts.value.get(id) || '')
const rankings = computed(() => [...(data.value?.stats || [])].sort((a,b)=> (a.covered-a.purchase)-(b.covered-b.purchase)))
const metrics = computed(() => {
  const stats = data.value?.stats || []
  const wallet = stats.filter(r => r.type===0 && r.currency==='CNY')
  const sum = (k:keyof Pick<typeof wallet[number],'amount'|'covered'|'purchase'|'known'>) => wallet.reduce((v,r)=>v+r[k],0)
  return [
    {name:'今日人民币余额计费',value:price(sum('amount'),'CNY'),tab:'今日毛利'},
    {name:'已知成本 · 余额请求',value:sum('known') ? price(sum('purchase'),'CNY') : '成本未知',tab:'采购成本'},
    {name:'已知部分预计毛利',value:sum('known') ? price(sum('covered')-sum('purchase'),'CNY') : '—',tab:'今日毛利'},
    {name:'待核查项目',value:String(data.value?.risks.length || 0),tab:'在售检查'}
  ]
})
const when = (d?:string) => d ? new Date(d).toLocaleString('zh-CN',{timeZone:'Asia/Shanghai',hour12:false}) : '尚未同步'
function message(e:unknown) {return (e as {message?:string})?.message || '操作未完成，请重试'}
async function refresh(){
  busy.value=true
  error.value=''
  try {
    data.value=await priceBook.load()
    selected.value=[]
  } catch(e){error.value=message(e)}finally{busy.value=false}
}
async function run(fn:()=>Promise<unknown>,done:string){
  if(busy.value)return
  busy.value=true
  error.value=''
  try{
    await fn()
    modal.value?.close()
    store.showSuccess(done)
    await refresh()
  }catch(e){error.value=message(e)}finally{busy.value=false}
}
function open(title:string){
  error.value=''
  reason.value=''
  confirmed.value=false
  adjust.value=1
  guard.value=data.value?.current.config.protected?.join(', ') || ''
  mode.value=title
  modal.value?.showModal()
}
function editCard(c:Card){
  original.value=c
  draft.value=clone(c)
  aliases.value=c.aliases?.join(', ') || ''
  open('编辑价卡')
}
function newCard(name=''){
  original.value=undefined
  aliases.value=''
  draft.value=empty(name.toLowerCase())
  open('新增价卡')
}
function adopt(model:string,r:Rates){
  const c=byName(model)
  if(c) editCard(c)
  else newCard(model)
  mode.value='审核参考价'
  draft.value.rates=clone(r)
  draft.value.currency='CNY'
  draft.value.free=false
  reason.value='核准官网参考价 '+model
}
function editPurchase(c?:Purchase){
  buyIndex.value=c ? data.value?.current.config.costs?.indexOf(c) ?? -1 : -1
  buy.value=c ? clone(c) : {account:accounts.value.keys().next().value || 0, model:'',currency:'CNY',factor:1}
  customCost.value=!!c?.rates
  draft.value=empty()
  draft.value.rates=c?.rates ? clone(c.rates) : zero()
  open('采购规则')
}
function removeCost(c:Purchase){
  if(!data.value||!window.confirm('移除该采购规则？历史流水将保留原成本。'))return
  const {id,config}=data.value.current
  const cfg={...config,costs:config.costs?.filter(p=>p!==c)||[]}
  void run(()=>priceBook.save(id,cfg,'移除账号采购规则 #'+c.account,false),'采购规则已移除')
}
const split = (s:string) => s.toLowerCase().split(/[,，\s]+/).filter(Boolean)
async function save(){
  if(!data.value)return
  const {id,config}=data.value.current
  const cfg=clone(config)
  cfg.cards ||= []
  if(isCard.value){
    const c=clone(draft.value)
    c.model=c.model.trim().toLowerCase()
    c.aliases=split(aliases.value)
    if(c.free)c.rates=zero()
    if(original.value)cfg.cards[cfg.cards.findIndex(p=>p.model===original.value?.model)]=c
    else cfg.cards.push(c)
  }else if(mode.value==='采购规则'){
    const p=clone(buy.value)
    p.model=p.model.toLowerCase()
    if(customCost.value)p.rates=clone(draft.value.rates)
    else delete p.rates
    cfg.costs ||= []
    if(buyIndex.value<0)cfg.costs.push(p)
    else cfg.costs[buyIndex.value]=p
  }else if(mode.value==='保护范围'){
    cfg.protected=split(guard.value)
  }else if(mode.value==='批量调价'){
    for(const c of cfg.cards.filter(x=>selected.value.includes(x.model))){
      for(const k of fields)c.rates[k]=Number((c.rates[k]*adjust.value).toFixed(8))
    }
  }
  await run(()=>priceBook.save(id,cfg,reason.value,confirmed.value),'新价卡已生效')
}
async function rollback(target:number){
  const id=data.value?.current.id
  if(id&&window.confirm('确认恢复 V'+target+' 的全部价卡和采购规则？只影响后续请求。')){
    await run(()=>priceBook.restore(id,target),'已恢复指定版本')
  }
}
async function synchronize(){await run(priceBook.sync,'同步检查完成，请核对各来源状态')}
watch(tab,()=>{query.value='';selected.value=[]})
onMounted(refresh)
</script>

<style scoped>
.book{max-width:100%;min-width:0;display:grid;grid-template-columns:minmax(0,1fr);gap:1.25rem;font-size:.875rem}
h1,h2{font-size:1.35rem;font-weight:700;letter-spacing:-.025em}
p,small,.metrics span{color:var(--text-secondary,#768499);line-height:1.6;font-size:.8rem}
small{display:block;max-width:21rem;white-space:normal;overflow-wrap:anywhere}
.toolbar,.actions,nav,.check{display:flex;align-items:center;flex-wrap:wrap;gap:.65rem}
.toolbar{justify-content:space-between}
.metrics{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:.9rem}
.metrics button,.panel,dialog{background:white;border:1px solid #e1e7ef;border-radius:1rem;text-align:left}
.metrics button{padding:1rem 1.25rem;display:grid;gap:.4rem}
.metrics button:hover{border-color:#6399e5}
.metrics b{font-size:1.28rem;font-variant-numeric:tabular-nums;overflow-wrap:anywhere}
nav{gap:1.4rem;border-bottom:1px solid #94a3b83d}
nav button{padding:.45rem 0 .8rem;border-bottom:2px solid transparent}
nav .active{color:#2563eb;border-color:currentColor;font-weight:600}
.panel{padding:1.2rem;min-width:0}
.panel>.toolbar{margin-bottom:.85rem}
.search{width:min(100%,23rem)}
.scroll{overflow-x:auto;margin-top:.6rem;max-height:65vh}
table{width:100%;text-align:left;font-size:.8125rem;white-space:nowrap;font-variant-numeric:tabular-nums}
td,th{padding:.85rem .75rem;border-bottom:1px solid #94a3b82e}
th{position:sticky;top:0;background:#f4f7fb;color:#64748b;font-size:.75rem}
tr:hover{background:#94a3b80d}
td button,a{font-weight:600;color:#3678e0}
button:disabled{opacity:.55}
.pill{display:inline-block;padding:.08rem .38rem;font-size:.7rem;border-radius:.5rem;background:#0d94881a;color:#0d9488}
.warn,.risk,.risk p{color:#b45309}
.risk{background:#f59e0b12;padding:.85rem 1rem;border-radius:.7rem;max-height:12rem;overflow:auto}
summary{cursor:pointer;font-weight:600}
dialog{width:min(34rem,94vw);max-height:90dvh;color:inherit;margin:auto;padding:1.4rem}
dialog::backdrop{background:#0f172a66;backdrop-filter:blur(2px)}
form,label{display:grid;gap:.9rem;min-width:0}
label{gap:.35rem;font-size:.8rem}
.pair{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:.7rem}
.check{display:flex;align-self:center}
:global(.dark) .metrics button,:global(.dark) .panel,:global(.dark) dialog,:global(.dark) th{background:#152032;border-color:#334155;color:#dbeafe}
:global(.dark) .risk,:global(.dark) .warn,:global(.dark) .risk p{color:#fbbf24}
@media(max-width:760px){.metrics{grid-template-columns:1fr 1fr;gap:.5rem}.metrics button,.panel{padding:.75rem}.metrics b{font-size:1rem}nav{gap:.65rem}.book{gap:1rem}nav button{padding:.3rem 0}.toolbar{align-items:flex-start}}
</style>
