import {
  createRouter,
  defineRoute,
  defineRoutes,
  useNavigate,
} from '@solidjs/router';
import { onSettled } from 'solid-js';
import { AuthenticatedLayout } from './components/layout';
import { I18nProvider } from './i18n';
import { FeedEdit } from './pages/feed-edit';
import { FeedList } from './pages/feed-list';
import { Login } from './pages/login';
import { SettingsPage } from './pages/settings';

const HomeRedirect = () => {
  const navigate = useNavigate();
  onSettled(() => navigate('/', { replace: true }));

  return null;
};

const Router = createRouter({
  routes: defineRoutes([
    defineRoute({ path: '/login', component: Login }),
    defineRoute({
      component: AuthenticatedLayout,
      children: defineRoutes([
        defineRoute({ path: '/', component: FeedList }),
        defineRoute({ path: '/feeds/new', component: FeedEdit }),
        defineRoute({ path: '/feeds/:id', component: FeedEdit }),
        defineRoute({ path: '/settings', component: SettingsPage }),
      ]),
    }),
    defineRoute({ path: '/*rest', component: HomeRedirect }),
  ]),
});

export const App = () => (
  <I18nProvider>
    <Router />
  </I18nProvider>
);
