import {defineConfig} from 'vite'
import vue from '@vitejs/plugin-vue'
import path from 'node:path'
import {consolidateChunks} from './plugins/consolidateChunks.js'
export default defineConfig({
  base: '/flows-workbench/',
  resolve: {alias: [
    {find:'override',replacement:path.resolve('src/override')},
    {find:/^moment-timezone$/,replacement:'moment-timezone/builds/moment-timezone-with-data-1970-2030'}
  ],dedupe:['vue','vue-router','pinia','echarts','vue-echarts','@vue-flow/core']},
  plugins:[consolidateChunks(),vue({template:{compilerOptions:{isCustomElement:t=>t==='rapi-doc'}}})],
  css: {postcss:{plugins:[{postcssPlugin:'keel-scope',OnceExit(root){
    root.walkRules(rule=>{if(/(^|,)\s*(html|body|:root)/.test(rule.selector))rule.selector=rule.selector.replace(/(^|,)\s*(html:root|:root|html|body)(?=[\s{,.#:\[]|$)/g,'$1:scope')})
    const scope=root.clone();root.removeAll();root.append({name:'scope',params:'(#kestra-workbench)',nodes:scope.nodes})
  }}]}},
  build:{target:'es2022',outDir:process.env.KEEL_WORKBENCH_OUTPUT,emptyOutDir:true,cssCodeSplit:true,rollupOptions:{input:'keel/entry.ts',preserveEntrySignatures:'allow-extension',output:{entryFileNames:'entry-[hash].js',chunkFileNames:'assets/[name]-[hash].js',assetFileNames:'assets/[name]-[hash][extname]'}},manifest:true},
  worker:{format:'es'}
})
