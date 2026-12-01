import {
  createRouter,
  defineRoute,
  defineRoutes,
  useNavigate,
} from '@solidjs/router';
import { onSettled } from 'solid-js';
import { AuthenticatedLayout } from './components/shell';
import { ToastProvider } from './components/toast';
import { I18nProvider } from './i18n';
import { FeedDetail } from './pages/feed-detail';
import { FeedItemsPage } from './pages/feed-items';
import { FeedList } from './pages/feed-list';
import { FeedNew } from './pages/feed-new';
import { FeedScriptPage } from './pages/feed-script';
import { FeedSettingsPage } from './pages/feed-settings';
import { Login } from './pages/login';
import { SettingsPage } from './pages/settings';
import { ThemeProvider } from './theme';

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
        defineRoute({ path: '/feeds/new', component: FeedNew }),
        defineRoute({
          path: '/feeds/:id',
          component: FeedDetail,
          children: defineRoutes([
            defineRoute({ path: '/', component: FeedItemsPage }),
            defineRoute({ path: '/script', component: FeedScriptPage }),
            defineRoute({ path: '/settings', component: FeedSettingsPage }),
          ]),
        }),
        defineRoute({ path: '/settings', component: SettingsPage }),
      ]),
    }),
    defineRoute({ path: '/*rest', component: HomeRedirect }),
  ]),
});

export const App = () => (
  <I18nProvider>
    <ThemeProvider>
      <ToastProvider>
        <Router />
      </ToastProvider>
    </ThemeProvider>
  </I18nProvider>
);
