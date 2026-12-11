import {
  createRouter,
  defineRoute,
  defineRoutes,
  useIsRouting,
  useNavigate,
} from '@solidjs/router';
import { lazy, onSettled, Show } from 'solid-js';
import { AuthenticatedLayout } from './components/shell';
import { ToastProvider } from './components/toast';
import { I18nProvider, useI18n } from './i18n';
import { FeedsPage } from './pages/feeds';
import { HomePage } from './pages/home';
import { Login } from './pages/login';
import { SettingsPage } from './pages/settings';
import { ThemeProvider } from './theme';

const ScriptPage = lazy(() => import('./pages/script-page'), {
  export: 'ScriptPage',
});

const TokensPage = lazy(() => import('./pages/tokens'), {
  export: 'TokensPage',
});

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
        defineRoute({ path: '/feeds', component: FeedsPage }),
        defineRoute({ path: '/tokens', component: TokensPage }),
        defineRoute({ path: '/settings', component: SettingsPage }),
        defineRoute({ path: '/scripts/new', component: ScriptPage }),
        defineRoute({ path: '/scripts/:id', component: ScriptPage }),
      ]),
    }),
    defineRoute({ path: '/*rest', component: HomeRedirect }),
  ]),
});

const NavigationStatus = () => {
  const routing = useIsRouting();
  const { t } = useI18n();

  return (
    <Show when={routing()}>
      <div
        role="status"
        class="pointer-events-none fixed inset-x-0 top-0 z-40 h-1"
      >
        <progress
          class="progress progress-primary block h-full w-full rounded-none"
          aria-label={t('app.loading')}
        />
      </div>
    </Show>
  );
};

export const App = () => (
  <I18nProvider>
    <ThemeProvider>
      <ToastProvider>
        <Router>
          {(props) => (
            <>
              <NavigationStatus />
              {props.children}
            </>
          )}
        </Router>
      </ToastProvider>
    </ThemeProvider>
  </I18nProvider>
);
