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
import { HomePage } from './pages/home';
import { Login } from './pages/login';
import { ScriptPage } from './pages/script-page';
import { SettingsPage } from './pages/settings';
import { SubscriptionsPage } from './pages/subscriptions';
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
        defineRoute({ path: '/', component: HomePage }),
        defineRoute({ path: '/scripts/new', component: ScriptPage }),
        defineRoute({ path: '/scripts/:id', component: ScriptPage }),
        defineRoute({ path: '/subscriptions', component: SubscriptionsPage }),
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
