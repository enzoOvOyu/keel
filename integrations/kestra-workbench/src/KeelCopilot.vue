<template>
  <section class="keel-copilot">
    <KsText tag="h3">{{ zh ? '流程 AI 助手' : 'Flow assistant' }}</KsText>
    <KsText type="secondary">{{ zh ? '使用平台配置的模型解释、生成和修复流程；保存与执行由你确认。' : 'Explain, draft and repair flows using your configured model. You control saving and execution.' }}</KsText>
    <KsInput v-model="prompt" type="textarea" :rows="5" :placeholder="zh ? '描述需要生成或调整的流程…' : 'Describe the flow or change you need…'" />
    <KsButton type="primary" :loading="pending" :disabled="!prompt.trim()" @click="ask">{{ zh ? '生成建议' : 'Generate suggestion' }}</KsButton>
    <KsAlert v-if="error" type="error" :title="error" :closable="false" />
    <KsMarkdown v-if="result" :content="result.explanation" />
    <template v-if="result?.yaml">
      <KsText>{{ result.valid ? (zh ? '流程校验通过' : 'Flow validation passed') : (zh ? '草稿需要修正' : 'Draft needs correction') }}</KsText>
      <pre>{{ result.yaml }}</pre>
      <KsAlert v-if="!result.valid" type="warning" :title="JSON.stringify(result.validation)" :closable="false" />
      <KsButton @click="openDraft">{{ zh ? '在编辑器中审阅' : 'Review in editor' }}</KsButton>
    </template>
  </section>
</template>
<script setup lang="ts">
import {ref,computed,watch} from 'vue'
import {useMiscStore} from '../src/override/stores/misc'
import type {components} from './keel-contracts'
import {useRouter,useRoute} from 'vue-router'
import {useFlowStore} from '../src/stores/flow'
import {useClient} from '@kestra-io/kestra-sdk'
const router=useRouter(),route=useRoute(),flow=useFlowStore()
const zh=computed(()=>(localStorage.getItem('keel.locale')||'zh-CN')!=='en-US')
const misc=useMiscStore()
const prompt=ref(''),pending=ref(false),error=ref('')
const result=ref<components['schemas']['FlowAssistantResponse']>()
watch(()=>misc.copilotPrompt,value=>{if(value)prompt.value=value},{immediate:true})
async function ask(){pending.value=true;error.value='';try{
 const {data}=await useClient().post('/api/v1/flows/assistant',{prompt:prompt.value,source:(route.name==='flows/create'||String(route.name).startsWith('flows/update'))?(flow.flowYaml||flow.flow?.source||''):''})
 result.value=data
}catch(e){error.value=e instanceof Error?e.message:String(e)}finally{pending.value=false}}
function openDraft(){router.push({name:'flows/create',params:route.params.tenant?{tenant:route.params.tenant}:{},query:{blueprintId:'keel-ai-draft',blueprintSourceYaml:result.value?.yaml}})}
</script>
<style scoped>
.keel-copilot {display:flex;flex-direction:column;gap:var(--ks-spacing-4);padding:var(--ks-spacing-4);height:100%;overflow:auto}
pre {white-space:pre-wrap;overflow-wrap:anywhere;font-size:inherit}
</style>
