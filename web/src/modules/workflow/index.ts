import { defineModule } from '@/kernel/module'

export default defineModule({
  name: 'workflow',
  locales: import.meta.glob('./locales/*.ts') as any,
  views: {
    'workflow/apply': () => import('./views/ApplyView.vue'),
    'workflow/apply-form': () => import('./views/ApplyFormView.vue'),
    'workflow/todo': () => import('./views/TodoView.vue'),
    'workflow/done': () => import('./views/DoneView.vue'),
    'workflow/cc': () => import('./views/CCView.vue'),
    'workflow/mine': () => import('./views/MineView.vue'),
    'workflow/instances': () => import('./views/InstanceView.vue'),
    'workflow/delegates': () => import('./views/DelegateView.vue'),
    'workflow/definitions': () => import('./views/DefinitionView.vue'),
    'workflow/definition-design': () => import('./views/DefinitionDesignView.vue'),
  },
  slots: {
    'dashboard:cards': () => import('./components/PendingTodoCard.vue'),
  },
})
