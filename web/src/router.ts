import { createRouter, createWebHistory } from 'vue-router'
import ModelsWorkspace from './views/ModelsWorkspace.vue'
import Operations from './views/Operations.vue'
import Keys from './views/Keys.vue'
import Logs from './views/Logs.vue'
import Analytics from './views/Analytics.vue'
import Settings from './views/Settings.vue'
import CatalogSources from './views/CatalogSources.vue'
import Profiles from './views/Profiles.vue'
import ModelDetail from './views/ModelDetail.vue'
import FallbackPage from './views/FallbackPage.vue'
import Fusion from './views/Fusion.vue'
import Signals from './views/Signals.vue'
import NotFound from './views/NotFound.vue'

const ws = (kind: string) => ({ component: ModelsWorkspace, props: { kind } })

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', redirect: '/models/chat' },
    { path: '/models', redirect: '/models/chat' },
    { path: '/models/chat', ...ws('chat') },
    { path: '/models/image', ...ws('image') },
    { path: '/models/video', ...ws('video') },
    { path: '/models/audio', ...ws('audio') },
    { path: '/models/embeddings', ...ws('embeddings') },
    { path: '/models/search', ...ws('search') },
    { path: '/models/decision', ...ws('decision') },
    { path: '/models/fusion', name: 'fusion', component: Fusion },
    { path: '/models/chat/fallback', name: 'fallback', component: FallbackPage },
    { path: '/models/:kind/:id', name: 'model-detail', component: ModelDetail, props: true },
    { path: '/keys', name: 'keys', component: Keys },
    { path: '/signals', name: 'signals', component: Signals },
    { path: '/ops', name: 'ops', component: Operations },
    { path: '/agents', name: 'agents', component: () => import('./views/Agents.vue') },
    { path: '/analytics', name: 'analytics', component: Analytics },
    { path: '/logs', name: 'logs', component: Logs },
    { path: '/catalog', name: 'catalog', component: CatalogSources },
    { path: '/profiles', name: 'profiles', component: Profiles },
    { path: '/settings', name: 'settings', component: Settings },
    { path: '/:catchAll', name: 'not-found', component: NotFound },

  ],
})
