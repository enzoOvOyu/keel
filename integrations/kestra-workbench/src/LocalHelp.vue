<template><section class="local-help"><KsText tag="h3">{{ zh ? '工作台帮助' : 'Workbench help' }}</KsText><KsInput v-model="query" :placeholder="zh ? '搜索本地帮助' : 'Search local help'"/><KsMarkdown v-for="item in visible" :key="item.title" :content="'## '+item.title+'\n'+item.text"/></section></template>
<script setup lang="ts">
import {computed,ref} from 'vue'
const query=ref(''),zh=computed(()=>(localStorage.getItem('keel.locale')||'zh-CN')!=='en-US')
const items=computed(()=>zh.value?[
 {title:'编写与检查流程',text:'在 Flow Code 中编辑 YAML 或脚本。No-code 提供结构化任务编辑，Topology 展示任务依赖。点击任务类型可查看当前运行环境提供的插件属性和说明。校验成功后由你明确保存，修订记录保留历史版本。'},
 {title:'执行与日志',text:'Execute 使用当前流程启动执行。执行页面提供 Gantt、任务状态、输入输出和日志。工作台的运行日志支持筛选；工程任务的执行记录还保留 Keel 项目、目标资产及固定流程版本。流程成功不等于业务验收通过。'},
 {title:'AI 与项目范围',text:'AI Provider 中的 Flows 接入配置决定助手所用模型。助手只生成建议与草稿，使用“在编辑器中审阅”后按原流程保存和执行。所有请求由 Keel 检查当前项目权限；切换项目不会改变账号登录会话。社区模板来自固定版本的本地资源，不会在浏览时访问厂商网站。'}
]:[
 {title:'Author and validate',text:'Edit YAML and scripts in Flow Code. No-code edits structured tasks; Topology shows dependencies. Select a task type for installed plugin properties and documentation. Save explicitly after validation; revisions retain history.'},
 {title:'Executions and logs',text:'Execute launches the selected flow. Execution details include Gantt, task state, inputs, outputs and logs. Keel Job executions retain the project, targets and pinned Flow version. Runtime success is separate from business acceptance.'},
 {title:'AI and project context',text:'Configure Flows in AI Provider to select the assistant model. AI returns suggestions and drafts; review them in the editor before saving or executing. Keel authorizes each project request. Community templates are pinned local resources; browsing never contacts vendor websites.'}
])
const visible=computed(()=>items.value.filter(item=>(item.title+' '+item.text).toLowerCase().includes(query.value.toLowerCase())))
</script>
<style scoped>.local-help{height:100%;overflow:auto;padding:var(--ks-spacing-4);display:flex;flex-direction:column;gap:var(--ks-spacing-4)}</style>
